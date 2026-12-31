#![windows_subsystem = "windows"]

use std::env;
use std::fs::{self, OpenOptions};
use std::io::{self, Read, Write};
use std::net::{SocketAddr, TcpStream};
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::thread;
use std::time::{Duration, Instant};

use tao::event_loop::{ControlFlow, EventLoopBuilder};
use tao::window::WindowBuilder;
use wry::{WebContext, WebViewBuilder};

#[cfg(target_os = "windows")]
mod lyrics_windows;
#[cfg(target_os = "windows")]
mod taskbar_windows;
#[cfg(target_os = "windows")]
mod tray_windows;

#[cfg(target_os = "macos")]
mod native_macos;

#[cfg(target_os = "windows")]
use std::os::windows::process::CommandExt;

#[derive(Debug)]
enum DesktopEvent {
    #[cfg(target_os = "windows")]
    Taskbar(taskbar_windows::TaskbarAction),
    #[cfg(target_os = "windows")]
    Tray(tray_windows::TrayAction),
    #[cfg(target_os = "windows")]
    Lyrics(lyrics_windows::Event),
    #[cfg(target_os = "macos")]
    PickDownloadFolder(u64),
}

mod window_config {
    pub const TITLE: &str = "music-dl-desktop-rust";
    pub const WIDTH: f64 = 1280.0;
    pub const HEIGHT: f64 = 800.0;
}

mod server_config {
    pub const PORT: &str = "37777";
    pub const HOST: &str = "127.0.0.1";
    pub const URL_PATH: &str = "/music/";
    pub const HEALTH_PATH: &str = "/music/healthz";
    pub const STARTUP_TIMEOUT_MS: u64 = 15_000;
    pub const STARTUP_POLL_MS: u64 = 250;
    pub const CONNECT_TIMEOUT_MS: u64 = 500;

    #[cfg(target_os = "windows")]
    pub const BINARY_NAME: &str = "music-dl.exe";
    #[cfg(not(target_os = "windows"))]
    pub const BINARY_NAME: &str = "music-dl";
}

mod system_config {
    #[cfg(target_os = "windows")]
    pub const CREATE_NO_WINDOW_FLAG: u32 = 0x08000000;
}

#[cfg(target_os = "windows")]
static MUSIC_DL_BINARY: &[u8] = include_bytes!("../../music-dl.exe");
#[cfg(not(target_os = "windows"))]
static MUSIC_DL_BINARY: &[u8] = include_bytes!("../../music-dl");

enum StartupContent {
    ServerUrl(String),
    ErrorHtml(String),
}

struct BackendProcess {
    child: Child,
    stopped: bool,
}

