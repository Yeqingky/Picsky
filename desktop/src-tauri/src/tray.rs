use tauri::{
    menu::{CheckMenuItem, Menu, MenuItem, Submenu},
    tray::{MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent},
    AppHandle, Manager,
};

use crate::clipboard::Command;
use crate::config::{self, Settings};
use crate::AppState;

pub struct TrayState {
    pub icon: TrayIcon<tauri::Wry>,
}

pub fn build(app: &AppHandle) -> Result<TrayState, String> {
    let settings = app
        .state::<AppState>()
        .settings
        .read()
        .map(|settings| settings.clone())
        .map_err(|_| "读取配置失败".to_string())?;
    let menu = build_menu(app, &settings)?;
    let icon = app
        .default_window_icon()
        .cloned()
        .ok_or_else(|| "缺少应用图标".to_string())?;
    let tray = TrayIconBuilder::with_id("main")
        .icon(icon)
        .tooltip("Picsky Clipboard")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| handle_menu(app, event.id.as_ref()))
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show_main_window(tray.app_handle());
            }
        })
        .build(app)
        .map_err(|err| format!("创建托盘失败: {err}"))?;
    Ok(TrayState { icon: tray })
}

pub fn show_main_window(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

pub fn refresh_menu(app: &AppHandle) -> Result<(), String> {
    let settings = app
        .state::<AppState>()
        .settings
        .read()
        .map(|settings| settings.clone())
        .map_err(|_| "读取配置失败".to_string())?;
    let menu = build_menu(app, &settings)?;
    let tray = app.state::<TrayState>().icon.clone();
    tray.set_menu(Some(menu))
        .map_err(|err| format!("更新托盘菜单失败: {err}"))
}

fn build_menu(app: &AppHandle, settings: &Settings) -> Result<Menu<tauri::Wry>, String> {
    let show = MenuItem::with_id(app, "show", "打开窗口", true, None::<&str>)
        .map_err(|err| format!("创建菜单失败: {err}"))?;
    let auto = CheckMenuItem::with_id(
        app,
        "auto",
        "自动上传",
        true,
        settings.auto_upload,
        None::<&str>,
    )
    .map_err(|err| format!("创建菜单失败: {err}"))?;
    let upload = MenuItem::with_id(app, "upload", "立即上传剪贴板", true, None::<&str>)
        .map_err(|err| format!("创建菜单失败: {err}"))?;
    let settings_item = MenuItem::with_id(app, "settings", "配置", true, None::<&str>)
        .map_err(|err| format!("创建菜单失败: {err}"))?;
    let quit = MenuItem::with_id(app, "quit", "退出", true, None::<&str>)
        .map_err(|err| format!("创建菜单失败: {err}"))?;

    let profiles = Submenu::with_id(app, "profiles", "切换配置", true)
        .map_err(|err| format!("创建菜单失败: {err}"))?;
    for (index, profile) in settings.profiles.iter().enumerate() {
        let item = CheckMenuItem::with_id(
            app,
            format!("profile:{index}"),
            profile.name.as_str(),
            true,
            index == settings.active_profile,
            None::<&str>,
        )
        .map_err(|err| format!("创建菜单失败: {err}"))?;
        profiles
            .append(&item)
            .map_err(|err| format!("创建菜单失败: {err}"))?;
    }

    Menu::with_items(
        app,
        &[&show, &auto, &profiles, &upload, &settings_item, &quit],
    )
    .map_err(|err| format!("创建菜单失败: {err}"))
}

fn handle_menu(app: &AppHandle, id: &str) {
    match id {
        "show" | "settings" => show_main_window(app),
        "upload" => {
            let state = app.state::<AppState>();
            if state.sender.send(Command::UploadNow).is_err() {
                set_error(app, "上传线程不可用".into());
            }
        }
        "auto" => toggle_auto(app),
        "quit" => app.exit(0),
        id if id.starts_with("profile:") => {
            let Ok(index) = id["profile:".len()..].parse::<usize>() else {
                return;
            };
            update_settings(app, |settings| {
                if index < settings.profiles.len() {
                    settings.active_profile = index;
                }
            });
        }
        _ => {}
    }
}

fn toggle_auto(app: &AppHandle) {
    update_settings(app, |settings| {
        settings.auto_upload = !settings.auto_upload;
    });
    let state = app.state::<AppState>();
    let _ = state.sender.send(Command::Recheck);
}

fn update_settings(app: &AppHandle, update: impl FnOnce(&mut Settings)) {
    let state = app.state::<AppState>();
    let settings = {
        let Ok(mut settings) = state.settings.write() else {
            set_error(app, "更新配置失败".into());
            return;
        };
        update(&mut settings);
        settings.normalize();
        settings.clone()
    };
    if let Err(err) = config::save(&state.config_path, &settings) {
        set_error(app, err);
        return;
    }
    if let Err(err) = refresh_menu(app) {
        set_error(app, err);
    }
}

fn set_error(app: &AppHandle, message: String) {
    if let Ok(mut status) = app.state::<AppState>().status.lock() {
        status.fail(message);
    }
}

pub fn save_autostart(app: &AppHandle, enabled: bool) {
    use tauri_plugin_autostart::ManagerExt;
    let manager = app.autolaunch();
    let result = if enabled {
        manager.enable()
    } else {
        manager.disable()
    };
    if let Err(err) = result {
        if let Ok(mut status) = app.state::<AppState>().status.lock() {
            status.fail(format!("更新开机自启失败: {err}"));
        }
    }
}
