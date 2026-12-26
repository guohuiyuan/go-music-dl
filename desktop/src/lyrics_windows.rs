use std::fs;
use std::path::{Path, PathBuf};

use tao::dpi::{LogicalSize, PhysicalPosition, PhysicalSize};
use tao::event_loop::EventLoopWindowTarget;
use tao::platform::windows::{WindowBuilderExtWindows, WindowExtWindows};
use tao::window::{Window, WindowBuilder};
use windows::core::HSTRING;
use windows::Win32::Foundation::{HWND, POINT};
use windows::Win32::UI::WindowsAndMessaging::{
    GetCursorPos, GetWindowLongW, SetWindowLongW, ShowWindow, GWL_EXSTYLE, GWL_STYLE, SW_HIDE,
    SW_SHOWNOACTIVATE, WS_CLIPSIBLINGS, WS_EX_APPWINDOW, WS_EX_LAYERED, WS_EX_NOACTIVATE,
    WS_EX_TOOLWINDOW, WS_EX_TRANSPARENT, WS_EX_WINDOWEDGE, WS_POPUP,
};
use wry::{WebContext, WebView, WebViewBuilder, WebViewExtWindows};

use crate::{taskbar_windows::TaskbarAction, tray_windows, tray_windows::TrayAction, DesktopEvent};

#[derive(Debug)]
pub enum Event {
    Player(String),
    Ready,
    Drag(PhysicalPosition<i32>),
    Visible(bool),
}

struct Overlay {
    view: WebView,
    window: Window,
    ready: bool,
}

impl Overlay {
    fn create(
        target: &EventLoopWindowTarget<DesktopEvent>,
        context: &mut WebContext,
        proxy: tao::event_loop::EventLoopProxy<DesktopEvent>,
        position_file: &Path,
    ) -> Result<Self, Box<dyn std::error::Error>> {
        let window = WindowBuilder::new()
            .with_title("music-dl 桌面歌词")
            .with_visible(false)
            .with_focused(false)
            .with_decorations(false)
            .with_resizable(false)
            .with_undecorated_shadow(false)
            .with_skip_taskbar(true)
            .with_always_on_top(true)
            .with_transparent(true)
            .with_inner_size(LogicalSize::new(900., 100.))
            .build(target)?;
        // Tao keeps a caption on top-level windows, even with decorations disabled.
        unsafe {
            SetWindowLongW(
                HWND(window.hwnd() as _),
                GWL_STYLE,
                (WS_POPUP | WS_CLIPSIBLINGS).0 as i32,
            );
        }
        let saved = fs::read_to_string(position_file).ok().and_then(|s| {
            let (x, y) = s.split_once(',')?;
            Some(PhysicalPosition::new(x.parse().ok()?, y.parse().ok()?))
        });
        place(&window, saved);
        let view = WebViewBuilder::new(&window)
            .with_web_context(context)
            .with_focused(false)
            .with_transparent(true)
            .with_html(include_str!("lyrics.html"))
            .with_navigation_handler(|url| {
                url == "about:blank" || url.starts_with("data:text/html")
            })
            .with_ipc_handler(move |request| {
                if let Some(event) = overlay_event(request.body()) {
                    let _ = proxy.send_event(event);
                }
            })
            .build()?;
        Ok(Self {
            view,
            window,
            ready: false,
        })
    }

