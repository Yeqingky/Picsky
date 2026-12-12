package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/config"
	"github.com/yeqingky/Picsky/internal/hashing"
	"github.com/yeqingky/Picsky/internal/imgdetect"
	"github.com/yeqingky/Picsky/internal/model"
	"github.com/yeqingky/Picsky/internal/spool"
	"github.com/yeqingky/Picsky/internal/storage"
)

// MaxUploadSize 是单次上传的硬上限: 后端无分片能力, 超过该体积直接拒绝.
const MaxUploadSize int64 = 2 << 30

// maxAuditErrorBytes 限制失败日志中的原始错误长度.
const maxAuditErrorBytes = 2048

// Upload 实现上传流程: 校验, 哈希层与路径层冲突检查, 外部写入, 记录入库与配额计费.
type Upload struct {
	db       *gorm.DB
	cfg      *config.Config
	settings *Settings
	audit    *Audit
	limiter  *RateLimiter
	policies *Policies
	log      *slog.Logger

	pathLockMu sync.Mutex
	pathLocks  map[int64]*sync.Mutex

	concurrencyMu sync.Mutex
	concurrency   map[int64]*policyConcurrency

	contentMu      sync.Mutex
	contentPending map[string]chan struct{}

	pathKeyMu sync.Mutex
	pathKeys  map[string]*pathKeyLock

	userConcurrencyMu sync.Mutex
	userConcurrency   map[int64]int
}

// NewUpload 创建上传服务.
func NewUpload(database *gorm.DB, cfg *config.Config, settings *Settings, audit *Audit, policies *Policies, log *slog.Logger) *Upload {
	return &Upload{
		db:              database,
		cfg:             cfg,
		settings:        settings,
		audit:           audit,
		limiter:         NewRateLimiter(time.Minute),
		policies:        policies,
		pathLocks:       make(map[int64]*sync.Mutex),
		concurrency:     make(map[int64]*policyConcurrency),
		contentPending:  make(map[string]chan struct{}),
		pathKeys:        make(map[string]*pathKeyLock),
		userConcurrency: make(map[int64]int),
		log:             log,
	}
}

// SpooledUpload 是已完整缓冲并可重读的上传内容.
type SpooledUpload struct {
	Spool     *spool.Spool
	Hashes    hashing.Result
	Head      []byte
	Filename  string
	Truncated bool // limit 非 0 且输入超过 limit 时为 true, 调用方必须拒绝
}

// SpoolReader 单遍读取输入: 同时计算全部哈希并缓冲内容.
// limit 为允许的最大字节数 (0 表示不限); 超过 limit 时截断并置 Truncated, 由调用方拒绝该请求.
func SpoolReader(tempDir string, memLimit int64, reader io.Reader, filename string, limit int64) (*SpooledUpload, error) {
	buffer := spool.New(tempDir, memLimit)
	hasher := hashing.New()

	source := reader
	if limit > 0 {
		source = io.LimitReader(reader, limit+1)
	}
	written, err := io.Copy(io.MultiWriter(buffer, hasher), source)
	if err != nil {
		buffer.Close()
		return nil, apperr.ErrInvalidRequest.WithMessage("读取上传内容失败: " + err.Error())
	}

	spooled := &SpooledUpload{
		Spool:     buffer,
		Hashes:    hasher.Result(),
		Filename:  filename,
		Truncated: limit > 0 && written > limit,
	}
	if seekable, err := buffer.Reader(); err == nil {
		head := make([]byte, 512)
		read, readErr := io.ReadFull(seekable, head)
		if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
			buffer.Close()
			return nil, apperr.ErrInvalidRequest.WithMessage("读取上传内容失败: " + readErr.Error())
		}
		spooled.Head = head[:read]
	}
	return spooled, nil
}

// UploadRequest 是一次上传请求.
type UploadRequest struct {
	Principal *Principal
	PolicyID  *int64
	Spooled   *SpooledUpload
	Source    string
	ClientIP  string
	UserAgent string
	Permit    *UploadPermit
}

// UploadPermit 是在读取请求体前预留的单次上传许可.
type UploadPermit struct {
	upload      *Upload
	userID      int64
	used        atomic.Bool
	release     func()
	releaseOnce sync.Once
}

// Release 释放预检占用的用户并发名额; 重复调用无副作用.
func (p *UploadPermit) Release() {
	if p == nil {
		return
	}
	p.releaseOnce.Do(func() {
		if p.release != nil {
			p.release()
		}
	})
}

// UploadResult 是上传结果.
type UploadResult struct {
	Record       *model.Image
	URLs         []model.PolicyURL
	Distribution string
	Dedup        bool
	QuotaCharged bool
	Status       int
}

// Preflight 校验上传权限并预留限流额度, 应在读取 multipart 文件内容前调用.
func (u *Upload) Preflight(principal *Principal) (*UploadPermit, error) {
	if principal == nil || principal.User == nil {
		return nil, apperr.ErrUnauthorized
	}
	if !principal.Has(model.PermUpload) {
		return nil, apperr.ErrForbidden.WithMessage("当前用户组没有上传权限")
	}
	if err := u.allowRateLimit(principal); err != nil {
		return nil, err
	}
	release, err := u.acquireUserConcurrency(principal.User.ID, EffectiveConcurrencyLimit(principal.Group))
	if err != nil {
		return nil, err
	}
	return &UploadPermit{upload: u, userID: principal.User.ID, release: release}, nil
}

