package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/config"
	"github.com/yeqingky/Picsky/internal/crypto"
	"github.com/yeqingky/Picsky/internal/hashing"
	"github.com/yeqingky/Picsky/internal/imgdetect"
	"github.com/yeqingky/Picsky/internal/model"
	"github.com/yeqingky/Picsky/internal/spool"
	"github.com/yeqingky/Picsky/internal/storage"
)

// 扫描相关限制.
const (
	scanMaxFileSize      = 64 << 20 // 扫描时读取内容的体积上限
	scanHeadBytes        = 512
	scanPreflightTimeout = 20 * time.Second
)

// maxPolicyConcurrency 是策略多并发上限的最大值.
const maxPolicyConcurrency = 64

// Policies 管理存储策略, 分发域名, 路径渲染与扫描补录.
type Policies struct {
	db       *gorm.DB
	cfg      *config.Config
	settings *Settings
	cipher   *crypto.Cipher
	audit    *Audit
	log      *slog.Logger
	tasks    *Tasks
}

// NewPolicies 创建策略服务.
func NewPolicies(database *gorm.DB, cfg *config.Config, settings *Settings, cipher *crypto.Cipher, audit *Audit, log *slog.Logger) *Policies {
	return &Policies{db: database, cfg: cfg, settings: settings, cipher: cipher, audit: audit, log: log}
}

// SetTasks 注入维护任务队列, 用于创建策略后自动扫描.
func (p *Policies) SetTasks(tasks *Tasks) { p.tasks = tasks }

// URLInput 是分发域名入参.
type URLInput struct {
	Alias     string `json:"alias"`
	URL       string `json:"url"`
	IsDefault bool   `json:"is_default"`
	Sort      int    `json:"sort"`
}

// PolicyInput 是策略创建/更新入参.
type PolicyInput struct {
	Name         string  `json:"name"`
	Hint         *string `json:"hint"`
	Type         string  `json:"type"`
	Distribution string  `json:"distribution"`
	Enabled      *bool   `json:"enabled"`
	PathTemplate string  `json:"path_template"`
	// DistributionTemplate 是本地分发的路径模板; 远程分发时必须为空.
	DistributionTemplate string `json:"distribution_template"`
	ConflictPolicy       string `json:"conflict_policy"`
	ReuseReleasedSeq     *bool  `json:"reuse_released_seq"`
	// MaxFileSizeBytes 是策略级单对象上限 (字节); 0 表示不限. 不能超过驱动声明与系统基线.
	MaxFileSizeBytes *int64 `json:"max_file_size_bytes"`
	// ConcurrencyLimit 是策略允许同时执行外部写入的最大上传数.
	ConcurrencyLimit *int              `json:"concurrency_limit"`
	Config           map[string]string `json:"config"`
	Secrets          map[string]string `json:"secrets"`
	URLs             []URLInput        `json:"urls"`
	Sort             *int              `json:"sort"`
}

// BucketListInput 是读取驱动存储桶选项的入参; 凭据来自策略编辑页当前表单.
type BucketListInput struct {
	Type    string            `json:"type"`
	Config  map[string]string `json:"config"`
	Secrets map[string]string `json:"secrets"`
}

// PolicyOrderInput 是策略排序入参: 按 ids 顺序写入新的展示顺序.
type PolicyOrderInput struct {
	IDs []int64 `json:"ids"`
}

// PolicyView 是策略的管理视图.
type PolicyView struct {
	*model.StoragePolicy
	URLs              []model.PolicyURL `json:"urls"`
	Capabilities      []string          `json:"capabilities"`
	DistributionModes []string          `json:"distribution_modes"`
	ConfigValues      map[string]string `json:"config"`
	Secrets           map[string]string `json:"secrets,omitempty"`
	SecretsPresent    bool              `json:"secrets_present"`
	LoginReady        bool              `json:"login_ready"`
	DriverLabel       string            `json:"driver_label"`
	ConfigFields      []storage.Field   `json:"config_fields"`
	SecretFields      []storage.Field   `json:"secret_fields"`
	URLFromBackend    bool              `json:"url_from_backend"`
	URLPrefixOverride bool              `json:"url_prefix_override"`
	Formats           []string          `json:"formats"`
	// DriverMaxFileSize 是驱动声明的单对象上限; 0 表示不限.
	DriverMaxFileSize int64 `json:"driver_max_file_size"`
	// MaxFileSizeLimit 是策略级上限可设置的最大值 (驱动上限与系统基线取较小者); 0 表示不限.
	MaxFileSizeLimit int64 `json:"max_file_size_limit"`
	ImageCount       int64 `json:"image_count"`
}

// ConfigMap 解码非敏感配置.
func (p *Policies) ConfigMap(policy *model.StoragePolicy) (map[string]string, error) {
	values := map[string]string{}
	if strings.TrimSpace(policy.Config) == "" {
		return values, nil
	}
	if err := json.Unmarshal([]byte(policy.Config), &values); err != nil {
		return nil, fmt.Errorf("策略配置解析失败: %w", err)
	}
	return values, nil
}

// storagePrefix 返回策略的对象路径前缀; 目前仅 Cloudreve 使用配置目录.
func storagePrefix(policy *model.StoragePolicy) string {
	if policy.Type != "cloudreve" {
		return ""
	}
	config := map[string]string{}
	_ = json.Unmarshal([]byte(policy.Config), &config)
	prefix, err := storage.NormalizePrefix(config["directory"])
	if err != nil || prefix == "" {
		return "picsky"
	}
	return prefix
}

// relativeRecordPath 把实际对象键转换为记录路径; 目录前缀不进入 rel_path.
func relativeRecordPath(prefix, key string) string {
	prefix = strings.Trim(prefix, "/")
	key = strings.Trim(key, "/")
	if prefix != "" && strings.HasPrefix(key, prefix+"/") {
		return strings.TrimPrefix(key, prefix+"/")
	}
	return key
}

// recordPathForPolicy 计算记录 rel_path: 模板已包含目录时保留完整路径, 否则去掉目录.
func recordPathForPolicy(policy *model.StoragePolicy, key string) string {
	prefix := storagePrefix(policy)
	key = strings.Trim(key, "/")
	if prefix != "" && strings.HasPrefix(policy.PathTemplate, prefix+"/") {
		return key
	}
	return relativeRecordPath(prefix, key)
}

// SecretsMap 解密敏感配置.
func (p *Policies) SecretsMap(policy *model.StoragePolicy) (map[string]string, error) {
	values := map[string]string{}
	if strings.TrimSpace(policy.Secrets) == "" {
		return values, nil
	}
	plain, err := p.cipher.Decrypt(policy.Secrets)
	if err != nil {
		return nil, fmt.Errorf("策略凭据解密失败: %w", err)
	}
	if err := json.Unmarshal([]byte(plain), &values); err != nil {
		return nil, fmt.Errorf("策略凭据解析失败: %w", err)
	}
	return values, nil
}

