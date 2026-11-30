fn main() {
    let target_os = std::env::var("CARGO_CFG_TARGET_OS").unwrap_or_default();
    if target_os != "windows" {
        eprintln!(
            "Picsky Clipboard 仅支持 Windows。\n\
             WSL/Linux 只能执行 cargo check --target x86_64-pc-windows-gnu；\n\
             cargo tauri build 必须在 Windows 上运行，或使用 GitHub Actions 的 desktop-build 工作流。"
        );
        std::process::exit(1);
    }
    tauri_build::build();
}