// acquireUserConcurrency 占用一个用户并发上传名额; 超过上限返回 429.
func (u *Upload) acquireUserConcurrency(userID int64, limit int) (func(), error) {
	if limit <= 0 {
		return func() {}, nil
	}
	u.userConcurrencyMu.Lock()
	current := u.userConcurrency[userID]
	if current >= limit {
		u.userConcurrencyMu.Unlock()
		return nil, apperr.ErrRateLimited.
			WithMessage("并发上传数超过用户组上限").
			WithDetails(map[string]any{"concurrency_limit": limit})
	}
	u.userConcurrency[userID] = current + 1
	u.userConcurrencyMu.Unlock()

	return func() {
		u.userConcurrencyMu.Lock()
		if current := u.userConcurrency[userID]; current <= 1 {
			delete(u.userConcurrency, userID)
		} else {
			u.userConcurrency[userID] = current - 1
		}
		u.userConcurrencyMu.Unlock()
	}, nil
}

func (u *Upload) allowRateLimit(principal *Principal) error {
	rateLimit := EffectiveUploadRateLimit(principal.Group)
	if rateLimit <= 0 {
		return nil
	}
	allowed, retryAfter := u.limiter.Allow(fmt.Sprintf("upload:%d", principal.User.ID), rateLimit)
	if allowed {
		return nil
	}
	seconds := int(retryAfter.Seconds()) + 1
	return apperr.ErrRateLimited.WithDetails(map[string]any{"retry_after_seconds": seconds})
}

// Upload 执行上传, 并在失败时写入日志.
func (u *Upload) Upload(ctx context.Context, req UploadRequest) (*UploadResult, error) {
	result, err := u.upload(ctx, req)
	if err != nil {
		u.RecordFailure(req, "upload", err)
	}
	return result, err
}

// RecordFailure 写入上传失败日志; 由 API 层用于预检与解析阶段的失败.
func (u *Upload) RecordFailure(req UploadRequest, stage string, err error) {
	if u == nil || u.audit == nil || err == nil || req.Principal == nil || req.Principal.User == nil {
		return
	}
	apiErr := apperr.From(err)
	detail := map[string]any{
		"success":    false,
		"stage":      stage,
		"source":     sourceOrDefault(req.Source),
		"error":      truncate(err.Error(), maxAuditErrorBytes),
		"error_code": apiErr.Code,
		"status":     apiErr.Status,
	}
	if apiErr.Details != nil {
		detail["error_details"] = apiErr.Details
	}
	var targetID *int64
	targetType := ""
	if req.PolicyID != nil {
		policyID := *req.PolicyID
		targetID = &policyID
		targetType = "policy"
		detail["policy_id"] = policyID
	}
	if req.Spooled != nil {
		detail["size"] = req.Spooled.Hashes.Size
		detail["original_filename"] = truncate(req.Spooled.Filename, maxAuditFilenameBytes)
	}
	u.audit.Recordf(Entry{
		UserID:     &req.Principal.User.ID,
		Action:     "upload_failed",
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		IP:         req.ClientIP,
		UserAgent:  req.UserAgent,
	})
}