// Adapter 实例化策略对应的存储驱动.
func (p *Policies) Adapter(policy *model.StoragePolicy) (storage.Adapter, error) {
	config, err := p.ConfigMap(policy)
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	secrets, err := p.SecretsMap(policy)
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	adapter, err := storage.New(policy.Type, storage.Options{Config: config, Secrets: secrets})
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage("初始化存储后端失败: " + err.Error())
	}
	return adapter, nil
}

// URLs 返回策略的分发域名, 默认域名优先.
func (p *Policies) URLs(policyID int64) ([]model.PolicyURL, error) {
	var urls []model.PolicyURL
	if err := p.db.Where("policy_id = ?", policyID).Order("is_default DESC, sort ASC, id ASC").Find(&urls).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return urls, nil
}

// DefaultURL 返回默认分发域名 URL.
func (p *Policies) DefaultURL(policyID int64) (string, error) {
	var row model.PolicyURL
	err := p.db.Where("policy_id = ? AND is_default = ?", policyID, true).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = p.db.Where("policy_id = ?", policyID).Order("sort ASC, id ASC").First(&row).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", apperr.ErrInternal.WithMessage("策略未配置分发域名")
	}
	if err != nil {
		return "", apperr.ErrInternal.WithMessage(err.Error())
	}
	return row.URL, nil
}

// Get 读取策略.
func (p *Policies) Get(id int64) (*model.StoragePolicy, error) {
	var policy model.StoragePolicy
	if err := p.db.First(&policy, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.ErrNotFound.WithMessage("存储策略不存在")
		}
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &policy, nil
}

// View 组装策略管理视图.
func (p *Policies) View(policy *model.StoragePolicy) (*PolicyView, error) {
	urls, err := p.URLs(policy.ID)
	if err != nil {
		return nil, err
	}
	config, err := p.ConfigMap(policy)
	if err != nil {
		return nil, err
	}
	secrets, err := p.SecretsMap(policy)
	if err != nil {
		// 凭据损坏时不影响管理列表读取, 仅记录日志
		p.log.Warn("策略凭据解密失败", "policy_id", policy.ID, "error", err)
		secrets = map[string]string{}
	}
	spec, _ := storage.SpecOf(policy.Type)
	formats := spec.Formats
	if formats == nil {
		formats = []string{}
	}
	loginReady := true
	if policy.Type == "cloudreve" {
		loginReady = strings.TrimSpace(secrets["refresh_token"]) != ""
	}
	modes := spec.DistributionModes
	if modes == nil {
		modes = []string{}
	}
	view := &PolicyView{
		StoragePolicy:     policy,
		URLs:              urls,
		Capabilities:      spec.Capabilities,
		DistributionModes: modes,
		ConfigValues:      config,
		Secrets:           secrets,
		SecretsPresent:    strings.TrimSpace(policy.Secrets) != "",
		LoginReady:        loginReady,
		DriverLabel:       spec.Label,
		ConfigFields:      spec.ConfigFields,
		SecretFields:      spec.SecretFields,
		URLFromBackend:    spec.URLFromBackend,
		URLPrefixOverride: spec.URLPrefixOverride,
		Formats:           formats,
		DriverMaxFileSize: spec.MaxFileSize,
		MaxFileSizeLimit:  MaxAllowedPolicyFileSize(policy.Type, SystemMaxFileSize(p.settings)),
	}
	if view.URLs == nil {
		view.URLs = []model.PolicyURL{}
	}
	return view, nil
}

// List 返回全部策略 (含停用).
func (p *Policies) List() ([]PolicyView, error) {
	var policies []model.StoragePolicy
	if err := p.db.Order("sort ASC, id ASC").Find(&policies).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	views := make([]PolicyView, 0, len(policies))
	for i := range policies {
		view, err := p.View(&policies[i])
		if err != nil {
			return nil, err
		}
		views = append(views, *view)
	}
	if len(policies) == 0 {
		return views, nil
	}
	ids := make([]int64, len(policies))
	for i := range policies {
		ids[i] = policies[i].ID
	}
	type policyImageCount struct {
		PolicyID int64
		Count    int64
	}
	var counts []policyImageCount
	if err := p.db.Model(&model.Image{}).
		Select("policy_id, COUNT(*) AS count").
		Where("policy_id IN ? AND kind = ?", ids, model.KindImage).
		Group("policy_id").
		Scan(&counts).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	countByPolicy := make(map[int64]int64, len(counts))
	for _, item := range counts {
		countByPolicy[item.PolicyID] = item.Count
	}
	for i := range views {
		views[i].ImageCount = countByPolicy[views[i].ID]
	}
	return views, nil
}

// AllowedFor 返回主体可用的启用策略: 用户组具备 manage_policies 时视为可访问全部策略.
func (p *Policies) AllowedFor(principal *Principal) ([]model.StoragePolicy, error) {
	query := p.db.Where("enabled = ?", true).Order("sort ASC, id ASC")
	groupHasAll := principal.Group != nil && principal.Group.Permissions.Has(model.PermManagePolicies)
	if !groupHasAll {
		query = query.Where("id IN (?)", p.db.Model(&model.GroupPolicy{}).
			Select("policy_id").
			Where("group_id = ?", principal.Group.ID))
	}
	var policies []model.StoragePolicy
	if err := query.Find(&policies).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return policies, nil
}

// Resolve 选择上传目标策略: 请求值 -> 用户默认 -> 组内第一个可用策略.
// 显式请求的策略不存在, 已停用或不在用户组白名单时统一返回 404, 避免枚举策略 ID.
func (p *Policies) Resolve(principal *Principal, requestedID *int64) (*model.StoragePolicy, error) {
	if requestedID != nil {
		allowed, err := p.AllowedFor(principal)
		if err != nil {
			return nil, err
		}
		for i := range allowed {
			if allowed[i].ID == *requestedID {
				return &allowed[i], nil
			}
		}
		return nil, apperr.ErrNotFound.WithMessage("存储策略不存在")
	}

	if principal.User.DefaultPolicyID != nil {
		policy, err := p.Get(*principal.User.DefaultPolicyID)
		if err == nil && policy.Enabled {
			allowed, allowedErr := p.AllowedFor(principal)
			if allowedErr != nil {
				return nil, allowedErr
			}
			for i := range allowed {
				if allowed[i].ID == policy.ID {
					return &allowed[i], nil
				}
			}
		} else if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			return nil, err
		}
	}

	allowed, err := p.AllowedFor(principal)
	if err != nil {
		return nil, err
	}
	if len(allowed) == 0 {
		return nil, apperr.ErrInvalidRequest.WithMessage("当前用户组没有可用的存储策略")
	}
	return &allowed[0], nil
}

