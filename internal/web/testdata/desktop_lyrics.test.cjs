const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const read = file => fs.readFileSync(path.resolve(__dirname, file), "utf8");
const bridge = read("../../../desktop/src/lyrics_bridge.js");
const html = read("../../../desktop/src/lyrics.html");
const app = read("../templates/static/js/app.js");

function fixture() {
  const messages = [], storage = new Map();
  const window = {
    ipc: { postMessage: msg => messages.push(msg) },
    addEventListener() {},
  };
  window.top = window;
  const ctx = {
    window, location: { protocol: "http:" },
    localStorage: {
      getItem: key => storage.get(key),
      setItem: (key, value) => storage.set(key, value),
    },
    document: { getElementById: () => null },
  };
  vm.runInNewContext(bridge, ctx);
  const audio = Object.assign(new EventTarget(), { currentTime: 1, playbackRate: 1.5 });
  const lyrics = window.musicDlDesktopLyrics;
  lyrics.attach(audio, () => {});
  return { lyrics, messages, audio, ctx };
}

test("desktop lyric preferences and playback clock only run when needed", () => {
  const { lyrics, messages, audio, ctx } = fixture();
  assert.equal(lyrics.enabled, false);
  lyrics.setEnabled(true);
  lyrics.toggleLock();
  lyrics.track([{ start: 0, lines: [{ text: "A" }] }]);
  audio.dispatchEvent(new Event("timeupdate"));
  assert.deepEqual(messages, [
    "lyrics|settings|0|0", "lyrics|settings|1|0", "lyrics|settings|1|1", "lyrics|available",
  ]);
  lyrics.setActive(true);
  const clock = () => JSON.parse(messages.at(-1).slice("lyrics|data|".length));
  assert.equal(clock().time, 1000);
  assert.equal(clock().rate, 1.5);
  audio.dispatchEvent(new Event("waiting"));
  assert.equal(clock().rate, 0);
  assert.equal(clock().playing, true);
  audio.dispatchEvent(new Event("playing"));
  assert.equal(clock().rate, 1.5);
  audio.paused = true;
  audio.currentTime = 8;
  audio.dispatchEvent(new Event("seeked"));
  assert.equal(clock().time, 8000);
  assert.equal(clock().playing, false);
  assert.equal(clock().rate, 0);
  lyrics.track([{ start: 0, lines: [{ text: "纯音乐 / 无歌词" }] }]);
  audio.dispatchEvent(new Event("timeupdate"));
  assert.equal(messages.at(-1), "lyrics|clear");
  vm.runInNewContext(bridge, ctx);
  ctx.window.musicDlDesktopLyrics.attach(audio, () => {});
  assert.equal(messages.at(-1), "lyrics|settings|1|1");
});

test("the Go shell receives the same clock, lyrics and settings without Rust IPC", () => {
  const { lyrics, ctx, audio } = fixture();
  const messages = [];
  delete ctx.window.ipc;
  ctx.window.musicDlLyricsMessage = msg => messages.push(msg);
  lyrics.setEnabled(true);
  lyrics.toggleLock();
  const groups = [{ start: 0, lines: [{ text: "A" }] }];
  lyrics.track(groups);
  lyrics.setActive(true);
  assert.deepEqual(messages.slice(0, 3), ["settings|1|0", "settings|1|1", "available"]);
  assert.deepEqual(JSON.parse(messages[3].slice(5)).groups, groups);
  assert.equal(JSON.parse(messages[4].slice(5)).time, audio.currentTime * 1000);
  lyrics.track(null);
  assert.equal(messages.at(-1), "clear");
});

test("desktop-only style changes persist on save and stay separate from shared colors", () => {
  const { lyrics, ctx, messages } = fixture();
  const inputs = Object.entries({ base: "#ffffff", stroke: "#000000", outline: "0", opacity: "100", backdrop: "0" })
    .map(([lyricsStyle, defaultValue]) => ({
      dataset: { lyricsStyle }, defaultValue, type: defaultValue.startsWith("#") ? "color" : "range",
      get valueAsNumber() { return Number(this.value); },
    }));
  ctx.document.querySelectorAll = () => inputs;
  lyrics.style({});
  inputs[2].value = "1.5";
  inputs[3].value = "60";
  inputs[4].value = "35";
  lyrics.saveStyle();
  inputs[2].value = "3";
  vm.runInNewContext(bridge, ctx);
  const restored = ctx.window.musicDlDesktopLyrics;
  restored.style({ color: "#123456" });
  restored.setEnabled(true);
  restored.track([{ lines: [{ text: "A" }] }]);
  restored.setActive(true);
  assert.deepEqual(JSON.parse(messages.at(-1).slice("lyrics|data|".length)).appearance, {
    base: "#ffffff", stroke: "#000000", outline: 1.5, opacity: 60, backdrop: 35, color: "#123456",
  });
});

