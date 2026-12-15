const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const read = (name) => readFileSync(join(__dirname, "../templates/static/js", name), "utf8");
const app = read("app.js");
const video = read("videogen.js");
const setup = app.slice(0, app.indexOf("const WEB_SETTINGS_KEY"));

for (const [device, platform, touches, direct] of [
  ["iPhone", "iPhone", 5, true],
  ["iPad desktop mode", "MacIntel", 5, true],
  ["macOS", "MacIntel", 0, false],
  ["Android", "Linux armv8l", 5, false],
]) {
  test("audio routing on " + device, () => {
    const audio = {};
    const session = {};
    let bindings = 0;
    const node = () => ({ connect() {}, disconnect() {}, gain: {} });
    const context = vm.createContext({
      navigator: { userAgent: platform, platform, maxTouchPoints: touches, audioSession: session },
      ap: { audio },
      AudioContext: class {
        createAnalyser() { return node(); }
        createGain() { return node(); }
        createMediaElementSource(element) {
          assert.equal(element, audio);
          bindings++;
          return node();
        }
      },
    });
    context.window = context;
    vm.runInContext(setup, context);
    vm.runInContext(video, context);
    const player = context.VideoGen;
    assert.equal(session.type, direct ? "playback" : undefined);
    assert.equal(bindings, direct ? 0 : 1, "initial routing");
    player.setVolumeNormalizationEnabled(true);
    assert.equal(player.resumeAudioRouting(), !direct);
    assert.equal(player.connectAudioSource(), !direct);
    assert.equal(bindings, direct ? 0 : 1, "after gestures and opening the visualizer");
  });
}

test("iOS without the Audio Session API still uses direct media output", () => {
  const context = vm.createContext({ navigator: { userAgent: "iPhone" }, ap: { audio: {} } });
  context.window = context;
  vm.runInContext(setup, context);
  assert.equal(vm.runInContext("useIOSMediaPlayback", context), true);
});