// policySecretValue 读取入参或已有策略中的凭据值; 入参优先.
func (p *Policies) policySecretValue(in PolicyInput, policy *model.StoragePolicy, name string) (string, error) {
	if in.Secrets != nil {
		if raw, ok := in.Secrets[name]; ok {
			return raw, nil
		}
	}
	if policy == nil {
		return "", nil
	}
	secrets, err := p.SecretsMap(policy)
	if err != nil {
		return "", apperr.ErrInternal.WithMessage(err.Error())
	}
	return secrets[name], nil
}

// cloudreveTokenPresent 判断入参或已有策略中是否保存了 Cloudreve 登录令牌.
func (p *Policies) cloudreveTokenPresent(in PolicyInput, policy *model.StoragePolicy) (bool, error) {
	if in.Secrets != nil {
		if token, ok := in.Secrets["refresh_token"]; ok {
			return strings.TrimSpace(token) != "", nil
		}
	}
	if policy == nil {
		return false, nil
	}
	secrets, err := p.SecretsMap(policy)
	if err != nil {
		return false, apperr.ErrInternal.WithMessage(err.Error())
	}
	return strings.TrimSpace(secrets["refresh_token"]) != "", nil
}

// Validate 校验策略入参.
func (p *Policies) Validate(in *PolicyInput, policy *model.StoragePolicy) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.ErrInvalidRequest.WithMessage("策略名称不能为空")
	}
	if len([]rune(in.Name)) > 64 {
		return apperr.ErrInvalidRequest.WithMessage("策略名称过长")
	}
	if in.Hint != nil && len([]rune(strings.TrimSpace(*in.Hint))) > 500 {
		return apperr.ErrInvalidRequest.WithMessage("提示文字不能超过 500 个字符")
	}
	spec, ok := storage.SpecOf(in.Type)
	if !ok {
		return apperr.ErrInvalidRequest.WithMessage("未知存储后端类型: " + in.Type)
	}
	if !spec.Has(storage.CapUpload) {
		return apperr.ErrInvalidRequest.WithMessage("存储后端未声明上传能力")
	}
	mode := strings.TrimSpace(in.Distribution)
	if policy != nil {
		current := strings.TrimSpace(policy.Distribution)
		if current == "" {
			current = model.DistributionRemote
		}
		if mode == "" {
			mode = current
		}
		if mode != current {
			return apperr.ErrInvalidRequest.WithMessage("分发模式创建后不可修改")
		}
	} else if mode == "" {
		mode = model.DistributionRemote
	}
	switch mode {
	case model.DistributionLocal, model.DistributionRemote:
	default:
		return apperr.ErrInvalidRequest.WithMessage("未知分发模式: " + mode)
	}
	if !spec.SupportsDistribution(mode) {
		return apperr.ErrInvalidRequest.WithMessage("该存储驱动不支持所选分发模式")
	}
	if mode == model.DistributionLocal && !spec.Has(storage.CapRead) {
		return apperr.ErrInvalidRequest.WithMessage("该存储驱动不支持本地分发")
	}
	in.Distribution = mode
	if in.ConcurrencyLimit != nil && (*in.ConcurrencyLimit < 1 || *in.ConcurrencyLimit > maxPolicyConcurrency) {
		return apperr.ErrInvalidRequest.WithMessage(
			fmt.Sprintf("多并发上限必须在 1-%d 之间", maxPolicyConcurrency),
		)
	}
	if in.MaxFileSizeBytes != nil {
		limit := *in.MaxFileSizeBytes
		if limit < 0 {
			return apperr.ErrInvalidRequest.WithMessage("单文件上限不能为负数")
		}
		// 策略级上限同时受驱动声明与系统基线约束, 避免绕过前端校验放宽限制.
		if allowed := MaxAllowedPolicyFileSize(in.Type, SystemMaxFileSize(p.settings)); allowed > 0 && limit > allowed {
			return apperr.ErrInvalidRequest.
				WithMessage("单文件上限不能超过 " + FormatBytes(allowed)).
				WithDetails(map[string]any{"limit": limit, "allowed": allowed})
		}
	}
	if spec.URLFromBackend {
		// 后端自行分配直链: 只填策略名也能创建; 声明前缀覆盖的驱动可另配分发域名.
		if strings.TrimSpace(in.PathTemplate) == "" {
			template := strings.TrimSpace(spec.DefaultPathTemplate)
			if template == "" && p.settings != nil {
				template = strings.TrimSpace(p.settings.String("default_path_template"))
			}
			if template == "" {
				template = "{md5:2}/{md5}.{ext}"
			}
			in.PathTemplate = template
		}
		if in.ConflictPolicy == "" {
			in.ConflictPolicy = model.ConflictRename
		}
		if in.Distribution == model.DistributionRemote && len(in.URLs) > 0 && !spec.URLPrefixOverride {
			return apperr.ErrInvalidRequest.WithMessage("该后端由服务端返回直链, 不支持分发域名")
		}
	}
	if err := storage.ValidateTemplate(in.PathTemplate); err != nil {
		return apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	if in.Distribution == model.DistributionLocal {
		template := strings.TrimSpace(in.DistributionTemplate)
		if template == "" {
			if policy != nil {
				template = strings.TrimSpace(policy.DistributionTemplate)
			}
			if template == "" {
				template = storage.DefaultDistributionTemplate
			}
		}
		if err := storage.ValidateDistributionTemplate(template); err != nil {
			return apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
		if strings.Contains(template, "{seq}") && !strings.Contains(in.PathTemplate, "{seq}") {
			return apperr.ErrInvalidRequest.WithMessage("分发路径中的 {seq} 需要存储路径同时使用 {seq}")
		}
		in.DistributionTemplate = template
	} else {
		if strings.TrimSpace(in.DistributionTemplate) != "" {
			return apperr.ErrInvalidRequest.WithMessage("分发路径仅适用于本地分发")
		}
		in.DistributionTemplate = ""
	}
	switch in.ConflictPolicy {
	case model.ConflictRename, model.ConflictSkip:
	default:
		return apperr.ErrInvalidRequest.WithMessage("未知冲突策略: " + in.ConflictPolicy)
	}
	if strings.Contains(in.PathTemplate, "{seq}") && in.ConflictPolicy != model.ConflictRename {
		return apperr.ErrInvalidRequest.WithMessage("包含 {seq} 的路径模板只支持 rename 冲突策略")
	}
	for _, field := range spec.ConfigFields {
		value := strings.TrimSpace(in.Config[field.Name])
		if field.Required && value == "" {
			return apperr.ErrInvalidRequest.WithMessage("缺少必填后端配置: " + field.Label)
		}
		if value == "" || len(field.Options) == 0 {
			continue
		}
		valid := false
		for _, option := range field.Options {
			if option.Value == value {
				valid = true
				break
			}
		}
		if !valid {
			return apperr.ErrInvalidRequest.WithMessage("后端配置项 " + field.Label + " 的值无效")
		}
	}
	for _, field := range spec.SecretFields {
		if !field.Required {
			continue
		}
		value := ""
		present := false
		if in.Secrets != nil {
			raw, ok := in.Secrets[field.Name]
			if ok {
				present = true
				value = strings.TrimSpace(raw)
			}
		}
		if !present && policy != nil {
			existing, err := p.SecretsMap(policy)
			if err != nil {
				return apperr.ErrInternal.WithMessage(err.Error())
			}
			value = strings.TrimSpace(existing[field.Name])
		}
		if value == "" {
			return apperr.ErrInvalidRequest.WithMessage("缺少必填后端凭据: " + field.Label)
		}
	}
	if in.Type == "oneimg" {
		bucketID := strings.TrimSpace(in.Config["bucket_id"])
		if bucketID != "" {
			id, err := strconv.Atoi(bucketID)
			if err != nil || id <= 0 {
				return apperr.ErrInvalidRequest.WithMessage("存储桶 ID 必须是正整数")
			}
		}
	}
	if in.Type == "acgfaka" {
		if in.Config == nil {
			in.Config = map[string]string{}
		}
		switch strings.TrimSpace(in.Config["auto_login"]) {
		case "", "true", "false":
		default:
			return apperr.ErrInvalidRequest.WithMessage("异次元店铺系统自动登录配置无效")
		}
		if strings.EqualFold(strings.TrimSpace(in.Config["auto_login"]), "true") {
			for _, field := range []struct {
				name    string
				message string
			}{
				{"username", "异次元店铺系统自动登录需要账号"},
				{"password", "异次元店铺系统自动登录需要密码"},
			} {
				value, err := p.policySecretValue(*in, policy, field.name)
				if err != nil {
					return err
				}
				if strings.TrimSpace(value) == "" {
					return apperr.ErrInvalidRequest.WithMessage(field.message)
				}
			}
		}
	}
	if in.Type == "cloudreve" {
		if in.Config == nil {
			in.Config = map[string]string{}
		}
		directory := strings.TrimSpace(in.Config["directory"])
		if directory == "" {
			directory = "/picsky"
		}
		prefix, err := storage.NormalizePrefix(directory)
		if err != nil || prefix == "" {
			return apperr.ErrInvalidRequest.WithMessage("Cloudreve 目录非法")
		}
		in.Config["directory"] = "/" + prefix
		switch strings.TrimSpace(in.Config["auto_login"]) {
		case "", "true", "false":
		default:
			return apperr.ErrInvalidRequest.WithMessage("Cloudreve 自动登录配置无效")
		}
		hasToken, err := p.cloudreveTokenPresent(*in, policy)
		if err != nil {
			return err
		}
		if in.Enabled == nil {
			enabled := hasToken
			if policy != nil {
				enabled = policy.Enabled && hasToken
			}
			in.Enabled = &enabled
		} else if *in.Enabled && !hasToken {
			return apperr.ErrInvalidRequest.WithMessage("Cloudreve 策略需要先在策略编辑页登录才能启用")
		}
	}
	if mode == model.DistributionLocal && len(in.URLs) == 0 {
		if policy == nil {
			defaultURL := p.settings.LocalDistributionURL()
			if defaultURL == "" {
				return apperr.ErrInvalidRequest.WithMessage("本地分发需要配置站点地址或至少一个分发域名")
			}
			in.URLs = []URLInput{{Alias: "默认", URL: defaultURL, IsDefault: true}}
		}
	}
	if in.Distribution == model.DistributionLocal && len(in.URLs) == 0 {
		return apperr.ErrInvalidRequest.WithMessage("本地分发需要至少一个分发域名")
	}
	if in.Distribution == model.DistributionRemote && !spec.URLFromBackend && len(in.URLs) == 0 {
		return apperr.ErrInvalidRequest.WithMessage("至少配置一个分发域名")
	}
	defaultCount := 0
	for i := range in.URLs {
		in.URLs[i].Alias = strings.TrimSpace(in.URLs[i].Alias)
		if in.URLs[i].Alias == "" {
			return apperr.ErrInvalidRequest.WithMessage("分发域名别名不能为空")
		}
		if len([]rune(in.URLs[i].Alias)) > 64 {
			return apperr.ErrInvalidRequest.WithMessage("分发域名别名过长")
		}
		normalized, err := storage.NormalizeURLBase(in.URLs[i].URL)
		if err != nil {
			return apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
		if len(normalized) > 255 {
			return apperr.ErrInvalidRequest.WithMessage("分发域名 URL 过长")
		}
		in.URLs[i].URL = normalized
		if in.URLs[i].IsDefault {
			defaultCount++
		}
	}
	if len(in.URLs) > 0 && defaultCount != 1 {
		return apperr.ErrInvalidRequest.WithMessage("必须恰好有一个默认分发域名")
	}
	_ = policy
	return nil
}

// Create 创建策略并自动入队首次扫描.
func (p *Policies) Create(in PolicyInput, actor *Principal, ip, userAgent string) (*model.StoragePolicy, error) {
	if err := p.Validate(&in, nil); err != nil {
		return nil, err
	}
	var existing int64
	if err := p.db.Model(&model.StoragePolicy{}).Where("name = ?", in.Name).Count(&existing).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	if existing > 0 {
		return nil, apperr.ErrInvalidRequest.WithMessage("策略名称已存在")
	}

	secrets, err := p.encryptSecrets(in.Secrets)
	if err != nil {
		return nil, err
	}
	configJSON, err := json.Marshal(normalizeMap(in.Config))
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	reuseReleased := false
	if in.ReuseReleasedSeq != nil {
		reuseReleased = *in.ReuseReleasedSeq
	}
	hint := ""
	if in.Hint != nil {
		hint = strings.TrimSpace(*in.Hint)
	}
	sortOrder := 0
	if in.Sort != nil {
		sortOrder = *in.Sort
	}
	if sortOrder == 0 {
		// 未显式指定顺序时追加到末尾, 避免新策略抢占列表首项.
		if err := p.db.Model(&model.StoragePolicy{}).
			Select("COALESCE(MAX(sort), 0)").
			Scan(&sortOrder).Error; err != nil {
			return nil, apperr.ErrInternal.WithMessage(err.Error())
		}
		sortOrder++
	}
	maxFileSize := int64(0)
	if in.MaxFileSizeBytes != nil {
		maxFileSize = *in.MaxFileSizeBytes
	}
	concurrency := model.DefaultConcurrencyLimit
	if in.ConcurrencyLimit != nil {
		concurrency = *in.ConcurrencyLimit
	}
	policy := model.StoragePolicy{
		Name:                 in.Name,
		Type:                 in.Type,
		Distribution:         in.Distribution,
		Enabled:              enabled,
		PathTemplate:         in.PathTemplate,
		DistributionTemplate: in.DistributionTemplate,
		ConflictPolicy:       in.ConflictPolicy,
		ReuseReleasedSeq:     reuseReleased,
		MaxFileSizeBytes:     maxFileSize,
		ConcurrencyLimit:     concurrency,
		Hint:                 hint,
		Config:               string(configJSON),
		Secrets:              secrets,
		Sort:                 sortOrder,
		CreatedAt:            nowUTC(),
		UpdatedAt:            nowUTC(),
	}
	if err := p.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&policy).Error; err != nil {
			return err
		}
		return p.replaceURLs(tx, policy.ID, in.URLs)
	}); err != nil {
		return nil, apperr.ErrInternal.WithMessage("创建策略失败: " + err.Error())
	}

	var actorID *int64
	if actor != nil {
		actorID = &actor.User.ID
	}
	p.audit.Recordf(Entry{
		UserID:     actorID,
		Action:     "policy_create",
		TargetType: "policy",
		TargetID:   &policy.ID,
		Detail:     map[string]any{"name": policy.Name, "type": policy.Type},
		IP:         ip,
		UserAgent:  userAgent,
	})

	p.enqueueInitialScan(&policy, ownerID(actor))
	return &policy, nil
}

