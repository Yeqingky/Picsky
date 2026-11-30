#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app;
mod autostart;
mod clipboard;
mod config;
mod platform;
mod status;
mod uploader;

fn main() -> iced::Result {
    if !single_instance() {
        return Ok(());
    }
    app::run()
}

#[cfg(windows)]
fn single_instance() -> bool {
    use std::ptr::null_mut;
    use windows_sys::Win32::Foundation::{GetLastError, ERROR_ALREADY_EXISTS};
    use windows_sys::Win32::System::Threading::CreateMutexW;

    let name: Vec<u16> = "PicskyClipboardSingleInstance\0".encode_utf16().collect();
    unsafe {
        let handle = CreateMutexW(null_mut(), 0, name.as_ptr());
        if handle.is_null() {
            return true;
        }
        GetLastError() != ERROR_ALREADY_EXISTS
    }
    // 句柄故意不关闭, 覆盖进程生命周期.
}

#[cfg(not(windows))]
fn single_instance() -> bool {
    true
}
