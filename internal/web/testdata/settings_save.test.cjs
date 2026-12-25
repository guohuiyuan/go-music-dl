const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const app = fs.readFileSync(path.join(__dirname, "../templates/static/js/app.js"), "utf8");
const save = app.slice(app.indexOf("async function saveCookies()"), app.indexOf('window.addEventListener("scroll"'));
const baselines = app.slice(app.indexOf("let systemConfigLoadSequence"), app.indexOf("function closeSystemConfig("));
const highest = app.slice(app.indexOf("function applyHighestAvailableAudioQualityDefaults("), app.indexOf("function loadWebSettingsFromCache("));

async function saveWithCookie(value, overrides = {}) {
  const cookie = { id: "cookie-qq", value, dataset: { savedCookie: "old" } };
  const requests = [];
  const identity = x => x;
  const ctx = {
    API_ROOT: "/music", webSettings: {},
    document: {
      getElementById: () => null, querySelector: () => null,
      querySelectorAll: () => [cookie],
    },
    DEFAULT_DOWNLOAD_TIP_DURATION: 3, DEFAULT_WEB_PAGE_SIZE: 10, DEFAULT_CLI_PAGE_SIZE: 10,
    DEFAULT_UPDATE_REPO_URL: "", DEFAULT_GITHUB_PROXY_URL: "", DEFAULT_ACCENT_COLOR: "",
    DEFAULT_LYRIC_HIGHLIGHT_COLOR: "", setShortcutCaptureStatus(message) { throw new Error(message); },
    useIOSMediaPlayback: false, parsePositiveInt: identity, normalizeWebSettings: identity,
    normalizeAudioQuality: identity, normalizeLyricFontFamily: identity, normalizeLyricFontSize: identity,
    normalizeThemeMode: identity, normalizeWebColor: identity, readPlaybackShortcutSettingsFromForm: () => ({}),
    readAudioQualityDefaultsFromForm: () => ({ qq: "standard" }),
    audioQualityOptions: { qq: [{ value: "high" }] }, audioQualityWarnings: { qq: "warning" },
    AUDIO_QUALITY_SOURCE_LABELS: {}, applyAudioQualityRuntimeOptions() {},
    normalizeAudioQualityDefaults: identity, canonicalAudioQuality: identity,
    populateAudioQualityDefaults: identity, handleConfigAuthResponse: () => false,
    setAuthFloatLoggedIn() {},
    applyWebSettings(settings, options) {
      ctx.saved = settings;
      ctx.keptQualityForm = options.keepQualityForm;
    },
    showToast(title, message, type) { if (type === "error") throw new Error(message); },
    async fetch(url, options) {
      requests.push([options.method || "GET", url]);
      return { ok: true, json: async () => JSON.parse(options.body || "{}") };
    },
    ...overrides,
  };
  vm.runInNewContext(baselines + highest + save, ctx);
  const sequence = () => vm.runInContext("systemConfigLoadSequence", ctx);
  await ctx.saveCookies();
  return { requests, ctx, cookie, sequence };
}

test("saving unrelated settings does not wait for providers or discard runtime quality", async () => {
  const { requests, ctx, sequence } = await saveWithCookie("old");
  assert.deepEqual(requests, [["POST", "/music/cookies"], ["POST", "/music/settings?local=1"]]);
  assert.equal(ctx.saved.audioQualityDefaults.qq, "standard");
  assert.equal(ctx.keptQualityForm, true);
  assert.equal(sequence(), 0);
});

test("saving during a background lookup preserves preferences on all platforms", async () => {
  for (const useIOSMediaPlayback of [false, true]) {
    const { ctx, sequence } = await saveWithCookie("old", {
      useIOSMediaPlayback,
      isLoopbackPageHost: () => true,
      webSettings: { audioQualityDefaults: { qq: "high" } },
      audioQualityOptions: {},
      readAudioQualityDefaultsFromForm: () => ({}),
    });
    assert.equal(sequence(), 0);
    assert.equal(ctx.saved.audioQualityDefaults.qq, "high");
    assert.equal(ctx.keptQualityForm, true);
    assert.ok(!ctx.saved.audioQualityOptions);
  }
});

test("changing or clearing a cookie refreshes availability, but only a new cookie upgrades quality", async () => {
  for (const value of ["new", ""]) {
    const { requests, ctx, sequence } = await saveWithCookie(value);
    assert.deepEqual(requests, [["POST", "/music/cookies"], ["GET", "/music/settings"], ["POST", "/music/settings"]]);
    assert.equal(ctx.saved.audioQualityDefaults.qq, value ? "high" : "standard");
    assert.equal(ctx.keptQualityForm, false);
    assert.equal(sequence(), 1);
  }
});

test("reverting a cookie after a partial save refreshes quality before resuming local saves", async () => {
  const calls = [];
  let premium = false;
  let selected = "standard";
  let available = [];
  const { cookie, ctx } = await saveWithCookie("new", {
    async fetch(url, options) {
      calls.push([options.method || "GET", url]);
      if (url === "/music/cookies") premium = JSON.parse(options.body).qq === "new";
      if (!options.method) {
        return { ok: true, json: async () => premium ? ["high", "standard"] : ["standard"] };
      }
      const ok = !(premium && url === "/music/settings");
      return { ok, json: async () => JSON.parse(options.body) };
    },
    applyAudioQualityRuntimeOptions(options) { available = options; },
    readAudioQualityDefaultsFromForm: () => ({ qq: selected }),
    populateAudioQualityDefaults(defaults) {
      selected = available.includes(defaults.qq) ? defaults.qq : available[0];
      return { qq: selected };
    },
    showToast() {},
  });
  assert.equal(ctx.saved, undefined);
  assert.equal(selected, "high");
  assert.equal(cookie.dataset.savedCookie, "old");
  cookie.value = "old";
  calls.length = 0;
  await ctx.saveCookies();
  assert.deepEqual(calls, [["POST", "/music/cookies"], ["GET", "/music/settings"], ["POST", "/music/settings"]]);
  assert.equal(ctx.saved.audioQualityDefaults.qq, "standard");
  calls.length = 0;
  await ctx.saveCookies();
  assert.deepEqual(calls, [["POST", "/music/cookies"], ["POST", "/music/settings?local=1"]]);
});
