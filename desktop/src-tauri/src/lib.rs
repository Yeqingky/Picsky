mod clipboard;
mod config;
mod status;
mod tray;
mod uploader;

use std::path::PathBuf;
use std::sync::mpsc::Sender;
use std::sync::{Arc, Mutex, RwLock};

use serde::Serialize;
use tauri::{AppHandle, Manager, State};
use tauri_plugin_global_shortcut::{GlobalShortcutExt, Shortcut, ShortcutState};

use clipboard::Command;
use config::Settings;
use status::Status;
use uploader::DriverInfo;

pub struct AppState {
    pub settings: Arc<RwLock<Settings>>,
    pub status: Arc<Mutex<Status>>,
    pub config_path: PathBuf,
    pub sender: Sender<Command>,
}

#[derive(Clone, Serialize)]
struct Snapshot {
    settings: Settings,
    status: Status,
}

fn snapshot(state: &AppState) -> Snapshot {
    let settings = state
        .settings
        .read()
        .map(|settings| settings.clone())
        .unwrap_or_default();
    let status = state
        .status
        .lock()
        .map(|status| status.clone())
        .unwrap_or_default();
    Snapshot { settings, status }
}

#[tauri::command]
fn get_state(state: State<'_, AppState>) -> Snapshot {
    snapshot(&state)
}

#[tauri::command]
fn save_settings(
    app: AppHandle,
    state: State<'_, AppState>,
    mut settings: Settings,
) -> Result<Snapshot, String> {
    settings.normalize();
    settings.validate_profiles()?;

    let new_shortcut = settings
        .shortcut
        .parse::<Shortcut>()
        .map_err(|err| format!("快捷键格式非法: {err}"))?;
    let old_shortcut = state
        .settings
        .read()
        .map(|current| current.shortcut.clone())
        .unwrap_or_else(|_| "F8".into());

    let mut shortcut_error = None;
    if !app.global_shortcut().is_registered(new_shortcut) {
        match app.global_shortcut().register(new_shortcut) {
            Ok(()) => {
                if let Ok(old) = old_shortcut.parse::<Shortcut>() {
                    if old != new_shortcut && app.global_shortcut().is_registered(old) {
                        if let Err(err) = app.global_shortcut().unregister(old) {
                            shortcut_error = Some(format!("旧快捷键注销失败: {err}"));
                        }
                    }
                }
            }
            Err(err) => {
                shortcut_error = Some(format!(
                    "快捷键 {} 注册失败, 可能已被其他程序占用; 请换一个快捷键: {err}",
                    settings.shortcut
                ));
            }
        }
    }

    config::save(&state.config_path, &settings)?;
    if let Ok(mut current) = state.settings.write() {
        *current = settings.clone();
    }
    if let Ok(mut status) = state.status.lock() {
        status.shortcut_error = shortcut_error;
    }
    tray::save_autostart(&app, settings.autostart);
    tray::refresh_menu(&app)?;
    let _ = state.sender.send(Command::Recheck);
    Ok(snapshot(&state))
}

#[tauri::command]
fn upload_now(state: State<'_, AppState>) -> Result<(), String> {
    state
        .sender
        .send(Command::UploadNow)
        .map_err(|_| "上传线程不可用".to_string())
}

#[tauri::command]
async fn list_drivers(state: State<'_, AppState>) -> Result<Vec<DriverInfo>, String> {
    let profile = state
        .settings
        .read()
        .map(|settings| settings.active().clone())
        .map_err(|_| "读取配置失败".to_string())?;
    tauri::async_runtime::spawn_blocking(move || uploader::fetch_drivers(&profile))
        .await
        .map_err(|err| format!("读取驱动失败: {err}"))?
}

fn register_initial_shortcut(app: &AppHandle, shortcut: &str) -> Result<(), String> {
    let shortcut = shortcut
        .parse::<Shortcut>()
        .map_err(|err| format!("快捷键格式非法: {err}"))?;
    app.global_shortcut()
        .register(shortcut)
        .map_err(|err| format!("注册快捷键失败: {err}"))
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            tray::show_main_window(app);
        }))
        .setup(|app| {
            let config_path = app.path().app_config_dir()?.join("settings.json");
            let first_run = !config_path.exists();
            let settings = config::load(&config_path);
            let settings = Arc::new(RwLock::new(settings));
            let status = Arc::new(Mutex::new(Status::default()));
            let sender = clipboard::spawn(settings.clone(), status.clone());

            app.manage(AppState {
                settings,
                status,
                config_path,
                sender,
            });

            app.handle().plugin(tauri_plugin_autostart::init(
                tauri_plugin_autostart::MacosLauncher::LaunchAgent,
                None,
            ))?;

            app.handle().plugin(
                tauri_plugin_global_shortcut::Builder::new()
                    .with_handler(|app, _shortcut, event| {
                        if event.state() == ShortcutState::Pressed {
                            if let Some(state) = app.try_state::<AppState>() {
                                let _ = state.sender.send(Command::UploadNow);
                            }
                        }
                    })
                    .build(),
            )?;

            let (shortcut, autostart) = {
                let current = app.state::<AppState>();
                let settings = current.settings.read().ok();
                (
                    settings
                        .as_ref()
                        .map(|settings| settings.shortcut.clone())
                        .unwrap_or_else(|| "F8".into()),
                    settings.map(|settings| settings.autostart).unwrap_or(false),
                )
            };

            if let Err(err) = register_initial_shortcut(app.handle(), &shortcut) {
                if let Ok(mut status) = app.state::<AppState>().status.lock() {
                    status.shortcut_error = Some(err);
                }
            }
            tray::save_autostart(app.handle(), autostart);

            app.manage(tray::build(app.handle())?);
            if first_run {
                tray::show_main_window(app.handle());
            }

            Ok(())
        })
        .on_window_event(|window, event| {
            if window.label() != "main" {
                return;
            }
            if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                api.prevent_close();
                let _ = window.hide();
            }
        })
        .invoke_handler(tauri::generate_handler![
            get_state,
            save_settings,
            upload_now,
            list_drivers
        ])
        .run(tauri::generate_context!())
        .expect("error while running Picsky Clipboard");
}
