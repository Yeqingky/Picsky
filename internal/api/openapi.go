package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/yeqingky/Picsky/internal/middleware"
	"github.com/yeqingky/Picsky/internal/service"
	"github.com/yeqingky/Picsky/internal/storage"
)

// openAPIDrivers 返回已注册的存储驱动与单文件上限.
func (s *Server) openAPIDrivers(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"global_max_file_size": service.SystemMaxFileSize(s.svc.Settings),
		"drivers":              storage.Specs(),
	})
}

// openAPIPolicies 返回当前密钥用户可用的存储策略, 供客户端选择上传目标.
func (s *Server) openAPIPolicies(c *gin.Context) {
	principal := middleware.Principal(c)
	policies, err := s.svc.Policies.AllowedFor(principal)
	if err != nil {
		s.fail(c, err)
		return
	}
	defaultPolicyID := int64(0)
	if principal.User.DefaultPolicyID != nil {
		defaultPolicyID = *principal.User.DefaultPolicyID
	}
	found := false
	for _, policy := range policies {
		if policy.ID == defaultPolicyID {
			found = true
			break
		}
	}
	if !found && len(policies) > 0 {
		defaultPolicyID = policies[0].ID
	}
	items := make([]gin.H, 0, len(policies))
	for _, policy := range policies {
		spec, _ := storage.SpecOf(policy.Type)
		items = append(items, gin.H{
			"id":            policy.ID,
			"name":          policy.Name,
			"type":          policy.Type,
			"driver_label":  spec.Label,
			"hint":          policy.Hint,
			"is_default":    policy.ID == defaultPolicyID,
			"max_file_size": service.MaxAllowedPolicyFileSize(policy.Type, service.SystemMaxFileSize(s.svc.Settings)),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "default_id": defaultPolicyID})
}