    fn lock(&self, locked: bool) {
        // Preserve actual visibility and focus while toggling hit testing.
        let hwnd = HWND(self.window.hwnd() as _);
        unsafe {
            let mut styles = GetWindowLongW(hwnd, GWL_EXSTYLE) as u32;
            styles &= !(WS_EX_APPWINDOW | WS_EX_WINDOWEDGE | WS_EX_TRANSPARENT | WS_EX_LAYERED).0;
            styles |= (WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW).0;
            if locked {
                styles |= (WS_EX_TRANSPARENT | WS_EX_LAYERED).0;
            }
            SetWindowLongW(hwnd, GWL_EXSTYLE, styles as i32);
        }
        if self.ready && locked {
            self.post(r#"{"locked":true}"#);
        }
    }

    fn drag(&self, offset: PhysicalPosition<i32>) {
        // Native caption dragging enters a modal move loop on the WebView thread.
        // Sample the physical cursor instead so queued moves never accumulate lag.
        let mut cursor = POINT::default();
        if unsafe { GetCursorPos(&mut cursor) }.is_ok() {
            self.window.set_outer_position(PhysicalPosition::new(
                cursor.x.saturating_sub(offset.x),
                cursor.y.saturating_sub(offset.y),
            ));
        }
    }

    fn post(&self, data: &str) {
        // Keep untrusted lyric text out of executable JavaScript.
        let result = unsafe {
            self.view
                .controller()
                .CoreWebView2()
                .and_then(|web| web.PostWebMessageAsJson(&HSTRING::from(data)))
        };
        if let Err(err) = result {
            eprintln!("Desktop lyrics message failed: {err}");
        }
    }

    fn visible(&self, show: bool) {
        if self.window.is_visible() == show {
            return;
        }
        if show {
            place(&self.window, self.window.outer_position().ok());
        }
        // Tao's set_visible(true) activates the window on subsequent shows.
        unsafe {
            let _ = ShowWindow(
                HWND(self.window.hwnd() as _),
                if show { SW_SHOWNOACTIVATE } else { SW_HIDE },
            );
        }
    }
}

// Only the local overlay can dispatch these commands. Reuse the native player
// and tray paths so all three surfaces control the same playback session.
fn overlay_event(message: &str) -> Option<DesktopEvent> {
    Some(match message {
        "previous" => DesktopEvent::Taskbar(TaskbarAction::Previous),
        "toggle" => DesktopEvent::Taskbar(TaskbarAction::Toggle),
        "next" => DesktopEvent::Taskbar(TaskbarAction::Next),
        "lock" => DesktopEvent::Tray(TrayAction::ToggleLyricsLock),
        "close" => DesktopEvent::Tray(TrayAction::ToggleLyrics),
        "ready" => DesktopEvent::Lyrics(Event::Ready),
        "show" => DesktopEvent::Lyrics(Event::Visible(true)),
        "hide" => DesktopEvent::Lyrics(Event::Visible(false)),
        _ => DesktopEvent::Lyrics(Event::Drag(drag_offset(message)?)),
    })
}

fn drag_offset(message: &str) -> Option<PhysicalPosition<i32>> {
    let (x, y) = message.strip_prefix("drag|")?.split_once('|')?;
    let offset = PhysicalPosition::new(x.parse().ok()?, y.parse().ok()?);
    (offset.x >= 0 && offset.y >= 0).then_some(offset)
}

fn contains(
    origin: PhysicalPosition<i32>,
    size: PhysicalSize<u32>,
    point: PhysicalPosition<i32>,
) -> bool {
    let x = i64::from(point.x) - i64::from(origin.x);
    let y = i64::from(point.y) - i64::from(origin.y);
    (0..i64::from(size.width)).contains(&x) && (0..i64::from(size.height)).contains(&y)
}

fn place(window: &Window, saved: Option<PhysicalPosition<i32>>) {
    let monitor = saved.and_then(|pos| {
        window
            .available_monitors()
            .find(|m| contains(m.position(), m.size(), pos))
    });
    let saved = saved.filter(|_| monitor.is_some());
    let Some(monitor) = monitor.or_else(|| window.primary_monitor()) else {
        return;
    };
    let origin = monitor.position();
    let screen = monitor.size();
    let scale = monitor.scale_factor();
    let width = ((900. * scale) as u32).min(screen.width);
    let height = ((100. * scale) as u32).min(screen.height);
    let dx = (screen.width - width) as i32;
    let dy = (screen.height - height) as i32;
    let pos = saved.unwrap_or_else(|| {
        PhysicalPosition::new(origin.x + dx / 2, origin.y + dy - (90. * scale) as i32)
    });
    window.set_outer_position(PhysicalPosition::new(
        pos.x.clamp(origin.x, origin.x + dx),
        pos.y.clamp(origin.y, origin.y + dy),
    ));
    window.set_inner_size(PhysicalSize::new(width, height));
}

pub struct Lyrics {
    overlay: Option<Overlay>,
    position_file: PathBuf,
    proxy: tao::event_loop::EventLoopProxy<DesktopEvent>,
    enabled: bool,
    locked: bool,
    available: bool,
    active: bool,
}

impl Lyrics {
    pub fn new(dir: &Path, proxy: tao::event_loop::EventLoopProxy<DesktopEvent>) -> Self {
        Self {
            overlay: None,
            position_file: dir.join("lyrics-position.txt"),
            proxy,
            enabled: false,
            locked: false,
            available: false,
            active: false,
        }
    }