function overlayFixture() {
  let receive;
  const messages = [];
  const listeners = {}, captures = [];
  const style = () => ({ setProperty(key, value) { this[key] = value; } });
  const panel = { style: style(), offsetWidth: 300, offsetHeight: 42 };
  const toggle = { dataset: {}, setAttribute(k, v) { this[k] = v; } };
  const controls = {
    hidden: true,
    contains: target => target === toggle,
    addEventListener(name, listener) { this[name] = listener; },
  };
  const line = {
    style: style(), children: [],
    appendChild(child) { this.children.push(child); },
    replaceChildren() { this.children = []; this.textContent = ""; },
  };
  const ctx = {
    window: {
      chrome: { webview: { addEventListener: (_, cb) => { receive = data => cb({ data }); } } },
      ipc: { postMessage: msg => messages.push(msg) },
      addEventListener(name, listener) { listeners[name] = listener; },
    },
    innerWidth: 900, innerHeight: 100,
    devicePixelRatio: 1.5,
    document: {
      documentElement: { setPointerCapture(id) { captures.push(id); } },
      body: { style: style() },
      getElementById: id => ({ line, panel, controls, toggle })[id],
      createElement: () => ({ style: style(), dataset: {} }),
    },
    cancelAnimationFrame() {},
    requestAnimationFrame() { throw Error("paused frame should not animate"); },
  };
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], ctx);
  const emit = (name, overrides = {}) => listeners[name]({
    pointerId: 7, button: 0, buttons: 1, isPrimary: true,
    clientX: 100, clientY: 25, screenX: -450, screenY: 120,
    ...overrides,
  });
  return { receive, messages, line, panel, controls, toggle, emit, captures };
}

test("click toggles controls, buttons cannot drag, and lock or stop dismisses controls", () => {
  const { receive, controls, emit, toggle, captures, messages } = overlayFixture();
  const click = () => { emit("pointerdown"); emit("pointerup"); };
  click();
  assert.equal(controls.hidden, false);
  emit("pointerdown", { target: toggle });
  emit("pointermove", { screenX: 200 });
  emit("pointerup");
  assert.deepEqual(captures, [7]);
  receive({ time: 0, at: Date.now(), rate: 0, playing: true });
  assert.equal(toggle.title, "暂停");
  receive({ time: 0, at: Date.now(), rate: 0, playing: false });
  assert.equal(toggle["aria-label"], "播放");
  const commands = ["previous", "toggle", "next", "lock", "close"];
  for (const action of commands) {
    if (controls.hidden) click();
    controls.click({ target: { closest: () => ({ dataset: { action } }) } });
  }
  assert.deepEqual(messages, ["ready", ...commands]);
  assert.equal(controls.hidden, true);
  for (const data of [{ locked: true }, { stop: true }]) {
    click();
    receive(data);
    assert.equal(controls.hidden, true);
  }
});

test("desktop view renders plain text, highlights timed words and resets on seek or stop", () => {
  const { receive, messages, line } = overlayFixture();
  const start = app.indexOf("const KaraokeLyrics =");
  const end = app.indexOf("window.KaraokeLyrics = KaraokeLyrics;", start);
  const parsed = vm.runInNewContext(app.slice(start, end) +
    'KaraokeLyrics.parse("[00:01.00]<b>plain</b>\\n[00:04.00]<00:04.00>A<00:06.00>B<00:08.00>")');
  receive({ groups: parsed.groups });
  const seek = time => receive({ time, rate: 0, at: Date.now() });
  seek(5000);
  assert.equal(line.children[0].style["--progress"], "50%");
  assert.equal(line.children[1].style["--progress"], "0%");
  seek(2000);
  assert.equal(line.children[0].textContent, "<b>plain</b>");
  assert.ok(Math.abs(parseFloat(line.children[0].style["--progress"]) - 100 / 3) < 0.01);
  seek(0);
  assert.equal(messages.at(-1), "hide");
  seek(4500);
  receive({ stop: true });
  assert.equal(line.children.length, 0);
  assert.equal(messages.at(-1), "hide");
});

test("clicks, small movements and unrelated pointers never start a window drag", () => {
  const { emit, captures, messages } = overlayFixture();
  emit("pointerdown", { button: 2 });
  emit("pointerdown", { isPrimary: false });
  emit("pointerdown");
  emit("pointermove", { screenX: -448, screenY: 121 });
  emit("pointermove", { pointerId: 9, screenX: 100 });
  emit("pointerup");
  emit("pointermove", { screenX: 100 });
  assert.deepEqual(captures, [7]);
  assert.deepEqual(messages, ["ready"]);
});

test("drag keeps the original scaled grab point across lyric changes and stops on release or capture loss", () => {
  for (const end of ["pointerup", "pointercancel", "lostpointercapture", "pointermove"]) {
    const { emit, receive, line, messages } = overlayFixture();
    receive({ groups: ["A", "B"].map((text, start) => ({ start, lines: [{ text }] })) });
    receive({ time: 0, rate: 0, at: Date.now() });
    emit("pointerdown");
    emit("pointermove", { screenX: -400, clientX: 150 });
    receive({ time: 1, rate: 0, at: Date.now() });
    assert.equal(line.textContent, "B");
    emit("pointermove", { screenX: -450, clientX: 50 });
    emit(end, { buttons: 0 });
    emit("pointermove", { screenX: -300 });
    assert.deepEqual(messages.filter(m => m.startsWith("drag")), ["drag|150|38", "drag|150|38"]);
  }
});
