package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/yeqingky/Picsky/internal/model"
	"github.com/yeqingky/Picsky/internal/storage"
)

// serveDistribution 处理本地分发路径; 返回 true 表示请求已由该处理器接管.
func (s *Server) serveDistribution(c *gin.Context) bool {
	prefix := s.svc.Settings.DistributionPath()
	requestPath := c.Request.URL.Path
	if requestPath != prefix && !strings.HasPrefix(requestPath, prefix+"/") {
		return false
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		c.Status(http.StatusNotFound)
		return true
	}
	distPath := strings.TrimPrefix(requestPath, prefix)
	distPath = strings.TrimPrefix(distPath, "/")
	if distPath == "" || storage.ValidateObjectKey(distPath) != nil {
		c.Status(http.StatusNotFound)
		return true
	}

	var record model.Image
	err := s.svc.DB.Model(&model.Image{}).
		Joins("JOIN storage_policies ON storage_policies.id = images.policy_id").
		Where("images.dist_path = ? AND storage_policies.distribution = ?", distPath, model.DistributionLocal).
		Order("images.id ASC").
		First(&record).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.Status(http.StatusNotFound)
		return true
	case err != nil:
		s.log.Error("查询本地分发记录失败", "path", distPath, "error", err)
		c.Status(http.StatusInternalServerError)
		return true
	}

	policy, err := s.svc.Policies.Get(record.PolicyID)
	if err != nil {
		s.log.Error("读取本地分发策略失败", "policy_id", record.PolicyID, "error", err)
		c.Status(http.StatusNotFound)
		return true
	}
	adapter, err := s.svc.Policies.Adapter(policy)
	if err != nil {
		s.log.Error("初始化本地分发驱动失败", "policy_id", policy.ID, "error", err)
		c.Status(http.StatusBadGateway)
		return true
	}
	if !adapter.Capabilities().Has(storage.CapRead) {
		c.Status(http.StatusNotFound)
		return true
	}

	if c.Request.Method == http.MethodHead {
		writeDistributionHeaders(c, &record)
		c.Status(http.StatusOK)
		return true
	}
	reader, err := adapter.Read(c.Request.Context(), record.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.Status(http.StatusNotFound)
			return true
		}
		s.log.Error("读取本地分发对象失败", "policy_id", policy.ID, "object_key", record.ObjectKey, "error", err)
		c.Status(http.StatusBadGateway)
		return true
	}
	defer reader.Close()

	writeDistributionHeaders(c, &record)
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, reader); err != nil {
		s.log.Warn("写入本地分发响应失败", "object_key", record.ObjectKey, "error", err)
	}
	return true
}

// writeDistributionHeaders 设置分发响应的内容元数据.
func writeDistributionHeaders(c *gin.Context, record *model.Image) {
	contentType := strings.TrimSpace(record.MIME)
	if contentType == "" && record.Ext != "" {
		contentType = mime.TypeByExtension("." + record.Ext)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", strconv.FormatInt(record.Size, 10))
	if record.SHA256 != "" {
		c.Header("ETag", `"`+record.SHA256+`"`)
	}
}
