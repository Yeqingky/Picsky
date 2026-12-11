package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/model"
)

// Groups 管理用户组: 权限位, 配额, 限额与策略白名单.
type Groups struct {
	db       *gorm.DB
	settings *Settings
	audit    *Audit
}

// NewGroups 创建用户组服务.
func NewGroups(database *gorm.DB, settings *Settings, audit *Audit) *Groups {
	return &Groups{db: database, settings: settings, audit: audit}
}

// OptionalField 区分 JSON 字段未出现, 显式为 null 与有值三种状态.
type OptionalField[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON 记录字段出现状态; null 保留 Set 且 Value 为 nil.
func (o *OptionalField[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Value = nil
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
}

// GroupInput 是用户组创建/更新入参; OptionalField 未出现或切片为 nil 表示更新时不修改.
type GroupInput struct {
	Name             string                `json:"name"`
	Description      OptionalField[string] `json:"description"`
	IsDefault        *bool                 `json:"is_default"`
	Permissions      []string              `json:"permissions"`
	QuotaMode        OptionalField[string] `json:"quota_mode"`
	QuotaValue       OptionalField[int64]  `json:"quota_value"`
	MaxFileSizeBytes OptionalField[int64]  `json:"max_file_size_bytes"`
	UploadRateLimit  OptionalField[int]    `json:"upload_rate_limit"`
	ConcurrencyLimit OptionalField[int]    `json:"concurrency_limit"`
	Sort             OptionalField[int]    `json:"sort"`
	PolicyIDs        []int64               `json:"policy_ids"`
}

// GroupView 是用户组视图.
type GroupView struct {
	model.Group
	PermissionNames []string `json:"permissions"`
	PermissionBits  int64    `json:"permission_bits"`
	UserCount       int64    `json:"user_count"`
	PolicyIDs       []int64  `json:"policy_ids"`
	// MaxFileSizeLimit 是系统基线单文件上限, 用户组只能收紧不能放宽; 0 表示不限.
	MaxFileSizeLimit int64 `json:"max_file_size_limit"`
}

// List 返回全部用户组.
func (g *Groups) List() ([]GroupView, error) {
	var groups []model.Group
	if err := g.db.Order("sort ASC, id ASC").Find(&groups).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	views := make([]GroupView, 0, len(groups))
	for _, group := range groups {
		view, err := g.view(&group)
		if err != nil {
			return nil, err
		}
		views = append(views, *view)
	}
	return views, nil
}

// Get 读取用户组.
func (g *Groups) Get(id int64) (*model.Group, error) {
	var group model.Group
	if err := g.db.First(&group, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.ErrNotFound.WithMessage("用户组不存在")
		}
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &group, nil
}

// View 组装用户组视图.
func (g *Groups) View(group *model.Group) (*GroupView, error) { return g.view(group) }

// Create 创建用户组.
func (g *Groups) Create(in GroupInput, actor *Principal, ip, userAgent string) (*model.Group, error) {
	permissions, err := g.validate(&in, nil)
	if err != nil {
		return nil, err
	}
	if permissionsExceedActor(actor, permissions) {
		return nil, apperr.ErrInvalidRequest.WithMessage("用户组权限不能超出当前用户权限")
	}
	description := ""
	if in.Description.Value != nil {
		description = strings.TrimSpace(*in.Description.Value)
	}
	sort := 0
	if in.Sort.Value != nil {
		sort = *in.Sort.Value
	}
	quotaMode := normalizeQuotaMode(in.QuotaMode.Value)
	quotaValue := in.QuotaValue.Value
	maxFileSize := in.MaxFileSizeBytes.Value
	rateLimit := in.UploadRateLimit.Value
	concurrency := model.DefaultGroupConcurrencyLimit
	if in.ConcurrencyLimit.Value != nil {
		concurrency = *in.ConcurrencyLimit.Value
	}
	if !permissions.Has(model.PermUpload) {
		quotaMode, quotaValue, maxFileSize, rateLimit = nil, nil, nil, nil
	}
	group := model.Group{
		Name:             in.Name,
		Description:      description,
		IsDefault:        in.IsDefault != nil && *in.IsDefault,
		Permissions:      permissions,
		QuotaMode:        quotaMode,
		QuotaValue:       quotaValue,
		MaxFileSizeBytes: maxFileSize,
		UploadRateLimit:  rateLimit,
		ConcurrencyLimit: concurrency,
		Sort:             sort,
		CreatedAt:        nowUTC(),
		UpdatedAt:        nowUTC(),
	}
	if err := g.db.Transaction(func(tx *gorm.DB) error {
		if group.IsDefault {
			if err := tx.Model(&model.Group{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
		return g.replacePolicies(tx, group.ID, in.PolicyIDs)
	}); err != nil {
		return nil, apperr.ErrInternal.WithMessage("创建用户组失败: " + err.Error())
	}

	g.audit.Recordf(Entry{
		UserID:     actorID(actor),
		Action:     "group_create",
		TargetType: "group",
		TargetID:   &group.ID,
		Detail:     map[string]any{"name": group.Name},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return &group, nil
}

// Update 更新用户组.
func (g *Groups) Update(id int64, in GroupInput, actor *Principal, ip, userAgent string) (*model.Group, error) {
	group, err := g.Get(id)
	if err != nil {
		return nil, err
	}
	if permissionsExceedActor(actor, group.Permissions) {
		return nil, apperr.ErrForbidden.WithMessage("目标用户组权限超出当前用户权限")
	}
	if in.Name == "" {
		in.Name = group.Name
	}
	permissions, err := g.validate(&in, group)
	if err != nil {
		return nil, err
	}
	if permissionsExceedActor(actor, permissions) {
		return nil, apperr.ErrInvalidRequest.WithMessage("用户组权限不能超出当前用户权限")
	}
	isDefault := group.IsDefault
	if in.IsDefault != nil {
		isDefault = *in.IsDefault
	}
	description := group.Description
	if in.Description.Set {
		description = ""
		if in.Description.Value != nil {
			description = strings.TrimSpace(*in.Description.Value)
		}
	}
	sort := group.Sort
	if in.Sort.Set {
		sort = 0
		if in.Sort.Value != nil {
			sort = *in.Sort.Value
		}
	}
	quotaMode := group.QuotaMode
	if in.QuotaMode.Set {
		quotaMode = normalizeQuotaMode(in.QuotaMode.Value)
	}
	quotaValue := group.QuotaValue
	if in.QuotaValue.Set {
		quotaValue = in.QuotaValue.Value
	}
	maxFileSize := group.MaxFileSizeBytes
	if in.MaxFileSizeBytes.Set {
		maxFileSize = in.MaxFileSizeBytes.Value
	}
	rateLimit := group.UploadRateLimit
	if in.UploadRateLimit.Set {
		rateLimit = in.UploadRateLimit.Value
	}
	concurrency := group.ConcurrencyLimit
	if in.ConcurrencyLimit.Set {
		concurrency = model.DefaultGroupConcurrencyLimit
		if in.ConcurrencyLimit.Value != nil {
			concurrency = *in.ConcurrencyLimit.Value
		}
	} else if concurrency < 1 {
		concurrency = model.DefaultGroupConcurrencyLimit
	}
	if quotaMode == nil {
		quotaValue = nil
	}
	if !permissions.Has(model.PermUpload) {
		quotaMode, quotaValue, maxFileSize, rateLimit = nil, nil, nil, nil
	}
	updates := map[string]any{
		"name":                in.Name,
		"description":         description,
		"is_default":          isDefault,
		"permissions":         int64(permissions),
		"quota_mode":          quotaMode,
		"quota_value":         quotaValue,
		"max_file_size_bytes": maxFileSize,
		"upload_rate_limit":   rateLimit,
		"concurrency_limit":   concurrency,
		"sort":                sort,
		"updated_at":          nowUTC(),
	}
	if err := g.db.Transaction(func(tx *gorm.DB) error {
		if isDefault {
			if err := tx.Model(&model.Group{}).Where("is_default = ? AND id <> ?", true, group.ID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&model.Group{}).Where("id = ?", group.ID).Updates(updates).Error; err != nil {
			return err
		}
		if in.PolicyIDs != nil {
			return g.replacePolicies(tx, group.ID, in.PolicyIDs)
		}
		return nil
	}); err != nil {
		return nil, apperr.ErrInternal.WithMessage("更新用户组失败: " + err.Error())
	}

	g.audit.Recordf(Entry{
		UserID:     actorID(actor),
		Action:     "group_update",
		TargetType: "group",
		TargetID:   &group.ID,
		Detail:     map[string]any{"name": in.Name, "permissions": permissions.Names()},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return g.Get(group.ID)
}

// Delete 删除用户组; 仍有关联用户时拒绝.
func (g *Groups) Delete(id int64, actor *Principal, ip, userAgent string) error {
	group, err := g.Get(id)
	if err != nil {
		return err
	}
	if permissionsExceedActor(actor, group.Permissions) {
		return apperr.ErrForbidden.WithMessage("目标用户组权限超出当前用户权限")
	}
	if group.IsSystem {
		return apperr.ErrInvalidRequest.WithMessage("内置用户组不能删除")
	}
	var userCount int64
	if err := g.db.Model(&model.User{}).Where("group_id = ? OR restore_group_id = ?", group.ID, group.ID).Count(&userCount).Error; err != nil {
		return apperr.ErrInternal.WithMessage(err.Error())
	}
	if userCount > 0 {
		return apperr.ErrInvalidRequest.WithMessage("用户组仍被用户或账号恢复目标引用, 不能删除")
	}
	if group.IsDefault {
		return apperr.ErrInvalidRequest.WithMessage("默认用户组不能删除")
	}
	if err := g.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("group_id = ?", group.ID).Delete(&model.GroupPolicy{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Group{}, group.ID).Error
	}); err != nil {
		return apperr.ErrInternal.WithMessage("删除用户组失败: " + err.Error())
	}
	g.audit.Recordf(Entry{
		UserID:     actorID(actor),
		Action:     "group_delete",
		TargetType: "group",
		TargetID:   &group.ID,
		Detail:     map[string]any{"name": group.Name},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return nil
}

// SetPolicies 覆盖组的策略白名单.
func (g *Groups) SetPolicies(id int64, policyIDs []int64, actor *Principal, ip, userAgent string) error {
	group, err := g.Get(id)
	if err != nil {
		return err
	}
	if permissionsExceedActor(actor, group.Permissions) {
		return apperr.ErrForbidden.WithMessage("目标用户组权限超出当前用户权限")
	}
	if err := g.db.Transaction(func(tx *gorm.DB) error {
		return g.replacePolicies(tx, group.ID, policyIDs)
	}); err != nil {
		return apperr.ErrInternal.WithMessage("更新策略白名单失败: " + err.Error())
	}
	g.audit.Recordf(Entry{
		UserID:     actorID(actor),
		Action:     "group_policies_update",
		TargetType: "group",
		TargetID:   &group.ID,
		Detail:     map[string]any{"policy_ids": policyIDs},
		IP:         ip,
		UserAgent:  userAgent,
	})
	return nil
}

// PolicyIDsFor 返回组的策略白名单.
func (g *Groups) PolicyIDsFor(groupID int64) ([]int64, error) {
	var rows []model.GroupPolicy
	if err := g.db.Where("group_id = ?", groupID).Find(&rows).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.PolicyID)
	}
	return ids, nil
}

func (g *Groups) view(group *model.Group) (*GroupView, error) {
	policyIDs, err := g.PolicyIDsFor(group.ID)
	if err != nil {
		return nil, err
	}
	var userCount int64
	if err := g.db.Model(&model.User{}).Where("group_id = ?", group.ID).Count(&userCount).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return &GroupView{
		Group:            *group,
		PermissionNames:  group.Permissions.Names(),
		PermissionBits:   int64(group.Permissions),
		UserCount:        userCount,
		PolicyIDs:        policyIDs,
		MaxFileSizeLimit: SystemMaxFileSize(g.settings),
	}, nil
}

// validate 校验用户组入参.
func (g *Groups) validate(in *GroupInput, group *model.Group) (model.Permission, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return 0, apperr.ErrInvalidRequest.WithMessage("用户组名称不能为空")
	}
	var duplicate int64
	query := g.db.Model(&model.Group{}).Where("name = ?", in.Name)
	if group != nil {
		query = query.Where("id <> ?", group.ID)
	}
	if err := query.Count(&duplicate).Error; err != nil {
		return 0, apperr.ErrInternal.WithMessage(err.Error())
	}
	if duplicate > 0 {
		return 0, apperr.ErrInvalidRequest.WithMessage("用户组名称已存在")
	}

	var permissions model.Permission
	if group != nil && in.Permissions == nil {
		permissions = group.Permissions
	} else {
		parsed, err := model.PermissionsFromNames(in.Permissions)
		if err != nil {
			return 0, apperr.ErrInvalidRequest.WithMessage(err.Error())
		}
		permissions = parsed
	}
	if group != nil && group.IsSystem {
		if permissions != group.Permissions {
			return 0, apperr.ErrInvalidRequest.WithMessage("内置用户组的权限位不可修改")
		}
		if in.IsDefault != nil && *in.IsDefault {
			return 0, apperr.ErrInvalidRequest.WithMessage("内置用户组不能设为默认组")
		}
	}
	if in.QuotaMode.Set && in.QuotaMode.Value != nil {
		mode := strings.TrimSpace(*in.QuotaMode.Value)
		switch mode {
		case "", model.QuotaModeCount, model.QuotaModeBytes:
		default:
			return 0, apperr.ErrInvalidRequest.WithMessage("配额方式只能是 count 或 bytes")
		}
	}
	if in.QuotaValue.Set && in.QuotaValue.Value != nil && *in.QuotaValue.Value < 0 {
		return 0, apperr.ErrInvalidRequest.WithMessage("配额数值不能为负数")
	}
	if in.MaxFileSizeBytes.Set && in.MaxFileSizeBytes.Value != nil {
		value := *in.MaxFileSizeBytes.Value
		if value < 0 {
			return 0, apperr.ErrInvalidRequest.WithMessage("单文件上限不能为负数")
		}
		if value > 0 {
			// 系统基线是硬上限: 用户组只能收紧, 不能放宽 (docs/permissions.md 第 4 节).
			if global := SystemMaxFileSize(g.settings); global > 0 && value > global {
				return 0, apperr.ErrInvalidRequest.
					WithMessage("单文件上限不能超过系统上限 " + FormatBytes(global)).
					WithDetails(map[string]any{"limit": value, "global": global})
			}
		}
	}
	if in.UploadRateLimit.Set && in.UploadRateLimit.Value != nil && *in.UploadRateLimit.Value < 0 {
		return 0, apperr.ErrInvalidRequest.WithMessage("上传速率限制不能为负数")
	}
	if in.ConcurrencyLimit.Set && in.ConcurrencyLimit.Value != nil {
		value := *in.ConcurrencyLimit.Value
		if value < 1 || value > model.MaxGroupConcurrencyLimit {
			return 0, apperr.ErrInvalidRequest.WithMessage(
				fmt.Sprintf("多并发上限必须在 1-%d 之间", model.MaxGroupConcurrencyLimit),
			)
		}
	}
	if in.Sort.Set && in.Sort.Value != nil && *in.Sort.Value < 0 {
		return 0, apperr.ErrInvalidRequest.WithMessage("排序不能为负数")
	}
	return permissions, nil
}

// replacePolicies 覆盖写入组策略白名单.
func (g *Groups) replacePolicies(tx *gorm.DB, groupID int64, policyIDs []int64) error {
	if err := tx.Where("group_id = ?", groupID).Delete(&model.GroupPolicy{}).Error; err != nil {
		return err
	}
	rows := make([]model.GroupPolicy, 0, len(policyIDs))
	seen := map[int64]bool{}
	for _, policyID := range policyIDs {
		if policyID <= 0 || seen[policyID] {
			continue
		}
		seen[policyID] = true
		rows = append(rows, model.GroupPolicy{GroupID: groupID, PolicyID: policyID})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

// normalizeQuotaMode 规范化配额方式.
func normalizeQuotaMode(mode *string) *string {
	if mode == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*mode)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func permissionsExceedActor(actor *Principal, permissions model.Permission) bool {
	if actor == nil {
		return permissions != 0
	}
	return permissions & ^actor.Permissions != 0
}

func actorID(actor *Principal) *int64 {
	if actor == nil || actor.User == nil {
		return nil
	}
	id := actor.User.ID
	return &id
}

// ownerID 返回主体的用户 ID, 无主体时为 0 (系统记录).
func ownerID(actor *Principal) int64 {
	if actor == nil || actor.User == nil {
		return 0
	}
	return actor.User.ID
}
