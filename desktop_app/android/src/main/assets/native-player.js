// APlayer owns the controls and lyrics. Only the native player opens the stream.
function bindAPlayer(ap, send) {
  Object.defineProperty(navigator, 'mediaSession', { configurable: true, value: null });
  const { audio, list } = ap;
  const emit = event => audio.dispatchEvent(new Event(event));
  let ready = false, applying = false, scheduled = false;
  let pending = {}, urls = [];
  let src = '', duration = 0, position = 0, buffered = 0, paused = true;
  let metadata = false, wasPlaying = false, wasPaused = true, lastError = '';
  let lyrics = !!window.musicDlBluetoothLyricEnabled;
  const mode = () => ap.options.loop === 'one' ? 2 : ap.options.order === 'random' ? 1 : 0;
  const volume = () => audio.muted ? 0 : audio.volume;
  const settings = () => ({ lyrics, speed: audio.playbackRate, volume: volume(), mode: mode() });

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
      pending.queue = list.audios;
      pending.index = list.index;
    }
    send(pending);
    pending = {};
  }

  for (const event of ['listadd', 'listremove', 'listclear']) ap.on(event, () => change({}, true));
  ap.on('listswitch', ({ index }) => change({ index }, urls[index] !== list.audios[index]?.url));
  audio.addEventListener('volumechange', () => change({ volume: volume() }));
  audio.addEventListener('ratechange', () => change({ speed: audio.playbackRate }));
  for (const name of ['order', 'loop']) {
    let value = ap.options[name];
    Object.defineProperty(ap.options, name, {
      configurable: true, get: () => value, set(next) { value = next; change({ mode: mode() }); },
    });
  }
  Object.defineProperty(window, 'musicDlBluetoothLyricEnabled', {
    configurable: true, get: () => lyrics, set(value) { lyrics = !!value; change({ lyrics }); },
  });
  const label = document.querySelector('label[for="setting-bluetooth-lyric"]');
  const title = label?.querySelector('.setting-toggle-text');
  if (title && label.nextElementSibling) {
    title.textContent = '锁屏 / 蓝牙歌词';
    label.nextElementSibling.textContent = '开启后，当前歌词将显示在系统媒体标题中，通知栏、锁屏和部分蓝牙设备均可看到。';
  }

  function seek(seconds) {
    if (applying || !Number.isFinite(seconds)) return;
    position = Math.max(0, seconds);
    change({ position: Math.round(position * 1000) });
    emit('seeked');
  }
  Object.defineProperties(audio, {
    src: { get: () => src, set(value) {
      src = value;
      position = buffered = 0;
      duration = Number(list.audios[list.index]?.duration) || 0;
      metadata = false;
    } },
    currentSrc: { get: () => src },
    currentTime: { get: () => position, set: seek },
    duration: { get: () => duration },
    readyState: { get: () => wasPlaying ? 4 : duration > 0 ? 1 : 0 },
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
      if (!applying) { paused = true; change({ play: false }); }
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
      wasPlaying = false;
      wasPaused = paused = true;
      return;
    }
    const switched = initial || state.index !== list.index;
    if (switched) list.switch(state.index);
    const previous = position;
    position = state.position / 1000;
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
    if (Math.abs(previous - position) > 1.8) emit('seeked');
    emit('timeupdate');
    emit('progress');
    if (state.error && lastError !== state.error) ap.notice('播放失败：' + state.error);
    lastError = state.error;
  }

  return state => {
    if (scheduled) return;
    if (state.rejected) {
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
    applying = true;
    try { render(state, initial); } finally { applying = false; }
  };
}

// AndroidX binds the reply channel to this document.
window.musicDlAttachPlayer = ap => {
  const port = window.MusicDLNative;
  let seq = 0;
  const render = bindAPlayer(ap, command => {
    port.postMessage(JSON.stringify({ ...command, seq: ++seq }));
  });
  port.onmessage = ({ data }) => {
    const state = JSON.parse(data);
    if (state.seq >= seq) render(state);
  };
  port.postMessage('{"ready":true}');
};
