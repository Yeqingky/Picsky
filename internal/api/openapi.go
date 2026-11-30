package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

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
