const test = require("node:test");
const assert = require("node:assert/strict");
const selection = require("./templates/static/js/source-selection.js");
function checkbox(value, { playlist = true, album = true, songDefault = true, playlistDefault = true, albumDefault = true } = {}) {
  return { value, checked: false, disabled: false, dataset: { playlistSupported: String(playlist), albumSupported: String(album), defaultSong: String(songDefault), defaultPlaylist: String(playlistDefault), defaultAlbum: String(albumDefault) } };
}
function storage() {
  const values = new Map();
  return { getItem: (key) => values.has(key) ? values.get(key) : null, setItem: (key, value) => values.set(key, String(value)) };
}
test("restores independent selections on type switches", () => {
  const boxes = [checkbox("netease"), checkbox("qq"), checkbox("local", { album: false, songDefault: false, playlistDefault: false, albumDefault: false })];
  const store = storage();
  boxes[0].checked = true;
  boxes[1].checked = true;
  selection.restore("song", boxes, store, true);
  boxes[1].checked = false;
  selection.save("song", boxes, store);
  selection.restore("playlist", boxes, store);
  assert.deepEqual(boxes.filter((b) => b.checked).map((b) => b.value), ["netease", "qq"]);
  boxes[0].checked = false;
  boxes[2].checked = true;
  selection.save("playlist", boxes, store);
  selection.restore("song", boxes, store);
  assert.deepEqual(boxes.filter((b) => b.checked).map((b) => b.value), ["netease"]);
  selection.restore("playlist", boxes, store);
  assert.deepEqual(boxes.filter((b) => b.checked).map((b) => b.value), ["qq", "local"]);
});
test("supports local playlist without contaminating album selection", () => {
  const boxes = [checkbox("local", { album: false, songDefault: false, playlistDefault: false, albumDefault: false }), checkbox("album-site", { playlist: false, album: true, songDefault: false, playlistDefault: false, albumDefault: true })];
  const store = storage();
  selection.restore("playlist", boxes, store);
  boxes[0].checked = true;
  selection.save("playlist", boxes, store);
  selection.restore("album", boxes, store);
  assert.equal(boxes[0].disabled, true);
  assert.equal(boxes[0].checked, false);
  assert.deepEqual(boxes.filter((b) => b.checked).map((b) => b.value), ["album-site"]);
  selection.restore("playlist", boxes, store);
  assert.equal(boxes[0].checked, true);
});
test("keeps explicit empty selection after restore", () => {
  const boxes = [checkbox("netease"), checkbox("qq")];
  const store = storage();
  selection.save("song", boxes, store);
  boxes.forEach((b) => { b.checked = true; });
  selection.restore("song", boxes, store);
  assert.deepEqual(boxes.filter((b) => b.checked), []);
  assert.equal(store.getItem(selection.key("song")), "[]");
});
test("uses browser storage without requiring authentication", () => {
  const boxes = [checkbox("netease")];
  const store = storage();
  boxes[0].checked = true;
  selection.save("song", boxes, store);
  assert.equal(store.getItem(selection.key("song")), '["netease"]');
});

test("explicit URL selection wins over stored selection", () => {
  const boxes = [checkbox("netease"), checkbox("qq")];
  const store = storage();
  boxes[0].checked = true;
  selection.save("song", boxes, store);
  boxes[0].checked = false;
  boxes[1].checked = true;
  selection.restore("song", boxes, store, true, true);
  assert.deepEqual(boxes.filter((b) => b.checked).map((b) => b.value), ["qq"]);
  assert.equal(store.getItem(selection.key("song")), '["netease"]');
});