impl BackendProcess {
    fn stop(&mut self) {
        if self.stopped {
            return;
        }
        self.stopped = true;
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

impl Drop for BackendProcess {
    fn drop(&mut self) {
        self.stop();
    }
}

#[cfg(target_os = "linux")]
fn use_software_rendering(preference: Option<&str>, wayland_session: bool) -> bool {
    match preference {
        Some("0") => true,
        Some("1") => false,
        _ => wayland_session,
    }
}

fn main() -> wry::Result<()> {
    let app_data_dir = prepare_app_data_dir().expect("Failed to prepare app data directory");

    let webview_data_dir = app_data_dir.join("webview");
    fs::create_dir_all(&webview_data_dir).expect("Failed to create webview data directory");

    let log_path = app_data_dir.join("logs").join("desktop-backend.log");
    #[cfg(target_os = "windows")]
    let taskbar_log_path = app_data_dir.join("logs").join("desktop-shell.log");
    let log_file = open_log_file(&log_path).ok();

    let backend_binary_path = extract_backend_binary(&app_data_dir);
    let server_url = format!(
        "http://{}:{}{}",
        server_config::HOST,
        server_config::PORT,
        server_config::URL_PATH
    );
    let server_prefix = server_url.clone();

    let mut child = start_backend(&backend_binary_path, &app_data_dir, log_file.as_ref());
    let startup_content = match child.as_mut() {
        Some(process) => match wait_for_server(process) {
            Ok(()) => StartupContent::ServerUrl(server_url.clone()),
            Err(message) => StartupContent::ErrorHtml(build_startup_error_page(
                &message,
                &server_url,
                &app_data_dir,
                Some(&log_path),
                read_log_tail(&log_path, 80),
            )),
        },
        None => StartupContent::ErrorHtml(build_startup_error_page(
            "Failed to spawn the embedded Go backend.",
            &server_url,
            &app_data_dir,
            Some(&log_path),
            read_log_tail(&log_path, 80),
        )),
    };

    const ICON_DATA: &[u8] = include_bytes!("../icon.png");
    let icon = match image::load_from_memory(ICON_DATA) {
        Ok(img) => {
            let icon_rgba = img.to_rgba8();
            let (width, height) = icon_rgba.dimensions();
            Some(tao::window::Icon::from_rgba(icon_rgba.into_raw(), width, height).unwrap())
        }
        Err(_) => None,
    };

    let event_loop = EventLoopBuilder::<DesktopEvent>::with_user_event().build();
    let window = WindowBuilder::new()
        .with_title(window_config::TITLE)
        .with_inner_size(tao::dpi::LogicalSize::new(
            window_config::WIDTH,
            window_config::HEIGHT,
        ))
        .with_window_icon(icon)
        .build(&event_loop)
        .unwrap();

    let mut web_context = WebContext::new(Some(webview_data_dir.clone()));
    // Wry's raw window handle path only supports Xlib on Linux. Embed in
    // Tao's GTK container so GTK manages sizing and drawing on both backends.
    #[cfg(target_os = "linux")]
    let builder = {
        use tao::platform::unix::WindowExtUnix;
        use wry::WebViewBuilderExtUnix;
        let container = window
            .default_vbox()
            .ok_or(wry::Error::UnsupportedWindowHandle)?;
        WebViewBuilder::new_gtk(container)
    };
    #[cfg(not(target_os = "linux"))]
    let builder = WebViewBuilder::new(&window);
    let builder = builder
        .with_web_context(&mut web_context)
        .with_new_window_req_handler(move |url| {
            if let Err(err) = open::that(&url) {
                eprintln!("Failed to open external link: {} ({})", url, err);
            }
            false
        })
        .with_navigation_handler(move |nav| {
            let url = nav.as_str();
            if url == "about:blank" || url.starts_with("data:") {
                return true;
            }

            if !url.starts_with(&server_prefix) {
                if let Err(err) = open::that(url) {
                    eprintln!("Failed to open external navigation: {} ({})", url, err);
                }
                return false;
            }

            true
        });

    #[cfg(not(target_os = "linux"))]
    let builder = match startup_content {
        StartupContent::ServerUrl(url) => builder.with_url(&url),
        StartupContent::ErrorHtml(html) => builder.with_html(html),
    };

    #[cfg(target_os = "windows")]
    let lyrics_proxy = event_loop.create_proxy();
    #[cfg(target_os = "windows")]
    let builder = builder
        .with_initialization_script(include_str!("lyrics_bridge.js"))
        .with_initialization_script(taskbar_windows::INITIALIZATION_SCRIPT)
        .with_initialization_script(tray_windows::INITIALIZATION_SCRIPT)
        .with_ipc_handler(move |request| {
            let body = request.body();
            if let Some(msg) = body.strip_prefix("lyrics|") {
                let _ = lyrics_proxy.send_event(DesktopEvent::Lyrics(
                    lyrics_windows::Event::Player(msg.to_owned()),
                ));
            } else if !tray_windows::handle_settings_ipc(body) {
                taskbar_windows::handle_playback_state(body);
            }
        });

    #[cfg(target_os = "macos")]
    let builder = {
        let proxy = event_loop.create_proxy();
        builder
            .with_initialization_script(native_macos::INITIALIZATION_SCRIPT)
            .with_ipc_handler(move |request| {
                let Some(id) = native_macos::parse_folder_pick_request(request.body()) else {
                    return;
                };
                if proxy
                    .send_event(DesktopEvent::PickDownloadFolder(id))
                    .is_err()
                {
                    eprintln!("Failed to dispatch folder picker request {id}");
                }
            })
    };

    #[cfg(target_os = "windows")]
    let tray_available = {
        use tao::platform::windows::WindowExtWindows;

        if let Err(error) =
            taskbar_windows::install(window.hwnd(), event_loop.create_proxy(), &taskbar_log_path)
        {
            taskbar_windows::record_unavailable(&taskbar_log_path, &error);
            eprintln!("Taskbar thumbnail toolbar is unavailable: {error}");
        }
        match tray_windows::install(window.hwnd(), event_loop.create_proxy()) {
            Ok(()) => true,
            Err(error) => {
                eprintln!("System tray is unavailable: {error}");
                false
            }
        }
    };

    let webview = builder.build()?;

    #[cfg(target_os = "linux")]
    {
        use webkit2gtk::{HardwareAccelerationPolicy, SettingsExt, WebViewExt};
        use wry::WebViewExtUnix;

        // XWayland may use GDK's X11 backend in a Wayland session. Set the
        // policy on this view before navigation, without changing the backend.
        let wayland = env::var_os("WAYLAND_DISPLAY").is_some_and(|v| !v.is_empty())
            || env::var("XDG_SESSION_TYPE").as_deref() == Ok("wayland");
        let preference = env::var("MUSIC_DL_WEBKIT_HARDWARE_ACCELERATION").ok();
        let view = webview.webview();
        if use_software_rendering(preference.as_deref(), wayland) {
            if let Some(settings) = view.settings() {
                settings.set_hardware_acceleration_policy(HardwareAccelerationPolicy::Never);
            }
        }
        match startup_content {
            StartupContent::ServerUrl(url) => webview.load_url(&url)?,
            StartupContent::ErrorHtml(html) => view.load_html(&html, None),
        }
    }

    #[cfg(target_os = "windows")]
    {
        let initial_settings = fetch_initial_desktop_settings();
        tray_windows::apply_settings(initial_settings);
        if tray_available
            && (tray_windows::startup_args_minimized() || initial_settings.start_minimized)
        {
            window.set_visible(false);
        }
    }

    #[cfg(target_os = "macos")]
    native_macos::install_native_menu();

    #[cfg(target_os = "windows")]
    let mut lyrics = lyrics_windows::Lyrics::new(&app_data_dir, event_loop.create_proxy());

    event_loop.run(move |event, _target, control_flow| {
        // Linux has no platform-specific callbacks that otherwise capture the view.
        #[cfg(target_os = "linux")]
        let _keep_alive = &webview;
        *control_flow = ControlFlow::Wait;

        match event {
            #[cfg(target_os = "windows")]
            tao::event::Event::UserEvent(DesktopEvent::Lyrics(event)) => {
                lyrics.handle(event);
                lyrics.sync(&window, &webview, _target, &mut web_context);
            }
            #[cfg(target_os = "windows")]
            tao::event::Event::WindowEvent {
                window_id,
                event: tao::event::WindowEvent::Resized(_),
                ..
            } if window_id == window.id() => {
                lyrics.sync(&window, &webview, _target, &mut web_context);
            }
            #[cfg(target_os = "windows")]
            tao::event::Event::UserEvent(DesktopEvent::Taskbar(action)) => {
                let script = taskbar_windows::control_script(action);
                if let Err(error) = webview.evaluate_script(&script) {
                    eprintln!(
                        "Failed to run taskbar control {}: {}",
                        action.as_str(),
                        error
                    );
                }
            }
            #[cfg(target_os = "windows")]
            tao::event::Event::UserEvent(DesktopEvent::Tray(action)) => match action {
                tray_windows::TrayAction::Show => {
                    window.set_visible(true);
                    window.set_minimized(false);
                    window.set_focus();
                    lyrics.sync(&window, &webview, _target, &mut web_context);
                }
                tray_windows::TrayAction::ToggleVisible => {
                    if window.is_visible() {
                        window.set_visible(false);
                    } else {
                        window.set_visible(true);
                        window.set_minimized(false);
                        window.set_focus();
                    }
                    lyrics.sync(&window, &webview, _target, &mut web_context);
                }
                tray_windows::TrayAction::ToggleLyrics => {
                    let _ = webview.evaluate_script(
                        "window.musicDlDesktopLyrics?.setEnabled(!window.musicDlDesktopLyrics.enabled)",
                    );
                }
                tray_windows::TrayAction::ToggleLyricsLock => {
                    let _ = webview.evaluate_script("window.musicDlDesktopLyrics?.toggleLock()");
                }
                tray_windows::TrayAction::Player(player_action) => {
                    let script = taskbar_windows::control_script(player_action);
                    if let Err(error) = webview.evaluate_script(&script) {
                        eprintln!(
                            "Failed to run tray player control {}: {}",
                            player_action.as_str(),
                            error
                        );
                    }
                }
                tray_windows::TrayAction::Exit => {
                    lyrics.hide();
                    tray_windows::shutdown();
                    taskbar_windows::shutdown();
                    window.set_visible(false);
                    cleanup_runtime(&mut child);
                    *control_flow = ControlFlow::Exit;
                }
            },
            #[cfg(target_os = "macos")]
            tao::event::Event::UserEvent(DesktopEvent::PickDownloadFolder(id)) => {
                let path = native_macos::pick_folder();
                window.set_focus();
                let script = native_macos::folder_pick_result_script(id, path.as_deref());
                if let Err(error) = webview.evaluate_script(&script) {
                    eprintln!("Failed to return folder picker result {id}: {error}");
                }
            }
            tao::event::Event::WindowEvent {
                window_id: _window_id,
                event: tao::event::WindowEvent::CloseRequested,
                ..
            } => {
                #[cfg(target_os = "windows")]
                if _window_id != window.id() {
                    lyrics.hide();
                    let _ = webview.evaluate_script("window.musicDlDesktopLyrics?.setEnabled(false)");
                    return;
                }
                #[cfg(target_os = "windows")]
                if tray_available && tray_windows::should_close_to_tray() {
                    window.set_visible(false);
                    lyrics.sync(&window, &webview, _target, &mut web_context);
                    return;
                }

                #[cfg(target_os = "windows")]
                {
                    tray_windows::shutdown();
                    taskbar_windows::shutdown();
                }

                window.set_visible(false);
                cleanup_runtime(&mut child);
                *control_flow = ControlFlow::Exit;
            }
            tao::event::Event::LoopDestroyed => {
                #[cfg(target_os = "windows")]
                {
                    lyrics.hide();
                    tray_windows::shutdown();
                    taskbar_windows::shutdown();
                }

                cleanup_runtime(&mut child);
            }
            _ => {}
        }
    });
}

fn cleanup_runtime(child: &mut Option<BackendProcess>) {
    if let Some(child) = child.as_mut() {
        child.stop();
    }
}

fn backend_binary_path(app_data_dir: &Path) -> PathBuf {
    app_data_dir
        .join("runtime")
        .join(server_config::BINARY_NAME)
}

fn extract_backend_binary(app_data_dir: &Path) -> PathBuf {
    let binary_path = backend_binary_path(app_data_dir);
    let runtime_dir = binary_path
        .parent()
        .expect("backend binary path should have a parent");
    fs::create_dir_all(runtime_dir).expect("Failed to create backend runtime directory");

    // Keep the executable at a stable path and filename. Windows Firewall
    // remembers rules by executable path; a PID-suffixed temp file makes the
    // firewall prompt again on every launch.
    let needs_write = match fs::read(&binary_path) {
        Ok(existing) => existing != MUSIC_DL_BINARY,
        Err(_) => true,
    };
    if needs_write {
        let new_binary_path = runtime_dir.join(format!("{}.new", server_config::BINARY_NAME));
        fs::write(&new_binary_path, MUSIC_DL_BINARY)
            .expect("Failed to write embedded backend binary");

        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;

            let mut perms = fs::metadata(&new_binary_path)
                .expect("Failed to read backend metadata")
                .permissions();
            perms.set_mode(0o755);
            fs::set_permissions(&new_binary_path, perms)
                .expect("Failed to make embedded backend executable");
        }

        match fs::rename(&new_binary_path, &binary_path) {
            Ok(()) => {}
            Err(err) => {
                let _ = fs::remove_file(&new_binary_path);
                // A backend from a previous instance may still be running from
                // the stable path. Keep using that copy instead of forcing a
                // new temp filename (which would trigger the firewall again).
                if !binary_path.exists() {
                    panic!("Failed to install embedded backend binary: {err}");
                }
            }
        }
    }

    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;

        let mut perms = fs::metadata(&binary_path)
            .expect("Failed to read backend metadata")
            .permissions();
        perms.set_mode(0o755);
        fs::set_permissions(&binary_path, perms)
            .expect("Failed to make embedded backend executable");
    }

