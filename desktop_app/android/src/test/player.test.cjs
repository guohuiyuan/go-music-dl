// Run from desktop_app/android after installing jsdom in the ignored build/web-test folder.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { JSDOM, VirtualConsole } = require('../../build/web-test/node_modules/jsdom');
const tick = () => new Promise(resolve => setImmediate(resolve));
const song = id => ({ name: 'track' + id, artist: 'Artist', duration: 180, source: 'local',
  custom_id: String(id), url: `/music/download?id=${id}&source=local&stream=1`, lrc: '' });
function setup(t, ios = false) {
  const dom = new JSDOM('<div id="aplayer"></div>', {url: 'http://127.0.0.1:37777/music/',
    runScripts:'outside-only', virtualConsole: new VirtualConsole().on('jsdomError', e => { throw e; })});
  const w = dom.window;
  let now = 0;
  w.performance.now = () => now;
  t.after(() => w.close());
  // APlayer fetches sidecar lyrics when switching tracks.
  w.XMLHttpRequest = class { open() {} send() {} };
  const out = [];
  let page;
  const postMessage = text => out.push(JSON.parse(text));
  if (ios) {
    w.webkit = { messageHandlers: { musicdl: { postMessage(message) {
      page = message.id;
      postMessage(message.text);
    } } } };
  } else {
    w.MusicDLNative = { postMessage };
  }
  const bridge = ios ? '../apple/iOS/ios-bridge.js' : 'src/main/assets/native-player.js';
  w.eval(fs.readFileSync(bridge, 'utf8'));
  w.eval(fs.readFileSync('../../internal/web/templates/static/vendor/aplayer/APlayer.min.js', 'utf8'));
  const source = fs.readFileSync('../../internal/web/templates/static/js/app.js', 'utf8');
  const init = source.slice(source.indexOf('let ap = null;'), source.indexOf('window.ap = ap;') + 15);
  w.eval('const webSettings = {accentColor:"#abc"};' + init);
  assert.deepEqual(out.shift(), { ready: true });
  const reply = (state, origin = page) => {
    const value = { seq: out.at(-1)?.seq || 0, index: 0, play: true, playing: true,
      duration: 180000, buffered: 75000, position: 0, ...state };
    if (ios) w.MusicDLNative(origin, value);
    else w.MusicDLNative.onmessage({ data: JSON.stringify(value) });
  };
  return { w, ap: w.ap, out, reply, source, advance: ms => { now += ms; } };
}

test('real APlayer: one native operation, no HTML source, seek, remote skip/pause without feedback', async t => {
  const { ap, out, reply } = setup(t);
  reply({ queue: [], play: false });
  await tick();
  const before = out.length;
  ap.list.clear(); ap.list.add([song(1), song(2)]); ap.list.switch(1); ap.play();
  await tick();
  assert.equal(out.length, before + 1);
  assert.equal(out.at(-1).queue.length, 2);
  assert.equal(out.at(-1).index, 1);
  assert.equal(out.at(-1).play, true);
  assert.equal(ap.audio.hasAttribute('src'), false);
  reply({ index: 1, position: 2000 });
  ap.seek(68);
  await tick();
  assert.equal(out.at(-1).position, 68000);
  assert.equal(out.at(-1).queue, undefined);
  const count = out.length;
  reply({ index: 0, position: 5000 });
  reply({ index: 0, position: 5500, play: false, playing: false });
  await tick();
  assert.equal(ap.list.index, 0);
  assert.equal(ap.audio.currentTime, 5.5);
  assert.ok(ap.audio.paused && ap.paused);
  assert.equal(out.length, count);
});

test('live service wins over delayed IndexedDB pause; settings and queue changes propagate', async t => {
  const { ap, out, reply, w } = setup(t, true);
  w.musicDlSetNormalization(true);
  ap.list.add([song(5)]); ap.pause(); ap.seek(21);
  reply({ queue: [song(1),song(2)], index: 1, position: 75000 });
  await tick();
  assert.equal(ap.list.audios[1].name, 'track2');
  assert.equal(ap.audio.currentTime, 75);
  assert.ok(!ap.audio.paused && !ap.paused);
  assert.ok(out.every(cmd => !cmd.queue && cmd.play === undefined && cmd.position === undefined));
  assert.equal(out.at(-1).normalize, true);
  w.musicDlBluetoothLyricEnabled = true;
  w.musicDlSetNormalization(false);
  ap.options.order = 'random'; ap.options.loop = 'all';
  ap.list.add([song(3)]);
  await tick();
  const add = out.at(-1);
  assert.equal(add.mode, 1);
  assert.equal(add.lyrics, true);
  assert.equal(add.normalize, false);
  assert.equal(add.queue.length, 3);
  assert.equal(add.position, undefined);
  ap.list.clear(); await tick();
  assert.deepEqual(out.at(-1).queue, []);
});