// upload 执行上传主流程.
func (u *Upload) upload(ctx context.Context, req UploadRequest) (*UploadResult, error) {
	if req.Principal == nil || req.Principal.User == nil {
		return nil, apperr.ErrUnauthorized
	}
	user := req.Principal.User
	if !req.Principal.Has(model.PermUpload) {
		return nil, apperr.ErrForbidden.WithMessage("当前用户组没有上传权限")
	}

	if req.Permit != nil && (req.Permit.upload != u || req.Permit.userID != user.ID || !req.Permit.used.CompareAndSwap(false, true)) {
		return nil, apperr.ErrInvalidRequest.WithMessage("上传预检许可无效")
	}
	if req.Spooled == nil || req.Spooled.Spool == nil {
		return nil, apperr.ErrInvalidRequest.WithMessage("缺少上传内容")
	}

	detected := imgdetect.Detect(req.Spooled.Head)
	if imgdetect.IsSVG(detected) {
		return nil, apperr.ErrUnsupportedFormat.WithMessage("系统级禁止上传 SVG")
	}
	if !imgdetect.IsImage(detected) {
		return nil, apperr.ErrUnsupportedFormat.WithMessage("仅支持位图图片, 探测到 " + detected.Format)
	}
	allowedFormats := EffectiveAllowedFormats(u.settings)
	if !formatAllowed(detected.Format, allowedFormats) {
		return nil, apperr.ErrUnsupportedFormat.WithDetails(map[string]any{
			"format":  detected.Format,
			"allowed": allowedFormats,
		})
	}

	sums := req.Spooled.Hashes
	if req.Permit == nil {
		if err := u.allowRateLimit(req.Principal); err != nil {
			return nil, err
		}
	}

	policy, err := u.policies.Resolve(req.Principal, req.PolicyID)
	if err != nil {
		return nil, err
	}
	spec, specFound := storage.SpecOf(policy.Type)
	if specFound {
		if err := checkPolicyFormats(spec.Formats, detected.Format); err != nil {
			return nil, err
		}
	}
	// 单文件上限按 全局 -> 用户组 -> 存储驱动 的顺序判定:
	// 用户组覆盖只在未触发系统基线时生效, 驱动上限始终生效 (docs/permissions.md 第 4 节).
	limits := FileSizeLimits(SystemMaxFileSize(u.settings), groupMaxFileSize(req.Principal.Group), policyStorageMaxFileSize(policy, spec))
	if req.Spooled.Truncated || (limits.Effective > 0 && sums.Size > limits.Effective) {
		return nil, fileSizeLimitError(limits, sums.Size)
	}
	adapter, err := u.policies.Adapter(policy)
	if err != nil {
		return nil, err
	}
	urls, err := u.policies.URLs(policy.ID)
	if err != nil {
		return nil, err
	}
	// 由后端分配直链的驱动默认不配置分发域名; 声明前缀覆盖时可选用默认域名替换直链前缀.
	prefixOverride := spec.URLFromBackend && spec.URLPrefixOverride
	defaultURL := ""
	if len(urls) > 0 && (!spec.URLFromBackend || prefixOverride) {
		defaultURL, err = u.policies.DefaultURL(policy.ID)
		if err != nil {
			return nil, err
		}
	}
	caps := adapter.Capabilities()
	local := policy.Distribution == model.DistributionLocal
	if local {
		if !caps.Has(storage.CapRead) {
			return nil, apperr.ErrInvalidRequest.WithMessage("该存储驱动不支持本地分发")
		}
		if _, ok := adapter.(storage.FileURLProvider); !ok {
			return nil, apperr.ErrInternal.WithMessage("存储驱动未提供本地文件访问链接")
		}
	}

	// 同一去重集合内的相同内容串行: 并发相同内容只写一次外部对象, 等待者复用已有记录.
	releaseContent, err := u.acquireContentUpload(ctx, contentScope(policy), sums.SHA256)
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage("等待相同内容上传失败: " + err.Error())
	}
	defer releaseContent()

	// 冲突检查第一层: 远程策略在同策略内按内容去重; 本地策略共享同一套去重集合.
	existing, err := u.contentRecordForUpload(policy, sums.SHA256)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return u.reuseRecord(req, policy, defaultURL, urls, existing)
	}

	// 冲突检查第二层: 路径与外部对象.
	renderer, err := storage.NewPathRenderer(policy.PathTemplate, storage.PathVars{
		MD5:    sums.MD5,
		SHA256: sums.SHA256,
		SHA512: sums.SHA512,
		Ext:    detected.Ext,
	})
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage("魔法路径渲染失败: " + err.Error())
	}
	// 存储写入并发上限: 同一策略同时执行的外部操作不超过配置值.
	concurrency := policy.ConcurrencyLimit
	if concurrency <= 0 {
		concurrency = model.DefaultConcurrencyLimit
	}
	releaseConcurrency := u.acquirePolicyConcurrency(policy.ID, concurrency)
	defer releaseConcurrency()

	prefixDir := storagePrefix(policy)
	lockPath := local || policy.ConflictPolicy == model.ConflictRename || renderer.HasSequence()
	lockID := policy.ID
	if local {
		lockID = 0
	}

	type pathCandidate struct {
		reuse     *model.Image
		relPath   string
		objectKey string
		sequence  uint64
	}

	// 路径选择: 序号分配与 rename 递增在策略路径锁内完成, 避免并发选择同一路径.
	selectPath := func() (pathCandidate, error) {
		unlockPath := func() {}
		if lockPath {
			unlockPath = u.lockPolicyPath(lockID)
		}
		defer unlockPath()

		concurrentExisting, err := u.contentRecordForUpload(policy, sums.SHA256)
		if err != nil {
			return pathCandidate{}, err
		}
		if concurrentExisting != nil {
			return pathCandidate{reuse: concurrentExisting}, nil
		}

		sequence := uint64(0)
		fromReleased := false
		excludedSequences := map[uint64]struct{}{}
		if renderer.HasSequence() {
			allocation, err := allocatePolicySequence(u.db, policy, excludedSequences)
			if err != nil {
				return pathCandidate{}, err
			}
			sequence, fromReleased = allocation.Value, allocation.FromReleased
		}
		relPath, err := renderer.Render(sequence)
		if err != nil {
			return pathCandidate{}, apperr.ErrInternal.WithMessage("魔法路径渲染失败: " + err.Error())
		}
		for {
			objectKey := storage.WithPrefix(prefixDir, relPath)
			conflictRecord, err := u.recordAtPath(policy, relPath, objectKey)
			if err != nil {
				return pathCandidate{}, err
			}
			objectExists := conflictRecord != nil
			if conflictRecord == nil && caps.Has(storage.CapStat) {
				exists, statErr := u.statObject(ctx, adapter, objectKey)
				if statErr != nil {
					u.log.Error("冲突检查时查询外部对象失败", "policy_id", policy.ID, "object_key", objectKey, "error", statErr)
					return pathCandidate{}, apperr.ErrBackend.WithMessage("查询存储对象状态失败")
				}
				objectExists = exists
			}
			if !objectExists {
				return pathCandidate{relPath: relPath, objectKey: objectKey, sequence: sequence}, nil
			}
			if conflictRecord != nil && conflictRecord.SHA256 == sums.SHA256 {
				return pathCandidate{reuse: conflictRecord}, nil
			}
			if conflictRecord == nil {
				// 对象已存在但记录尚不可见: 可能是并发上传相同内容, 先按内容再确认一次.
				contentRecord, err := u.contentRecordForUser(policy, sums.SHA256, user.ID)
				if err != nil {
					return pathCandidate{}, err
				}
				if contentRecord != nil {
					return pathCandidate{reuse: contentRecord}, nil
				}
			}

			switch policy.ConflictPolicy {
			case model.ConflictSkip:
				return pathCandidate{}, apperr.ErrPathConflict.WithDetails(map[string]any{
					"object_key": objectKey,
					"policy":     policy.ConflictPolicy,
				})
			case model.ConflictRename:
				if renderer.HasSequence() {
					if fromReleased {
						if err := releasePolicySequence(u.db, policy, sequence); err != nil {
							u.log.Warn("归还未使用的释放序号失败", "policy_id", policy.ID, "sequence", sequence, "error", err)
						}
						excludedSequences[sequence] = struct{}{}
					}
					allocation, err := allocatePolicySequence(u.db, policy, excludedSequences)
					if err != nil {
						return pathCandidate{}, err
					}
					sequence, fromReleased = allocation.Value, allocation.FromReleased
				} else if sequence == 0 {
					prefix, suffix := renderer.SequencePattern()
					maxSequence, err := u.maxPathSequence(policy, prefix, suffix)
					if err != nil {
						return pathCandidate{}, err
					}
					sequence, err = nextPathSequence(maxSequence)
					if err != nil {
						return pathCandidate{}, apperr.ErrPathConflict.WithMessage(err.Error())
					}
				} else {
					sequence, err = nextPathSequence(sequence)
					if err != nil {
						return pathCandidate{}, apperr.ErrPathConflict.WithMessage(err.Error())
					}
				}
				relPath, err = renderer.Render(sequence)
				if err != nil {
					return pathCandidate{}, apperr.ErrPathConflict.WithMessage("递增序号后路径无效: " + err.Error())
				}
			default:
				return pathCandidate{}, apperr.ErrPathConflict
			}
		}
	}

	var relPath, objectKey string
	var storageSequence uint64
	for {
		candidate, err := selectPath()
		if err != nil {
			return nil, err
		}
		if candidate.reuse != nil {
			return u.reuseRecord(req, policy, defaultURL, urls, candidate.reuse)
		}

		// 目标键锁: 同一路径的写入串行, 复核后确认路径仍空闲.
		unlockKey := u.lockPathKey(pathKey(policy, candidate.relPath, candidate.objectKey))
		conflictRecord, err := u.recordAtPath(policy, candidate.relPath, candidate.objectKey)
		if err != nil {
			unlockKey()
			return nil, err
		}
		objectExists := conflictRecord != nil
		if conflictRecord == nil && caps.Has(storage.CapStat) {
			exists, statErr := u.statObject(ctx, adapter, candidate.objectKey)
			if statErr != nil {
				unlockKey()
				u.log.Error("冲突复核时查询外部对象失败", "policy_id", policy.ID, "object_key", candidate.objectKey, "error", statErr)
				return nil, apperr.ErrBackend.WithMessage("查询存储对象状态失败")
			}
			objectExists = exists
		}
		if objectExists {
			unlockKey()
			if conflictRecord != nil && conflictRecord.SHA256 == sums.SHA256 {
				return u.reuseRecord(req, policy, defaultURL, urls, conflictRecord)
			}
			continue
		}

		relPath, objectKey = candidate.relPath, candidate.objectKey
		storageSequence = candidate.sequence
		defer unlockKey()
		break
	}

	// 提前判定计费与配额: 明显超限时不必写入外部对象; 事务内会再次原子校验.
	existingForKey, err := u.recordAtPath(policy, relPath, objectKey)
	if err != nil {
		return nil, err
	}
	if existingForKey == nil {
		quotaUser, err := u.freshUser(user.ID)
		if err != nil {
			return nil, err
		}
		if err := CheckQuota(EffectiveQuota(req.Principal.Group, quotaUser), 1, sums.Size); err != nil {
			return nil, err
		}
	}

	// 写入外部对象.
	body, err := req.Spooled.Spool.Reader()
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage("读取缓冲内容失败: " + err.Error())
	}
	putResult, err := adapter.Put(ctx, objectKey, body, sums.Size, detected.MIME)
	if err != nil {
		u.log.Error("写入外部对象失败", "policy_id", policy.ID, "object_key", objectKey, "error", err)
		if errors.Is(err, storage.ErrObjectExists) {
			return nil, apperr.ErrPathConflict.WithMessage("目标文件已存在")
		}
		return nil, apperr.ErrBackend.WithMessage(err.Error())
	}
	var recordURL string
	if local {
		objectPath := objectKey
		if value := strings.TrimSpace(putResult.ObjectKey); value != "" {
			objectPath = strings.Trim(value, "/")
		}
		recordURL, err = localFileAccessURL(adapter, objectPath, putResult)
		if err != nil {
			return nil, apperr.ErrBackend.WithMessage(err.Error())
		}
		if prefixDir == "" && objectPath != objectKey {
			relPath = objectPath
		}
		objectKey = objectPath
	} else {
		var objectPath string
		recordURL, objectPath, err = resolveRecordURL(defaultURL, relPath, prefixOverride, putResult)
		if err != nil {
			return nil, apperr.ErrBackend.WithMessage(err.Error())
		}
		if prefixDir == "" {
			relPath = objectPath
		}
		objectKey = objectPath
	}

	now := nowUTC()
	distPath := ""
	if local {
		template := strings.TrimSpace(policy.DistributionTemplate)
		if template == "" {
			// 兼容直接构造的旧策略; 未配置模板时沿用旧的域名 + rel_path 行为.
			template = "/{storage_path}"
		}
		renderer, err := storage.NewDistributionRenderer(template, storage.PathVars{
			MD5:         sums.MD5,
			SHA256:      sums.SHA256,
			SHA512:      sums.SHA512,
			Ext:         detected.Ext,
			PolicyID:    strconv.FormatInt(policy.ID, 10),
			StoragePath: relPath,
		})
		if err != nil {
			return nil, apperr.ErrInternal.WithMessage("分发路径渲染失败: " + err.Error())
		}
		distPath, err = renderer.Render(storageSequence)
		if err != nil {
			return nil, apperr.ErrInternal.WithMessage("分发路径渲染失败: " + err.Error())
		}
	}
	record := model.Image{
		UserID:           user.ID,
		PolicyID:         policy.ID,
		RelPath:          relPath,
		DistPath:         distPath,
		ObjectKey:        objectKey,
		MD5:              sums.MD5,
		SHA1:             sums.SHA1,
		SHA256:           sums.SHA256,
		SHA512:           sums.SHA512,
		Size:             sums.Size,
		Kind:             model.KindImage,
		Format:           detected.Format,
		Ext:              detected.Ext,
		MIME:             detected.MIME,
		OriginalFilename: imgdetect.SanitizeFilenameBase(req.Spooled.Filename) + "." + detected.Ext,
		URL:              recordURL,
		Source:           sourceOrDefault(req.Source),
		ClientIP:         truncate(req.ClientIP, 45),
		CreatedAt:        now,
	}
	if width, height := imgdetect.Dimensions(body, detected); width > 0 && height > 0 {
		record.Width = &width
		record.Height = &height
	}

	// 事务内重新判定计费并原子入账: 并发上传相同内容时只保留一条计费记录.
	var (
		charged bool
		reused  *model.Image
	)
	if err := u.db.Transaction(func(tx *gorm.DB) error {
		existing, err := recordForKeyTx(tx, policy.ID, objectKey)
		if err != nil {
			return err
		}

		// 并发上传相同内容: 幂等复用已有记录, 不新建.
		if existing != nil && existing.UserID == user.ID && existing.SHA256 == sums.SHA256 {
			reused = existing
			return nil
		}

		// 事务内再按内容确认一次 (串行化点): 并发相同内容上传只保留一条计费记录.
		contentRecord, err := contentRecordTx(tx, policy.ID, sums.SHA256, user.ID)
		if err != nil {
			return err
		}
		if contentRecord != nil && contentRecord.SHA256 == sums.SHA256 {
			reused = contentRecord
			return nil
		}

		charge := existing == nil
		if charge {
			locked, err := u.lockUserTx(tx, user.ID)
			if err != nil {
				return err
			}
			if err := CheckQuota(EffectiveQuota(req.Principal.Group, locked), 1, sums.Size); err != nil {
				return err
			}
		}
		record.QuotaCharged = charge
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		if charge {
			if err := tx.Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
				"used_images": gorm.Expr("used_images + 1"),
				"used_bytes":  gorm.Expr("used_bytes + ?", sums.Size),
				"updated_at":  now,
			}).Error; err != nil {
				return err
			}
		}
		charged = charge
		return nil
	}); err != nil {
		if apiErr := apperr.From(err); apiErr.Status < http.StatusInternalServerError {
			return nil, apiErr
		}
		// 外部对象已写入但没有记录: 属文档中已知的孤立对象竞态, 由维护任务或人工处理.
		u.log.Warn("写入图片记录失败, 可能存在孤立对象", "object_key", objectKey, "error", err)
		return nil, apperr.ErrInternal.WithMessage("写入图片记录失败: " + err.Error())
	}

	if reused != nil {
		u.audit.Recordf(Entry{
			UserID:     &user.ID,
			Action:     "upload",
			TargetType: "image",
			TargetID:   &reused.ID,
			Detail: map[string]any{
				"policy_id":     policy.ID,
				"object_key":    reused.ObjectKey,
				"size":          reused.Size,
				"sha256":        reused.SHA256,
				"dedup":         true,
				"concurrent":    true,
				"quota_charged": reused.QuotaCharged,
			},
			IP:        req.ClientIP,
			UserAgent: req.UserAgent,
		})
		return &UploadResult{Record: reused, URLs: urls, Distribution: policy.Distribution, Dedup: true, QuotaCharged: reused.QuotaCharged, Status: http.StatusOK}, nil
	}

	u.audit.Recordf(Entry{
		UserID:     &user.ID,
		Action:     "upload",
		TargetType: "image",
		TargetID:   &record.ID,
		Detail: map[string]any{
			"policy_id":         policy.ID,
			"object_key":        objectKey,
			"size":              sums.Size,
			"format":            detected.Format,
			"original_filename": truncate(req.Spooled.Filename, maxAuditFilenameBytes),
			"sha256":            sums.SHA256,
			"dedup":             false,
			"quota_charged":     charged,
		},
		IP:        req.ClientIP,
		UserAgent: req.UserAgent,
	})

	return &UploadResult{Record: &record, URLs: urls, Distribution: policy.Distribution, Dedup: false, QuotaCharged: charged, Status: 201}, nil
}

