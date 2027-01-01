// Installed on local pages independently of the optional native playback bridge.
(() => {
  if (typeof window.visibleTVOverlays !== 'function') return;

  // The Go queue writes directly to shared storage. Browser exports use
  // the system picker and don't require this permission.
  window.musicDlCheckDownloadAccess = (settings, allowDirect = true) => {
    if (window.musicDlSharedStorageGranted) return;
    if (allowDirect && settings.webdavEnabled && settings.webdavDirectOnly && settings.webdavUrl?.trim()) return;
    const dir = (settings.downloadDir || 'data/downloads').trim().replace(/\/+$/, '');
    if (dir && dir !== 'data/downloads' && !/^\/(?:sdcard|storage|mnt)(?:\/|$)/.test(dir)) return;
    if (!document.getElementById('android-storage-dialog')) {
      const dialog = document.createElement('dialog');
      dialog.id = 'android-storage-dialog';
      dialog.className = 'modal utility-modal batch-download-confirm';
      dialog.setAttribute('aria-labelledby', 'android-storage-title');
      dialog.innerHTML = '<div class="modal-header"><h3 id="android-storage-title">需要共享目录权限</h3></div>' +
        '<form method="dialog" class="modal-body">' +
        '<p>请在 Android 下载设置中授权后重试。也可以使用浏览器下载，自己选择保存位置。</p>' +
        '<div class="utility-modal-footer utility-modal-actions">' +
        '<button class="btn-pill" value="cancel" autofocus>取消</button>' +
        '<a class="btn-pill btn-pill-primary" href="musicdl://downloads">打开下载设置</a></div></form>';
      dialog.querySelector('a').addEventListener('click', () => dialog.close());
      dialog.addEventListener('close', () => dialog.remove(), { once: true });
      document.body.appendChild(dialog);
      dialog.showModal();
    }
    throw new Error('请先授权共享目录，然后重试下载');
  };

  function topOverlay() {
    // Equal z-index overlays stack in document order.
    let top = null;
    let highest = -Infinity;
    for (const overlay of visibleTVOverlays()) {
      const z = Number(getComputedStyle(overlay).zIndex) || 0;
      if (z >= highest) {
        top = overlay;
        highest = z;
      }
    }
    return top;
  }

  function handleBack() {
    const dialog = document.activeElement?.closest("dialog[open]") ||
      document.querySelector("dialog[open]");
    if (dialog) {
      dialog.close("cancel");
      return true;
    }

    const overlay = topOverlay();
    if (overlay) {
      if (overlay.id === "vg-modal" && window.VideoGen?.close) {
        window.VideoGen.close();
        return true;
      }
      const closeButton = overlay.querySelector(
        "[data-tv-back], .modal-close, [onclick*='style.display = \"none\"'], [onclick*=\"style.display = 'none'\"]",
      );
      if (closeButton) {
        closeButton.click();
      } else {
        overlay.style.display = "none";
      }
      if (tvUIEnabled && tvRestoreFocusElement && tvElementVisible(tvRestoreFocusElement)) {
        window.setTimeout(() => focusTVElement(tvRestoreFocusElement), 0);
      }
      return true;
    }

    if (document.querySelector('.action-more-toggle[aria-expanded="true"]')) {
      closeSongActionMenus();
      return true;
    }
    if (document.querySelector(".song-list-tools-popover:not([hidden])")) {
      closeSongListTools();
      return true;
    }
    const speed = document.querySelector('.player-speed-btn[aria-expanded="true"]');
    if (speed) {
      speed.click();
      return true;
    }
    const player = window.ap;
    if (player?.container?.matches(".aplayer-fixed:not(.aplayer-narrow)")) {
      player.setMode("mini");
      return true;
    }
    return false;
  }

  window.__musicDlHandleBack = handleBack;
  // Keep TV focus navigation and remote Escape on the same layer as Android Back.
  if (window.__musicDlTVHandleKey) {
    window.getActiveTVOverlay = topOverlay;
    window.closeTVTopLayer = handleBack;
  }

  const panel = document.getElementById('settings-panel-download');
  if (!panel || document.getElementById('android-downloads')) return;
  const presets = document.getElementById('setting-download-dir-preset');
  for (const option of Array.from(presets?.options || [])) {
    if (/^(PC |Docker )/.test(option.textContent)) option.remove();
  }
  panel.querySelector('[onclick="pickDownloadFolder()"]')?.remove();
  const hint = document.getElementById('setting-download-dir-hint');
  if (hint) hint.textContent = '选择手机音乐或下载目录，也可手动输入有写入权限的路径。';
  const link = document.createElement('a');
  link.id = 'android-downloads';
  link.className = 'btn-pill';
  link.href = 'musicdl://downloads';
  link.textContent = 'Android 存储权限与 FFmpeg';
  panel.prepend(link);
})();
