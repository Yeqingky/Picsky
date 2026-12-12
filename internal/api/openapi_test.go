package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/yeqingky/Picsky/internal/model"
)

func enableAPIKeysForTest(t *testing.T, s *server) {
	t.Helper()
	if err := s.svc.Settings.Update(map[string]string{
		"experimental_api_keys_enabled": "true",
	}); err != nil {
		t.Fatalf("启用 API 密钥失败: %v", err)
	}
}

func TestAPIEndpointsHiddenWhenDisabled(t *testing.T) {
	s := newServer(t)
	cookie, _ := s.bootstrap()
	keys := s.raw(http.MethodGet, "/api/internal/keys", nil, nil, []*http.Cookie{cookie})
	if keys.Status != http.StatusNotFound {
		t.Fatalf("API 密钥关闭时端点应返回 404, 实际 %d %s", keys.Status, string(keys.Body))
	}
	open := s.raw(http.MethodGet, "/api/v1/drivers", nil, nil, nil)
	if open.Status != http.StatusNotFound {
		t.Fatalf("OpenAPI 关闭时端点应返回 404, 实际 %d %s", open.Status, string(open.Body))
	}

	enableAPIKeysForTest(t, s)
	if list := s.raw(http.MethodGet, "/api/internal/keys", nil, nil, []*http.Cookie{cookie}); list.Status != http.StatusOK {
		t.Fatalf("启用后密钥列表应可用: %d %s", list.Status, string(list.Body))
	}
	if unauthorized := s.raw(http.MethodGet, "/api/v1/drivers", nil, nil, nil); unauthorized.Status != http.StatusUnauthorized {
		t.Fatalf("启用后 OpenAPI 应要求密钥认证: %d %s", unauthorized.Status, string(unauthorized.Body))
	}
}