// reuseRecord 复用已有对象: 自己的记录幂等返回, 他人的记录新建免费记录.
func (u *Upload) reuseRecord(req UploadRequest, policy *model.StoragePolicy, defaultURL string, urls []model.PolicyURL, existing *model.Image) (*UploadResult, error) {
	user := req.Principal.User
	recordPolicy := policy
	if existing.PolicyID != policy.ID {
		loaded, err := u.policies.Get(existing.PolicyID)
		if err != nil {
			return nil, err
		}
		recordPolicy = loaded
		urls, err = u.policies.URLs(recordPolicy.ID)
		if err != nil {
			return nil, err
		}
		if recordPolicy.Distribution != model.DistributionLocal {
			defaultURL, err = u.policies.DefaultURL(recordPolicy.ID)
			if err != nil {
				return nil, err
			}
		}
	}
	recordPath := existing.RelPath
	if strings.TrimSpace(recordPath) == "" {
		recordPath = existing.ObjectKey
	}
	if recordPolicy.Distribution != model.DistributionLocal {
		existing.URL = defaultDomainRecordURL(defaultURL, recordPath, existing.URL)
	}
	if existing.UserID == user.ID {
		u.audit.Recordf(Entry{
			UserID:     &user.ID,
			Action:     "upload",
			TargetType: "image",
			TargetID:   &existing.ID,
			Detail: map[string]any{
				"policy_id":         recordPolicy.ID,
				"object_key":        existing.ObjectKey,
				"size":              existing.Size,
				"original_filename": truncate(req.Spooled.Filename, maxAuditFilenameBytes),
				"sha256":            existing.SHA256,
				"dedup":             true,
				"quota_charged":     existing.QuotaCharged,
			},
			IP:        req.ClientIP,
			UserAgent: req.UserAgent,
		})
		return &UploadResult{Record: existing, URLs: urls, Distribution: recordPolicy.Distribution, Dedup: true, QuotaCharged: existing.QuotaCharged, Status: 200}, nil
	}

	now := nowUTC()
	record := model.Image{
		UserID:           user.ID,
		PolicyID:         existing.PolicyID,
		RelPath:          existing.RelPath,
		DistPath:         existing.DistPath,
		ObjectKey:        existing.ObjectKey,
		MD5:              existing.MD5,
		SHA1:             existing.SHA1,
		SHA256:           existing.SHA256,
		SHA512:           existing.SHA512,
		Size:             existing.Size,
		Kind:             model.KindImage,
		Format:           existing.Format,
		Ext:              existing.Ext,
		MIME:             existing.MIME,
		Width:            existing.Width,
		Height:           existing.Height,
		OriginalFilename: imgdetect.SanitizeFilenameBase(req.Spooled.Filename) + "." + existing.Ext,
		URL:              existing.URL,
		QuotaCharged:     false,
		Source:           sourceOrDefault(req.Source),
		ClientIP:         truncate(req.ClientIP, 45),
		CreatedAt:        now,
	}
	if err := u.db.Create(&record).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage("写入复用记录失败: " + err.Error())
	}

	u.audit.Recordf(Entry{
		UserID:     &user.ID,
		Action:     "upload",
		TargetType: "image",
		TargetID:   &record.ID,
		Detail: map[string]any{
			"policy_id":         recordPolicy.ID,
			"object_key":        record.ObjectKey,
			"size":              record.Size,
			"original_filename": truncate(req.Spooled.Filename, maxAuditFilenameBytes),
			"sha256":            record.SHA256,
			"dedup":             true,
			"reused_from":       existing.ID,
			"quota_charged":     false,
		},
		IP:        req.ClientIP,
		UserAgent: req.UserAgent,
	})
	return &UploadResult{Record: &record, URLs: urls, Distribution: recordPolicy.Distribution, Dedup: true, QuotaCharged: false, Status: 200}, nil
}