    binary_path
}

fn start_backend(
    backend_path: &Path,
    app_data_dir: &Path,
    log_file: Option<&std::fs::File>,
) -> Option<BackendProcess> {
    let mut cmd = Command::new(backend_path);
    cmd.arg("web")
        .arg("--desktop")
        .arg("--no-browser")
        .arg("-p")
        .arg(server_config::PORT)
        .current_dir(app_data_dir);

    // Use the verified writable data directory for every backend-owned file.
    cmd.env("MUSIC_DL_DATA_DIR", app_data_dir);
    // Update the launcher (or its application package), never the extracted backend.
    if let Ok(exe) = env::current_exe() {
        cmd.env("MUSIC_DL_DESKTOP_EXE", exe);
    }

    if let Some(file) = log_file {
        if let Ok(stdout) = file.try_clone() {
            cmd.stdout(Stdio::from(stdout));
        }
        if let Ok(stderr) = file.try_clone() {
            cmd.stderr(Stdio::from(stderr));
        }
    }

    #[cfg(target_os = "windows")]
    {
        cmd.creation_flags(system_config::CREATE_NO_WINDOW_FLAG);
    }

    match cmd.spawn() {
        Ok(child) => Some(BackendProcess {
            child,
            stopped: false,
        }),
        Err(err) => {
            eprintln!("Failed to start backend: {}", err);
            None
        }
    }
}

