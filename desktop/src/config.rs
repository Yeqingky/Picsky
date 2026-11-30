use std::fs;
use std::path::Path;

use serde::{Deserialize, Serialize};

/// 一个上传目标配置.
#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(default)]
pub struct Profile {
    pub name: String,
    pub base_url: String,
    pub api_key: String,
    pub policy_id: Option<i64>,
}

impl Default for Profile {
    fn default() -> Self {
        Self {
            name: "默认配置".into(),
            base_url: String::new(),
            api_key: String::new(),
            policy_id: None,
        }
    }
}

/// 客户端配置.
#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(default)]
pub struct Settings {
    pub profiles: Vec<Profile>,
    pub active_profile: usize,
    pub auto_upload: bool,
    pub shortcut: String,
    pub autostart: bool,
}

impl Default for Settings {
    fn default() -> Self {
        Self {
            profiles: vec![Profile::default()],
            active_profile: 0,
            auto_upload: false,
            shortcut: "F8".into(),
            autostart: false,
        }
    }
}

impl Settings {
    pub fn normalize(&mut self) {
        if self.profiles.is_empty() {
            self.profiles.push(Profile::default());
        }
        self.active_profile = self.active_profile.min(self.profiles.len() - 1);
        self.shortcut = self.shortcut.trim().to_string();
        if self.shortcut.is_empty() {
            self.shortcut = "F8".into();
        }
        for profile in &mut self.profiles {
            profile.name = profile.name.trim().to_string();
            if profile.name.is_empty() {
                profile.name = "未命名配置".into();
            }
            profile.base_url = profile.base_url.trim().trim_end_matches('/').to_string();
            profile.api_key = profile.api_key.trim().to_string();
        }
    }

    pub fn active(&self) -> &Profile {
        &self.profiles[self.active_profile]
    }

    pub fn validate_profiles(&self) -> Result<(), String> {
        for profile in &self.profiles {
            if profile.base_url.is_empty() {
                continue;
            }
            let url = profile.base_url.to_ascii_lowercase();
            if !url.starts_with("http://") && !url.starts_with("https://") {
                return Err(format!(
                    "{}: 服务地址必须以 http:// 或 https:// 开头",
                    profile.name
                ));
            }
            if profile.policy_id.is_some_and(|id| id <= 0) {
                return Err(format!("{}: 存储策略 ID 必须为正整数", profile.name));
            }
        }
        Ok(())
    }
}

pub fn load(path: &Path) -> Settings {
    let mut settings = fs::read_to_string(path)
        .ok()
        .and_then(|raw| serde_json::from_str::<Settings>(&raw).ok())
        .unwrap_or_default();
    settings.normalize();
    settings
}

pub fn save(path: &Path, settings: &Settings) -> Result<(), String> {
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|err| format!("创建配置目录失败: {err}"))?;
    }
    let raw =
        serde_json::to_string_pretty(settings).map_err(|err| format!("序列化配置失败: {err}"))?;
    fs::write(path, raw).map_err(|err| format!("写入配置失败: {err}"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalize_keeps_one_profile_and_clamps_active() {
        let mut settings = Settings {
            profiles: Vec::new(),
            active_profile: 9,
            shortcut: "  ".into(),
            ..Settings::default()
        };
        settings.normalize();
        assert_eq!(settings.profiles.len(), 1);
        assert_eq!(settings.active_profile, 0);
        assert_eq!(settings.shortcut, "F8");
    }

    #[test]
    fn normalize_cleans_profile_fields() {
        let mut settings = Settings::default();
        settings.profiles[0].name = "  ".into();
        settings.profiles[0].base_url = " https://example.com/api/ ".into();
        settings.normalize();
        assert_eq!(settings.profiles[0].name, "未命名配置");
        assert_eq!(settings.profiles[0].base_url, "https://example.com/api");
    }
}