// checkPolicyFormats 校验驱动声明的图片格式; 空列表表示不额外限制.
func checkPolicyFormats(allowed []string, format string) error {
	if len(allowed) == 0 {
		return nil
	}
	for _, item := range allowed {
		if item == format {
			return nil
		}
	}
	labels := make([]string, len(allowed))
	for i, item := range allowed {
		labels[i] = strings.ToUpper(item)
	}
	return apperr.ErrUnsupportedFormat.
		WithMessage("此存储策略不支持 " + strings.ToUpper(format) + " 格式, 仅支持 " + strings.Join(labels, ", ")).
		WithDetails(map[string]any{"format": format, "allowed": allowed, "scope": "policy"})
}

// policyStorageMaxFileSize 返回策略级与驱动级合并后的上限: 两者都配置时取较小值.
// 策略级上限已由管理接口保证不高于驱动声明, 这里仍取最小值兜底历史数据.
func policyStorageMaxFileSize(policy *model.StoragePolicy, spec storage.Spec) int64 {
	driver := spec.MaxFileSize
	if policy == nil || policy.MaxFileSizeBytes <= 0 {
		return driver
	}
	if driver <= 0 || policy.MaxFileSizeBytes < driver {
		return policy.MaxFileSizeBytes
	}
	return driver
}

