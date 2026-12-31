const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const app = fs.readFileSync(path.join(__dirname, "../templates/static/js/app.js"), "utf8");
const section = (start, end) => app.slice(app.indexOf(start), app.indexOf(end, app.indexOf(start)));

test("floating pagination ignores filter notices and reads the rendered page after navigation", () => {
  const page = (currentPage, totalPages) => ({
    querySelector(selector) {
      if (selector === ".page-summary") return { textContent: "按当前设置已过滤 2 首" };
      assert.equal(selector, ".page-summary[data-current-page][data-total-pages]");
      return { dataset: { currentPage, totalPages } };
    },
  });
  const jumps = [];
  const ctx = {
    document: page("1", "2"), window: { location: { search: "?page=99" } }, URLSearchParams,
    isLocalMusicPageActive: () => false, goToPage: n => jumps.push(n),
  };
  vm.runInNewContext(section("function parsePositiveInt(", "function parseSizeToBytes(") +
    section("function getRenderedSearchPageInfo(", "function floatPageNumClick("), ctx);
  ctx.floatPageDown();
  assert.deepEqual(jumps, [2]);
  const next = ctx.getRenderedSearchPageInfo(page("2", "2"));
  assert.equal(next.current, 2);
  assert.equal(next.total, 2);
  ctx.document = page("2", "2");
  ctx.floatPageDown();
  ctx.floatPageUp();
  assert.deepEqual(jumps, [2, 1]);
});

test("only a matching playlist card inherits the count from a successful detail", () => {
  const ctx = {};
  vm.runInNewContext(section("const loadedTrackCounts =", "function initializePageContent("), ctx);
  const data = { source: "qq", contentType: "playlist", externalId: "42" };
  const sync = (...buttons) => ctx.syncPlaylistCardCounts({ querySelectorAll: () => buttons });
  const detail = (trackCount, loaded) => ({
    dataset: { ...data, trackCount }, closest: () => null, hasAttribute: () => loaded,
  });
  const card = (overrides = {}) => {
    const label = {};
    return { dataset: { ...data, trackCount: "60", ...overrides }, label,
      closest: () => ({ querySelector: () => label }) };
  };
  sync(detail("54", true));
  sync(detail("1", false));
  const playlist = card(), other = card({ source: "netease" }), album = card({ contentType: "album" });
  sync(playlist, other, album);
  assert.equal(playlist.label.textContent, "共 54 首");
  assert.equal(playlist.dataset.trackCount, "54");
  assert.equal(other.dataset.trackCount, "60");
  assert.equal(album.dataset.trackCount, "60");
});

test("login preserves the current route, and auth-free clients open platform settings", () => {
  const form = { dataset: {}, addEventListener(type, listener) { this[type] = listener; } };
  const location = { pathname: "/custom/search", search: "?q=a&b=1", hash: "#songs" };
  const ctx = {
    API_ROOT: "/custom", window: { location }, document: { getElementById: () => form },
    openSystemConfig(tab) { ctx.opened = tab; },
  };
  vm.runInNewContext(section("function bindAuthFloat(", "function buildDownloadRequestURL("), ctx);
  ctx.bindAuthFloat();
  let blocked = 0;
  const click = () => form.submit({ preventDefault() { blocked++; } });
  click();
  assert.equal(location.href, "/custom/login?next=" + encodeURIComponent("/custom/search?q=a&b=1#songs"));
  assert.equal(ctx.opened, undefined);
  form.dataset.loggedIn = "1";
  click();
  assert.equal(blocked, 1);
  ctx.window.MUSIC_AUTH_DISABLED = true;
  form.dataset.loggedIn = "0";
  click();
  assert.equal(ctx.opened, "cookies");
});

test("QR login and download labels use the same display name without changing source IDs", () => {
  const ctx = { window: { MUSIC_SOURCE_LABELS: { soda: "汽水音乐", qq: "QQ音乐" } } };
  vm.runInNewContext(section("const SOURCE_LABELS =", "const OPEN_CONFIG_QUERY") +
    section("const QR_LOGIN_SOURCES =", "const QR_LOGIN_COOKIE_SOURCES") +
    section("function qrLoginSourceLabel(", "function qrLoginCookieSource("), ctx);
  assert.ok(vm.runInNewContext('QR_LOGIN_SOURCES.has("soda")', ctx));
  assert.equal(ctx.qrLoginSourceLabel("soda"), "汽水音乐");
  assert.equal(ctx.qrLoginSourceLabel("qq_wx"), "QQ音乐微信");
  assert.equal(ctx.sourceDisplayName("qq"), "QQ音乐");
  assert.equal(ctx.sourceDisplayName("custom"), "custom");
});
