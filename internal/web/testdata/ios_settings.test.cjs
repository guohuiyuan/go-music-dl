const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const path = require("node:path");

const source = fs.readFileSync(path.join(__dirname, "../templates/static/js/app.js"), "utf8");
function setup(fetch) {
  const ctx = {
    API_ROOT: "/music",
    useIOSMediaPlayback: true,
    isLoopbackPageHost: () => true,
    fetch,
    setTimeout: (cb) => cb(),
    systemConfigLoadSequence: 1,
  };
  vm.runInNewContext(source.slice(
    source.indexOf("async function fetchConfigRead("),
    source.indexOf("function systemConfigReturnURL("),
  ), ctx);
  return ctx;
}

test("iOS reads local settings after a transient listener outage", async () => {
  let attempts = 0;
  const ctx = setup(async (url) => {
    assert.equal(url, "/music/settings?local=1");
    if (++attempts < 3) throw new TypeError("Load failed");
    return { ok: true };
  });
  assert.equal((await ctx.fetchConfigRead("/settings")).ok, true);
  assert.equal(attempts, 3);
});

test("non-iOS settings reads skip providers and keep the normal cookie endpoint", async () => {
  const calls = [];
  const ctx = setup(async url => { calls.push(url); return { ok: true }; });
  ctx.useIOSMediaPlayback = false;
  await ctx.fetchConfigRead("/settings");
  await ctx.fetchConfigRead("/cookies");
  assert.deepEqual(calls, ["/music/settings?local=1", "/music/cookies"]);
});

test("closing the modal cancels retries and an auth response is never retried", async () => {
  let calls = 0;
  const controller = new AbortController();
  const ctx = setup(async () => {
    calls++;
    controller.abort();
    throw new TypeError("Load failed");
  });
  await assert.rejects(ctx.fetchConfigRead("/cookies", controller.signal));
  assert.equal(calls, 1);
  ctx.fetch = async () => { calls++; return { status: 401 }; };
  assert.equal((await ctx.fetchConfigRead("/cookies")).status, 401);
  assert.equal(calls, 2);
});

test("a slow provider cannot overwrite a new modal or an edited quality", async () => {
  const ctx = setup(async () => ({ ok: true, json: async () => ({}) }));
  const updates = [];
  ctx.webSettings = { audioQualityDefaults: { a: "high", b: "standard" } };
  ctx.readAudioQualityDefaultsFromForm = () => ({ a: "standard" });
  ctx.applyAudioQualityRuntimeOptions = () => {};
  ctx.populateAudioQualityDefaults = (prefs) => updates.push({ ...prefs });
  await ctx.refreshConfigQuality(0);
  assert.equal(updates.length, 0);
  await ctx.refreshConfigQuality(1);
  assert.deepEqual(updates, [{ a: "standard", b: "standard" }]);
});
