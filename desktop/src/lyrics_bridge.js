// Shared by the Go and Rust Windows players.
(() => {
  if (window !== window.top || location.protocol !== "http:") return;
  const key = "musicdl:desktopLyrics";
  let enabled = localStorage.getItem(key) === "1";
  let locked = localStorage.getItem(key + ":locked") === "1";
  let audio, refresh, appearance;
  let waiting = false;
  let groups = null;
  let active = false;

  function send(message) {
    if (window.musicDlLyricsMessage) window.musicDlLyricsMessage(message);
    else window.ipc.postMessage("lyrics|" + message);
  }

  function syncSettings() {
    send("settings|" + Number(enabled) + "|" + Number(locked));
    const input = document.getElementById("setting-desktop-lyrics");
    if (input) input.checked = enabled;
  }

  function clock() {
    if (!active || !audio || !groups) return;
    send("data|" + JSON.stringify({
      time: audio.currentTime * 1000,
      playing: !audio.paused && !audio.ended,
      rate: audio.paused || audio.ended || audio.seeking || waiting ? 0 : audio.playbackRate,
      at: Date.now(),
    }));
  }

  window.musicDlDesktopLyrics = {
    get enabled() { return enabled; },
    setEnabled(value) {
      if (enabled === value) return;
      enabled = value;
      localStorage.setItem(key, enabled ? "1" : "0");
      groups = null;
      syncSettings();
      refresh?.();
    },
    toggleLock() {
      locked = !locked;
      localStorage.setItem(key + ":locked", locked ? "1" : "0");
      syncSettings();
    },
    attach(player, sync) {
      audio = player;
      refresh = sync;
      for (const name of ["timeupdate", "play", "playing", "pause", "seeking", "seeked",
                          "ratechange", "waiting", "ended", "loadedmetadata"]) {
        audio.addEventListener(name, () => {
          if (name === "waiting") waiting = true;
          if (name === "playing" || name === "loadedmetadata") waiting = false;
          clock();
        });
      }
      syncSettings();
    },
    style(value) {
      appearance = { ...value };
      // HTML range and color controls normalize stored values before use.
      for (const input of document.querySelectorAll("[data-lyrics-style]")) {
        const name = input.dataset.lyricsStyle;
        input.value = localStorage.getItem(key + ":" + name) ?? input.defaultValue;
        appearance[name] = input.type === "range" ? input.valueAsNumber : input.value;
      }
      if (active) send("data|" + JSON.stringify({ appearance }));
    },
    saveStyle() {
      for (const input of document.querySelectorAll("[data-lyrics-style]")) {
        localStorage.setItem(key + ":" + input.dataset.lyricsStyle, input.value);
      }
    },
    track(next) {
      if (!enabled || groups === next) return;
      // The lyric endpoints return a timestamped placeholder for missing lyrics.
      const missing = next?.length === 1 && next[0].lines[0]?.text === "纯音乐 / 无歌词";
      groups = next?.length && !missing ? next : null;
      send(groups ? "available" : "clear");
      if (active && groups) this.setActive(true);
    },
    setActive(value) {
      active = value;
      if (!active || !groups) return;
      send("data|" + JSON.stringify({ groups, appearance }));
      clock();
    },
  };
  window.addEventListener("pagehide", () => send("clear"));
})();