    pub fn handle(&mut self, event: Event) {
        match event {
            Event::Player(msg) => {
                if let Some(settings) = msg.strip_prefix("settings|") {
                    let Some((enabled, locked)) = settings.split_once('|') else {
                        return;
                    };
                    self.enabled = enabled == "1";
                    self.locked = locked == "1";
                    if !self.enabled {
                        self.available = false;
                    }
                    tray_windows::set_lyrics_state(self.enabled, self.locked);
                    if let Some(overlay) = &self.overlay {
                        overlay.lock(self.locked);
                    }
                } else if msg == "available" {
                    self.available = self.enabled;
                } else if msg == "clear" {
                    self.available = false;
                } else if let Some(json) = msg.strip_prefix("data|") {
                    if let Some(overlay) = self.overlay.as_ref().filter(|_| self.active) {
                        overlay.post(json);
                    }
                }
            }
            Event::Ready => {
                if let Some(overlay) = &mut self.overlay {
                    overlay.ready = true;
                }
            }
            Event::Visible(show) => {
                if let Some(overlay) = &self.overlay {
                    overlay.visible(show && self.active);
                }
            }
            Event::Drag(offset) if self.active && !self.locked => {
                if let Some(overlay) = self.overlay.as_ref().filter(|o| o.window.is_visible()) {
                    overlay.drag(offset);
                }
            }
            Event::Drag(_) => {}
        }
    }

    pub fn sync(
        &mut self,
        main: &Window,
        player: &WebView,
        target: &EventLoopWindowTarget<DesktopEvent>,
        context: &mut WebContext,
    ) {
        let wanted = self.enabled && self.available && (!main.is_visible() || main.is_minimized());
        if wanted && self.overlay.is_none() {
            match Overlay::create(target, context, self.proxy.clone(), &self.position_file) {
                Ok(overlay) => {
                    overlay.lock(self.locked);
                    self.overlay = Some(overlay);
                }
                Err(err) => {
                    eprintln!("Could not open desktop lyrics: {err}");
                    self.available = false;
                    return;
                }
            }
        }
        let Some(overlay) = &self.overlay else {
            return;
        };
        let active = wanted && overlay.ready;
        if self.active == active {
            return;
        }
        self.active = active;
        if !active {
            self.hide();
            overlay.post(r#"{"stop":true}"#);
        }
        if let Err(err) =
            player.evaluate_script(&format!("window.musicDlDesktopLyrics?.setActive({active})"))
        {
            eprintln!("Could not update desktop lyrics: {err}");
        }
    }

    pub fn hide(&self) {
        if let Some(overlay) = &self.overlay {
            if let Ok(pos) = overlay.window.outer_position() {
                let _ = fs::write(&self.position_file, format!("{},{}", pos.x, pos.y));
            }
            overlay.visible(false);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn overlay_controls_only_dispatch_known_commands() {
        for (message, action) in [
            ("previous", TaskbarAction::Previous),
            ("toggle", TaskbarAction::Toggle),
            ("next", TaskbarAction::Next),
        ] {
            assert!(
                matches!(overlay_event(message), Some(DesktopEvent::Taskbar(a)) if a == action)
            );
        }
        assert!(matches!(
            overlay_event("lock"),
            Some(DesktopEvent::Tray(TrayAction::ToggleLyricsLock))
        ));
        assert!(matches!(
            overlay_event("close"),
            Some(DesktopEvent::Tray(TrayAction::ToggleLyrics))
        ));
        assert!(overlay_event("exit").is_none());
        assert!(overlay_event("toggle|next").is_none());
    }

    #[test]
    fn only_drag_with_physical_offsets_moves_the_overlay() {
        assert_eq!(
            drag_offset("drag|630|75"),
            Some(PhysicalPosition::new(630, 75))
        );
        for msg in ["drag", "drag|", "drag|-1|1", "drag|1|2|3", "show|1|2"] {
            assert_eq!(drag_offset(msg), None);
        }
    }

    #[test]
    fn restore_on_secondary_monitor_and_reject_offscreen_points() {
        let origin = PhysicalPosition::new(-1920, -100);
        let size = PhysicalSize::new(1920, 1080);
        assert!(contains(origin, size, PhysicalPosition::new(-1800, 20)));
        assert!(!contains(origin, size, PhysicalPosition::new(0, 20)));
        assert!(!contains(origin, size, PhysicalPosition::new(-100, 980)));
        assert!(!contains(origin, size, PhysicalPosition::new(i32::MAX, 0)));
    }
}
