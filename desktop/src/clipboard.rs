use std::io::Cursor;
use std::sync::mpsc::{self, Receiver, RecvTimeoutError, Sender};
use std::sync::{Arc, Mutex, RwLock};
use std::thread;
use std::time::Duration;

use arboard::Clipboard;
use image::{ImageFormat, RgbaImage};
use sha2::{Digest, Sha256};

use crate::config::{Profile, Settings};
use crate::status::Status;
use crate::uploader;

#[derive(Debug)]
pub enum Command {
    UploadNow,
    Recheck,
    Copy(String),
}

const POLL_INTERVAL: Duration = Duration::from_millis(300);

/// 启动剪贴板工作线程; 全局快捷键与托盘上传都投递到该线程.
pub fn spawn(settings: Arc<RwLock<Settings>>, status: Arc<Mutex<Status>>) -> Sender<Command> {
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || run(receiver, settings, status));
    sender
}

fn run(receiver: Receiver<Command>, settings: Arc<RwLock<Settings>>, status: Arc<Mutex<Status>>) {
    let mut clipboard = match Clipboard::new() {
        Ok(clipboard) => clipboard,
        Err(err) => {
            set_failure(&status, format!("打开剪贴板失败: {err}"));
            return;
        }
    };
    let mut last_hash: Option<[u8; 32]> = None;
    let mut last_sequence = clipboard_sequence();

    loop {
        match receiver.recv_timeout(POLL_INTERVAL) {
            Ok(Command::UploadNow) => {
                if let Some(profile) = active_profile(&settings) {
                    manual_upload(&mut clipboard, &profile, &status, &mut last_hash);
                }
            }
            Ok(Command::Recheck) => {
                last_hash = None;
                last_sequence = 0;
            }
            Ok(Command::Copy(text)) => {
                if let Err(err) = clipboard.set_text(text) {
                    set_failure(&status, format!("写入剪贴板失败: {err}"));
                }
            }
            Err(RecvTimeoutError::Timeout) => {
                if auto_enabled(&settings) {
                    let sequence = clipboard_sequence();
                    if sequence == 0 || sequence != last_sequence {
                        last_sequence = sequence;
                        if let Some(profile) = active_profile(&settings) {
                            auto_poll(&mut clipboard, &profile, &status, &mut last_hash);
                        }
                    }
                }
            }
            Err(RecvTimeoutError::Disconnected) => break,
        }
    }
}

fn auto_enabled(settings: &Arc<RwLock<Settings>>) -> bool {
    settings
        .read()
        .map(|settings| settings.auto_upload)
        .unwrap_or(false)
}

fn active_profile(settings: &Arc<RwLock<Settings>>) -> Option<Profile> {
    let settings = settings.read().ok()?;
    if settings.profiles.is_empty() {
        return None;
    }
    Some(settings.active().clone())
}

fn auto_poll(
    clipboard: &mut Clipboard,
    profile: &Profile,
    status: &Arc<Mutex<Status>>,
    last_hash: &mut Option<[u8; 32]>,
) {
    if profile.base_url.is_empty() || profile.api_key.is_empty() {
        return;
    }
    let Ok(image) = clipboard.get_image() else {
        *last_hash = None;
        return;
    };
    let hash = image_hash(&image);
    if *last_hash == Some(hash) {
        return;
    }
    *last_hash = Some(hash);
    match encode_png(&image) {
        Ok(png) => upload_png(clipboard, profile, status, png),
        Err(err) => set_failure(status, err),
    }
}

fn manual_upload(
    clipboard: &mut Clipboard,
    profile: &Profile,
    status: &Arc<Mutex<Status>>,
    last_hash: &mut Option<[u8; 32]>,
) {
    if profile.base_url.is_empty() || profile.api_key.is_empty() {
        set_failure(status, "请先在设置中填写服务地址与 API Key".into());
        return;
    }
    let image = match clipboard.get_image() {
        Ok(image) => image,
        Err(_) => {
            set_failure(status, "剪贴板中没有图片".into());
            return;
        }
    };
    let hash = image_hash(&image);
    *last_hash = Some(hash);
    match encode_png(&image) {
        Ok(png) => upload_png(clipboard, profile, status, png),
        Err(err) => set_failure(status, err),
    }
}

fn validate_image(image: &arboard::ImageData<'_>) -> Result<(), String> {
    if image.width == 0 || image.height == 0 {
        return Err("剪贴板图片尺寸无效".into());
    }
    let expected = image.width.saturating_mul(image.height).saturating_mul(4);
    if image.bytes.len() != expected {
        return Err("剪贴板图片像素数据不完整".into());
    }
    Ok(())
}

fn image_hash(image: &arboard::ImageData<'_>) -> [u8; 32] {
    let mut hasher = Sha256::new();
    hasher.update(image.width.to_le_bytes());
    hasher.update(image.height.to_le_bytes());
    hasher.update(&image.bytes);
    hasher.finalize().into()
}

fn encode_png(image: &arboard::ImageData<'_>) -> Result<Vec<u8>, String> {
    validate_image(image)?;
    let rgba = RgbaImage::from_raw(
        image.width as u32,
        image.height as u32,
        image.bytes.to_vec(),
    )
    .ok_or_else(|| "剪贴板图片解码失败".to_string())?;
    let mut png = Vec::new();
    rgba.write_to(&mut Cursor::new(&mut png), ImageFormat::Png)
        .map_err(|err| format!("图片编码失败: {err}"))?;
    Ok(png)
}

fn clipboard_sequence() -> u32 {
    #[cfg(windows)]
    unsafe {
        windows_sys::Win32::System::DataExchange::GetClipboardSequenceNumber()
    }
    #[cfg(not(windows))]
    {
        0
    }
}

fn upload_png(
    clipboard: &mut Clipboard,
    profile: &Profile,
    status: &Arc<Mutex<Status>>,
    png: Vec<u8>,
) {
    if !begin(status) {
        return;
    }
    let filename = format!("clipboard-{}.png", crate::status::now_millis());
    match uploader::upload_png(profile, png, filename) {
        Ok(url) => {
            if let Err(err) = clipboard.set_text(url.clone()) {
                set_failure(status, format!("上传成功但写入剪贴板失败: {err}"));
                return;
            }
            if let Ok(mut status) = status.lock() {
                status.success(url);
            }
        }
        Err(err) => set_failure(status, err),
    }
}

fn begin(status: &Arc<Mutex<Status>>) -> bool {
    match status.lock() {
        Ok(mut status) if !status.busy => {
            status.begin();
            true
        }
        _ => false,
    }
}

fn set_failure(status: &Arc<Mutex<Status>>, message: String) {
    if let Ok(mut status) = status.lock() {
        status.fail(message);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rejects_incomplete_pixel_buffer() {
        let image = arboard::ImageData {
            width: 2,
            height: 2,
            bytes: std::borrow::Cow::Owned(vec![0; 3]),
        };
        assert!(encode_png(&image).is_err());
    }

    #[test]
    fn encodes_valid_rgba_image() {
        let image = arboard::ImageData {
            width: 1,
            height: 1,
            bytes: std::borrow::Cow::Owned(vec![255, 0, 0, 255]),
        };
        let png = encode_png(&image).expect("encode");
        assert!(png.starts_with(&[0x89, b'P', b'N', b'G']));
        assert_eq!(image_hash(&image).len(), 32);
    }
}
