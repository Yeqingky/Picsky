use std::path::PathBuf;
use std::sync::mpsc::Sender;
use std::sync::{Arc, Mutex, RwLock};
use std::time::Duration;

use chrono::TimeZone;
use iced::widget::{
    button, checkbox, column, container, pick_list, row, scrollable, text, text_input, Space,
};
use iced::window;
use iced::{Element, Font, Length, Subscription, Task, Theme};

use crate::autostart;
use crate::clipboard::{self, Command};
use crate::config::{self, Profile, Settings};
use crate::platform::{Platform, PlatformEvent};
use crate::status::Status;
use crate::uploader::{self, DriverInfo};

const POLL: Duration = Duration::from_millis(250);

pub fn run() -> iced::Result {
    let config_path = config_path();
    let first_run = !config_path.exists();
    let window = window::Settings {
        size: iced::Size::new(560.0, 760.0),
        min_size: Some(iced::Size::new(480.0, 600.0)),
        visible: first_run,
        exit_on_close_request: false,
        ..window::Settings::default()
    };
    let path = config_path.clone();
    iced::application(move || App::new(path.clone()), App::update, App::view)
        .title("Picsky")
        .window(window)
        .default_font(Font::with_name("Microsoft YaHei UI"))
        .subscription(App::subscription)
        .theme(|_: &App| Theme::Light)
        .run()
}

fn config_path() -> PathBuf {
    dirs::config_dir()
        .unwrap_or_default()
        .join("com.yeqing.picsky.clipboard")
        .join("settings.json")
}

struct App {
    settings: Settings,
    shared: Arc<RwLock<Settings>>,
    status: Arc<Mutex<Status>>,
    config_path: PathBuf,
    clipboard: Sender<Command>,
    policy_id: String,
    platform: Option<Platform>,
    platform_started: bool,
    window_id: Option<window::Id>,
    show_pending: bool,
    drivers: Vec<DriverInfo>,
    drivers_loading: bool,
    drivers_error: Option<String>,
    message: Option<(String, bool)>,
    dirty: bool,
}

#[derive(Debug, Clone)]
enum Message {
    Tick,
    WindowId(Option<window::Id>),
    CloseRequested(window::Id),
    ProfileSelected(String),
    ProfileAdd,
    ProfileRemove,
    NameChanged(String),
    BaseUrlChanged(String),
    ApiKeyChanged(String),
    PolicyChanged(String),
    ShortcutChanged(String),
    AutoToggled(bool),
    AutostartToggled(bool),
    Save,
    UploadNow,
    CopyUrl(String),
    FetchDrivers,
    DriversLoaded(Result<Vec<DriverInfo>, String>),
}

impl App {
    fn new(config_path: PathBuf) -> (Self, Task<Message>) {
        let mut settings = config::load(&config_path);
        settings.normalize();
        let policy_id = settings
            .active()
            .policy_id
            .map(|value| value.to_string())
            .unwrap_or_default();
        let shared = Arc::new(RwLock::new(settings.clone()));
        let status = Arc::new(Mutex::new(Status::default()));
        let clipboard = clipboard::spawn(shared.clone(), status.clone());
        let app = Self {
            settings,
            shared,
            status,
            config_path,
            clipboard,
            policy_id,
            platform: None,
            platform_started: false,
            window_id: None,
            show_pending: false,
            drivers: Vec::new(),
            drivers_loading: false,
            drivers_error: None,
            message: None,
            dirty: false,
        };
        (app, window::latest().map(Message::WindowId))
    }

    fn display_name(&self) -> Option<String> {
        self.settings
            .profiles
            .get(self.settings.active_profile)
            .map(|profile| profile.name.clone())
    }

    fn profile_names(&self) -> Vec<String> {
        self.settings
            .profiles
            .iter()
            .map(|profile| profile.name.clone())
            .collect()
    }

    fn active(&self) -> Option<&Profile> {
        self.settings.profiles.get(self.settings.active_profile)
    }

    fn sync_policy_field(&mut self) {
        self.policy_id = self
            .active()
            .and_then(|profile| profile.policy_id)
            .map(|value| value.to_string())
            .unwrap_or_default();
    }

    fn mark_dirty(&mut self) {
        self.dirty = true;
        self.message = None;
    }

