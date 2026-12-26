use std::cell::RefCell;
use std::env;
use std::ffi::OsStr;
use std::os::windows::ffi::OsStrExt;
use std::path::Path;
use std::sync::atomic::{AtomicBool, Ordering};

use tao::event_loop::EventLoopProxy;
use windows::core::{w, PCWSTR};
use windows::Win32::Foundation::{HINSTANCE, HWND, LPARAM, LRESULT, POINT, WPARAM};
use windows::Win32::System::LibraryLoader::GetModuleHandleW;
use windows::Win32::System::Registry::{
    RegCloseKey, RegCreateKeyExW, RegDeleteValueW, RegSetValueExW, HKEY, HKEY_CURRENT_USER,
    KEY_SET_VALUE, REG_OPTION_NON_VOLATILE, REG_SZ,
};
use windows::Win32::UI::Shell::{
    DefSubclassProc, RemoveWindowSubclass, SetWindowSubclass, Shell_NotifyIconW, NIF_ICON,
    NIF_MESSAGE, NIF_TIP, NIM_ADD, NIM_DELETE, NOTIFYICONDATAW,
};
use windows::Win32::UI::WindowsAndMessaging::{
    AppendMenuW, CreatePopupMenu, DestroyIcon, DestroyMenu, GetCursorPos, IsWindowVisible,
    LoadIconW, LoadImageW, PostMessageW, RegisterWindowMessageW, SetForegroundWindow,
    TrackPopupMenu, HICON, IDI_APPLICATION, IMAGE_ICON, LR_DEFAULTCOLOR, MF_SEPARATOR, MF_STRING,
    TPM_BOTTOMALIGN, TPM_RETURNCMD, TPM_RIGHTALIGN, TPM_RIGHTBUTTON, WM_APP, WM_CONTEXTMENU,
    WM_LBUTTONDBLCLK, WM_LBUTTONUP, WM_NCDESTROY, WM_NULL, WM_RBUTTONUP,
};

use crate::taskbar_windows::TaskbarAction;
use crate::DesktopEvent;

const TRAY_SUBCLASS_ID: usize = 0xE002;
const TRAY_CALLBACK_MSG: u32 = WM_APP + 0x422;
const TRAY_ICON_ID: u32 = 1;

const MENU_SHOW_HIDE: usize = 41001;
const MENU_PLAY_PAUSE: usize = 41002;
const MENU_PREVIOUS: usize = 41003;
const MENU_NEXT: usize = 41004;
const MENU_EXIT: usize = 41005;
const MENU_LYRICS: usize = 41006;
const MENU_LOCK_LYRICS: usize = 41007;

static LYRICS_ENABLED: AtomicBool = AtomicBool::new(false);
static LYRICS_LOCKED: AtomicBool = AtomicBool::new(false);

pub fn set_lyrics_state(enabled: bool, locked: bool) {
    LYRICS_ENABLED.store(enabled, Ordering::Relaxed);
    LYRICS_LOCKED.store(locked, Ordering::Relaxed);
}

pub const INITIALIZATION_SCRIPT: &str = r#"
Object.defineProperty(window, "musicDlDesktopSettings", {
  configurable: true,
  value: function (settings) {
    if (!settings || typeof settings !== "object") return;
    window.ipc.postMessage(
      "settings|" +
        (settings.closeToTray ? "1" : "0") + "|" +
        (settings.autoStart ? "1" : "0") + "|" +
        (settings.startMinimized ? "1" : "0") + "|" +
        (settings.lanControlEnabled ? "1" : "0"),
    );
  },
});
"#;

