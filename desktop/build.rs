fn main() {
    let target_os = std::env::var("CARGO_CFG_TARGET_OS").unwrap_or_default();
    if target_os != "windows" {
        eprintln!(
            "Picsky 客户端仅支持 Windows。\n\
             WSL/Linux 只能执行 cargo check --target x86_64-pc-windows-gnu；\n\
             安装包必须在 Windows 上构建，或使用 GitHub Actions 的 desktop-build 工作流。"
        );
        std::process::exit(1);
    }
    let _ = embed_resource::compile("resources.rc", embed_resource::NONE);
}