// fileSizeLimitError 按生效上限来源生成超限错误; 驱动上限优先说明策略限制.
func fileSizeLimitError(limits FileSizeLimit, size int64) error {
	message := "文件超过单文件上限 " + FormatBytes(limits.Effective)
	if limits.Source == "driver" {
		message = "此存储策略最大支持" + FormatBytes(limits.Driver)
	}
	return apperr.ErrFileTooLarge.WithMessage(message).WithDetails(map[string]any{
		"size":   size,
		"limit":  limits.Effective,
		"scope":  limits.Source,
		"global": limits.Global,
		"group":  limits.Group,
		"driver": limits.Driver,
	})
}

// UploadLimit 计算读取上传输入时的字节上限: 组上限 (或系统上限) 与硬上限取较小值.
func UploadLimit(settings *Settings, group *model.Group) int64 {
	limit := EffectiveMaxFileSize(settings, group)
	if limit <= 0 || limit > MaxUploadSize {
		return MaxUploadSize
	}
	return limit
}

// freshUser 读取用户当前状态, 用于配额与限额判定.
func (u *Upload) freshUser(userID int64) (*model.User, error) {
	var user model.User
	if err := u.db.First(&user, userID).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage("读取用户失败: " + err.Error())
	}
	return &user, nil
}

// uploadContentQuery 构造内容去重查询: 本地策略共享同一套集合, 远程策略限定当前策略.
func uploadContentQuery(tx *gorm.DB, policy *model.StoragePolicy) *gorm.DB {
	query := tx.Model(&model.Image{})
	if policy.Distribution == model.DistributionLocal {
		return query.
			Joins("JOIN storage_policies ON storage_policies.id = images.policy_id").
			Where("storage_policies.distribution = ?", model.DistributionLocal)
	}
	return query.Where("images.policy_id = ?", policy.ID)
}

