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
  audio.dispatchEvent(new Event("playing"));
  assert.equal(clock().rate, 1.5);
  audio.paused = true;
  audio.currentTime = 8;
  audio.dispatchEvent(new Event("seeked"));
  assert.equal(clock().time, 8000);
  assert.equal(clock().rate, 0);
  lyrics.track([{ start: 0, lines: [{ text: "纯音乐 / 无歌词" }] }]);
  audio.dispatchEvent(new Event("timeupdate"));
  assert.equal(messages.at(-1), "lyrics|clear");
  vm.runInNewContext(bridge, ctx);
  ctx.window.musicDlDesktopLyrics.attach(audio, () => {});
  assert.equal(messages.at(-1), "lyrics|settings|1|1");
});

test("desktop view renders plain text, highlights timed words and resets on seek or stop", () => {
  let receive;
  const visibility = [];
  const line = {
    style: {}, children: [], offsetWidth: 300,
    appendChild(child) { this.children.push(child); },
    replaceChildren() { this.children = []; this.textContent = ""; },
  };
  const ctx = {
    window: {
      chrome: { webview: { addEventListener: (_, cb) => { receive = data => cb({ data }); } } },
      ipc: { postMessage: msg => visibility.push(msg) },
      addEventListener() {},
    },
    innerWidth: 900,
    document: {
      getElementById: () => line,
      createElement: () => ({ style: { setProperty(key, value) { this[key] = value; } } }),
    },
    cancelAnimationFrame() {},
    requestAnimationFrame() { throw Error("paused frame should not animate"); },
  };
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], ctx);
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
  assert.equal(line.textContent, "<b>plain</b>");
  seek(0);
  assert.equal(visibility.at(-1), "hide");
  seek(4500);
  receive({ stop: true });
  assert.equal(line.children.length, 0);
  assert.equal(visibility.at(-1), "hide");
});
