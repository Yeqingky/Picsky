use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use global_hotkey::{hotkey::HotKey, GlobalHotKeyEvent, GlobalHotKeyManager, HotKeyState};
use tray_icon::{
    menu::{CheckMenuItem, Menu, MenuEvent, MenuItem, Submenu},
    Icon, TrayIcon, TrayIconBuilder, TrayIconEvent,
};

use crate::config::Settings;

pub struct Platform {
    tray: Option<TrayIcon>,
    hotkey: Option<GlobalHotKeyManager>,
    current: Option<HotKey>,
    events: Arc<Mutex<Vec<PlatformEvent>>>,
    initialized: AtomicBool,
}

#[derive(Debug, Clone)]
pub enum PlatformEvent {
    Show,
    Upload,
    ToggleAuto,
    SwitchProfile(usize),
    Quit,
    Error(String),
    Shortcut(String),
}

impl Platform {
    pub fn new() -> Self {
        Self {
            tray: None,
            hotkey: None,
            current: None,
            events: Arc::new(Mutex::new(Vec::new())),
            initialized: AtomicBool::new(false),
        }
    }

    pub fn initialize(&mut self, settings: &Settings) -> Result<Vec<PlatformEvent>, String> {
        if self.initialized.swap(true, Ordering::SeqCst) {
            return Ok(Vec::new());
        }
        let mut events = Vec::new();
        let manager = match GlobalHotKeyManager::new() {
            Ok(manager) => Some(manager),
            Err(err) => {
                events.push(PlatformEvent::Error(format!("创建全局快捷键失败: {err}")));
                None
            }
        };
        self.current = match settings.shortcut.parse::<HotKey>() {
            Ok(hotkey) => match &manager {
                Some(manager) => match manager.register(hotkey) {
                    Ok(()) => Some(hotkey),
                    Err(err) => {
                        events.push(PlatformEvent::Shortcut(format!(
                            "快捷键 {} 注册失败, 可能已被其他程序占用: {err}",
                            settings.shortcut
                        )));
                        None
                    }
                },
                None => None,
            },
            Err(err) => {
                events.push(PlatformEvent::Shortcut(format!("快捷键格式非法: {err}")));
                None
            }
        };
        self.hotkey = manager;

        let icon = image::load_from_memory(include_bytes!("../icons/32x32.png"))
            .map_err(|err| format!("加载托盘图标失败: {err}"))?
            .to_rgba8();
        let (width, height) = icon.dimensions();
        let icon = Icon::from_rgba(icon.into_raw(), width, height)
            .map_err(|err| format!("托盘图标格式无效: {err}"))?;
        let menu = build_menu(settings)?;
        let tray = TrayIconBuilder::new()
            .with_icon(icon)
            .with_tooltip("Picsky")
            .with_menu(Box::new(menu))
            .with_menu_on_left_click(false)
            .build()
            .map_err(|err| format!("创建托盘图标失败: {err}"))?;
        let events_handle = self.events.clone();
        TrayIconEvent::set_event_handler(Some(move |event: TrayIconEvent| {
            if let TrayIconEvent::Click {
                button: tray_icon::MouseButton::Left,
                button_state: tray_icon::MouseButtonState::Up,
                ..
            } = event
            {
                push(&events_handle, PlatformEvent::Show);
            }
        }));
        let events_for_menu = self.events.clone();
        MenuEvent::set_event_handler(Some(move |event: MenuEvent| {
            let id = event.id.as_ref().to_string();
            if let Some(index) = id.strip_prefix("profile:") {
                if let Ok(index) = index.parse::<usize>() {
                    push(&events_for_menu, PlatformEvent::SwitchProfile(index));
                }
            } else {
                match id.as_str() {
                    "show" | "settings" => push(&events_for_menu, PlatformEvent::Show),
                    "auto" => push(&events_for_menu, PlatformEvent::ToggleAuto),
                    "upload" => push(&events_for_menu, PlatformEvent::Upload),
                    "quit" => push(&events_for_menu, PlatformEvent::Quit),
                    _ => {}
                }
            }
        }));
        self.tray = Some(tray);
        Ok(events)
    }

    pub fn rebuild_menu(&self, settings: &Settings) -> Result<(), String> {
        let Some(tray) = &self.tray else {
            return Ok(());
        };
        let menu = build_menu(settings)?;
        tray.set_menu(Some(Box::new(menu)));
        Ok(())
    }

    pub fn apply_shortcut(&mut self, shortcut: &str) -> Result<(), String> {
        let next: HotKey = shortcut
            .parse()
            .map_err(|err| format!("快捷键格式非法: {err}"))?;
        let Some(manager) = &self.hotkey else {
            return Err("全局快捷键不可用".into());
        };
        if let Some(old) = self.current {
            manager
                .unregister(old)
                .map_err(|err| format!("注销旧快捷键失败: {err}"))?;
        }
        if let Err(err) = manager.register(next) {
            if let Some(old) = self.current {
                let _ = manager.register(old);
            }
            return Err(format!(
                "快捷键 {shortcut} 注册失败, 可能已被其他程序占用: {err}"
            ));
        }
        self.current = Some(next);
        Ok(())
    }

    pub fn drain_events(&self) -> Vec<PlatformEvent> {
        let mut guard = self.events.lock().unwrap_or_else(|err| err.into_inner());
        std::mem::take(&mut *guard)
    }

    pub fn drain_hotkeys(&self) -> bool {
        let mut pressed = false;
        while let Ok(event) = GlobalHotKeyEvent::receiver().try_recv() {
            if event.state == HotKeyState::Pressed {
                pressed = true;
            }
        }
        pressed
    }

    pub fn quit(&self) {
        std::process::exit(0);
    }
}

fn push(events: &Arc<Mutex<Vec<PlatformEvent>>>, event: PlatformEvent) {
    if let Ok(mut events) = events.lock() {
        events.push(event);
    }
}

fn build_menu(settings: &Settings) -> Result<Menu, String> {
    let menu = Menu::new();
    let show = MenuItem::with_id("show", "打开窗口", true, None);
    let auto = CheckMenuItem::with_id("auto", "自动上传", true, settings.auto_upload, None);
    let upload = MenuItem::with_id("upload", "立即上传剪贴板", true, None);
    let settings_item = MenuItem::with_id("settings", "配置", true, None);
    let quit = MenuItem::with_id("quit", "退出", true, None);

    let profiles = Submenu::with_id("profiles", "切换配置", true);
    for (index, profile) in settings.profiles.iter().enumerate() {
        let item = CheckMenuItem::with_id(
            format!("profile:{index}"),
            profile.name.clone(),
            true,
            index == settings.active_profile,
            None,
        );
        profiles
            .append(&item)
            .map_err(|err| format!("创建托盘菜单失败: {err}"))?;
    }

    menu.append_items(&[&show, &auto, &profiles, &upload, &settings_item, &quit])
        .map_err(|err| format!("创建托盘菜单失败: {err}"))?;
    Ok(menu)
}