test('click before service connection, stale replies, media keys and playback settings', async t => {
  const { ap, out, reply, w } = setup(t);
  ap.list.add([song(1), song(2)]);
  ap.list.switch(1);
  ap.play();
  await tick();
  assert.equal(out.length, 0);
  reply({ queue: [] });
  await tick();
  assert.equal(out.at(-1).index, 1);
  assert.equal(out.at(-1).play, true);
  reply({ index: 1 });
  ap.pause();
  await tick();
  assert.equal(out.at(-1).play, false);
  reply({ seq: 1, index: 0 });
  assert.equal(ap.list.index, 1);
  assert.ok(ap.audio.paused);
  reply({ index: 0, position: 35000 });
  assert.equal(ap.audio.currentTime, 35);
  assert.ok(!ap.paused);
  ap.audio.playbackRate = 1.5;
  ap.audio.dispatchEvent(new w.Event('ratechange'));
  ap.options.loop = 'one';
  await tick();
  assert.equal(out.at(-1).speed, 1.5);
  assert.equal(out.at(-1).mode, 2);
});

test('native clock interpolates at the actual speed, corrects jitter and stops on stalls', async t => {
  const { ap, reply, advance, out, w } = setup(t);
  reply({ queue: [song(1), song(2)], position: 10000 });
  await tick();
  const sent = out.length;
  const at = seconds => assert.ok(Math.abs(ap.audio.currentTime - seconds) < 1e-6,
    `expected ${seconds}, got ${ap.audio.currentTime}`);
  for (let i = 1; i <= 5; i++) { advance(100); at(10 + i / 10); }
  reply({ position: 10470 }); // Late delivery should not rewind the highlight.
  at(10.5);
  advance(250); at(10.72);
  reply({ position: 10720, speed: 1.5 });
  advance(200); at(11.02);
  reply({ position: 11030, playing: false });
  advance(600); at(11.03);
  reply({ position: 11030, speed: 0.5 });
  advance(200); at(11.13);
  reply({ index: 1, position: 0 });
  advance(200); at(0.2);
  advance(30000); at(1.5); // No unbounded drift while the bridge is suspended.
  reply({ index: 1, position: 30200 });
  at(30.2);
  assert.equal(out.length, sent);
  ap.audio.playbackRate = 2;
  ap.audio.dispatchEvent(new w.Event('ratechange'));
  advance(100); at(30.4);
  ap.seek(45);
  advance(100); at(45);
  await tick();
  reply({ index: 1, position: 45000, speed: 2 });
  advance(100); at(45.2);
  ap.pause();
  advance(200); at(45.2);
  await tick();
  reply({ index: 1, position: 179900 });
  advance(300); at(180);
});

test('plain LRC advances between native snapshots and cancels its next line on pause', t => {
  const { ap, w, reply, advance } = setup(t, true);
  Object.defineProperty(w.document, 'hidden', { value: false });
  reply({ queue: [song(1)] });
  ap.lrc.current = ap.lrc.parse('[00:00.00]first\n[00:00.20]second\n[00:00.40]third');
  ap.lrc.index = 0;
  ap.lrc.container.innerHTML = '<p class="aplayer-lrc-current">first</p><p>second</p><p>third</p>';
  const timers = [];
  w.setTimeout = (fn, ms) => timers.push({ fn, ms });
  w.clearTimeout = id => { if (id) timers[id - 1] = null; };
  reply({ position: 0, speed: 2 });
  assert.equal(timers[0].ms, 100);
  advance(100); timers[0].fn();
  assert.equal(ap.lrc.index, 1);
  assert.equal(timers[1].ms, 100);
  reply({ position: 200, playing: false, play: false });
  assert.equal(timers[1], null);
});

