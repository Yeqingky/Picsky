package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/middleware"
	"github.com/yeqingky/Picsky/internal/model"
)

type apiKeyDTO struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Permissions []string   `json:"permissions"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type apiKeyCreatedDTO struct {
	apiKeyDTO
	Key string `json:"key"`
}

func toAPIKeyDTO(key *model.APIKey) apiKeyDTO {
	return apiKeyDTO{
		ID:          key.ID,
		Name:        key.Name,
		Permissions: model.APIKeyScopeNames(key.Scopes),
		LastUsedAt:  key.LastUsedAt,
		CreatedAt:   key.CreatedAt,
	}
}

// listKeys 返回当前用户的 OpenAPI 密钥列表.
func (s *Server) listKeys(c *gin.Context) {
	principal := middleware.Principal(c)
	rows, err := s.svc.APIKeys.List(principal.User.ID)
	if err != nil {
		s.fail(c, err)
		return
	}
	items := make([]apiKeyDTO, 0, len(rows))
	for idx := range rows {
		items = append(items, toAPIKeyDTO(&rows[idx]))
	}
	c.JSON(http.StatusOK, items)
}

// createKey 创建密钥, 明文仅此一次返回.
func (s *Server) createKey(c *gin.Context) {
	principal := middleware.Principal(c)
	var payload struct {
		Name   string `json:"name"`
		Upload *bool  `json:"upload"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		s.fail(c, apperr.ErrInvalidRequest.WithMessage("请求体解析失败: "+err.Error()))
		return
	}
	upload := payload.Upload == nil || *payload.Upload
	key, token, err := s.svc.APIKeys.Create(principal.User.ID, payload.Name, upload)
	if err != nil {
		s.fail(c, err)
		return
	}
	created := apiKeyCreatedDTO{apiKeyDTO: toAPIKeyDTO(key), Key: token}
	s.svc.Audit.Recordf(serviceEntry(principal, "api_key_create", "api_key", key.ID, map[string]any{"name": key.Name, "permissions": model.APIKeyScopeNames(key.Scopes)}, clientIP(c), userAgent(c)))
	c.JSON(http.StatusCreated, created)
}

// deleteKey 删除密钥.
func (s *Server) deleteKey(c *gin.Context) {
	principal := middleware.Principal(c)
	id, err := idParam(c, "id")
	if err != nil {
		s.fail(c, err)
		return
	}
	if err := s.svc.APIKeys.Delete(principal.User.ID, id); err != nil {
		s.fail(c, err)
		return
	}
	s.svc.Audit.Recordf(serviceEntry(principal, "api_key_delete", "api_key", id, nil, clientIP(c), userAgent(c)))
	c.Status(http.StatusNoContent)
}
