const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const test = require("node:test");
const vm = require("node:vm");
const { webcrypto } = require("node:crypto");

const read = file => readFileSync(join(__dirname, "../../..", file), "utf8");
const app = read("internal/web/templates/static/js/app.js");
const android = "desktop_app/android/src/main/assets/";
const playerCode = app.slice(app.indexOf("function buildDownloadRequestURL("), app.indexOf("function buildDownloadURL("))
  + app.slice(app.indexOf("function syncSongToAPlayer("), app.indexOf("function switchSource("));

for (const ios of [false, true]) {
  test((ios ? "iOS" : "Android") + " syncs an edited next song without rewinding playback", async () => {
    const commands = [], listeners = {};
    const list = {
      index: 0, audios: [],
      clear() { listeners.listclear(); this.audios = []; },
      add(items) { listeners.listadd(); this.audios.push(...items); },
      switch(index) { listeners.listswitch({index}); this.index = index; },
    };
    const ap = {
      list, audio: Object.assign(new EventTarget(), {volume: 1, playbackRate: 1}),
      options: {loop: "all"}, on(name, fn) { listeners[name] = fn; }, paused: false,
    };
    let page, saves = 0;
    const window = {
      webkit: {messageHandlers: {musicdl: {postMessage(message) {
        page = message.id;
        commands.push(JSON.parse(message.text));
      }}}},
      MusicDLNative: {postMessage(message) { commands.push(JSON.parse(message)); }},
    };
    const context = vm.createContext({
      window, ap, crypto: webcrypto, navigator: {}, performance, Event, queueMicrotask, clearTimeout,
      document: {hidden: true, querySelector: () => null, addEventListener() {}},
      API_ROOT: "/music", URLSearchParams, serializeSongExtra: () => "",
      lyricURLsForPlayback: () => ({line: "", auto: ""}), schedulePlaybackSessionSave() { saves++; },
    });
    vm.runInContext(read(ios ? "desktop_app/apple/iOS/ios-bridge.js" : android + "native-player.js"), context);
    vm.runInContext(playerCode, context);
    window.musicDlAttachPlayer(ap);
    assert.deepEqual(commands.shift(), {ready: true});
    const send = delta => {
      const state = {seq: 0, position: 24000, duration: 60000, buffered: 0, play: true, playing: true, ...delta};
      if (ios) window.MusicDLNative(page, state);
      else window.MusicDLNative.onmessage({data: JSON.stringify(state)});
    };
    // IDs are only unique within a source.
    const original = ["other", "fixture"].map(source => ({
      custom_id: "B", source, original_source: source, url: context.buildStreamURL("B", source),
    }));
    send({index: 0, queue: structuredClone(original)});
    context.syncSongToAPlayer("B", {id: "C", name: "New", source: "alt"}, "fixture");
    await Promise.resolve();
    assert.equal(saves, 1);
    assert.equal(commands.length, 1);
    const [edit] = commands;
    assert.deepEqual(Object.keys(edit).sort(), ["queue", "seq"]);
    assert.deepEqual(edit.queue[0], original[0]);
    assert.equal(edit.queue[1].original_source, "alt");
    assert.match(edit.queue[1].url, /id=C&source=alt/);
    send({index: 1, seq: edit.seq, position: 0});
    await Promise.resolve();
    assert.equal(list.audios[list.index].custom_id, edit.queue[1].custom_id);
    assert.equal(commands.length, 1);
  });
}

test("Android prompts only for shared downloads, and rechecks after authorization", () => {
  const window = {visibleTVOverlays() {}, musicDlSharedStorageGranted: false};
  let prompts = 0;
  const document = {
    getElementById: () => null,
    createElement: () => ({
      querySelector() { return this; }, setAttribute() {}, addEventListener() {}, showModal() { prompts++; },
    }),
    body: {appendChild() {}},
  };
  vm.runInNewContext(read(android + "android-ui.js"), {window, document});
  const check = window.musicDlCheckDownloadAccess;
  check({downloadDir: "private/music"});
  check({webdavEnabled: true, webdavDirectOnly: true, webdavUrl: "https://dav.example"});
  assert.equal(prompts, 0);
  for (const downloadDir of ["data/downloads", "/sdcard/Music", "/storage/emulated/0/Music"]) {
    assert.throws(() => check({downloadDir}), /共享目录/);
  }
  window.musicDlSharedStorageGranted = true;
  check({downloadDir: "data/downloads"});
  assert.equal(prompts, 3);
});

test("Android suspends only view timers and refreshes once on return", () => {
  const source = app.slice(app.indexOf("function startViewRefresh("), app.indexOf("startViewRefresh(() =>"));
  for (const hidden of [false, true]) {
    const document = Object.assign(new EventTarget(), {hidden});
    const timers = new Map();
    let id = 0, updates = 0;
    const window = {
      MusicDLNative: {},
      setInterval(fn) { timers.set(++id, fn); return id; },
      clearInterval(key) { timers.delete(key); },
    };
    const start = vm.runInNewContext(source + "\nstartViewRefresh", {window, document});
    const playback = window.setInterval(() => {}, 500);
    start(() => updates++, 500);
    assert.equal(timers.size, hidden ? 1 : 2);
    for (let cycle = 1; cycle <= 3; cycle++) {
      document.hidden = true;
      document.dispatchEvent(new Event("visibilitychange"));
      assert.deepEqual([...timers.keys()], [playback]);
      document.hidden = false;
      document.dispatchEvent(new Event("visibilitychange"));
      document.dispatchEvent(new Event("visibilitychange"));
      assert.equal(updates, cycle);
      assert.equal(timers.size, 2);
    }
  }
});