static CLOSE_TO_TRAY: AtomicBool = AtomicBool::new(true);

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum TrayAction {
    Show,
    ToggleVisible,
    ToggleLyrics,
    ToggleLyricsLock,
    Player(TaskbarAction),
    Exit,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub struct DesktopSettingsState {
    pub close_to_tray: bool,
    pub auto_start: bool,
    pub start_minimized: bool,
}

impl Default for DesktopSettingsState {
    fn default() -> Self {
        Self {
            close_to_tray: true,
            auto_start: false,
            start_minimized: false,
        }
    }
}

struct SystemTray {
    hwnd: HWND,
    icon: HICON,
    own_icon: bool,
    taskbar_created_msg: u32,
    proxy: EventLoopProxy<DesktopEvent>,
}

thread_local! {
    static TRAY: RefCell<Option<SystemTray>> = const { RefCell::new(None) };
}

pub fn startup_args_minimized() -> bool {
    env::args().skip(1).any(|arg| {
        matches!(
            arg.trim().to_ascii_lowercase().as_str(),
            "--minimized" | "-minimized" | "--tray" | "-tray"
        )
    })
}

pub fn should_close_to_tray() -> bool {
    CLOSE_TO_TRAY.load(Ordering::Relaxed)
}

pub fn handle_settings_ipc(body: &str) -> bool {
    let Some(rest) = body.strip_prefix("settings|") else {
        return false;
    };
    let parts: Vec<&str> = rest.split('|').collect();
    if parts.len() < 3 {
        return true;
    }
    let state = DesktopSettingsState {
        close_to_tray: parts[0] == "1",
        auto_start: parts[1] == "1",
        start_minimized: parts[2] == "1",
    };
    apply_settings(state);
    true
}

pub fn apply_settings(state: DesktopSettingsState) {
    CLOSE_TO_TRAY.store(state.close_to_tray, Ordering::Relaxed);
    if let Err(err) = sync_windows_autostart(state.auto_start, state.start_minimized) {
        eprintln!("Failed to sync Windows autostart registry: {err}");
    }
}

pub fn install(hwnd: isize, proxy: EventLoopProxy<DesktopEvent>) -> Result<(), String> {
    if hwnd == 0 {
        return Err("window handle is null".into());
    }
    let hwnd = HWND(hwnd as *mut core::ffi::c_void);
    let (icon, own_icon) = load_tray_icon();
    let taskbar_created_msg = unsafe { RegisterWindowMessageW(w!("TaskbarCreated")) };

    let tray = SystemTray {
        hwnd,
        icon,
        own_icon,
        taskbar_created_msg,
        proxy,
    };

    unsafe {
        if !SetWindowSubclass(hwnd, Some(tray_window_proc), TRAY_SUBCLASS_ID, 0).as_bool() {
            if own_icon && !icon.is_invalid() {
                let _ = DestroyIcon(icon);
            }
            return Err("SetWindowSubclass(tray) failed".into());
        }
    }

    if let Err(err) = add_tray_icon(hwnd, icon) {
        unsafe {
            let _ = RemoveWindowSubclass(hwnd, Some(tray_window_proc), TRAY_SUBCLASS_ID);
            if own_icon && !icon.is_invalid() {
                let _ = DestroyIcon(icon);
            }
        }
        return Err(err);
    }

    TRAY.with(|slot| {
        *slot.borrow_mut() = Some(tray);
    });
    Ok(())
}

pub fn shutdown() {
    TRAY.with(|slot| {
        if let Some(tray) = slot.borrow_mut().take() {
            cleanup_tray(tray);
        }
    });
}

fn cleanup_tray(tray: SystemTray) {
    remove_tray_icon(tray.hwnd);
    unsafe {
        let _ = RemoveWindowSubclass(tray.hwnd, Some(tray_window_proc), TRAY_SUBCLASS_ID);
        if tray.own_icon && !tray.icon.is_invalid() {
            let _ = DestroyIcon(tray.icon);
        }
    }
}

fn load_tray_icon() -> (HICON, bool) {
    unsafe {
        if let Ok(module) = GetModuleHandleW(PCWSTR::null()) {
            let hinst = HINSTANCE(module.0);
            if let Ok(handle) = LoadImageW(
                hinst,
                PCWSTR(1usize as *const u16),
                IMAGE_ICON,
                16,
                16,
                LR_DEFAULTCOLOR,
            ) {
                let icon = HICON(handle.0);
                if !icon.is_invalid() {
                    return (icon, true);
                }
            }
        }
        let fallback = LoadIconW(HINSTANCE::default(), IDI_APPLICATION).unwrap_or_default();
        (fallback, false)
    }
}

fn add_tray_icon(hwnd: HWND, icon: HICON) -> Result<(), String> {
    let mut tip_buf = [0u16; 128];
    let tip: Vec<u16> = OsStr::new("music-dl").encode_wide().collect();
    let copy_len = tip.len().min(tip_buf.len().saturating_sub(1));
    tip_buf[..copy_len].copy_from_slice(&tip[..copy_len]);

    let data = NOTIFYICONDATAW {
        cbSize: std::mem::size_of::<NOTIFYICONDATAW>() as u32,
        hWnd: hwnd,
        uID: TRAY_ICON_ID,
        uFlags: NIF_MESSAGE | NIF_ICON | NIF_TIP,
        uCallbackMessage: TRAY_CALLBACK_MSG,
        hIcon: icon,
        szTip: tip_buf,
        ..Default::default()
    };

    let ok = unsafe { Shell_NotifyIconW(NIM_ADD, &data).as_bool() };
    if !ok {
        return Err("Shell_NotifyIconW(NIM_ADD) failed".into());
    }
    Ok(())
}

fn remove_tray_icon(hwnd: HWND) {
    let data = NOTIFYICONDATAW {
        cbSize: std::mem::size_of::<NOTIFYICONDATAW>() as u32,
        hWnd: hwnd,
        uID: TRAY_ICON_ID,
        ..Default::default()
    };
    unsafe {
        let _ = Shell_NotifyIconW(NIM_DELETE, &data);
    }
}

fn show_context_menu(hwnd: HWND, proxy: &EventLoopProxy<DesktopEvent>) {
    unsafe {
        let Ok(menu) = CreatePopupMenu() else {
            return;
        };

        let show_label = if IsWindowVisible(hwnd).as_bool() {
            w!("隐藏到系统托盘")
        } else {
            w!("显示主窗口")
        };
        let _ = AppendMenuW(menu, MF_STRING, MENU_SHOW_HIDE, show_label);
        let _ = AppendMenuW(menu, MF_SEPARATOR, 0, PCWSTR::null());
        let _ = AppendMenuW(menu, MF_STRING, MENU_PLAY_PAUSE, w!("播放 / 暂停"));
        let _ = AppendMenuW(menu, MF_STRING, MENU_PREVIOUS, w!("上一首"));
        let _ = AppendMenuW(menu, MF_STRING, MENU_NEXT, w!("下一首"));
        let _ = AppendMenuW(menu, MF_SEPARATOR, 0, PCWSTR::null());
        let lyrics_label = if LYRICS_ENABLED.load(Ordering::Relaxed) {
            w!("关闭桌面歌词")
        } else {
            w!("开启桌面歌词")
        };
        let _ = AppendMenuW(menu, MF_STRING, MENU_LYRICS, lyrics_label);
        if LYRICS_ENABLED.load(Ordering::Relaxed) {
            let lock_label = if LYRICS_LOCKED.load(Ordering::Relaxed) {
                w!("解锁桌面歌词")
            } else {
                w!("锁定桌面歌词（鼠标穿透）")
            };
            let _ = AppendMenuW(menu, MF_STRING, MENU_LOCK_LYRICS, lock_label);
        }
        let _ = AppendMenuW(menu, MF_SEPARATOR, 0, PCWSTR::null());
        let _ = AppendMenuW(menu, MF_STRING, MENU_EXIT, w!("退出 music-dl"));

        let mut pt = POINT::default();
        let _ = GetCursorPos(&mut pt);
        let _ = SetForegroundWindow(hwnd);
        let cmd = TrackPopupMenu(
            menu,
            TPM_RIGHTALIGN | TPM_BOTTOMALIGN | TPM_RETURNCMD | TPM_RIGHTBUTTON,
            pt.x,
            pt.y,
            0,
            hwnd,
            None,
        )
        .0 as usize;
        let _ = DestroyMenu(menu);
        let _ = PostMessageW(hwnd, WM_NULL, WPARAM(0), LPARAM(0));

        let action = match cmd {
            MENU_SHOW_HIDE => Some(TrayAction::ToggleVisible),
            MENU_PLAY_PAUSE => Some(TrayAction::Player(TaskbarAction::Toggle)),
            MENU_PREVIOUS => Some(TrayAction::Player(TaskbarAction::Previous)),
            MENU_NEXT => Some(TrayAction::Player(TaskbarAction::Next)),
            MENU_LYRICS => Some(TrayAction::ToggleLyrics),
            MENU_LOCK_LYRICS => Some(TrayAction::ToggleLyricsLock),
            MENU_EXIT => Some(TrayAction::Exit),
            _ => None,
        };
        if let Some(action) = action {
            let _ = proxy.send_event(DesktopEvent::Tray(action));
        }
    }
}

unsafe extern "system" fn tray_window_proc(
    hwnd: HWND,
    msg: u32,
    wparam: WPARAM,
    lparam: LPARAM,
    _uid: usize,
    _ref_data: usize,
) -> LRESULT {
    if msg == WM_NCDESTROY {
        shutdown();
        return DefSubclassProc(hwnd, msg, wparam, lparam);
    }

    if msg == TRAY_CALLBACK_MSG {
        let event = (lparam.0 & 0xFFFF) as u32;
        match event {
            WM_LBUTTONUP | WM_LBUTTONDBLCLK => {
                TRAY.with(|slot| {
                    if let Some(tray) = slot.borrow().as_ref() {
                        let _ = tray.proxy.send_event(DesktopEvent::Tray(TrayAction::Show));
                    }
                });
                return LRESULT(0);
            }
            WM_RBUTTONUP | WM_CONTEXTMENU => {
                let proxy = TRAY.with(|slot| slot.borrow().as_ref().map(|t| t.proxy.clone()));
                if let Some(proxy) = proxy {
                    show_context_menu(hwnd, &proxy);
                }
                return LRESULT(0);
            }
            _ => {}
        }
    }

    let recreate = TRAY.with(|slot| {
        slot.borrow()
            .as_ref()
            .filter(|tray| tray.taskbar_created_msg != 0 && msg == tray.taskbar_created_msg)
            .map(|tray| (tray.hwnd, tray.icon))
    });
    if let Some((tray_hwnd, icon)) = recreate {
        let _ = add_tray_icon(tray_hwnd, icon);
        return LRESULT(0);
    }

    DefSubclassProc(hwnd, msg, wparam, lparam)
}

fn build_autostart_command(exe_path: &Path, start_minimized: bool) -> String {
    let quoted = format!("\"{}\"", exe_path.display());
    if start_minimized {
        format!("{quoted} --minimized")
    } else {
        quoted
    }
}

fn sync_windows_autostart(enabled: bool, start_minimized: bool) -> Result<(), String> {
    let exe_path = env::current_exe().map_err(|err| format!("current_exe: {err}"))?;
    let mut key = HKEY::default();
    let status = unsafe {
        RegCreateKeyExW(
            HKEY_CURRENT_USER,
            w!("Software\\Microsoft\\Windows\\CurrentVersion\\Run"),
            0,
            PCWSTR::null(),
            REG_OPTION_NON_VOLATILE,
            KEY_SET_VALUE,
            None,
            &mut key,
            None,
        )
    };
    if status.is_err() {
        return Err(format!("RegCreateKeyExW failed: {:?}", status));
    }

    let result = if !enabled {
        let _ = unsafe { RegDeleteValueW(key, w!("go-music-dl")) };
        Ok(())
    } else {
        let cmd = build_autostart_command(&exe_path, start_minimized);
        let wide: Vec<u16> = OsStr::new(&cmd)
            .encode_wide()
            .chain(std::iter::once(0))
            .collect();
        let bytes =
            unsafe { std::slice::from_raw_parts(wide.as_ptr() as *const u8, wide.len() * 2) };
        let set_status = unsafe { RegSetValueExW(key, w!("go-music-dl"), 0, REG_SZ, Some(bytes)) };
        if set_status.is_err() {
            Err(format!("RegSetValueExW failed: {:?}", set_status))
        } else {
            Ok(())
        }
    };

    unsafe {
        let _ = RegCloseKey(key);
    }
    result
}