// contentRecordForUpload 按内容哈希查询可复用的记录, 不限定用户.
func (u *Upload) contentRecordForUpload(policy *model.StoragePolicy, sha256 string) (*model.Image, error) {
	return contentRecordForUploadTx(u.db, policy, sha256)
}

func contentRecordForUploadTx(tx *gorm.DB, policy *model.StoragePolicy, sha256 string) (*model.Image, error) {
	var record model.Image
	err := uploadContentQuery(tx, policy).
		Where("images.sha256 = ? AND images.kind = ?", sha256, model.KindImage).
		Order("images.id ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &record, nil
}

// contentRecordForUser 按内容哈希与用户查询记录, 用于并发路径冲突确认.
func (u *Upload) contentRecordForUser(policy *model.StoragePolicy, sha256 string, userID int64) (*model.Image, error) {
	var record model.Image
	err := uploadContentQuery(u.db, policy).
		Where("images.sha256 = ? AND images.kind = ? AND images.user_id = ?", sha256, model.KindImage, userID).
		Order("images.id ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &record, nil
}

// statMaxAttempts 是外部对象状态查询的超时重试上限 (含首次查询).
const statMaxAttempts = 3

// statObject 查询外部对象是否存在: 仅超时错误重试, 最多 statMaxAttempts 次.
// 对象不存在返回 false, nil; 其他错误立即返回, 由调用方记录日志并转换为通用错误.
func (u *Upload) statObject(ctx context.Context, adapter storage.Adapter, key string) (bool, error) {
	var lastErr error
	for attempt := 1; attempt <= statMaxAttempts; attempt++ {
		if _, err := adapter.Stat(ctx, key); err == nil {
			return true, nil
		} else if errors.Is(err, storage.ErrNotFound) {
			return false, nil
		} else if !isTimeoutError(err) {
			return false, err
		} else {
			lastErr = err
		}
		if attempt < statMaxAttempts {
			u.log.Warn("查询外部对象超时, 重试", "object_key", key, "attempt", attempt, "error", lastErr)
		}
	}
	return false, lastErr
}

// isTimeoutError 判断适配器错误是否由超时引起; 只对超时错误重试.
func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var timeoutErr interface{ Timeout() bool }
	return errors.As(err, &timeoutErr) && timeoutErr.Timeout()
}

// contentRecordTx 在事务内按内容哈希查询同一策略下当前用户的记录.
func contentRecordTx(tx *gorm.DB, policyID int64, sha256 string, userID int64) (*model.Image, error) {
	var record model.Image
	err := tx.Where("policy_id = ? AND sha256 = ? AND user_id = ? AND kind = ?",
		policyID, sha256, userID, model.KindImage).
		Order("id ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &record, nil
}

// recordAtPath 查询目标路径上的记录: 本地策略共享魔法路径集合, 远程策略按对象键.
func (u *Upload) recordAtPath(policy *model.StoragePolicy, relPath, objectKey string) (*model.Image, error) {
	var record model.Image
	query := u.db.Model(&model.Image{})
	if policy.Distribution == model.DistributionLocal {
		query = query.
			Joins("JOIN storage_policies ON storage_policies.id = images.policy_id").
			Where("storage_policies.distribution = ?", model.DistributionLocal).
			Where("images.rel_path = ?", relPath)
	} else {
		query = query.Where("images.policy_id = ? AND images.object_key = ?", policy.ID, objectKey)
	}
	err := query.Order("images.id ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &record, nil
}

// recordForKeyTx 在事务内查询同一策略下指定对象键的记录; 不存在时返回 nil, nil.
func recordForKeyTx(tx *gorm.DB, policyID int64, objectKey string) (*model.Image, error) {
	var record model.Image
	err := tx.Where("policy_id = ? AND object_key = ?", policyID, objectKey).
		Order("id ASC").First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &record, nil
}

// lockUserTx 在事务内读取用户行并加锁: PostgreSQL 使用行锁, SQLite 由单写连接串行化.
func (u *Upload) lockUserTx(tx *gorm.DB, userID int64) (*model.User, error) {
	query := tx
	if u.cfg.DBDriver == "postgres" {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var user model.User
	if err := query.First(&user, userID).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage("读取用户失败: " + err.Error())
	}
	return &user, nil
}

func (u *Upload) lockPolicyPath(policyID int64) func() {
	u.pathLockMu.Lock()
	if u.pathLocks == nil {
		u.pathLocks = make(map[int64]*sync.Mutex)
	}
	lock := u.pathLocks[policyID]
	if lock == nil {
		lock = &sync.Mutex{}
		u.pathLocks[policyID] = lock
	}
	u.pathLockMu.Unlock()

	lock.Lock()
	return lock.Unlock
}

// policyConcurrency 是单个策略的外部写入名额池.
type policyConcurrency struct {
	limit int
	slots chan struct{}
}

// acquirePolicyConcurrency 获取策略的外部写入名额, 返回释放函数.
func (u *Upload) acquirePolicyConcurrency(policyID int64, limit int) func() {
	if limit <= 0 {
		return func() {}
	}
	u.concurrencyMu.Lock()
	entry := u.concurrency[policyID]
	if entry == nil || entry.limit != limit {
		entry = &policyConcurrency{limit: limit, slots: make(chan struct{}, limit)}
		u.concurrency[policyID] = entry
	}
	slots := entry.slots
	u.concurrencyMu.Unlock()

	slots <- struct{}{}
	return func() { <-slots }
}

// acquireContentUpload 串行化同一去重集合内的相同内容, 返回释放函数.
// 等待者被唤醒后重新进入循环, 由后续去重检查复用已完成写入的记录.
func (u *Upload) acquireContentUpload(ctx context.Context, scope, sha256 string) (func(), error) {
	key := scope + ":" + sha256
	for {
		u.contentMu.Lock()
		done, pending := u.contentPending[key]
		if !pending {
			done = make(chan struct{})
			u.contentPending[key] = done
			u.contentMu.Unlock()
			return func() {
				u.contentMu.Lock()
				delete(u.contentPending, key)
				close(done)
				u.contentMu.Unlock()
			}, nil
		}
		u.contentMu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// contentScope 返回内容去重集合键: 本地策略共享, 远程策略按策略隔离.
func contentScope(policy *model.StoragePolicy) string {
	if policy.Distribution == model.DistributionLocal {
		return "local"
	}
	return "policy:" + strconv.FormatInt(policy.ID, 10)
}

// pathKey 返回路径写入锁的键: 本地策略按相对路径共享, 远程策略按对象键隔离.
func pathKey(policy *model.StoragePolicy, relPath, objectKey string) string {
	if policy.Distribution == model.DistributionLocal {
		return "local:" + relPath
	}
	return "policy:" + strconv.FormatInt(policy.ID, 10) + ":" + objectKey
}

// pathKeyLock 是单个目标路径的写入锁, refs 统计持有者与等待者.
type pathKeyLock struct {
	refs int
	mu   sync.Mutex
}

// lockPathKey 锁定目标路径, 返回释放函数.
func (u *Upload) lockPathKey(key string) func() {
	u.pathKeyMu.Lock()
	entry := u.pathKeys[key]
	if entry == nil {
		entry = &pathKeyLock{}
		u.pathKeys[key] = entry
	}
	entry.refs++
	u.pathKeyMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		u.pathKeyMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(u.pathKeys, key)
		}
		u.pathKeyMu.Unlock()
	}
}

func (u *Upload) maxPathSequence(policy *model.StoragePolicy, prefix, suffix string) (uint64, error) {
	pattern := escapeLikeLiteral(prefix) + "%" + escapeLikeLiteral(suffix)
	query := u.db.Model(&model.Image{}).Select("images.rel_path")
	if policy.Distribution == model.DistributionLocal {
		query = query.
			Joins("JOIN storage_policies ON storage_policies.id = images.policy_id").
			Where("storage_policies.distribution = ?", model.DistributionLocal)
	} else {
		query = query.Where("images.policy_id = ?", policy.ID)
	}
	rows, err := query.Where("images.rel_path LIKE ? ESCAPE '!'", pattern).Rows()
	if err != nil {
		return 0, apperr.ErrInternal.WithMessage("查询递增序号失败: " + err.Error())
	}
	defer rows.Close()

	var highest uint64
	for rows.Next() {
		var objectKey string
		if err := rows.Scan(&objectKey); err != nil {
			return 0, apperr.ErrInternal.WithMessage("读取递增序号失败: " + err.Error())
		}
		if len(objectKey) < len(prefix)+len(suffix) ||
			!strings.HasPrefix(objectKey, prefix) ||
			!strings.HasSuffix(objectKey, suffix) {
			continue
		}
		digits := objectKey[len(prefix) : len(objectKey)-len(suffix)]
		if digits == "" {
			continue
		}
		isDecimal := true
		for i := range digits {
			if digits[i] < '0' || digits[i] > '9' {
				isDecimal = false
				break
			}
		}
		if !isDecimal {
			continue
		}
		sequence, err := strconv.ParseUint(digits, 10, 64)
		if err == nil && sequence > highest {
			highest = sequence
		}
	}
	if err := rows.Err(); err != nil {
		return 0, apperr.ErrInternal.WithMessage("读取递增序号失败: " + err.Error())
	}
	return highest, nil
}

func escapeLikeLiteral(value string) string {
	if !strings.ContainsAny(value, "!%_") {
		return value
	}
	var escaped strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] == '!' || value[i] == '%' || value[i] == '_' {
			escaped.WriteByte('!')
		}
		escaped.WriteByte(value[i])
	}
	return escaped.String()
}

func nextPathSequence(current uint64) (uint64, error) {
	if current == ^uint64(0) {
		return 0, errors.New("递增序号已达到上限")
	}
	return current + 1, nil
}

func sourceOrDefault(source string) string {
	switch source {
	case model.SourceWeb, model.SourceAPI, model.SourceScan:
		return source
	default:
		return model.SourceWeb
	}
}

// resolveRecordURL 按驱动写入结果确定记录直链与实际对象路径.
// 后端分配直链时以其路径作为对象键; 驱动声明前缀覆盖且配置了默认分发域名时改用默认域名拼接,
// 否则直接使用后端直链.
func defaultDomainRecordURL(defaultURL, relPath, storedURL string) string {
	if defaultURL == "" {
		return storedURL
	}
	relPath = strings.Trim(relPath, "/")
	if relPath == "" {
		return storedURL
	}
	return storage.JoinURL(defaultURL, relPath)
}

func resolveRecordURL(defaultURL, relPath string, prefixOverride bool, result storage.PutResult) (string, string, error) {
	if result.URL == "" {
		if defaultURL == "" {
			return "", "", errors.New("存储后端未返回直链")
		}
		return storage.JoinURL(defaultURL, relPath), relPath, nil
	}
	objectPath := strings.Trim(result.ObjectKey, "/")
	urlPath, err := storage.ObjectPathFromURL(result.URL)
	if err != nil {
		return "", "", fmt.Errorf("存储后端返回的直链无效: %w", err)
	}
	if objectPath == "" {
		objectPath = urlPath
	}
	if prefixOverride && defaultURL != "" {
		return storage.JoinURL(defaultURL, objectPath), objectPath, nil
	}
	return result.URL, objectPath, nil
}
