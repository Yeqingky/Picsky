use std::env;

use auto_launch::AutoLaunchBuilder;

pub fn apply(enabled: bool) -> Result<(), String> {
    let exe = env::current_exe().map_err(|err| format!("读取程序路径失败: {err}"))?;
    let exe = exe.to_string_lossy();
    let auto = AutoLaunchBuilder::new()
        .set_app_name("Picsky")
        .set_app_path(exe.as_ref())
        .build()
        .map_err(|err| format!("初始化开机自启失败: {err}"))?;
    if enabled {
        auto.enable()
            .map_err(|err| format!("启用开机自启失败: {err}"))?;
    } else {
        auto.disable()
            .map_err(|err| format!("关闭开机自启失败: {err}"))?;
    }
    Ok(())
}
