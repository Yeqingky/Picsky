// Package middleware 提供认证, 授权与错误恢复等 HTTP 中间件.
package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yeqingky/Picsky/internal/apperr"
	"github.com/yeqingky/Picsky/internal/model"
	"github.com/yeqingky/Picsky/internal/service"
)

// SessionCookieName 是会话 cookie 名称.
const SessionCookieName = "picsky_session"

const principalKey = "picsky.principal"

// Auth 负责从请求中解析主体.
type Auth struct {
	svc *service.Services
}

// NewAuth 创建认证中间件.
func NewAuth(svc *service.Services) *Auth {
	return &Auth{svc: svc}
}

// APIKeyHeader 是 OpenAPI 的密钥请求头.
const APIKeyHeader = "X-API-Key"

// Resolve 解析会话 cookie; 未携带凭据时返回 nil, nil.
func (a *Auth) Resolve(c *gin.Context) (*service.Principal, error) {
	if cookie, err := c.Cookie(SessionCookieName); err == nil && strings.TrimSpace(cookie) != "" {
		principal, err := a.svc.Auth.SessionPrincipal(cookie)
		if err != nil {
			return nil, err
		}
		return principal, nil
	}
	return nil, nil
}

// Required 要求认证, 并把主体写入上下文.
func (a *Auth) Required() gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, err := a.Resolve(c)
		if err != nil {
			c.AbortWithStatusJSON(apperr.From(err).Status, apperr.From(err))
			return
		}
		if principal == nil {
			c.AbortWithStatusJSON(apperr.ErrUnauthorized.Status, apperr.ErrUnauthorized)
			return
		}
		SetPrincipal(c, principal)
		c.Next()
	}
}

// APIKeyRequired 要求 X-API-Key 认证; 不接受会话 Cookie.
func (a *Auth) APIKeyRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := strings.TrimSpace(c.GetHeader(APIKeyHeader))
		if token == "" {
			c.AbortWithStatusJSON(apperr.ErrUnauthorized.Status, apperr.ErrUnauthorized)
			return
		}
		key, err := a.svc.APIKeys.Authenticate(token)
		if err != nil {
			apiErr := apperr.From(err)
			c.AbortWithStatusJSON(apiErr.Status, apiErr)
			return
		}
		principal, err := a.svc.Auth.PrincipalFor(key.UserID)
		if err != nil {
			apiErr := apperr.From(err)
			c.AbortWithStatusJSON(apiErr.Status, apiErr)
			return
		}
		SetPrincipal(c, principal)
		SetAPIKey(c, key)
		c.Next()
	}
}

const apiKeyContextKey = "picsky.api_key"

// SetAPIKey 把密钥记录写入上下文.
func SetAPIKey(c *gin.Context, key *model.APIKey) {
	c.Set(apiKeyContextKey, key)
}

// APIKeyFromContext 读取上下文中的密钥记录.
func APIKeyFromContext(c *gin.Context) *model.APIKey {
	value, exists := c.Get(apiKeyContextKey)
	if !exists {
		return nil
	}
	key, ok := value.(*model.APIKey)
	if !ok {
		return nil
	}
	return key
}

// RequireAPIKeyScope 要求密钥具备指定权限.
func RequireAPIKeyScope(scope int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := APIKeyFromContext(c)
		if !key.HasScope(scope) {
			c.AbortWithStatusJSON(apperr.ErrForbidden.Status, apperr.ErrForbidden.
				WithMessage("API 密钥不具备该权限"))
			return
		}
		c.Next()
	}
}

// Require 要求指定权限位.
func Require(bit model.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal := Principal(c)
		if principal == nil {
			c.AbortWithStatusJSON(apperr.ErrUnauthorized.Status, apperr.ErrUnauthorized)
			return
		}
		if !principal.Has(bit) {
			c.AbortWithStatusJSON(apperr.ErrForbidden.Status, apperr.ErrForbidden.
				WithMessage("需要权限: "+model.PermissionNameOf(bit)))
			return
		}
		c.Next()
	}
}

// SetPrincipal 把主体写入上下文.
func SetPrincipal(c *gin.Context, principal *service.Principal) {
	c.Set(principalKey, principal)
}

// Principal 读取上下文中的主体, 未认证时为 nil.
func Principal(c *gin.Context) *service.Principal {
	value, exists := c.Get(principalKey)
	if !exists {
		return nil
	}
	principal, ok := value.(*service.Principal)
	if !ok {
		return nil
	}
	return principal
}