    fn set_status_error(&self, message: String) {
        if let Ok(mut status) = self.status.lock() {
            status.last_error = Some(message);
        }
    }

    fn set_shortcut_error(&self, message: Option<String>) {
        if let Ok(mut status) = self.status.lock() {
            status.shortcut_error = message;
        }
    }

    fn persist(&mut self) {
        self.settings.normalize();
        if let Ok(mut shared) = self.shared.write() {
            *shared = self.settings.clone();
        }
        if let Err(err) = config::save(&self.config_path, &self.settings) {
            self.set_status_error(err);
        }
        if let Some(platform) = &self.platform {
            if let Err(err) = platform.rebuild_menu(&self.settings) {
                self.set_status_error(err);
            }
        }
    }

    fn save(&mut self) {
        if let Some(profile) = self.settings.profiles.get_mut(self.settings.active_profile) {
            let raw = self.policy_id.trim();
            if raw.is_empty() {
                profile.policy_id = None;
            } else {
                match raw.parse::<i64>() {
                    Ok(value) if value > 0 => profile.policy_id = Some(value),
                    _ => {
                        self.message = Some(("存储策略 ID 必须为正整数".into(), false));
                        return;
                    }
                }
            }
        }
        self.settings.normalize();
        if let Err(err) = self.settings.validate_profiles() {
            self.message = Some((err, false));
            return;
        }
        if let Err(err) = config::save(&self.config_path, &self.settings) {
            self.message = Some((err, false));
            return;
        }
        if let Ok(mut shared) = self.shared.write() {
            *shared = self.settings.clone();
        }

        if let Err(err) = autostart::apply(self.settings.autostart) {
            self.set_status_error(err);
        }

        let shortcut_error = match &mut self.platform {
            Some(platform) => platform.apply_shortcut(&self.settings.shortcut).err(),
            None => Some("全局快捷键尚未初始化".into()),
        };
        self.set_shortcut_error(shortcut_error.clone());
        if let Some(platform) = &self.platform {
            if let Err(err) = platform.rebuild_menu(&self.settings) {
                self.set_status_error(err);
            }
        }
        self.dirty = false;
        self.message = Some((
            if shortcut_error.is_some() {
                "配置已保存, 但快捷键不可用".into()
            } else {
                "配置已保存".into()
            },
            shortcut_error.is_none(),
        ));
    }

    fn show_window(&mut self) -> Task<Message> {
        if let Some(id) = self.window_id {
            Task::batch([
                window::set_mode(id, window::Mode::Windowed),
                window::gain_focus(id),
            ])
        } else {
            self.show_pending = true;
            Task::none()
        }
    }

    fn ensure_platform(&mut self) {
        if self.platform_started {
            return;
        }
        self.platform_started = true;
        let mut platform = Platform::new();
        match platform.initialize(&self.settings) {
            Ok(events) => {
                self.platform = Some(platform);
                for event in events {
                    let _ = self.apply_platform_event(event);
                }
            }
            Err(err) => {
                self.platform = Some(platform);
                self.set_status_error(err);
            }
        }
    }

    fn apply_platform_event(&mut self, event: PlatformEvent) -> Task<Message> {
        match event {
            PlatformEvent::Show => self.show_window(),
            PlatformEvent::Upload => {
                let _ = self.clipboard.send(Command::UploadNow);
                Task::none()
            }
            PlatformEvent::ToggleAuto => {
                self.settings.auto_upload = !self.settings.auto_upload;
                self.persist();
                let _ = self.clipboard.send(Command::Recheck);
                Task::none()
            }
            PlatformEvent::SwitchProfile(index) => {
                if index < self.settings.profiles.len() {
                    self.settings.active_profile = index;
                    self.sync_policy_field();
                    self.persist();
                }
                Task::none()
            }
            PlatformEvent::Quit => {
                if let Some(platform) = &self.platform {
                    platform.quit();
                }
                Task::none()
            }
            PlatformEvent::Error(err) => {
                self.set_status_error(err);
                Task::none()
            }
            PlatformEvent::Shortcut(err) => {
                self.set_shortcut_error(Some(err));
                Task::none()
            }
        }
    }

    fn poll_platform(&mut self) -> Task<Message> {
        self.ensure_platform();
        let Some(platform) = &self.platform else {
            return Task::none();
        };
        let events = platform.drain_events();
        let pressed = platform.drain_hotkeys();
        let mut task = Task::none();
        for event in events {
            task = Task::batch([task, self.apply_platform_event(event)]);
        }
        if pressed {
            let _ = self.clipboard.send(Command::UploadNow);
        }
        task
    }

