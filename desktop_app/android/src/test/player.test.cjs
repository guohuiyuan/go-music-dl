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
  return { w, ap: w.ap, out, reply };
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
  ap.list.add([song(5)]); ap.pause(); ap.seek(21);
  reply({ queue: [song(1),song(2)], index: 1, position: 75000 });
  await tick();
  assert.equal(ap.list.audios[1].name, 'track2');
  assert.equal(ap.audio.currentTime, 75);
  assert.ok(!ap.audio.paused && !ap.paused);
  assert.ok(out.every(cmd => !cmd.queue && cmd.play === undefined && cmd.position === undefined));
  w.musicDlBluetoothLyricEnabled = true;
  ap.options.order = 'random'; ap.options.loop = 'all';
  ap.list.add([song(3)]);
  await tick();
  const add = out.at(-1);
  assert.equal(add.mode, 1);
  assert.equal(add.lyrics, true);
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

test('iOS: ignore previous pages and forward virtual volume', async t => {
  const { ap, out, reply } = setup(t, true);
  reply({ queue: [song(1)] }, 'old-page');
  assert.equal(ap.list.audios.length, 0);
  reply({ queue: [song(2)] });
  ap.audio.volume = 0.42;
  await tick();
  assert.equal(out.at(-1).volume, 0.42);
  assert.equal(ap.list.audios[0].name, 'track2');
});
