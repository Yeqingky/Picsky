// Package service 实现业务逻辑: 认证, 上传, 图库, 策略, 用户组, 设置与维护任务.
package service

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/clientip"
	"github.com/yeqingky/Picsky/internal/crypto"
	"github.com/yeqingky/Picsky/internal/model"
	"github.com/yeqingky/Picsky/internal/storage"
	"github.com/yeqingky/Picsky/migrations"
)

// Settings 提供系统设置的读写与缓存; 秘密字段以密文入库.
type Settings struct {
	db     *gorm.DB
	cipher *crypto.Cipher

	mu     sync.RWMutex
	values map[string]string
}

// NewSettings 加载全部设置.
func NewSettings(database *gorm.DB, cipher *crypto.Cipher) (*Settings, error) {
	settings := &Settings{db: database, cipher: cipher, values: map[string]string{}}
	if err := settings.Reload(); err != nil {
		return nil, err
	}
	return settings, nil
}

// Reload 从数据库重新加载设置.
func (s *Settings) Reload() error {
	var rows []model.Setting
	if err := s.db.Find(&rows).Error; err != nil {
		return fmt.Errorf("读取系统设置失败: %w", err)
	}
	values := make(map[string]string, len(migrations.DefaultSettings))
	for key, value := range migrations.DefaultSettings {
		values[key] = value
	}
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	s.mu.Lock()
	s.values = values
	s.mu.Unlock()
	return nil
}

// String 返回字符串设置值.
func (s *Settings) String(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key]
}

// DistributionPath 返回规范化后的本地分发路径.
func (s *Settings) DistributionPath() string {
	normalized, err := storage.NormalizeDistributionPath(s.String("distribution_path"))
	if err != nil {
		return "/i"
	}
	return normalized
}

// LocalDistributionURL 返回站点地址与分发路径拼接的默认本地分发域名.
// 站点地址未配置时返回空串.
func (s *Settings) LocalDistributionURL() string {
	return localDistributionURL(s.String("site_url"), s.DistributionPath())
}

func localDistributionURL(siteURL, distributionPath string) string {
	site, err := storage.NormalizeURLBase(siteURL)
	if err != nil {
		return ""
	}
	path, err := storage.NormalizeDistributionPath(distributionPath)
	if err != nil {
		return ""
	}
	return site + path
}

// Bool 返回布尔设置值.
func (s *Settings) Bool(key string, def bool) bool {
	raw := strings.TrimSpace(s.String(key))
	if raw == "" {
		if value, ok := migrations.DefaultSettings[key]; ok {
			raw = strings.TrimSpace(value)
		}
	}
	if raw == "" {
		return def
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return def
	}
	return parsed
}

// Int64 返回整数设置值.
func (s *Settings) Int64(key string, def int64) int64 {
	raw := strings.TrimSpace(s.String(key))
	if raw == "" {
		return def
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return def
	}
	return parsed
}

// OptionalInt64 返回可空整数设置值: 空串返回 nil.
func (s *Settings) OptionalInt64(key string) *int64 {
	raw := strings.TrimSpace(s.String(key))
	if raw == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

// Secret 解密并返回秘密设置值.
func (s *Settings) Secret(key string) (string, error) {
	return s.cipher.Decrypt(s.String(key))
}

// HasSecret 判断秘密设置是否已配置.
func (s *Settings) HasSecret(key string) bool {
	return strings.TrimSpace(s.String(key)) != ""
}

// VisibleValues 返回可下发的设置值: 秘密字段以空串呈现.
func (s *Settings) VisibleValues() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.values))
	for key, value := range s.values {
		if migrations.IsSecretSetting(key) {
			out[key] = ""
			continue
		}
		out[key] = value
	}
	return out
}

// Definitions 返回设置项的展示元数据.
func (s *Settings) Definitions() []migrations.SettingDefinition {
	return migrations.SettingDefinitions
}

// UpdateAs 按主体权限更新设置; 新用户默认组不得超出主体当前有效权限.
func (s *Settings) UpdateAs(actor *Principal, values map[string]string) error {
	if value, ok := values["default_group_id"]; ok {
		if err := s.validateDefaultGroupPermissions(value, actor); err != nil {
			return err
		}
	}
	return s.Update(values)
}

func (s *Settings) validateDefaultGroupPermissions(value string, actor *Principal) error {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err == nil && id > 0 {
		var group model.Group
		lookupErr := s.db.First(&group, id).Error
		if lookupErr == nil {
			if group.IsSystem {
				return nil
			}
			if permissionsExceedActor(actor, group.Permissions) {
				return apperr.ErrInvalidRequest.WithMessage("默认用户组权限不能超出当前用户权限")
			}
			return nil
		}
		if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return nil
		}
	}

	var group model.Group
	err = s.db.Where("is_default = ? AND is_system = ?", true, false).
		Order("sort ASC, id ASC").First(&group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = s.db.Where("is_system = ?", false).Order("id ASC").First(&group).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if permissionsExceedActor(actor, group.Permissions) {
		return apperr.ErrInvalidRequest.WithMessage("默认用户组权限不能超出当前用户权限")
	}
	return nil
}