    fn update(&mut self, message: Message) -> Task<Message> {
        match message {
            Message::Tick => self.poll_platform(),
            Message::WindowId(id) => {
                self.window_id = id;
                if self.show_pending {
                    self.show_pending = false;
                    return self.show_window();
                }
                Task::none()
            }
            Message::CloseRequested(id) => {
                self.window_id = Some(id);
                window::set_mode(id, window::Mode::Hidden)
            }
            Message::ProfileSelected(name) => {
                if let Some(index) = self.settings.profiles.iter().position(|p| p.name == name) {
                    self.settings.active_profile = index;
                    self.sync_policy_field();
                    self.mark_dirty();
                }
                Task::none()
            }
            Message::ProfileAdd => {
                let index = self.settings.profiles.len() + 1;
                self.settings.profiles.push(Profile {
                    name: format!("配置 {index}"),
                    ..Profile::default()
                });
                self.settings.active_profile = self.settings.profiles.len() - 1;
                self.sync_policy_field();
                self.mark_dirty();
                Task::none()
            }
            Message::ProfileRemove => {
                if self.settings.profiles.len() > 1 {
                    let index = self.settings.active_profile;
                    self.settings.profiles.remove(index);
                    self.settings.active_profile = index.min(self.settings.profiles.len() - 1);
                    self.sync_policy_field();
                    self.mark_dirty();
                }
                Task::none()
            }
            Message::NameChanged(value) => {
                if let Some(profile) = self.settings.profiles.get_mut(self.settings.active_profile)
                {
                    profile.name = value;
                }
                self.mark_dirty();
                Task::none()
            }
            Message::BaseUrlChanged(value) => {
                if let Some(profile) = self.settings.profiles.get_mut(self.settings.active_profile)
                {
                    profile.base_url = value;
                }
                self.mark_dirty();
                Task::none()
            }
            Message::ApiKeyChanged(value) => {
                if let Some(profile) = self.settings.profiles.get_mut(self.settings.active_profile)
                {
                    profile.api_key = value;
                }
                self.mark_dirty();
                Task::none()
            }
            Message::PolicyChanged(value) => {
                self.policy_id = value;
                self.mark_dirty();
                Task::none()
            }
            Message::ShortcutChanged(value) => {
                self.settings.shortcut = value;
                self.mark_dirty();
                Task::none()
            }
            Message::AutoToggled(value) => {
                self.settings.auto_upload = value;
                self.mark_dirty();
                Task::none()
            }
            Message::AutostartToggled(value) => {
                self.settings.autostart = value;
                self.mark_dirty();
                Task::none()
            }
            Message::Save => {
                self.save();
                Task::none()
            }
            Message::UploadNow => {
                let _ = self.clipboard.send(Command::UploadNow);
                self.message = Some(("已请求上传剪贴板".into(), true));
                Task::none()
            }
            Message::CopyUrl(url) => {
                self.clipboard.send(Command::Copy(url)).ok();
                Task::none()
            }
            Message::FetchDrivers => {
                let Some(profile) = self.active().cloned() else {
                    return Task::none();
                };
                self.drivers_loading = true;
                self.drivers_error = None;
                Task::perform(
                    async move { uploader::fetch_drivers(&profile) },
                    Message::DriversLoaded,
                )
            }
            Message::DriversLoaded(result) => {
                self.drivers_loading = false;
                match result {
                    Ok(drivers) => self.drivers = drivers,
                    Err(err) => self.drivers_error = Some(err),
                }
                Task::none()
            }
        }
    }

    fn subscription(&self) -> Subscription<Message> {
        Subscription::batch([
            iced::time::every(POLL).map(|_| Message::Tick),
            window::close_requests().map(Message::CloseRequested),
        ])
    }

    fn view(&self) -> Element<'_, Message> {
        let mut content = column![
            text("Picsky").size(26),
            text("剪贴板图片上传器").size(13),
            Space::new().height(8),
            row![
                text("上传配置").size(16),
                Space::new().width(Length::Fill),
                pick_list(
                    self.profile_names(),
                    self.display_name(),
                    Message::ProfileSelected
                )
                .width(180),
                button("新建").on_press(Message::ProfileAdd),
                button("删除").on_press(Message::ProfileRemove),
            ]
            .spacing(8)
            .align_y(iced::Alignment::Center),
        ]
        .spacing(8);

