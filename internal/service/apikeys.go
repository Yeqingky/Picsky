package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/crypto"
	"github.com/yeqingky/Picsky/internal/model"
)

const apiKeyPrefix = "pk_"

// APIKeys 管理 OpenAPI 访问密钥.
type APIKeys struct {
	db        *gorm.DB
	secretKey []byte
}

// NewAPIKeys 创建密钥服务.
func NewAPIKeys(database *gorm.DB, secretKey []byte) *APIKeys {
	return &APIKeys{db: database, secretKey: secretKey}
}

// Create 创建密钥并返回明文 (仅此一次).
func (k *APIKeys) Create(userID int64, name string, upload bool) (*model.APIKey, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("密钥名称不能为空")
	}
	if len([]rune(name)) > 64 {
		return nil, "", apperr.ErrInvalidRequest.WithMessage("密钥名称过长")
	}

	raw, err := crypto.RandomToken(32)
	if err != nil {
		return nil, "", apperr.ErrInternal.WithMessage(err.Error())
	}
	token := apiKeyPrefix + raw
	scopes := model.APIKeyScopeDrivers
	if upload {
		scopes |= model.APIKeyScopeUpload
	}
	row := model.APIKey{
		UserID:    userID,
		Name:      name,
		KeyHash:   k.hash(token),
		Scopes:    scopes,
		CreatedAt: nowUTC(),
	}
	if err := k.db.Create(&row).Error; err != nil {
		return nil, "", apperr.ErrInternal.WithMessage("创建密钥失败: " + err.Error())
	}
	return &row, token, nil
}

// List 列出用户的密钥.
func (k *APIKeys) List(userID int64) ([]model.APIKey, error) {
	var rows []model.APIKey
	if err := k.db.Where("user_id = ?", userID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	return rows, nil
}

// Delete 删除用户的密钥.
func (k *APIKeys) Delete(userID int64, id int64) error {
	result := k.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.APIKey{})
	if result.Error != nil {
		return apperr.ErrInternal.WithMessage(result.Error.Error())
	}
	if result.RowsAffected == 0 {
		return apperr.ErrNotFound.WithMessage("密钥不存在")
	}
	return nil
}

// Authenticate 校验 API Key 并返回密钥记录.
func (k *APIKeys) Authenticate(token string) (*model.APIKey, error) {
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, apiKeyPrefix) {
		return nil, apperr.ErrUnauthorized
	}
	var row model.APIKey
	if err := k.db.Where("key_hash = ?", k.hash(token)).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.ErrUnauthorized
		}
		return nil, apperr.ErrInternal.WithMessage(err.Error())
	}
	now := nowUTC()
	if err := k.db.Model(&model.APIKey{}).Where("id = ?", row.ID).Update("last_used_at", now).Error; err != nil {
		return nil, apperr.ErrInternal.WithMessage("更新密钥使用时间失败: " + err.Error())
	}
	row.LastUsedAt = &now
	return &row, nil
}

// hash 用服务主密钥计算 HMAC-SHA256.
func (k *APIKeys) hash(token string) string {
	mac := hmac.New(sha256.New, k.secretKey)
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}