fn wait_for_server(child: &mut BackendProcess) -> Result<(), String> {
    let timeout = Duration::from_millis(server_config::STARTUP_TIMEOUT_MS);
    let deadline = Instant::now() + timeout;

    loop {
        if is_server_ready() {
            return Ok(());
        }

        match child.child.try_wait() {
            Ok(Some(status)) => {
                return Err(format!(
                    "The backend exited before the UI became ready: {}",
                    status
                ));
            }
            Ok(None) => {}
            Err(err) => {
                return Err(format!("Failed to inspect backend status: {}", err));
            }
        }

        if Instant::now() >= deadline {
            return Err(format!(
                "Timed out after {} seconds while waiting for the backend to respond.",
                timeout.as_secs()
            ));
        }

        thread::sleep(Duration::from_millis(server_config::STARTUP_POLL_MS));
    }
}

fn is_server_ready() -> bool {
    let port = match server_config::PORT.parse::<u16>() {
        Ok(port) => port,
        Err(_) => return false,
    };

    let addr = SocketAddr::from(([127, 0, 0, 1], port));
    let mut stream = match TcpStream::connect_timeout(
        &addr,
        Duration::from_millis(server_config::CONNECT_TIMEOUT_MS),
    ) {
        Ok(stream) => stream,
        Err(_) => return false,
    };

    let _ = stream.set_read_timeout(Some(Duration::from_millis(
        server_config::CONNECT_TIMEOUT_MS,
    )));
    let _ = stream.set_write_timeout(Some(Duration::from_millis(
        server_config::CONNECT_TIMEOUT_MS,
    )));

    let request = format!(
        "GET {} HTTP/1.1\r\nHost: {}\r\nConnection: close\r\n\r\n",
        server_config::HEALTH_PATH,
        server_config::HOST
    );
    if stream.write_all(request.as_bytes()).is_err() {
        return false;
    }

    let mut response = [0_u8; 128];
    let bytes_read = match stream.read(&mut response) {
        Ok(bytes_read) => bytes_read,
        Err(_) => return false,
    };
    if bytes_read == 0 {
        return false;
    }

    let head = String::from_utf8_lossy(&response[..bytes_read]);
    head.contains(" 200 ") || head.contains(" 301 ") || head.contains(" 302 ")
}