// secretEndpointSettings 列出会改变凭据发送目标的设置; 这些设置变化时必须清空对应密钥.
var secretEndpointSettings = map[string][]string{
	"smtp_password":  {"smtp_host", "smtp_port", "smtp_encryption"},
	"captcha_secret": {"captcha_provider", "captcha_endpoint"},
}

// Update 批量写入设置: 秘密字段自动加密, 空串表示清空.
func (s *Settings) Update(values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	clearSecrets := map[string]bool{}
	for secret, endpoints := range secretEndpointSettings {
		if _, supplied := values[secret]; supplied {
			continue
		}
		for _, endpoint := range endpoints {
			next, supplied := values[endpoint]
			if supplied && next != s.String(endpoint) {
				clearSecrets[secret] = true
				break
			}
		}
	}
	oldDefaultURL := s.LocalDistributionURL()
	prepared := make(map[string]string, len(values)+len(clearSecrets))
	for key, value := range values {
		if _, known := migrations.DefaultSettings[key]; !known {
			return apperr.ErrInvalidRequest.WithMessage("未知设置项: " + key)
		}
		if key == "distribution_path" {
			normalized, err := storage.NormalizeDistributionPath(value)
			if err != nil {
				return apperr.ErrInvalidRequest.WithMessage(err.Error())
			}
			prepared[key] = normalized
			continue
		}
		if key == clientip.SettingKey {
			source := clientip.NormalizeSource(value)
			if !clientip.ValidSource(source) {
				return apperr.ErrInvalidRequest.WithMessage("客户端 IP 来源格式无效")
			}
			prepared[key] = source
			continue
		}
		if key == "default_conflict_policy" && value != model.ConflictRename && value != model.ConflictSkip {
			return apperr.ErrInvalidRequest.WithMessage("默认冲突策略无效")
		}
		if key == "default_path_template" {
			if err := storage.ValidateTemplate(strings.TrimSpace(value)); err != nil {
				return apperr.ErrInvalidRequest.WithMessage(err.Error())
			}
		}
		if key == "max_file_size_bytes" {
			trimmed := strings.TrimSpace(value)
			limit, err := strconv.ParseInt(trimmed, 10, 64)
			if trimmed != "" && (err != nil || limit < 0) {
				return apperr.ErrInvalidRequest.WithMessage("单文件上限必须是非负整数")
			}
			if err != nil {
				limit = 0
			}
			if err := s.checkFileSizeLimitChange(limit); err != nil {
				return err
			}
		}
		if key == "default_group_id" {
			if err := s.checkDefaultGroup(value); err != nil {
				return err
			}
		}
		if key == "registration_email_allowlist" {
			if err := validateEmailDomainAllowlist(value); err != nil {
				return err
			}
		}
		if key == "referrer_allowlist" {
			normalized, err := normalizeReferrerAllowlist(value)
			if err != nil {
				return err
			}
			prepared[key] = normalized
			continue
		}
		if migrations.IsSecretSetting(key) {
			encrypted, err := s.cipher.Encrypt(strings.TrimSpace(value))
			if err != nil {
				return fmt.Errorf("加密设置项 %s 失败: %w", key, err)
			}
			prepared[key] = encrypted
			continue
		}
		prepared[key] = value
	}
	for secret := range clearSecrets {
		prepared[secret] = ""
	}
	newSiteURL := s.String("site_url")
	if value, ok := values["site_url"]; ok {
		newSiteURL = strings.TrimSpace(value)
	}
	newDistributionPath := s.DistributionPath()
	if value, ok := prepared["distribution_path"]; ok {
		newDistributionPath = value
	}
	newDefaultURL := localDistributionURL(newSiteURL, newDistributionPath)

	now := nowUTC()
	rows := make([]model.Setting, 0, len(prepared))
	for key, value := range prepared {
		rows = append(rows, model.Setting{Key: key, Value: value, UpdatedAt: now})
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
		}).Create(&rows).Error; err != nil {
			return err
		}
		return updateLocalDistributionURLs(tx, oldDefaultURL, newDefaultURL)
	}); err != nil {
		return fmt.Errorf("写入系统设置失败: %w", err)
	}
	return s.Reload()
}

