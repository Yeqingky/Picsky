use std::time::Duration;

use serde::{Deserialize, Serialize};

use crate::config::Profile;

const REQUEST_TIMEOUT: Duration = Duration::from_secs(45);

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct DriverInfo {
    #[serde(rename = "type")]
    pub kind: String,
    pub label: String,
}

fn api_base(base_url: &str) -> String {
    let base = base_url.trim().trim_end_matches('/');
    if base.ends_with("/api/v1") {
        base.to_string()
    } else {
        format!("{base}/api/v1")
    }
}

fn endpoint(base_url: &str, path: &str) -> String {
    format!("{}{path}", api_base(base_url))
}

fn client() -> Result<reqwest::blocking::Client, String> {
    reqwest::blocking::Client::builder()
        .timeout(REQUEST_TIMEOUT)
        .build()
        .map_err(|err| format!("创建 HTTP 客户端失败: {err}"))
}

fn profile_ready(profile: &Profile) -> Result<(), String> {
    if profile.base_url.is_empty() {
        return Err("未配置服务地址".into());
    }
    if profile.api_key.is_empty() {
        return Err("未配置 API Key".into());
    }
    Ok(())
}

/// 读取驱动的静态清单.
pub fn fetch_drivers(profile: &Profile) -> Result<Vec<DriverInfo>, String> {
    profile_ready(profile)?;
    let response = client()?
        .get(endpoint(&profile.base_url, "/drivers"))
        .header("X-API-Key", &profile.api_key)
        .send()
        .map_err(|err| format!("请求驱动列表失败: {err}"))?;
    if !response.status().is_success() {
        return Err(response_error(response));
    }
    let payload: serde_json::Value = response
        .json()
        .map_err(|err| format!("解析驱动列表失败: {err}"))?;
    serde_json::from_value(payload.get("drivers").cloned().unwrap_or_default())
        .map_err(|err| format!("解析驱动列表失败: {err}"))
}

/// 上传 PNG 并把返回的直链写入剪贴板.
pub fn upload_png(profile: &Profile, png: Vec<u8>, filename: String) -> Result<String, String> {
    profile_ready(profile)?;
    let part = reqwest::blocking::multipart::Part::bytes(png)
        .file_name(filename)
        .mime_str("image/png")
        .map_err(|err| format!("构造上传请求失败: {err}"))?;
    let mut form = reqwest::blocking::multipart::Form::new().part("file", part);
    if let Some(policy_id) = profile.policy_id {
        form = form.text("policy_id", policy_id.to_string());
    }
    let response = client()?
        .post(endpoint(&profile.base_url, "/upload"))
        .header("X-API-Key", &profile.api_key)
        .multipart(form)
        .send()
        .map_err(|err| format!("上传请求失败: {err}"))?;
    if !response.status().is_success() {
        return Err(response_error(response));
    }
    let payload: serde_json::Value = response
        .json()
        .map_err(|err| format!("解析上传响应失败: {err}"))?;
    payload
        .get("url")
        .and_then(|value| value.as_str())
        .filter(|url| !url.is_empty())
        .map(str::to_string)
        .ok_or_else(|| "上传响应缺少 url".into())
}

fn response_error(response: reqwest::blocking::Response) -> String {
    let status = response.status();
    let body = response.text().unwrap_or_default();
    let message = serde_json::from_str::<serde_json::Value>(&body)
        .ok()
        .and_then(|value| {
            value
                .get("message")
                .and_then(|item| item.as_str())
                .map(str::to_string)
        })
        .unwrap_or_else(|| body.chars().take(200).collect());
    if message.is_empty() {
        format!("HTTP {status}")
    } else {
        format!("HTTP {status}: {message}")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn endpoint_accepts_root_or_api_v1_base() {
        assert_eq!(
            endpoint("https://example.com", "/upload"),
            "https://example.com/api/v1/upload"
        );
        assert_eq!(
            endpoint("https://example.com/api/v1/", "/drivers"),
            "https://example.com/api/v1/drivers"
        );
    }
}