#[cfg(target_os = "windows")]
fn fetch_initial_desktop_settings() -> tray_windows::DesktopSettingsState {
    let mut state = tray_windows::DesktopSettingsState::default();
    let Ok(port) = server_config::PORT.parse::<u16>() else {
        return state;
    };
    let addr = SocketAddr::from(([127, 0, 0, 1], port));
    let Ok(mut stream) = TcpStream::connect_timeout(
        &addr,
        Duration::from_millis(server_config::CONNECT_TIMEOUT_MS),
    ) else {
        return state;
    };
    let _ = stream.set_read_timeout(Some(Duration::from_secs(2)));
    let _ = stream.set_write_timeout(Some(Duration::from_secs(2)));
    let request = format!(
        "GET /music/settings?local=1 HTTP/1.1\r\nHost: {}\r\nConnection: close\r\n\r\n",
        server_config::HOST
    );
    if stream.write_all(request.as_bytes()).is_err() {
        return state;
    }
    let mut body = String::new();
    if stream.read_to_string(&mut body).is_err() {
        return state;
    }
    if let Some(val) = parse_json_bool_field(&body, "closeToTray") {
        state.close_to_tray = val;
    }
    if let Some(val) = parse_json_bool_field(&body, "autoStart") {
        state.auto_start = val;
    }
    if let Some(val) = parse_json_bool_field(&body, "startMinimized") {
        state.start_minimized = val;
    }
    state
}

