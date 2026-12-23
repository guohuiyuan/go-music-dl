const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

test("clearing the artist separator restores the source-dependent preview", () => {
  const source = fs.readFileSync(path.join(__dirname, "../templates/static/js/app.js"), "utf8");
  const preview = {
    defaultValue: "随音源而定",
    get value() { return this.textContent; },
    set value(text) { this.textContent = text; },
  };
  const ctx = { document: { getElementById: () => preview } };
  vm.runInNewContext(source.slice(
    source.indexOf("function updateArtistSeparatorPreview("),
    source.indexOf("function applyWebSettings("),
  ), ctx);

  const input = { setCustomValidity(message) { this.validationMessage = message; } };
  function render(value) {
    input.value = value;
    ctx.updateArtistSeparatorPreview(input);
    return preview.value;
  }

  assert.equal(render(""), preview.defaultValue);
  for (const separator of [" & ", "、", ", ", "  +  "]) {
    assert.equal(render(separator), ["周华健", "成龙", "李宗盛"].join(separator));
  }
  assert.equal(render("/"), input.validationMessage);
  assert.ok(input.validationMessage);
  assert.equal(render(""), preview.defaultValue);
  assert.equal(input.validationMessage, "");
});
