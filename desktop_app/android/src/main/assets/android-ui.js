// Installed on local pages independently of the optional native playback bridge.
(() => {
  if (typeof window.visibleTVOverlays !== 'function') return;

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
  const link = document.createElement('a');
  link.id = 'android-downloads';
  link.className = 'btn-pill';
  link.href = 'musicdl://downloads';
  link.textContent = 'Android 存储权限与 FFmpeg';
  panel.prepend(link);
})();
