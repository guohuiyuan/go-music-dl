const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

for (const [file, pattern, clock, parser] of [
  ["app.js", "timeRe", "timeToMs", "parseLine"],
  ["videogen.js", "lyricTimeRe", "lyricTimeToMs", "parseLyricLine"],
]) {
  test(file + " reads both original and Enhanced LRC timing", () => {
    const source = fs.readFileSync(path.join(__dirname, "../templates/static/js", file), "utf8");
    const start = source.indexOf("const " + pattern + " =");
    const functions = source.indexOf("function " + clock + "(");
    const end = source.indexOf("function normalizeGroupWords(", functions);
    const ctx = {};
    vm.runInNewContext(source.slice(start, source.indexOf("\n", start)) + "\n" +
      source.slice(functions, end), ctx);
    for (const raw of [
      "[00:01.00]A [00:01.125]B[00:02.00]",
      "[00:01.00]<00:01.00>A <00:01.125>B<00:02.00>",
    ]) {
      const line = ctx[parser](raw);
      assert.equal(line.text, "A B");
      assert.equal(line.verbatim, true);
      assert.deepEqual(Array.from(line.words, w => [w.start, w.end, w.text]),
        [[1000, 1125, "A "], [1125, 2000, "B"]]);
    }
    assert.equal(ctx[parser]("[00:01.00]plain <aside>").verbatim, false);
  });
}