// Reorder 按给定顺序重排策略; ids 必须非空, 不重复且全部存在.
func (p *Policies) Reorder(ids []int64, actor *Principal, ip, userAgent string) error {
	if len(ids) == 0 {
		return apperr.ErrInvalidRequest.WithMessage("策略顺序不能为空")
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return apperr.ErrInvalidRequest.WithMessage("策略顺序包含无效的 ID")
		}
		if _, exists := seen[id]; exists {
			return apperr.ErrInvalidRequest.WithMessage("策略顺序不能包含重复项")
		}
		seen[id] = struct{}{}
	}
	var existing int64
	if err := p.db.Model(&model.StoragePolicy{}).Where("id IN ?", ids).Count(&existing).Error; err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if existing != int64(len(ids)) {
		return apperr.ErrInvalidRequest.WithMessage("策略顺序包含不存在的策略")
	}

	now := nowUTC()
	if err := p.db.Transaction(func(tx *gorm.DB) error {
		for index, id := range ids {
			if err := tx.Model(&model.StoragePolicy{}).
				Where("id = ?", id).
				Updates(map[string]any{"sort": index + 1, "updated_at": now}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return apperr.ErrInternal.WithMessage("更新策略顺序失败: " + err.Error())
	}

	var actorID *int64
	if actor != nil {
		actorID = &actor.User.ID
	}
	p.audit.Recordf(Entry{
		UserID:     actorID,
		Action:     "policy_reorder",
		TargetType: "policy",
		Detail:     map[string]any{"ids": ids},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return nil
}

// Update 更新策略.
func (p *Policies) Update(id int64, in PolicyInput, actor *Principal, ip, userAgent string) (*model.StoragePolicy, error) {
	policy, err := p.Get(id)
	if err != nil {
		return nil, err
	}
	if in.Type == "" {
		in.Type = policy.Type
	}
	if in.PathTemplate == "" {
		in.PathTemplate = policy.PathTemplate
	}
	if in.ConflictPolicy == "" {
		in.ConflictPolicy = policy.ConflictPolicy
	}
	if in.Config == nil {
		config, err := p.ConfigMap(policy)
		if err != nil {
			return nil, err
		}
		in.Config = config
	}
	if in.URLs == nil {
		urls, err := p.URLs(policy.ID)
		if err != nil {
			return nil, err
		}
		in.URLs = make([]URLInput, 0, len(urls))
		for _, url := range urls {
			in.URLs = append(in.URLs, URLInput{Alias: url.Alias, URL: url.URL, IsDefault: url.IsDefault, Sort: url.Sort})
		}
	}
	if in.Name == "" {
		in.Name = policy.Name
	}
	if err := p.Validate(&in, policy); err != nil {
		return nil, err
	}

	var duplicate int64
	if err := p.db.Model(&model.StoragePolicy{}).Where("name = ? AND id <> ?", in.Name, policy.ID).Count(&duplicate).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	if duplicate > 0 {
		return nil, apperr.ErrInvalidRequest.WithMessage("策略名称已存在")
	}

	secrets := policy.Secrets
	if len(in.Secrets) > 0 {
		merged, err := p.SecretsMap(policy)
		if err != nil {
			return nil, err
		}
		for key, value := range in.Secrets {
			if strings.TrimSpace(value) == "" {
				delete(merged, key)
				continue
			}
			merged[key] = value
		}
		secrets, err = p.encryptSecrets(merged)
		if err != nil {
			return nil, err
		}
	}
	configJSON, err := json.Marshal(normalizeMap(in.Config))
	if err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}

	enabled := policy.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	reuseReleased := policy.ReuseReleasedSeq
	if in.ReuseReleasedSeq != nil {
		reuseReleased = *in.ReuseReleasedSeq
	}
	hint := policy.Hint
	if in.Hint != nil {
		hint = strings.TrimSpace(*in.Hint)
	}
	sortOrder := policy.Sort
	if in.Sort != nil {
		sortOrder = *in.Sort
	}
	maxFileSize := policy.MaxFileSizeBytes
	if in.MaxFileSizeBytes != nil {
		maxFileSize = *in.MaxFileSizeBytes
	}
	concurrency := policy.ConcurrencyLimit
	if in.ConcurrencyLimit != nil {
		concurrency = *in.ConcurrencyLimit
	} else if concurrency < 1 {
		concurrency = model.DefaultConcurrencyLimit
	}
	updates := map[string]any{
		"name":                  in.Name,
		"type":                  in.Type,
		"distribution":          in.Distribution,
		"enabled":               enabled,
		"hint":                  hint,
		"path_template":         in.PathTemplate,
		"distribution_template": in.DistributionTemplate,
		"conflict_policy":       in.ConflictPolicy,
		"reuse_released_seq":    reuseReleased,
		"max_file_size_bytes":   maxFileSize,
		"concurrency_limit":     concurrency,
		"config":                string(configJSON),
		"secrets":               secrets,
		"sort":                  sortOrder,
		"updated_at":            nowUTC(),
	}
	if err := p.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.StoragePolicy{}).Where("id = ?", policy.ID).Updates(updates).Error; err != nil {
			return err
		}
		if err := p.replaceURLs(tx, policy.ID, in.URLs); err != nil {
			return err
		}
		// 模板变化后立即重置计数器: 旧模板的计数与释放队列不再适用.
		if policy.PathTemplate != in.PathTemplate {
			updated := *policy
			updated.PathTemplate = in.PathTemplate
			updated.ConflictPolicy = in.ConflictPolicy
			updated.ReuseReleasedSeq = reuseReleased
			if strings.Contains(updated.PathTemplate, "{seq}") {
				if _, err := ensurePolicySequence(tx, &updated); err != nil {
					return err
				}
			} else if err := tx.Where("policy_id = ?", policy.ID).Delete(&model.PolicySequence{}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, apperr.ErrInternal.WithMessage("更新策略失败: " + err.Error())
	}

	var actorID *int64
	if actor != nil {
		actorID = &actor.User.ID
	}
	p.audit.Recordf(Entry{
		UserID:     actorID,
		Action:     "policy_update",
		TargetType: "policy",
		TargetID:   &policy.ID,
		Detail:     map[string]any{"name": in.Name},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return p.Get(policy.ID)
}

// Delete 删除策略; 仍被记录引用时拒绝.
func (p *Policies) Delete(id int64, actor *Principal, ip, userAgent string) error {
	policy, err := p.Get(id)
	if err != nil {
		return err
	}
	var recordCount int64
	if err := p.db.Model(&model.Image{}).Where("policy_id = ?", policy.ID).Count(&recordCount).Error; err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if recordCount > 0 {
		return apperr.ErrInvalidRequest.WithMessage(fmt.Sprintf("策略仍被 %d 条记录引用, 不能删除", recordCount))
	}
	if err := p.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("policy_id = ?", policy.ID).Delete(&model.PolicyURL{}).Error; err != nil {
			return err
		}
		if err := tx.Where("policy_id = ?", policy.ID).Delete(&model.GroupPolicy{}).Error; err != nil {
			return err
		}
		if err := tx.Where("policy_id = ?", policy.ID).Delete(&model.PolicySequence{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.StoragePolicy{}, policy.ID).Error
	}); err != nil {
		return apperr.ErrInternal.WithMessage("删除策略失败: " + err.Error())
	}

	var actorID *int64
	if actor != nil {
		actorID = &actor.User.ID
	}
	p.audit.Recordf(Entry{
		UserID:     actorID,
		Action:     "policy_delete",
		TargetType: "policy",
		TargetID:   &policy.ID,
		Detail:     map[string]any{"name": policy.Name},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return nil
}

// ListBuckets 读取驱动提供的存储桶选项; 用于未保存策略在编辑页选择存储桶.
func (p *Policies) ListBuckets(ctx context.Context, in BucketListInput) ([]storage.Bucket, error) {
	spec, ok := storage.SpecOf(in.Type)
	if !ok {
		return nil, apperr.ErrInvalidRequest.WithMessage("未知存储后端类型: " + in.Type)
	}
	if !spec.Has(storage.CapUpload) {
		return nil, apperr.ErrInvalidRequest.WithMessage("存储后端未声明上传能力")
	}
	adapter, err := storage.New(in.Type, storage.Options{Config: in.Config, Secrets: in.Secrets})
	if err != nil {
		return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	lister, ok := adapter.(storage.BucketLister)
	if !ok {
		return nil, apperr.ErrInvalidRequest.WithMessage("该存储后端不支持存储桶列表")
	}
	buckets, err := lister.ListBuckets(ctx)
	if err != nil {
		return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	return buckets, nil
}

// Test 执行连接测试: 写入并删除探测对象.
func (p *Policies) Test(ctx context.Context, id int64) (time.Duration, error) {
	policy, err := p.Get(id)
	if err != nil {
		return 0, err
	}
	adapter, err := p.Adapter(policy)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	if err := adapter.Test(ctx, ""); err != nil {
		return time.Since(start), apperr.ErrBackend.WithMessage(err.Error())
	}
	return time.Since(start), nil
}

// PreviewInput 是路径预览入参.
type PreviewInput struct {
	PathTemplate         string  `json:"path_template"`
	DistributionTemplate string  `json:"distribution_template"`
	MD5                  *string `json:"md5"`
	SHA256               *string `json:"sha256"`
	SHA512               *string `json:"sha512"`
	Ext                  *string `json:"ext"`
	PolicyID             *int64  `json:"policy_id"`
}

// PreviewResult 是路径预览结果.
type PreviewResult struct {
	RelPath          string           `json:"rel_path"`
	DistPath         string           `json:"dist_path"`
	ObjectKey        string           `json:"object_key"`
	ConflictRelPath  string           `json:"conflict_rel_path"`  // 冲突重命名后的示例路径
	ConflictDistPath string           `json:"conflict_dist_path"` // 冲突重命名后的示例分发路径
	URLs             []PreviewURLItem `json:"urls"`
}

// PreviewURLItem 是预览中的单个域名 URL.
type PreviewURLItem struct {
	Alias     string `json:"alias"`
	URL       string `json:"url"`
	IsDefault bool   `json:"is_default"`
}

// Preview 渲染示例路径; 与上传共用同一渲染函数.
func (p *Policies) Preview(in PreviewInput) (*PreviewResult, error) {
	template := in.PathTemplate
	distTemplate := strings.TrimSpace(in.DistributionTemplate)
	previewPolicyID := int64(1)
	var urls []model.PolicyURL
	if in.PolicyID != nil {
		policy, err := p.Get(*in.PolicyID)
		if err != nil {
			return nil, err
		}
		previewPolicyID = policy.ID
		if template == "" {
			template = policy.PathTemplate
		}
		if distTemplate == "" && policy.Distribution == model.DistributionLocal {
			distTemplate = strings.TrimSpace(policy.DistributionTemplate)
		}
		urls, err = p.URLs(policy.ID)
		if err != nil {
			return nil, err
		}
	}
	md5Value := "0f1e2d3c4b5a69788796a5b4c3d2e1f0"
	sha256Value := "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"
	sha512Value := strings.Repeat("0f1e2d3c", 16)
	extValue := "png"
	if in.MD5 != nil && strings.TrimSpace(*in.MD5) != "" {
		md5Value = strings.TrimSpace(*in.MD5)
	}
	if in.SHA256 != nil && strings.TrimSpace(*in.SHA256) != "" {
		sha256Value = strings.TrimSpace(*in.SHA256)
	}
	if in.SHA512 != nil && strings.TrimSpace(*in.SHA512) != "" {
		sha512Value = strings.TrimSpace(*in.SHA512)
	}
	if in.Ext != nil && strings.TrimSpace(*in.Ext) != "" {
		extValue = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(*in.Ext)), ".")
	}

	renderer, err := storage.NewPathRenderer(template, storage.PathVars{
		MD5:    md5Value,
		SHA256: sha256Value,
		SHA512: sha512Value,
		Ext:    extValue,
	})
	if err != nil {
		return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	sequence := uint64(0)
	if renderer.HasSequence() {
		sequence = 1
	}
	relPath, err := renderer.Render(sequence)
	if err != nil {
		return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	conflictSequence := uint64(1)
	if renderer.HasSequence() {
		conflictSequence = 2
	}
	conflictRelPath, err := renderer.Render(conflictSequence)
	if err != nil {
		return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
	}
	objectKey := storage.NormalizeObjectKey("", relPath)
	distPath := ""
	conflictDistPath := ""
	if distTemplate != "" {
		render := func(storagePath string, sequence uint64) (string, error) {
			renderer, err := storage.NewDistributionRenderer(distTemplate, storage.PathVars{
				MD5:         md5Value,
				SHA256:      sha256Value,
				SHA512:      sha512Value,
				Ext:         extValue,
				PolicyID:    strconv.FormatInt(previewPolicyID, 10),
				StoragePath: storagePath,
			})
			if err != nil {
				return "", err
			}
			if renderer.HasSequence() {
				return renderer.Render(sequence)
			}
			return renderer.Render(0)
		}
		distPath, err = render(relPath, 1)
		if err != nil {
			return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
		conflictDistPath, err = render(conflictRelPath, 2)
		if err != nil {
			return nil, apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
	}
	resultURLPath := relPath
	if distPath != "" {
		resultURLPath = distPath
	}
	result := &PreviewResult{
		RelPath:          relPath,
		DistPath:         distPath,
		ObjectKey:        objectKey,
		ConflictRelPath:  conflictRelPath,
		ConflictDistPath: conflictDistPath,
		URLs:             []PreviewURLItem{},
	}
	for _, url := range urls {
		result.URLs = append(result.URLs, PreviewURLItem{
			Alias:     url.Alias,
			URL:       storage.JoinURL(url.URL, resultURLPath),
			IsDefault: url.IsDefault,
		})
	}
	return result, nil
}

// ScanResult 是扫描补录结果.
type ScanResult struct {
	Images  int           `json:"images"`
	Files   int           `json:"files"`
	Skipped int           `json:"skipped"`
	Failed  []ScanFailure `json:"failed"`
}

// ScanFailure 是扫描失败明细.
type ScanFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// scanSource 校验扫描能力与子路径, 返回适配器和规范化前缀.
func (p *Policies) scanSource(policyID int64, subPath *string) (storage.Adapter, string, error) {
	policy, err := p.Get(policyID)
	if err != nil {
		return nil, "", err
	}
	spec, ok := storage.SpecOf(policy.Type)
	if !ok {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("未知存储后端类型: " + policy.Type)
	}
	if spec.URLFromBackend {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("由后端下发直链的存储策略不支持扫描补录")
	}
	if policy.Distribution == model.DistributionLocal {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("本地分发策略不支持扫描补录")
	}
	adapter, err := p.Adapter(policy)
	if err != nil {
		return nil, "", err
	}
	caps := adapter.Capabilities()
	if !caps.Has(storage.CapList) || !caps.Has(storage.CapRead) {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("该存储后端不支持列举与读取能力, 无法扫描补录")
	}
	prefix := ""
	if subPath != nil && strings.TrimSpace(*subPath) != "" {
		if err := storage.ValidatePrefix(*subPath); err != nil {
			return nil, "", apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
		prefix = storage.NormalizeObjectKey("", strings.TrimSpace(*subPath))
	}
	return adapter, prefix, nil
}

// ListScanObjects 列举扫描补录的对象键, 不读取对象内容.
func (p *Policies) ListScanObjects(ctx context.Context, policyID int64, subPath *string) ([]string, error) {
	adapter, prefix, err := p.scanSource(policyID, subPath)
	if err != nil {
		return nil, err
	}
	objects, err := adapter.List(ctx, prefix)
	if err != nil {
		return nil, apperr.ErrBackend.WithMessage(err.Error())
	}
	keys := make([]string, 0, len(objects))
	for _, object := range objects {
		if !object.IsDir {
			keys = append(keys, strings.Trim(object.Key, "/"))
		}
	}
	return keys, nil
}

// EnqueueScan 立即创建扫描任务; 对象列举与清单持久化由后台任务完成.
func (p *Policies) EnqueueScan(ctx context.Context, policyID, ownerID int64, subPath *string, dryRun bool) (*model.MaintenanceTask, error) {
	if p.tasks == nil {
		return nil, apperr.ErrInternal.WithMessage("维护任务队列未初始化")
	}
	adapter, _, err := p.scanSource(policyID, subPath)
	if err != nil {
		return nil, err
	}
	if checker, ok := adapter.(storage.ScanChecker); ok {
		checkCtx, cancel := context.WithTimeout(ctx, scanPreflightTimeout)
		defer cancel()
		if err := checker.CheckScan(checkCtx); err != nil {
			return nil, apperr.ErrBackend.WithMessage("扫描预检失败: " + err.Error())
		}
	}
	return p.tasks.EnqueuePolicyScan(policyID, ownerID, subPath, dryRun)
}

// Scan 同步扫描补录, 供自动扫描和测试使用.
func (p *Policies) Scan(ctx context.Context, policyID int64, ownerID int64, subPath *string, dryRun bool) (*ScanResult, error) {
	keys, err := p.ListScanObjects(ctx, policyID, subPath)
	if err != nil {
		return nil, err
	}
	return p.ScanListed(ctx, policyID, ownerID, keys, dryRun)
}

// ScanListed 读取并补录已列举的对象键.
func (p *Policies) ScanListed(ctx context.Context, policyID, ownerID int64, keys []string, dryRun bool) (*ScanResult, error) {
	policy, err := p.Get(policyID)
	if err != nil {
		return nil, err
	}
	adapter, err := p.Adapter(policy)
	if err != nil {
		return nil, err
	}
	caps := adapter.Capabilities()
	if !caps.Has(storage.CapRead) {
		return nil, apperr.ErrInvalidRequest.WithMessage("该存储后端不支持读取能力, 无法扫描补录")
	}
	spec, _ := storage.SpecOf(policy.Type)
	if spec.URLFromBackend {
		return nil, apperr.ErrInvalidRequest.WithMessage("由后端下发直链的存储策略不支持扫描补录")
	}
	defaultURL, err := p.DefaultURL(policy.ID)
	if err != nil {
		return nil, err
	}

	result := &ScanResult{Failed: []ScanFailure{}}
	for _, key := range keys {
		var existing int64
		if err := p.db.Model(&model.Image{}).Where("policy_id = ? AND object_key = ?", policy.ID, key).Count(&existing).Error; err != nil {
			return nil, apperr.ErrInternal.WithMessage(err.Error())
		}
		if existing > 0 {
			result.Skipped++
			continue
		}
		if dryRun {
			result.Images++
			continue
		}

		info, err := p.scanObject(ctx, adapter, policy, key, defaultURL, ownerID)
		if err != nil {
			result.Failed = append(result.Failed, ScanFailure{Path: key, Error: err.Error()})
			continue
		}
		if info.Kind == model.KindImage {
			result.Images++
		} else {
			result.Files++
		}
	}

	if !dryRun {
		if strings.Contains(policy.PathTemplate, "{seq}") {
			if err := reconcilePolicySequence(p.db, policy); err != nil {
				return nil, err
			}
		}
		var actor *int64
		if ownerID > 0 {
			actor = &ownerID
		}
		p.audit.Recordf(Entry{
			UserID:     actor,
			Action:     "policy_scan",
			TargetType: "policy",
			TargetID:   &policy.ID,
			Detail:     map[string]any{"images": result.Images, "files": result.Files, "skipped": result.Skipped, "failed": len(result.Failed)},
		})
	}
	return result, nil
}

// localFileAccessURL 返回本地分发对象的访问链接; 优先使用驱动写入结果, 否则读取驱动能力.
func localFileAccessURL(adapter storage.Adapter, key string, result storage.PutResult) (string, error) {
	if value := strings.TrimSpace(result.URL); value != "" {
		return value, nil
	}
	provider, ok := adapter.(storage.FileURLProvider)
	if !ok {
		return "", errors.New("存储驱动未提供本地文件访问链接")
	}
	value, err := provider.FileURL(key)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", errors.New("存储驱动返回的本地文件访问链接为空")
	}
	return value, nil
}

// scanObject 读取单个外部对象并入库; 返回入库记录.
func (p *Policies) scanObject(ctx context.Context, adapter storage.Adapter, policy *model.StoragePolicy, key, defaultURL string, ownerID int64) (*model.Image, error) {
	recordURL := storage.JoinURL(defaultURL, key)
	if policy.Distribution == model.DistributionLocal {
		accessURL, accessErr := localFileAccessURL(adapter, key, storage.PutResult{})
		if accessErr != nil {
			return nil, accessErr
		}
		recordURL = accessURL
	}
	reader, err := adapter.Read(ctx, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	buffer := spool.New(p.cfg.TempDir, p.cfg.UploadMemoryLimit)
	defer buffer.Close()

	hasher := hashing.New()
	written, err := io.Copy(io.MultiWriter(buffer, hasher), io.LimitReader(reader, scanMaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if written > scanMaxFileSize {
		return nil, fmt.Errorf("文件超过扫描体积上限 %d 字节", scanMaxFileSize)
	}

	seekable, err := buffer.Reader()
	if err != nil {
		return nil, err
	}
	head := make([]byte, scanHeadBytes)
	headRead, err := io.ReadFull(seekable, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, err
	}
	head = head[:headRead]

	sums := hasher.Result()
	detected := imgdetect.Detect(head)
	if detected.Format == "unknown" {
		if known, ok := imgdetect.Known(FormatFromExtension(key)); ok {
			detected = known
		}
	}

	kind := model.KindFile
	mime := detected.MIME
	if imgdetect.IsImage(detected) {
		kind = model.KindImage
	}
	relPath := recordPathForPolicy(policy, key)
	ext := ExtensionOf(key)
	if ext == "" {
		ext = detected.Ext
	}
	now := nowUTC()
	record := model.Image{
		UserID:           ownerID,
		PolicyID:         policy.ID,
		RelPath:          relPath,
		ObjectKey:        key,
		MD5:              sums.MD5,
		SHA1:             sums.SHA1,
		SHA256:           sums.SHA256,
		SHA512:           sums.SHA512,
		Size:             sums.Size,
		Kind:             kind,
		Format:           detected.Format,
		Ext:              ext,
		MIME:             mime,
		OriginalFilename: path.Base(key),
		URL:              recordURL,
		QuotaCharged:     false,
		Source:           model.SourceScan,
		CreatedAt:        now,
	}
	if kind == model.KindImage {
		if width, height := imgdetect.Dimensions(seekable, detected); width > 0 && height > 0 {
			record.Width = &width
			record.Height = &height
		}
	}
	if err := p.db.Create(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// enqueueInitialScan 在创建策略后入队首次扫描.
func (p *Policies) enqueueInitialScan(policy *model.StoragePolicy, ownerID int64) {
	if p.tasks == nil || !policy.Enabled {
		return
	}
	spec, ok := storage.SpecOf(policy.Type)
	if !ok || spec.URLFromBackend || !spec.Has(storage.CapList) || !spec.Has(storage.CapRead) {
		return
	}
	payload := map[string]any{"policy_id": policy.ID, "user_id": ownerID}
	if _, err := p.tasks.Enqueue(model.TaskPolicyScan, payload); err != nil {
		p.log.Warn("入队首次扫描任务失败", "policy_id", policy.ID, "error", err)
	}
}

// replaceURLs 覆盖写入分发域名.
func (p *Policies) replaceURLs(tx *gorm.DB, policyID int64, urls []URLInput) error {
	if err := tx.Where("policy_id = ?", policyID).Delete(&model.PolicyURL{}).Error; err != nil {
		return err
	}
	now := nowUTC()
	rows := make([]model.PolicyURL, 0, len(urls))
	for i, item := range urls {
		rows = append(rows, model.PolicyURL{
			PolicyID:  policyID,
			Alias:     item.Alias,
			URL:       item.URL,
			IsDefault: item.IsDefault,
			Sort:      i,
			CreatedAt: now,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

// encryptSecrets 加密敏感配置.
func (p *Policies) encryptSecrets(values map[string]string) (string, error) {
	normalized := normalizeMap(values)
	if len(normalized) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return "", apperr.ErrInternal.WithMessage(err.Error())
	}
	encrypted, err := p.cipher.Encrypt(string(encoded))
	if err != nil {
		return "", apperr.ErrInternal.WithMessage("加密凭据失败: " + err.Error())
	}
	return encrypted, nil
}

// normalizeMap 去掉空值并裁剪空白.
func normalizeMap(values map[string]string) map[string]string {
	out := make(map[string]string, len(values))
	for key, value := range values {
		trimmedKey := strings.TrimSpace(key)
		if trimmedKey == "" {
			continue
		}
		trimmedValue := strings.TrimSpace(value)
		if trimmedValue == "" {
			continue
		}
		out[trimmedKey] = trimmedValue
	}
	return out
}