#[cfg(target_os = "windows")]
fn parse_json_bool_field(raw: &str, field: &str) -> Option<bool> {
    let needle = format!("\"{field}\"");
    let idx = raw.find(&needle)?;
    let after = raw[idx + needle.len()..].trim_start();
    let after = after.strip_prefix(':')?.trim_start();
    if after.starts_with("true") {
        Some(true)
    } else if after.starts_with("false") {
        Some(false)
    } else {
        None
    }
}

fn open_log_file(log_path: &Path) -> io::Result<std::fs::File> {
    if let Some(parent) = log_path.parent() {
        fs::create_dir_all(parent)?;
    }

    let mut file = OpenOptions::new()
        .create(true)
        .append(true)
        .open(log_path)?;
    writeln!(file, "\n== music-dl-desktop-rust launch ==")?;
    Ok(file)
}

fn build_startup_error_page(
    message: &str,
    server_url: &str,
    app_data_dir: &Path,
    log_path: Option<&Path>,
    log_excerpt: Option<String>,
) -> String {
    let log_line = log_path
        .map(|path| {
            format!(
                "<p><strong>Backend log:</strong> {}</p>",
                html_escape(&path.display().to_string())
            )
        })
        .unwrap_or_default();

    let log_excerpt_block = log_excerpt
        .filter(|content| !content.trim().is_empty())
        .map(|content| {
            format!(
                "<p><strong>Last backend log lines:</strong></p><code>{}</code>",
                html_escape(&content)
            )
        })
        .unwrap_or_default();

    format!(
        r#"<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>music-dl-desktop-rust</title>
  <style>
    body {{
      margin: 0;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      background: #0f172a;
      color: #e2e8f0;
      display: flex;
      min-height: 100vh;
      align-items: center;
      justify-content: center;
      padding: 24px;
      box-sizing: border-box;
    }}
    .card {{
      width: min(760px, 100%);
      background: rgba(15, 23, 42, 0.92);
      border: 1px solid rgba(148, 163, 184, 0.3);
      border-radius: 18px;
      padding: 28px;
      box-shadow: 0 18px 60px rgba(15, 23, 42, 0.45);
    }}
    h1 {{
      margin: 0 0 12px;
      font-size: 28px;
    }}
    p {{
      margin: 10px 0;
      line-height: 1.6;
    }}
    code {{
      display: block;
      margin-top: 6px;
      background: rgba(15, 23, 42, 0.8);
      border-radius: 10px;
      padding: 12px;
      overflow-wrap: anywhere;
    }}
    .actions {{
      display: flex;
      gap: 12px;
      margin-top: 20px;
      flex-wrap: wrap;
    }}
    button {{
      border: 0;
      border-radius: 999px;
      padding: 12px 18px;
      font-size: 15px;
      cursor: pointer;
      background: #38bdf8;
      color: #082f49;
      font-weight: 600;
    }}
    button.secondary {{
      background: #1e293b;
      color: #e2e8f0;
      border: 1px solid rgba(148, 163, 184, 0.35);
    }}
  </style>
</head>
<body>
  <div class="card">
    <h1>Desktop backend failed to come online</h1>
    <p>{}</p>
    <p><strong>App data directory:</strong> {}</p>
    {}
    {}
    <p>The desktop shell now runs the Go backend from a dedicated writable app-data directory. If this page still appears, the log above will usually show whether the port was already occupied or the backend crashed during startup.</p>
    <code>{}</code>
    <div class="actions">
      <button onclick="window.location.href='{}'">Retry</button>
      <button class="secondary" onclick="location.reload()">Reload This Page</button>
    </div>
  </div>
</body>
</html>"#,
        html_escape(message),
        html_escape(&app_data_dir.display().to_string()),
        log_line,
        log_excerpt_block,
        html_escape(server_url),
        html_escape(server_url),
    )
}