func TestWebAndOpenAPIAuthAreIsolated(t *testing.T) {
	s := newServer(t)
	enableAPIKeysForTest(t, s)
	cookie, policyID := s.bootstrap()

	created := s.json(http.MethodPost, "/api/internal/keys", map[string]any{"name": "CI"}, []*http.Cookie{cookie})
	if created.Status != http.StatusCreated {
		t.Fatalf("创建密钥失败: %d %s", created.Status, string(created.Body))
	}
	keyID := int64(s.decode(created)["id"].(float64))
	token := s.decode(created)["key"].(string)
	if !strings.HasPrefix(token, "pk_") {
		t.Fatalf("密钥格式不正确: %q", token)
	}

	// OpenAPI 不接受会话 Cookie.
	cookieOnly := s.raw(http.MethodGet, "/api/v1/drivers", nil, nil, []*http.Cookie{cookie})
	if cookieOnly.Status != http.StatusUnauthorized {
		t.Fatalf("OpenAPI 不应接受会话 Cookie: %d %s", cookieOnly.Status, string(cookieOnly.Body))
	}

	// 网页 API 不接受 X-API-Key.
	keyOnlyWeb := s.raw(http.MethodGet, "/api/internal/keys", nil, map[string]string{"X-API-Key": token}, nil)
	if keyOnlyWeb.Status != http.StatusUnauthorized {
		t.Fatalf("网页 API 不应接受 X-API-Key: %d %s", keyOnlyWeb.Status, string(keyOnlyWeb.Body))
	}

	drivers := s.raw(http.MethodGet, "/api/v1/drivers", nil, map[string]string{"X-API-Key": token}, nil)
	if drivers.Status != http.StatusOK {
		t.Fatalf("读取驱动列表失败: %d %s", drivers.Status, string(drivers.Body))
	}
	payload := s.decode(drivers)
	items, ok := payload["drivers"].([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("驱动列表为空: %s", string(drivers.Body))
	}

	upload := s.upload("/api/v1/upload", "openapi.png", pngContent(t, 61), map[string]string{
		"policy_id": fmt.Sprint(policyID),
	}, map[string]string{"X-API-Key": token}, nil)
	if upload.Status != http.StatusCreated {
		t.Fatalf("OpenAPI 上传失败: %d %s", upload.Status, string(upload.Body))
	}
	recordID := int64(s.decode(upload)["id"].(float64))
	var source string
	if err := s.db.Model(&model.Image{}).Where("id = ?", recordID).Pluck("source", &source).Error; err != nil {
		t.Fatalf("读取来源失败: %v", err)
	}
	if source != model.SourceAPI {
		t.Errorf("OpenAPI 上传来源应为 api, 实际 %q", source)
	}

	var stored model.APIKey
	if err := s.db.First(&stored, keyID).Error; err != nil {
		t.Fatalf("读取密钥失败: %v", err)
	}
	if stored.LastUsedAt == nil {
		t.Error("OpenAPI 请求后应更新密钥最近使用时间")
	}
}

func TestAPIKeyUploadPermissionCanBeDisabled(t *testing.T) {
	s := newServer(t)
	enableAPIKeysForTest(t, s)
	cookie, policyID := s.bootstrap()

	created := s.json(http.MethodPost, "/api/internal/keys", map[string]any{
		"name":   "drivers-only",
		"upload": false,
	}, []*http.Cookie{cookie})
	if created.Status != http.StatusCreated {
		t.Fatalf("创建密钥失败: %d %s", created.Status, string(created.Body))
	}
	permissions, ok := s.decode(created)["permissions"].([]any)
	if !ok || len(permissions) != 1 || permissions[0] != "drivers" {
		t.Fatalf("密钥权限不正确: %s", string(created.Body))
	}
	token := s.decode(created)["key"].(string)

	drivers := s.raw(http.MethodGet, "/api/v1/drivers", nil, map[string]string{"X-API-Key": token}, nil)
	if drivers.Status != http.StatusOK {
		t.Fatalf("基础权限应可读取驱动列表: %d %s", drivers.Status, string(drivers.Body))
	}

	denied := s.upload("/api/v1/upload", "denied.png", pngContent(t, 62), map[string]string{
		"policy_id": fmt.Sprint(policyID),
	}, map[string]string{"X-API-Key": token}, nil)
	if denied.Status != http.StatusForbidden {
		t.Fatalf("未勾选上传权限的密钥应返回 403, 实际 %d %s", denied.Status, string(denied.Body))
	}
}

func TestAPIKeyDeletionInvalidatesOpenAPIAccess(t *testing.T) {
	s := newServer(t)
	enableAPIKeysForTest(t, s)
	cookie, _ := s.bootstrap()

	created := s.json(http.MethodPost, "/api/internal/keys", map[string]any{"name": "temp"}, []*http.Cookie{cookie})
	keyID := int64(s.decode(created)["id"].(float64))
	token := s.decode(created)["key"].(string)

	deleted := s.raw(http.MethodDelete, fmt.Sprintf("/api/internal/keys/%d", keyID), nil, nil, []*http.Cookie{cookie})
	if deleted.Status != http.StatusNoContent {
		t.Fatalf("删除密钥失败: %d %s", deleted.Status, string(deleted.Body))
	}

	reuse := s.raw(http.MethodGet, "/api/v1/drivers", nil, map[string]string{"X-API-Key": token}, nil)
	if reuse.Status != http.StatusUnauthorized {
		t.Fatalf("已删除密钥应返回 401, 实际 %d %s", reuse.Status, string(reuse.Body))
	}
}

func TestOpenAPIPoliciesFollowKeyPermissions(t *testing.T) {
	s := newServer(t)
	enableAPIKeysForTest(t, s)
	cookie, policyID := s.bootstrap()

	created := s.json(http.MethodPost, "/api/internal/keys", map[string]any{"name": "policies"}, []*http.Cookie{cookie})
	if created.Status != http.StatusCreated {
		t.Fatalf("创建密钥失败: %d %s", created.Status, string(created.Body))
	}
	token := s.decode(created)["key"].(string)

	policies := s.raw(http.MethodGet, "/api/v1/policies", nil, map[string]string{"X-API-Key": token}, nil)
	if policies.Status != http.StatusOK {
		t.Fatalf("读取策略失败: %d %s", policies.Status, string(policies.Body))
	}
	payload := s.decode(policies)
	items, ok := payload["items"].([]any)
	if !ok || len(items) == 0 {
		t.Fatalf("策略列表为空: %s", string(policies.Body))
	}
	first := items[0].(map[string]any)
	if int64(first["id"].(float64)) != policyID {
		t.Errorf("策略 ID 不正确: %v", first["id"])
	}
	if first["name"] != "主存储" {
		t.Errorf("策略名称不正确: %v", first["name"])
	}
	if first["type"] != "webdav" {
		t.Errorf("驱动类型不正确: %v", first["type"])
	}
	if first["is_default"] != true {
		t.Errorf("首个策略应为默认: %v", first["is_default"])
	}
}
