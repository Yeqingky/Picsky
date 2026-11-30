use std::time::{SystemTime, UNIX_EPOCH};

use serde::Serialize;

/// 客户端最近状态, 供窗口轮询展示.
#[derive(Clone, Debug, Default, Serialize)]
pub struct Status {
    pub busy: bool,
    pub last_url: Option<String>,
    pub last_error: Option<String>,
    pub shortcut_error: Option<String>,
    pub last_upload_at: Option<u64>,
}

impl Status {
    pub fn begin(&mut self) {
        self.busy = true;
        self.last_error = None;
    }

    pub fn success(&mut self, url: String) {
        self.busy = false;
        self.last_url = Some(url);
        self.last_error = None;
        self.last_upload_at = Some(now_millis());
    }

    pub fn fail(&mut self, message: String) {
        self.busy = false;
        self.last_error = Some(message);
        self.last_upload_at = Some(now_millis());
    }
}

pub fn now_millis() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_millis() as u64)
        .unwrap_or(0)
}