const sample = '[00:01.00]one[00:01.50]two\n[00:02.00]three[00:02.50]four\n[00:03.00]end';
function lyricsPage(t) {
  const ctx = setup(t);
  const { w, source } = ctx;
  ctx.reply({ queue: [song(1)], position: 1100 });
  const script = source.slice(source.indexOf('const KaraokeLyrics ='), source.indexOf('// APlayer Config.'));
  w.eval('const ap = window.ap, floatingLyricsEnabled = () => true, playbackLyricsEnabled = floatingLyricsEnabled, escapeHTML = String;' + script);
  w.fetch = async () => ({ ok: true, text: async () => sample });
  let frame = 0, pending = new Map();
  Object.defineProperty(w.document, 'hidden', { value: false, writable: true });
  w.requestAnimationFrame = fn => { pending.set(++frame, fn); return frame; };
  w.cancelAnimationFrame = id => pending.delete(id);
  return { ...ctx, pending, draw() {
    const callbacks = [...pending.values()];
    pending.clear();
    callbacks.forEach(fn => fn());
  } };
}

test('floating lyrics render one row, repaint only changed words and suspend when hidden', async t => {
  const { w, reply, advance, pending, draw } = lyricsPage(t);
  const doc = w.document;
  await w.KaraokeLyrics.load({ raw_lrc: 'lyrics' });
  const words = doc.querySelectorAll('.karaoke-word');
  assert.equal(words.length, 2);
  assert.equal(words[0].style.getPropertyValue('--karaoke-progress'), '20.000%');
  const observer = new w.MutationObserver(() => {});
  observer.observe(doc.querySelector('.karaoke-lyrics-body'), { attributes: true, subtree: true });
  advance(100); draw();
  assert.equal(words[0].style.getPropertyValue('--karaoke-progress'), '40.000%');
  assert.deepEqual(observer.takeRecords().map(r => r.target), [words[0]]);
  w.KaraokeLyrics.onTimeUpdate();
  assert.equal(observer.takeRecords().length, 0);
  doc.hidden = true;
  doc.dispatchEvent(new w.Event('visibilitychange'));
  assert.equal(pending.size, 0);
  reply({ position: 2200 });
  doc.hidden = false;
  doc.dispatchEvent(new w.Event('visibilitychange'));
  assert.equal(doc.querySelector('.karaoke-group').dataset.index, '1');
  assert.equal(pending.size, 1);
  reply({ position: 0 }); draw();
  assert.equal(doc.querySelector('.karaoke-group'), null);
  w.KaraokeLyrics.hide();
  assert.equal(pending.size, 0);
});

test('detail lyrics mark crossed rows and restore word progress after reverse seeks', t => {
  const { w } = lyricsPage(t);
  w.HTMLElement.prototype.scrollIntoView = () => {};
  w.document.body.insertAdjacentHTML('beforeend', '<div id="vg-lyrics"></div>');
  w.eval(fs.readFileSync('../../internal/web/templates/static/js/videogen.js', 'utf8'));
  w.VideoGen.parseAndSetLyrics(sample);
  const lines = w.document.querySelectorAll('.vg-line');
  w.VideoGen.lyricTimeline(3100);
  assert.ok(lines[0].classList.contains('played') && lines[1].classList.contains('played'));
  w.VideoGen.lyricTimeline(1250);
  assert.equal(w.document.querySelectorAll('.vg-line.played').length, 0);
  assert.equal(w.document.querySelector('.vg-line.active'), lines[0]);
  assert.equal(lines[0].querySelector('.vg-word').style.getPropertyValue('--karaoke-progress'), '50.000%');
  w.VideoGen.lyricTimeline(0);
  assert.equal(w.document.querySelector('.vg-line.active'), null);
});

test('iOS: ignore previous pages and forward virtual volume', async t => {
  const { w, ap, out, reply } = setup(t, true);
  reply({ queue: [song(1)] }, 'old-page');
  assert.equal(ap.list.audios.length, 0);
  reply({ queue: [song(2)] });
  w.musicDlSetNormalization(true);
  ap.audio.volume = 0.42;
  await tick();
  assert.equal(out.at(-1).volume, 0.42);
  assert.equal(out.at(-1).normalize, true);
  assert.equal(ap.list.audios[0].name, 'track2');
});
