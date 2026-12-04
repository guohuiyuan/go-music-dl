(function (global, factory) {
  const api = factory();
  if (typeof module === "object" && module.exports) module.exports = api;
  if (global) global.SourceSelection = api;
})(typeof window !== "undefined" ? window : globalThis, function () {
  const STORAGE_PREFIX = "goMusicDl.searchSources.v1.";
  function key(type) { return STORAGE_PREFIX + (type || "song"); }
  function supports(type, checkbox) {
    if (type === "playlist") return checkbox.dataset.playlistSupported === "true";
    if (type === "album") return checkbox.dataset.albumSupported === "true";
    return true;
  }
  function defaults(type, checkboxes) {
    const attr = "default" + type[0].toUpperCase() + type.slice(1);
    return Array.from(checkboxes).filter((cb) => cb.dataset[attr] === "true").map((cb) => cb.value);
  }
  function save(type, checkboxes, storage) {
    const selected = Array.from(checkboxes).filter((cb) => supports(type, cb) && cb.checked).map((cb) => cb.value);
    storage.setItem(key(type), JSON.stringify(selected));
    return selected;
  }
  function restore(type, checkboxes, storage, useCurrentAsFallback = false, forceCurrent = false) {
    const list = Array.from(checkboxes);
    const stored = storage.getItem(key(type));
    let selected;
    if (forceCurrent) {
      selected = list.filter((cb) => cb.checked).map((cb) => cb.value);
    } else if (stored !== null) {
      try {
        const parsed = JSON.parse(stored);
        if (!Array.isArray(parsed) || parsed.some((item) => typeof item !== "string")) throw new Error("invalid selection");
        selected = parsed;
      } catch (_) { selected = defaults(type, list); }
    } else if (useCurrentAsFallback) {
      selected = list.filter((cb) => cb.checked).map((cb) => cb.value);
    } else { selected = defaults(type, list); }
    const selectedSet = new Set(selected);
    for (const cb of list) {
      const supported = supports(type, cb);
      cb.disabled = !supported;
      cb.checked = supported && selectedSet.has(cb.value);
    }
    return selected.filter((value) => list.some((cb) => cb.value === value && supports(type, cb)));
  }
  return { key, save, restore, supports };
});
