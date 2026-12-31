// WKWebView replies may arrive after navigation. Only the originating page accepts them.
(() => {
  // APlayer owns the controls and lyrics. Only the native player opens the stream.
  function bindAPlayer(ap, send) {
    Object.defineProperty(navigator, 'mediaSession', { configurable: true, value: null });
    const { audio, list } = ap;
    const emit = event => audio.dispatchEvent(new Event(event));
    let ready = false, applying = false, scheduled = false;
    let pending = {}, urls = [];
    let src = '', duration = 0, position = 0, buffered = 0, paused = true;
    // Native snapshots are sparse. Read the clock on demand, without a JS timer
    // or any additional bridge traffic. Never run indefinitely after a lost reply.
    const maxClockGap = 1500; // ms, also covers 0.5x playback on iOS
    let anchor = 0, rate = 0, correction = 0, lineTimer = 0;
    function currentTime(now = performance.now()) {
      if (!rate) return position;
      const elapsed = Math.min(maxClockGap, Math.max(0, now - anchor));
      const time = position + elapsed * rate / 1000 + correction * Math.max(0, 1 - elapsed / 250);
      return duration > 0 ? Math.min(time, duration) : time;
    }
    function setClock(seconds, speed = 0, now = performance.now(), offset = 0) {
      clearTimeout(lineTimer);
      position = seconds;
      anchor = now;
      rate = speed;
      correction = offset;
    }

    // APlayer uses timeupdate for plain LRC. Wake once at the next line boundary
    // rather than producing extra timeupdate events for every page listener.
    function scheduleLine() {
      if (!rate || document.hidden || ap.disableTimeupdate ||
          document.body.classList.contains('karaoke-lyrics-active') ||
          document.body.classList.contains('vg-open') ||
          ap.template.lrcWrap?.classList.contains('aplayer-lrc-hide')) return;
      const next = ap.lrc?.current?.[ap.lrc.index + 1]?.[0];
      if (!Number.isFinite(next)) return;
      const now = performance.now();
      const delay = (next - currentTime(now)) * 1000 / rate;
      if (delay <= 0 || now - anchor + delay > maxClockGap) return;
      lineTimer = setTimeout(() => {
        if (document.hidden || ap.disableTimeupdate) return;
        ap.lrc.update();
        scheduleLine();
      }, Math.max(16, Math.ceil(delay)));
    }

    let metadata = false, wasPlaying = false, wasPaused = true, lastError = '';
    let lyrics = !!window.musicDlBluetoothLyricEnabled;
    const mode = () => ap.options.loop === 'one' ? 2 : ap.options.order === 'random' ? 1 : 0;
    const volume = () => audio.muted ? 0 : audio.volume;
    let normalize = false;
    window.musicDlSetNormalization = enabled => {
      if (normalize === enabled) return;
      normalize = enabled;
      change({ normalize });
    };
    const settings = () => ({ lyrics, normalize, speed: audio.playbackRate, volume: volume(), mode: mode() });

    // APlayer emits list events before it mutates the array. Coalesce the full operation.
    function change(delta, listChanged = false) {
      if (applying) return;
      Object.assign(pending, delta);
      if (listChanged) pending.queue = true;
      if (ready && !scheduled) {
        scheduled = true;
        queueMicrotask(flush);
      }
    }
    function flush() {
      scheduled = false;
      if (pending.queue) {
        urls = list.audios.map(t => t.url);
        if (pending.queue !== 'edit') pending.index = list.index;
        pending.queue = list.audios;
      }
      send(pending);
      pending = {};
    }

    // In-place edits don't fire list events. Leave the native cursor alone
    // if a headset skip overtook the last WebView snapshot.
    window.musicDlSyncQueue = () => {
      if (!pending.queue) change({ queue: 'edit' });
    };
    for (const event of ['listadd', 'listremove', 'listclear']) ap.on(event, () => change({}, true));
    ap.on('listswitch', ({ index }) => change({ index }, urls[index] !== list.audios[index]?.url));
    audio.addEventListener('volumechange', () => change({ volume: volume() }));
    audio.addEventListener('ratechange', () => {
      if (rate && rate !== audio.playbackRate) setClock(currentTime(), audio.playbackRate);
      change({ speed: audio.playbackRate });
    });
    for (const name of ['order', 'loop']) {
      let value = ap.options[name];
      Object.defineProperty(ap.options, name, {
        configurable: true, get: () => value, set(next) { value = next; change({ mode: mode() }); },
      });
    }
    Object.defineProperty(window, 'musicDlBluetoothLyricEnabled', {
      configurable: true, get: () => lyrics, set(value) { lyrics = !!value; change({ lyrics }); },
    });

    function seek(seconds) {
      if (applying || !Number.isFinite(seconds)) return;
      setClock(Math.max(0, seconds));
      change({ position: Math.round(position * 1000) });
      emit('seeked');
    }
    Object.defineProperties(audio, {
      src: { get: () => src, set(value) {
        src = value;
        setClock(0);
        buffered = 0;
        duration = Number(list.audios[list.index]?.duration) || 0;
        metadata = false;
      } },
      currentSrc: { get: () => src },
      currentTime: { get: currentTime, set: seek },
      duration: { get: () => duration },
      readyState: { get: () => rate ? 4 : duration > 0 ? 1 : 0 },
      paused: { get: () => paused },
      buffered: { get: () => ({ length: buffered > 0 ? 1 : 0, start: () => 0, end: () => buffered }) },
      fastSeek: { value: seek },
      play: { value() {
        if (!applying && list.audios.length) {
          paused = false;
          change({ play: true, ...settings() });
        }
        return Promise.resolve();
      } },
      pause: { value() {
        if (!applying) {
          setClock(currentTime());
          paused = true;
          change({ play: false });
        }
      } },
    });

    function render(state, initial) {
      if (initial) {
        pending = {};
        urls = state.queue.map(t => t.url);
        list.clear();
        list.add(state.queue);
      }
      if (!list.audios.length) {
        setClock(0);
        wasPlaying = false;
        wasPaused = paused = true;
        return;
      }
      const switched = initial || state.index !== list.index;
      if (switched) list.switch(state.index);
      const now = performance.now();
      const next = state.position / 1000;
      const speed = state.playing && state.play && !state.error ? state.speed || audio.playbackRate : 0;
      // Blend small delivery jitter over 250 ms. Seeks, stalls, track changes and
      // resuming a suspended WebView must take the native position immediately.
      const drift = currentTime(now) - next;
      const smooth = rate && speed && !switched && now - anchor < maxClockGap && Math.abs(drift) < 0.08;
      setClock(next, speed, now, smooth ? drift : 0);
      buffered = state.buffered / 1000;
      const length = state.duration / 1000 || Number(list.audios[state.index]?.duration) || 0;
      const newDuration = duration !== length;
      duration = length;
      paused = !state.play;
      if (paused !== wasPaused || paused !== ap.paused || (switched && !paused)) emit(paused ? 'pause' : 'play');
      if (state.playing && (!wasPlaying || switched)) emit('playing');
      if (!state.playing && wasPlaying && !paused) emit('waiting');
      wasPlaying = state.playing;
      wasPaused = paused;
      if (duration && (!metadata || newDuration)) emit('durationchange');
      if (duration && !metadata) {
        metadata = true;
        // A deferred IndexedDB seek is a real user position, not native feedback.
        queueMicrotask(() => emit('loadedmetadata'));
      }
      if (Math.abs(drift) > 1.8) emit('seeked');
      emit('timeupdate');
      scheduleLine();
      emit('progress');
      if (state.error && lastError !== state.error) ap.notice('播放失败：' + state.error);
      lastError = state.error;
    }

    return state => {
      if (scheduled) return;
      if (state.rejected) {
        setClock(currentTime());
        paused = true;
        ap.setUIPaused();
        ap.notice('无法启动原生播放，请检查播放地址或重新加载页面');
        return;
      }
      const initial = Array.isArray(state.queue);
      if (initial) {
        ready = true;
        // IndexedDB can finish before the service binds. Its automatic pause must not
        // overwrite a live session when returning from the notification or refreshing.
        if (!state.queue.length || pending.play === true) {
          change(settings(), list.audios.length > 0);
          return;
        }
      }
      const syncGain = initial && pending.normalize !== undefined;
      applying = true;
      try { render(state, initial); } finally { applying = false; }
      if (syncGain) change({ normalize });
    };
  }

  const id = Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-');
  const post = command => window.webkit.messageHandlers.musicdl.postMessage({ id, text: JSON.stringify(command) });
  window.musicDlAttachPlayer = ap => {
    let seq = 0;
    const render = bindAPlayer(ap, command => post({ ...command, seq: ++seq }));
    window.MusicDLNative = (page, state) => {
      if (page === id && state.seq >= seq) render(state);
    };
    post({ ready: true });
    // iOS ignores writes to HTMLMediaElement.volume. Translate APlayer's
    // virtual element volume into a gain for AVPlayer, not system volume.
    const { audio } = ap;
    let gain = audio.volume;
    Object.defineProperty(audio, 'volume', {
      configurable: true, get: () => gain,
      set(value) {
        if (!Number.isFinite(value) || gain === value) return;
        gain = Math.min(1, Math.max(0, value));
        audio.dispatchEvent(new Event('volumechange'));
      },
    });
  };

  // The app only accepts paths relative to Documents. Keep the native
  // Files action and remove desktop presets before the web settings bind.
  document.addEventListener('DOMContentLoaded', () => {
    const dir = document.getElementById('setting-download-dir');
    if (dir) {
      dir.placeholder = 'Downloads';
      const control = dir.closest('.download-dir-control');
      if (control) {
        control.style.gridTemplateColumns = 'minmax(0, 1fr)';
        control.querySelector('select')?.remove();
        control.querySelector('[onclick="pickDownloadFolder()"]')?.remove();
      }
      const hint = document.getElementById('setting-download-dir-hint');
      if (hint) hint.textContent = '在「文件」App → 浏览 → 我的 iPhone/iPad → MusicDL 中查看。填写相对目录，例如 Downloads 或 Downloads/音乐。';
    }

    if (window.musicDlSetNormalization) {
      const hint = document.getElementById('setting-normalize-playback-volume')
        ?.closest('.setting-item')?.querySelector('.setting-hint');
      if (hint) hint.textContent = '由原生播放器自动均衡音量，不支持分析的音源保持原音量。';
    }

    const label = document.querySelector('label[for="setting-bluetooth-lyric"]');
    const title = label?.querySelector('.setting-toggle-text');
    if (title && label.nextElementSibling) {
      title.textContent = '锁屏 / 蓝牙歌词';
      label.nextElementSibling.textContent = '开启后，当前歌词将显示在系统媒体标题中，控制中心、锁屏和部分蓝牙设备均可看到。';
    }

    const style = document.createElement('style');
    style.textContent = '#desktop-lan-settings-section, #auth-float-form { display:none !important; }';
    document.head.appendChild(style);
  }, { once: true });

  // WKWebView has no popup host. A same-origin frame retains the player,
  // session cookie and any files selected for the render.
  window.musicDlOpenRender = url => {
    const dialog = document.createElement('dialog');
    dialog.style.cssText = 'width:100%;height:100%;max-width:none;max-height:none;padding:0;border:0';
    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'btn-pill';
    close.textContent = '返回播放器';
    close.style.cssText = 'position:absolute;top:max(12px,env(safe-area-inset-top));left:12px';
    close.onclick = () => dialog.close();
    const frame = document.createElement('iframe');
    frame.title = '视频导出';
    frame.style.cssText = 'display:block;width:100%;height:100%;border:0';
    frame.src = url;
    dialog.append(frame, close);
    dialog.addEventListener('close', () => {
      dialog.remove();
      delete window.__vgRenderData;
    }, { once: true });
    document.body.appendChild(dialog);
    dialog.showModal();
  };
})();
