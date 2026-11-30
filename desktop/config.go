package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Profile 是一个上传目标配置.
type Profile struct {
	Name     string `json:"name"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key"`
	PolicyID *int64 `json:"policy_id"`
}

// Settings 是客户端配置.
type Settings struct {
	Profiles      []Profile `json:"profiles"`
	ActiveProfile int       `json:"active_profile"`
	AutoUpload    bool      `json:"auto_upload"`
	Shortcut      string    `json:"shortcut"`
	Autostart     bool      `json:"autostart"`
}

// defaultPolicyLabel 是策略下拉框中 "跟随服务端默认" 的选项.
const defaultPolicyLabel = "默认策略"

func defaultSettings() Settings {
	return Settings{
		Profiles: []Profile{{
			Name:    "默认配置",
			BaseURL: "",
		}},
		Shortcut: "F8",
	}
}

func (s *Settings) normalize() {
	if len(s.Profiles) == 0 {
		s.Profiles = defaultSettings().Profiles
	}
	if s.ActiveProfile < 0 || s.ActiveProfile >= len(s.Profiles) {
		s.ActiveProfile = 0
	}
	s.Shortcut = strings.TrimSpace(s.Shortcut)
	if s.Shortcut == "" {
		s.Shortcut = "F8"
	}
	for i := range s.Profiles {
		profile := &s.Profiles[i]
		profile.Name = strings.TrimSpace(profile.Name)
		if profile.Name == "" {
			profile.Name = "未命名配置"
		}
		profile.BaseURL = strings.TrimRight(strings.TrimSpace(profile.BaseURL), "/")
		profile.APIKey = strings.TrimSpace(profile.APIKey)
	}
}

func (s Settings) validate() error {
	for _, profile := range s.Profiles {
		if profile.BaseURL == "" {
			continue
		}
		url := strings.ToLower(profile.BaseURL)
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			return fmt.Errorf("%s: 服务地址必须以 http:// 或 https:// 开头", profile.Name)
		}
		if profile.PolicyID != nil && *profile.PolicyID <= 0 {
			return fmt.Errorf("%s: 存储策略 ID 必须为正整数", profile.Name)
		}
	}
	return nil
}

func (s Settings) active() Profile {
	if len(s.Profiles) == 0 {
		return Profile{}
	}
	return s.Profiles[s.ActiveProfile]
}

// clone 返回不共享切片和指针的副本, 供上传线程只读.
func (s Settings) clone() Settings {
	clone := s
	clone.Profiles = make([]Profile, len(s.Profiles))
	copy(clone.Profiles, s.Profiles)
	for i := range clone.Profiles {
		if s.Profiles[i].PolicyID != nil {
			id := *s.Profiles[i].PolicyID
			clone.Profiles[i].PolicyID = &id
		}
	}
	return clone
}

// configPath 返回配置文件路径; PICSKY_CLIENT_CONFIG 可覆盖, 便于开发与测试隔离.
func configPath() string {
	if override := strings.TrimSpace(os.Getenv("PICSKY_CLIENT_CONFIG")); override != "" {
		return override
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "AppData")
	}
	return filepath.Join(dir, "com.yeqing.picsky.clipboard", "settings.json")
}

func loadSettings(path string) Settings {
	settings := defaultSettings()
	raw, err := os.ReadFile(path)
	if err == nil {
		// 手工编辑的配置文件可能带 UTF-8 BOM, 解析前去掉.
		raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		_ = json.Unmarshal(raw, &settings)
	}
	settings.normalize()
	return settings
}

func saveSettings(path string, settings Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	return nil
}