        if let Some(profile) = self.active() {
            content = content
                .push(field(
                    "配置名称",
                    text_input("例如：主站", &profile.name).on_input(Message::NameChanged),
                ))
                .push(field(
                    "服务地址",
                    text_input("https://picsky.example.com", &profile.base_url)
                        .on_input(Message::BaseUrlChanged),
                ))
                .push(field(
                    "API Key",
                    text_input("pk_...", &profile.api_key)
                        .secure(true)
                        .on_input(Message::ApiKeyChanged),
                ))
                .push(field(
                    "存储策略 ID（可选）",
                    text_input("留空使用默认策略", &self.policy_id)
                        .on_input(Message::PolicyChanged),
                ));
        }

        content = content
            .push(Space::new().height(8))
            .push(text("行为").size(16))
            .push(
                checkbox(self.settings.auto_upload)
                    .label("自动监听剪贴板并上传")
                    .on_toggle(Message::AutoToggled),
            )
            .push(field(
                "上传快捷键",
                text_input("F8 / Ctrl+Alt+V", &self.settings.shortcut)
                    .on_input(Message::ShortcutChanged),
            ))
            .push(
                checkbox(self.settings.autostart)
                    .label("登录 Windows 后自动启动")
                    .on_toggle(Message::AutostartToggled),
            )
            .push(
                row![
                    button("保存配置").on_press(Message::Save),
                    button("立即上传剪贴板").on_press(Message::UploadNow),
                ]
                .spacing(8),
            )
            .push(Space::new().height(8))
            .push(text("状态").size(16));

        if let Ok(status) = self.status.lock() {
            content = content
                .push(text(format!(
                    "监听: {}    忙碌: {}",
                    if self.settings.auto_upload {
                        "已开启"
                    } else {
                        "未开启"
                    },
                    if status.busy { "是" } else { "否" }
                )))
                .push(text(format!(
                    "最近上传: {}",
                    status
                        .last_upload_at
                        .map(format_time)
                        .unwrap_or_else(|| "-".into())
                )));
            if let Some(url) = &status.last_url {
                content = content.push(
                    row![
                        text(url.clone()).size(12),
                        button("复制直链").on_press(Message::CopyUrl(url.clone())),
                    ]
                    .spacing(8),
                );
            }
            if let Some(err) = &status.last_error {
                content = content.push(text(format!("错误: {err}")).size(12));
            }
            if let Some(err) = &status.shortcut_error {
                content = content.push(text(format!("快捷键: {err}")).size(12));
            }
        }

        content = content.push(Space::new().height(8)).push(
            row![
                text("可用存储驱动").size(16),
                Space::new().width(Length::Fill),
                button(if self.drivers_loading {
                    "读取中..."
                } else {
                    "读取"
                })
                .on_press_maybe((!self.drivers_loading).then_some(Message::FetchDrivers)),
            ]
            .spacing(8)
            .align_y(iced::Alignment::Center),
        );
        if let Some(err) = &self.drivers_error {
            content = content.push(text(format!("读取失败: {err}")).size(12));
        } else if self.drivers.is_empty() {
            content = content.push(text("读取当前配置的驱动清单").size(12));
        } else {
            for driver in &self.drivers {
                content =
                    content.push(text(format!("{} ({})", driver.label, driver.kind)).size(12));
            }
        }
        if let Some((message, success)) = &self.message {
            content = content.push(text(message.clone()).size(13));
            let _ = success;
        }

        container(scrollable(content.padding(20).spacing(10)))
            .width(Length::Fill)
            .height(Length::Fill)
            .padding(10)
            .into()
    }
}

fn field<'a>(label: &'a str, input: impl Into<Element<'a, Message>>) -> Element<'a, Message> {
    column![text(label).size(12), input.into()]
        .spacing(3)
        .into()
}

fn format_time(millis: u64) -> String {
    chrono::Local
        .timestamp_millis_opt(millis as i64)
        .single()
        .map(|moment| moment.format("%Y-%m-%d %H:%M:%S").to_string())
        .unwrap_or_else(|| "-".into())
}