// updateLocalDistributionURLs 在站点地址或分发路径变化后同步本地策略的默认分发域名.
// 只更新值等于旧默认域名的行, 用户自行填写的自定义域名保持不变.
func updateLocalDistributionURLs(tx *gorm.DB, oldURL, newURL string) error {
	if oldURL == "" || newURL == "" || oldURL == newURL {
		return nil
	}
	localPolicies := tx.Model(&model.StoragePolicy{}).
		Select("id").
		Where("distribution = ?", model.DistributionLocal)
	result := tx.Model(&model.PolicyURL{}).
		Where("url = ? AND policy_id IN (?)", oldURL, localPolicies).
		Update("url", newURL)
	if result.Error != nil {
		return fmt.Errorf("更新本地分发默认域名失败: %w", result.Error)
	}
	return nil
}

// checkFileSizeLimitChange 校验系统单文件上限下调后不会低于已有用户组或策略的上限.
// 系统基线是硬上限, 已有更宽的配置必须先由管理员收紧, 避免静默改写数据.
func (s *Settings) checkFileSizeLimitChange(next int64) error {
	if next <= 0 || next == SystemMaxFileSize(s) {
		return nil
	}
	var groups []model.Group
	if err := s.db.Where("max_file_size_bytes IS NOT NULL AND max_file_size_bytes > ?", next).
		Order("id ASC").Find(&groups).Error; err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if len(groups) > 0 {
		names := make([]string, 0, len(groups))
		for _, group := range groups {
			names = append(names, group.Name)
		}
		return apperr.ErrInvalidRequest.
			WithMessage("以下用户组的单文件上限高于新上限, 请先调整: " + strings.Join(names, ", ")).
			WithDetails(map[string]any{"limit": next, "groups": names})
	}
	var policies []model.StoragePolicy
	if err := s.db.Where("max_file_size_bytes > ?", next).Order("id ASC").Find(&policies).Error; err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if len(policies) > 0 {
		names := make([]string, 0, len(policies))
		for _, policy := range policies {
			names = append(names, policy.Name)
		}
		return apperr.ErrInvalidRequest.
			WithMessage("以下存储策略的单文件上限高于新上限, 请先调整: " + strings.Join(names, ", ")).
			WithDetails(map[string]any{"limit": next, "policies": names})
	}
	return nil
}

func validateEmailDomainAllowlist(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	for remaining := raw; ; {
		domain, rest, found := strings.Cut(remaining, ",")
		if !validEmailDomain(strings.TrimSpace(domain)) {
			return apperr.ErrInvalidRequest.WithMessage("邮箱白名单包含无效的域名")
		}
		if !found {
			return nil
		}
		remaining = rest
	}
}

// normalizeReferrerAllowlist 规范 Referrer 白名单: 一行一个域名, 小写去空白,
// 去除前导 *. 或 ., 去重后以换行保存; 最多 100 个.
func normalizeReferrerAllowlist(raw string) (string, error) {
	entries := make([]string, 0)
	seen := make(map[string]struct{})
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		domain := strings.ToLower(strings.TrimSpace(line))
		domain = strings.TrimSpace(strings.TrimPrefix(domain, "*."))
		domain = strings.TrimSpace(strings.TrimPrefix(domain, "."))
		domain = strings.TrimSuffix(domain, ".")
		if domain == "" {
			continue
		}
		if !validEmailDomain(domain) {
			return "", apperr.ErrInvalidRequest.WithMessage("Referrer 白名单包含无效的域名: " + domain)
		}
		if _, duplicate := seen[domain]; duplicate {
			continue
		}
		seen[domain] = struct{}{}
		entries = append(entries, domain)
		if len(entries) > 100 {
			return "", apperr.ErrInvalidRequest.WithMessage("Referrer 白名单最多 100 个域名")
		}
	}
	return strings.Join(entries, "\n"), nil
}

func validEmailDomain(domain string) bool {
	if len(domain) == 0 || len(domain) > 253 {
		return false
	}
	for remaining := domain; ; {
		label, rest, found := strings.Cut(remaining, ".")
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range label {
			char := label[i]
			if !((char >= 'a' && char <= 'z') ||
				(char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') ||
				char == '-') {
				return false
			}
		}
		if !found {
			return true
		}
		remaining = rest
	}
}

// checkDefaultGroup 拒绝把内置用户组写为新用户默认组; 非数字与不存在的组沿用读取时的静默回退行为.
func (s *Settings) checkDefaultGroup(value string) error {
	id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return nil
	}
	var group model.Group
	switch err := s.db.First(&group, id).Error; {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil
	case err != nil:
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if group.IsSystem {
		return apperr.ErrInvalidRequest.WithMessage("内置用户组不能设为默认组")
	}
	return nil
}

// Set 写入单个非秘密设置项.
func (s *Settings) Set(key, value string) error {
	return s.Update(map[string]string{key: value})
}