fn read_log_tail(log_path: &Path, max_lines: usize) -> Option<String> {
    let raw = fs::read_to_string(log_path).ok()?;
    let mut lines: Vec<&str> = raw.lines().collect();
    if lines.len() > max_lines {
        lines = lines.split_off(lines.len() - max_lines);
    }
    let joined = lines.join("\n").trim().to_string();
    if joined.is_empty() {
        None
    } else {
        Some(joined)
    }
}

fn html_escape(value: &str) -> String {
    value
        .replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
}

fn resolve_app_data_dir() -> PathBuf {
    // 优先：exe 所在目录（便携式，所有数据与 exe 同目录）
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            let candidate = dir.to_path_buf();
            // 验证目录可写（尝试创建临时文件）
            if candidate.is_dir() && is_dir_writable(&candidate) {
                return candidate;
            }
        }
    }

    #[cfg(target_os = "windows")]
    {
        if let Some(base) = env::var_os("LOCALAPPDATA") {
            return PathBuf::from(base).join("go-music-dl");
        }
    }

    #[cfg(target_os = "macos")]
    {
        if let Some(home) = home_dir() {
            return home
                .join("Library")
                .join("Application Support")
                .join("go-music-dl");
        }
    }

    #[cfg(all(unix, not(target_os = "macos")))]
    {
        if let Some(base) = env::var_os("XDG_DATA_HOME") {
            return PathBuf::from(base).join("go-music-dl");
        }
        if let Some(home) = home_dir() {
            return home.join(".local").join("share").join("go-music-dl");
        }
    }

    env::temp_dir().join("go-music-dl")
}

/// 验证目录可写：尝试创建并删除一个临时文件。
fn is_dir_writable(dir: &Path) -> bool {
    let test_path = dir.join(".writable_test");
    match std::fs::File::create(&test_path) {
        Ok(f) => {
            drop(f);
            let _ = std::fs::remove_file(&test_path);
            true
        }
        Err(_) => false,
    }
}

fn prepare_app_data_dir() -> io::Result<PathBuf> {
    let preferred = resolve_app_data_dir();
    if fs::create_dir_all(&preferred).is_ok() {
        return Ok(preferred);
    }

    let fallback = env::temp_dir().join("go-music-dl");
    fs::create_dir_all(&fallback)?;
    Ok(fallback)
}

#[cfg(any(target_os = "macos", all(unix, not(target_os = "macos"))))]
fn home_dir() -> Option<PathBuf> {
    env::var_os("HOME").map(PathBuf::from)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(target_os = "linux")]
    #[test]
    fn wayland_uses_software_rendering_unless_overridden() {
        assert!(use_software_rendering(None, true));
        assert!(!use_software_rendering(None, false));
        assert!(!use_software_rendering(Some("1"), true));
        assert!(use_software_rendering(Some("0"), false));
    }

    #[test]
    fn backend_binary_path_stays_stable_across_launches() {
        let root = env::temp_dir().join("music-dl-desktop-backend-path-test");
        let first = backend_binary_path(&root);
        let second = backend_binary_path(&root);

        assert_eq!(first, second);
        assert_eq!(
            first.file_name().unwrap(),
            std::ffi::OsStr::new(server_config::BINARY_NAME)
        );
        assert_eq!(
            first.parent().unwrap().file_name().unwrap(),
            std::ffi::OsStr::new("runtime")
        );
    }
}
