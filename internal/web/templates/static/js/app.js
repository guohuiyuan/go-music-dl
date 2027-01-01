// templates/app.js

const API_ROOT = window.API_ROOT;
// WebKit can suspend an AudioContext in the background even while the
// underlying audio element advances. Keep iOS playback on the media element.
const useIOSMediaPlayback =
  /iPhone|iPad|iPod/.test(navigator.userAgent) ||
  (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
if (useIOSMediaPlayback) {
  try {
    if (navigator.audioSession) navigator.audioSession.type = "playback";
  } catch (error) {
    console.warn("Unable to select the playback audio session", error);
  }
}
const WEB_SETTINGS_KEY = "musicdl:web_settings";
const INSPECT_REQUEST_DELAY_MS = 20;
const INSPECT_MAX_CONCURRENCY = 50;
const INSPECT_SOURCE_MAX_CONCURRENCY = 32;
const INSPECT_SOURCE_MIN_CONCURRENCY = 4;
const INSPECT_RETRY_BASE_DELAY_MS = 1200;
const INSPECT_RETRY_MAX_DELAY_MS = 30000;
const INSPECT_MAX_RETRIES = 2;
const AUTO_SWITCH_INVALID_DELAY_MS = 500;
const DEFAULT_WEB_PAGE_SIZE = 50;
const DEFAULT_CLI_PAGE_SIZE = 20;
const LOCAL_MUSIC_SOURCE = "local";
const LEGACY_LOCAL_MUSIC_SOURCE = "local-file";
const DOWNLOAD_DIR_CUSTOM_VALUE = "__custom__";
const DOWNLOAD_DIR_PRESET_VALUES = [
  "data/downloads",
  "downloads",
  "D:/Music/Downloads",
  "/home/appuser/data",
  "/sdcard/Music",
  "/storage/emulated/0/Music",
  "/sdcard/Download",
];
const DOWNLOAD_DIR_PRESETS = new Set(DOWNLOAD_DIR_PRESET_VALUES);
const DEFAULT_UPDATE_REPO_URL = "https://github.com/guohuiyuan/go-music-dl";
const DEFAULT_GITHUB_PROXY_URL = "https://edgeone.gh-proxy.com";
const DEFAULT_DOWNLOAD_TIP_DURATION = 8;
const DEFAULT_AUDIO_QUALITY = "high";
const DEFAULT_AUDIO_QUALITY_OPTIONS = Object.freeze([
  { value: "master", label: "臻品母带", format: "flac", bitrate: 0, vip: true },
  { value: "atmos_51", label: "全景声 5.1", format: "flac", bitrate: 0, vip: true },
  { value: "atmos", label: "全景声 2.0", format: "flac", bitrate: 0, vip: true },
  { value: "spatial", label: "空间音频", format: "m4a", bitrate: 0, vip: true },
  { value: "hires", label: "Hi-Res 无损", format: "flac", bitrate: 0, vip: true },
  { value: "lossless", label: "无损音质", format: "flac", bitrate: 0, vip: true },
  { value: "ultra", label: "超高品质", format: "ogg", bitrate: 640, vip: true },
  { value: "high", label: "高品质", format: "mp3", bitrate: 320, vip: false },
  { value: "higher", label: "较高品质", format: "mp3", bitrate: 192, vip: false },
  { value: "standard", label: "标准音质", format: "mp3", bitrate: 128, vip: false },
  { value: "low", label: "低品质", format: "mp3", bitrate: 64, vip: false },
  { value: "preview", label: "试听片段", format: "m4a", bitrate: 0, vip: false },
]);
const AUDIO_QUALITY_SOURCES = Object.freeze([
  "netease",
  "qq",
  "kugou",
  "kuwo",
  "migu",
  "soda",
  "apple",
  "spotify",
  "qianqian",
  "joox",
  "bilibili",
  "fivesing",
  "jamendo",
]);
const SOURCE_LABELS = Object.freeze(window.MUSIC_SOURCE_LABELS || {});

function sourceDisplayName(source) {
  const id = String(source || "").trim();
  return Object.prototype.hasOwnProperty.call(SOURCE_LABELS, id)
    ? SOURCE_LABELS[id]
    : id;
}

const OPEN_CONFIG_QUERY = "open_config";
const SCHEDULED_PLAYBACK_STORAGE_KEY = "musicdl:scheduledStop";
const SCHEDULED_PLAYBACK_LEGACY_STORAGE_KEY = "musicdl:scheduledPlayback";
const SCHEDULED_PLAYBACK_WAKE_INTERVAL_MS = 30000;
const GITHUB_PROXY_PRESETS = [
  "https://edgeone.gh-proxy.com",
  "https://hk.gh-proxy.com/",
  "https://gh-proxy.com/",
  "https://gh.llkk.cc",
];
const DEFAULT_SHORTCUT_PLAY_PAUSE = "Space";
const DEFAULT_LYRIC_FONT_FAMILY = "system";
const DEFAULT_LYRIC_FONT_SIZE = 24;
const DEFAULT_THEME_MODE = "light";
const DEFAULT_ACCENT_COLOR = "#10b981";
const DEFAULT_LYRIC_HIGHLIGHT_COLOR = "#10b981";
const SYSTEM_THEME_QUERY = window.matchMedia
  ? window.matchMedia("(prefers-color-scheme: dark)")
  : null;
const LYRIC_FONT_FAMILIES = Object.freeze({
  system:
    '"Segoe UI", "Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", "PingFang SC", -apple-system, BlinkMacSystemFont, sans-serif',
  sans: '"Segoe UI", "Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", "PingFang SC", sans-serif',
  serif: '"Songti SC", SimSun, "Noto Serif CJK SC", serif',
  yahei: '"Microsoft YaHei", "PingFang SC", sans-serif',
  pingfang: '"PingFang SC", "Microsoft YaHei", sans-serif',
  "source-han":
    '"Source Han Sans SC", "Noto Sans CJK SC", "Microsoft YaHei", sans-serif',
  lxgw: '"LXGW WenKai", "KaiTi", "STKaiti", serif',
});

function isLocalMusicSourceValue(source) {
  const value = String(source || "").trim();
  return value === LOCAL_MUSIC_SOURCE || value === LEGACY_LOCAL_MUSIC_SOURCE;
}

let webSettings = {
  embedDownload: true,
  requireAuth: false,
  aiTokenRequired: false,
  downloadLyricsToLocal: false,
  generateAlbumM3U8: true,
  lyricSaveFormat: "line",
  wordLyricExtension: "lrc",
  webdavDirectOnly: false,
  downloadDir: "data/downloads",
  downloadFilenameTemplate: "{name} - {artist}",
  downloadArtistSeparator: "",
  downloadTipDuration: DEFAULT_DOWNLOAD_TIP_DURATION,
  defaultAudioQuality: DEFAULT_AUDIO_QUALITY,
  audioQualityDefaults: {},
  webdavEnabled: false,
  webdavUrl: "",
  webdavUsername: "",
  webdavPassword: "",
  webdavDir: "music-dl",
  disableFloatingLyrics: false,
  bluetoothLyric: false,
  webPageSize: DEFAULT_WEB_PAGE_SIZE,
  cliPageSize: DEFAULT_CLI_PAGE_SIZE,
  autoCheckUpdate: true,
  autoSwitchInvalidSources: true,
  autoCacheOnPlay: false,
  filterVersionKeywords: false,
  versionFilterKeywords: "Live, Remix, Demo",
  filterShortTracks: false,
  normalizeChineseVariants: true,
  updateRepoUrl: DEFAULT_UPDATE_REPO_URL,
  githubProxyEnabled: false,
  githubProxyUrl: DEFAULT_GITHUB_PROXY_URL,
  sodaSignerUrl: "",
  sodaSignerToken: "",
  sodaClientDir: "",
  sodaLocalSignerAvailable: false,
  vgChangeCover: false,
  vgChangeAudio: false,
  vgChangeLyric: false,
  vgExportVideo: false,
  vgConcurrency: 1,
  shortcutPlayPause: DEFAULT_SHORTCUT_PLAY_PAUSE,
  shortcutPrevious: "",
  shortcutNext: "",
  shortcutSeekBack: "",
  shortcutSeekForward: "",
  lyricFontFamily: DEFAULT_LYRIC_FONT_FAMILY,
  lyricFontSize: DEFAULT_LYRIC_FONT_SIZE,
  themeMode: DEFAULT_THEME_MODE,
  accentColor: DEFAULT_ACCENT_COLOR,
  lyricHighlightColor: DEFAULT_LYRIC_HIGHLIGHT_COLOR,
  closeToTray: true,
  autoStart: false,
  startMinimized: false,
  lanControlEnabled: false,
  normalizePlaybackVolume: false,
};

let appearancePreviewSettings = null;
let audioQualityChoices = {};
let audioQualityOptions = {};
let audioQualityWarnings = {};
let lanControlRuntime = null;

function normalizeWebSettings(raw) {
  const next = {
    embedDownload: true,
    requireAuth: false,
    aiTokenRequired: false,
    downloadLyricsToLocal: false,
    generateAlbumM3U8: true,
    lyricSaveFormat: "line",
    wordLyricExtension: "lrc",
    webdavDirectOnly: false,
    downloadDir: "data/downloads",
    downloadFilenameTemplate: "{name} - {artist}",
    downloadArtistSeparator: "",
    downloadTipDuration: DEFAULT_DOWNLOAD_TIP_DURATION,
    defaultAudioQuality: DEFAULT_AUDIO_QUALITY,
    audioQualityDefaults: {},
    webdavEnabled: false,
    webdavUrl: "",
    webdavUsername: "",
    webdavPassword: "",
    webdavDir: "music-dl",
    disableFloatingLyrics: false,
    bluetoothLyric: false,
    webPageSize: DEFAULT_WEB_PAGE_SIZE,
    cliPageSize: DEFAULT_CLI_PAGE_SIZE,
    autoCheckUpdate: true,
    autoSwitchInvalidSources: true,
    autoCacheOnPlay: false,
    filterVersionKeywords: false,
    versionFilterKeywords: "Live, Remix, Demo",
    filterShortTracks: false,
    normalizeChineseVariants: true,
    updateRepoUrl: DEFAULT_UPDATE_REPO_URL,
    githubProxyEnabled: false,
    githubProxyUrl: DEFAULT_GITHUB_PROXY_URL,
    sodaSignerUrl: "",
    sodaSignerToken: "",
    sodaClientDir: "",
    sodaLocalSignerAvailable: false,
    vgChangeCover: false,
    vgChangeAudio: false,
    vgChangeLyric: false,
    vgExportVideo: false,
    vgConcurrency: 1,
    shortcutPlayPause: DEFAULT_SHORTCUT_PLAY_PAUSE,
    shortcutPrevious: "",
    shortcutNext: "",
    shortcutSeekBack: "",
    shortcutSeekForward: "",
    lyricFontFamily: DEFAULT_LYRIC_FONT_FAMILY,
    lyricFontSize: DEFAULT_LYRIC_FONT_SIZE,
    themeMode: DEFAULT_THEME_MODE,
    accentColor: DEFAULT_ACCENT_COLOR,
    lyricHighlightColor: DEFAULT_LYRIC_HIGHLIGHT_COLOR,
    closeToTray: true,
    autoStart: false,
    startMinimized: false,
    lanControlEnabled: false,
    normalizePlaybackVolume: false,
  };

  if (!raw || typeof raw !== "object") {
    return next;
  }

  if (typeof raw.embedDownload === "boolean") {
    next.embedDownload = raw.embedDownload;
  }
  if (raw.lyricSaveFormat === "word") next.lyricSaveFormat = "word";
  if (raw.wordLyricExtension === "elrc") next.wordLyricExtension = "elrc";
  if (typeof raw.generateAlbumM3U8 === "boolean") {
    next.generateAlbumM3U8 = raw.generateAlbumM3U8;
  }
  if (typeof raw.downloadLyricsToLocal === "boolean") {
    next.downloadLyricsToLocal = raw.downloadLyricsToLocal;
  }
  if (typeof raw.downloadDir === "string" && raw.downloadDir.trim() !== "") {
    next.downloadDir = raw.downloadDir.trim();
  }
  if (
    typeof raw.downloadFilenameTemplate === "string" &&
    raw.downloadFilenameTemplate.trim() !== ""
  ) {
    next.downloadFilenameTemplate = raw.downloadFilenameTemplate.trim();
  }
  if (typeof raw.downloadArtistSeparator === "string") {
    next.downloadArtistSeparator = raw.downloadArtistSeparator;
  }
  if (
    Number.isInteger(raw.downloadTipDuration) &&
    raw.downloadTipDuration > 0
  ) {
    next.downloadTipDuration = Math.min(raw.downloadTipDuration, 60);
  }
  if (typeof raw.defaultAudioQuality === "string") {
    next.defaultAudioQuality = normalizeAudioQuality(raw.defaultAudioQuality);
  }
  if (
    raw.audioQualityDefaults &&
    typeof raw.audioQualityDefaults === "object" &&
    !Array.isArray(raw.audioQualityDefaults)
  ) {
    next.audioQualityDefaults = normalizeAudioQualityDefaults(
      raw.audioQualityDefaults,
    );
  }
  if (typeof raw.requireAuth === "boolean") {
    next.requireAuth = raw.requireAuth;
  }
  if (typeof raw.aiTokenRequired === "boolean") {
    next.aiTokenRequired = raw.aiTokenRequired;
  }
  if (typeof raw.webdavEnabled === "boolean") {
    next.webdavEnabled = raw.webdavEnabled;
  }
  if (typeof raw.webdavDirectOnly === "boolean") {
    next.webdavDirectOnly = raw.webdavDirectOnly;
  }
  if (typeof raw.webdavUrl === "string" && raw.webdavUrl.trim() !== "") {
    next.webdavUrl = raw.webdavUrl.trim();
  }
  if (
    typeof raw.webdavUsername === "string" &&
    raw.webdavUsername.trim() !== ""
  ) {
    next.webdavUsername = raw.webdavUsername.trim();
  }
  if (typeof raw.webdavPassword === "string") {
    next.webdavPassword = raw.webdavPassword;
  }
  if (typeof raw.webdavDir === "string" && raw.webdavDir.trim() !== "") {
    next.webdavDir = raw.webdavDir.trim().replace(/^\/+|\/+$/g, "");
  }
  if (typeof raw.disableFloatingLyrics === "boolean") {
    next.disableFloatingLyrics = raw.disableFloatingLyrics;
  }
  if (typeof raw.bluetoothLyric === "boolean") {
    next.bluetoothLyric = raw.bluetoothLyric;
  }
  if (Number.isInteger(raw.webPageSize) && raw.webPageSize > 0) {
    next.webPageSize = Math.min(raw.webPageSize, 500);
  }
  if (Number.isInteger(raw.cliPageSize) && raw.cliPageSize > 0) {
    next.cliPageSize = Math.min(raw.cliPageSize, 200);
  }
  if (typeof raw.autoCheckUpdate === "boolean") {
    next.autoCheckUpdate = raw.autoCheckUpdate;
  }
  if (typeof raw.autoSwitchInvalidSources === "boolean") {
    next.autoSwitchInvalidSources = raw.autoSwitchInvalidSources;
  }
  if (typeof raw.autoCacheOnPlay === "boolean") {
    next.autoCacheOnPlay = raw.autoCacheOnPlay;
  }
  if (typeof raw.filterVersionKeywords === "boolean") {
    next.filterVersionKeywords = raw.filterVersionKeywords;
  }
  if (typeof raw.versionFilterKeywords === "string") {
    next.versionFilterKeywords =
      raw.versionFilterKeywords.trim() || "Live, Remix, Demo";
  }
  if (typeof raw.filterShortTracks === "boolean") {
    next.filterShortTracks = raw.filterShortTracks;
  }
  if (typeof raw.normalizeChineseVariants === "boolean") {
    next.normalizeChineseVariants = raw.normalizeChineseVariants;
  }
  if (
    typeof raw.updateRepoUrl === "string" &&
    raw.updateRepoUrl.trim() !== ""
  ) {
    next.updateRepoUrl = raw.updateRepoUrl.trim();
  }
  if (typeof raw.githubProxyEnabled === "boolean") {
    next.githubProxyEnabled = raw.githubProxyEnabled;
  }
  if (
    typeof raw.githubProxyUrl === "string" &&
    raw.githubProxyUrl.trim() !== ""
  ) {
    next.githubProxyUrl = raw.githubProxyUrl.trim();
  }
  if (typeof raw.sodaSignerUrl === "string") {
    next.sodaSignerUrl = raw.sodaSignerUrl.trim();
  }
  if (typeof raw.sodaSignerToken === "string") {
    next.sodaSignerToken = raw.sodaSignerToken;
  }
  if (typeof raw.sodaClientDir === "string") {
    next.sodaClientDir = raw.sodaClientDir.trim();
  }
  if (typeof raw.sodaLocalSignerAvailable === "boolean") {
    next.sodaLocalSignerAvailable = raw.sodaLocalSignerAvailable;
  }
  if (typeof raw.vgChangeCover === "boolean") {
    next.vgChangeCover = raw.vgChangeCover;
  }
  if (typeof raw.vgChangeAudio === "boolean") {
    next.vgChangeAudio = raw.vgChangeAudio;
  }
  if (typeof raw.vgChangeLyric === "boolean") {
    next.vgChangeLyric = raw.vgChangeLyric;
  }
  next.vgConcurrency = Math.min(8, Math.max(1, Math.trunc(Number(raw.vgConcurrency)) || 1));
  if (typeof raw.vgExportVideo === "boolean") {
    next.vgExportVideo = raw.vgExportVideo;
  }
  [
    "shortcutPlayPause",
    "shortcutPrevious",
    "shortcutNext",
    "shortcutSeekBack",
    "shortcutSeekForward",
  ].forEach((key) => {
    if (typeof raw[key] === "string") {
      next[key] = normalizeShortcutBinding(raw[key]);
    }
  });
  if (
    typeof raw.lyricFontFamily === "string" &&
    Object.prototype.hasOwnProperty.call(
      LYRIC_FONT_FAMILIES,
      raw.lyricFontFamily,
    )
  ) {
    next.lyricFontFamily = raw.lyricFontFamily;
  }
  if (Number.isInteger(raw.lyricFontSize)) {
    next.lyricFontSize = Math.max(14, Math.min(48, raw.lyricFontSize));
  }
  next.themeMode = normalizeThemeMode(raw.themeMode);
  next.accentColor = normalizeWebColor(
    raw.accentColor,
    DEFAULT_ACCENT_COLOR,
  );
  next.lyricHighlightColor = normalizeWebColor(
    raw.lyricHighlightColor,
    DEFAULT_LYRIC_HIGHLIGHT_COLOR,
  );
  if (typeof raw.closeToTray === "boolean") {
    next.closeToTray = raw.closeToTray;
  }
  if (typeof raw.autoStart === "boolean") {
    next.autoStart = raw.autoStart;
  }
  if (typeof raw.startMinimized === "boolean") {
    next.startMinimized = raw.startMinimized;
  }
  if (typeof raw.lanControlEnabled === "boolean") {
    next.lanControlEnabled = raw.lanControlEnabled;
  }
  if (typeof raw.normalizePlaybackVolume === "boolean") {
    next.normalizePlaybackVolume = raw.normalizePlaybackVolume;
  }
  return next;
}

function canonicalAudioQuality(value) {
  switch (String(value || "").trim().toLowerCase()) {
    case "":
      return "";
    case "auto":
      return "auto";
    case "preview":
    case "sample":
    case "trial":
    case "try":
      return "preview";
    case "low":
    case "64":
    case "64k":
    case "lq":
      return "low";
    case "standard":
    case "128":
    case "128k":
    case "m500":
      return "standard";
    case "higher":
    case "192":
    case "192k":
    case "medium":
      return "higher";
    case "high":
    case "320":
    case "320k":
    case "m800":
      return "high";
    case "hires":
    case "hi_res":
    case "hi-res":
    case "24bit":
    case "sq":
    case "zq":
    case "zq24":
      return "hires";
    case "lossless":
    case "flac":
    case "f000":
      return "lossless";
    case "ultra":
    case "640":
    case "640k":
    case "ogg":
    case "o801":
      return "ultra";
    case "atmos":
    case "q000":
    case "dolby":
      return "atmos";
    case "spatial":
    case "sky":
    case "jyeffect":
      return "spatial";
    case "vivid":
      return "vivid";
    case "atmos_51":
    case "spatial_51":
    case "5.1":
    case "q001":
      return "atmos_51";
    case "master":
    case "ai00":
    case "jymaster":
      return "master";
    default:
      return "";
  }
}

function normalizeAudioQuality(value) {
  return canonicalAudioQuality(value) || DEFAULT_AUDIO_QUALITY;
}

function normalizeAudioQualityDefaults(raw) {
  const defaults = {};
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return defaults;
  for (const [source, value] of Object.entries(raw)) {
    const sourceKey = String(source || "")
      .trim()
      .toLowerCase();
    const quality = canonicalAudioQuality(value);
    if (sourceKey && quality) defaults[sourceKey] = quality;
  }
  return defaults;
}

function normalizeAudioQualityOptions(raw) {
  if (!Array.isArray(raw)) return null;
  const allowed = new Set([
    "auto",
    "preview",
    "low",
    "standard",
    "higher",
    "high",
    "lossless",
    "hires",
    "ultra",
    "spatial",
    "vivid",
    "atmos",
    "atmos_51",
    "master",
  ]);
  const options = [];
  const seen = new Set();
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const value = String(item.value || "").trim().toLowerCase();
    if (!allowed.has(value) || seen.has(value)) continue;
    seen.add(value);
    options.push({
      value,
      label: String(item.label || value),
      format: String(item.format || ""),
      bitrate: Number.isFinite(item.bitrate) ? item.bitrate : 0,
      vip: item.vip === true,
    });
  }
  return options;
}

function applyAudioQualityRuntimeOptions(payload) {
  if (!payload || typeof payload !== "object") return;
  if (
    payload.audioQualityChoices &&
    typeof payload.audioQualityChoices === "object"
  ) {
    const nextChoices = {};
    for (const [rawSource, rawOptions] of Object.entries(
      payload.audioQualityChoices,
    )) {
      const source = String(rawSource || "")
        .trim()
        .toLowerCase();
      const options = normalizeAudioQualityOptions(rawOptions);
      if (source && options) {
        nextChoices[source] = options;
      }
    }
    audioQualityChoices = nextChoices;
  }
  if (
    payload.audioQualityOptions &&
    typeof payload.audioQualityOptions === "object"
  ) {
    const nextOptions = {};
    for (const [source, rawOptions] of Object.entries(
      payload.audioQualityOptions,
    )) {
      const sourceKey = String(source || "")
        .trim()
        .toLowerCase();
      const options = normalizeAudioQualityOptions(rawOptions);
      if (sourceKey && options) {
        nextOptions[sourceKey] = options;
      }
    }
    audioQualityOptions = nextOptions;
  }
  audioQualityWarnings =
    payload.audioQualityWarnings &&
    typeof payload.audioQualityWarnings === "object"
      ? {...payload.audioQualityWarnings}
      : {};
}

function audioQualityOptionText(option) {
  const labelHasBitrate =
    option.bitrate > 0 &&
    new RegExp(`(^|\\D)${option.bitrate}\\s*k`, "i").test(option.label);
  return (
    option.label +
    (option.format ? ` · ${option.format.toUpperCase()}` : "") +
    (option.bitrate && !labelHasBitrate ? ` · ${option.bitrate} kbps` : "")
  );
}

function orderedAudioQualitySources() {
  const container = document.getElementById("setting-audio-quality-sources");
  const configured = String(container?.dataset.sourceOrder || "")
    .split(",")
    .map((source) => source.trim().toLowerCase())
    .filter(Boolean);
  const candidates = [
    ...configured,
    ...AUDIO_QUALITY_SOURCES,
    ...Object.keys(audioQualityChoices),
    ...Object.keys(audioQualityOptions),
  ];
  const seen = new Set();
  return candidates.filter((source) => {
    if (
      !source ||
      seen.has(source) ||
      source === LOCAL_MUSIC_SOURCE ||
      source === LEGACY_LOCAL_MUSIC_SOURCE
    ) {
      return false;
    }
    seen.add(source);
    return true;
  });
}

function populateAudioQualityDefaults(preferred, loading = false) {
  const container = document.getElementById("setting-audio-quality-sources");
  const preferredDefaults = normalizeAudioQualityDefaults(preferred);
  const currentDefaults = normalizeAudioQualityDefaults(
    webSettings.audioQualityDefaults,
  );
  const result = {};
  if (!container) return {...currentDefaults, ...preferredDefaults};

  container.replaceChildren();
  for (const source of orderedAudioQualitySources()) {
    const hasRuntimeChoices = Object.prototype.hasOwnProperty.call(
      audioQualityChoices,
      source,
    );
    const hasRuntimeOptions = Object.prototype.hasOwnProperty.call(
      audioQualityOptions,
      source,
    );
    const availableOptions = hasRuntimeOptions
      ? audioQualityOptions[source] || []
      : [];
    let choices = hasRuntimeChoices ? audioQualityChoices[source] || [] : [];
    if (!choices.length && availableOptions.length) {
      choices = availableOptions;
    }
    if (!choices.length && !hasRuntimeChoices) {
      choices = DEFAULT_AUDIO_QUALITY_OPTIONS.filter(
        (option) =>
          option.value === "high" || option.value === "standard",
      );
    }

    const row = document.createElement("div");
    row.className = "audio-quality-source-row";
    const label = document.createElement("strong");
    label.className = "audio-quality-source-label";
    label.textContent = sourceDisplayName(source);
    row.appendChild(label);

    const group = document.createElement("div");
    group.id = `setting-audio-quality-${source}`;
    group.className = "audio-quality-choice-group";
    group.setAttribute("role", "radiogroup");
    group.setAttribute(
      "aria-label",
      `${sourceDisplayName(source)}默认音质`,
    );
    group.setAttribute(
      "aria-describedby",
      "setting-default-audio-quality-hint",
    );
    const availableValues = new Set(
      availableOptions.map((option) => option.value),
    );
    const requested = normalizeAudioQuality(
      preferredDefaults[source] ||
        currentDefaults[source] ||
        webSettings.defaultAudioQuality ||
        DEFAULT_AUDIO_QUALITY,
    );
    const selectedValue = availableValues.has(requested)
      ? requested
      : availableValues.has(DEFAULT_AUDIO_QUALITY)
        ? DEFAULT_AUDIO_QUALITY
        : availableOptions[0]?.value || "";
    if (selectedValue) result[source] = selectedValue;

    for (const option of choices) {
      const available = availableValues.has(option.value);
      const choice = document.createElement("label");
      choice.className = "audio-quality-choice";
      choice.classList.toggle("is-disabled", !available);
      choice.title = available || loading
        ? audioQualityOptionText(option)
        : `${audioQualityOptionText(option)}（当前 Cookie 不可用）`;

      const input = document.createElement("input");
      input.type = "radio";
      input.name = `setting-audio-quality-${source}`;
      input.value = option.value;
      input.dataset.audioQualitySource = source;
      input.dataset.audioQualityValue = option.value;
      input.checked = available && option.value === selectedValue;
      input.disabled = !available;

      const text = document.createElement("span");
      text.textContent = audioQualityOptionText(option);
      choice.append(input, text);
      group.appendChild(choice);
    }
    row.appendChild(group);
    const qqWarning = source === "qq" && audioQualityWarnings.qq;
    if (!loading && (qqWarning || !availableOptions.length)) {
      const empty = document.createElement("span");
      empty.className = "audio-quality-source-empty";
      empty.textContent = qqWarning || (source === "qq"
        ? "暂未检测到可用音质，重新登录或重启服务后可重试"
        : "当前 Cookie 无可播放音质");
      row.appendChild(empty);
    }
    container.appendChild(row);
  }
  const hint = document.getElementById("setting-default-audio-quality-hint");
  if (hint) {
    const warnings = Object.entries(audioQualityWarnings).filter(
      ([source]) => source !== "qq",
    ).map(
      ([source, warning]) =>
        `${sourceDisplayName(source)}：${warning}`,
    );
    hint.textContent = warnings.length
      ? `部分平台暂时无法刷新：${warnings.join("；")}`
      : "全部音质档位始终显示；灰色档位表示当前 Cookie 不可用。单曲缺少所选档位时会自动向下回退到可播放档位。";
  }
  return result;
}

function applyHighestAvailableAudioQualityDefaults(preferred, sources) {
  const result = normalizeAudioQualityDefaults(preferred);
  for (const rawSource of sources || []) {
    const source = String(rawSource || "")
      .trim()
      .toLowerCase();
    const highest = canonicalAudioQuality(
      audioQualityOptions[source]?.[0]?.value,
    );
    if (source && highest) result[source] = highest;
  }
  return result;
}

function loadWebSettingsFromCache() {
  try {
    const raw = localStorage.getItem(WEB_SETTINGS_KEY);
    if (!raw) return webSettings;
    webSettings = normalizeWebSettings(JSON.parse(raw));
  } catch (_) {}
  return webSettings;
}

function persistWebSettingsCache() {
  try {
    localStorage.setItem(WEB_SETTINGS_KEY, JSON.stringify(webSettings));
  } catch (_) {}
}

let activeSettingsTab = "general";

function setSettingsTab(tabName) {
  const tabs = Array.from(document.querySelectorAll("[data-settings-tab]"));
  const panels = Array.from(document.querySelectorAll("[data-settings-panel]"));
  if (!tabs.length || !panels.length) return;

  const requested = String(tabName || "").trim();
  const target = panels.some((panel) => panel.dataset.settingsPanel === requested)
    ? requested
    : "general";
  activeSettingsTab = target;

  tabs.forEach((tab) => {
    const active = tab.dataset.settingsTab === target;
    tab.classList.toggle("is-active", active);
    tab.setAttribute("aria-selected", String(active));
    tab.tabIndex = active ? 0 : -1;
  });
  panels.forEach((panel) => {
    panel.hidden = panel.dataset.settingsPanel !== target;
  });
}

function bindSettingsTabs() {
  const tabs = Array.from(document.querySelectorAll("[data-settings-tab]"));
  if (!tabs.length) return;

  tabs.forEach((tab, index) => {
    if (tab.dataset.bound === "1") return;
    tab.dataset.bound = "1";
    tab.addEventListener("click", () => setSettingsTab(tab.dataset.settingsTab));
    tab.addEventListener("keydown", (event) => {
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      event.preventDefault();
      const offset = event.key === "ArrowRight" ? 1 : -1;
      const next = tabs[(index + offset + tabs.length) % tabs.length];
      next.focus();
      setSettingsTab(next.dataset.settingsTab);
    });
  });
  setSettingsTab(activeSettingsTab);
}

function applyVideoGenFeatureVisibility() {
  const featureDisplayMap = {
    vgChangeCover: "vg-feature-change-cover",
    vgChangeAudio: "vg-feature-change-audio",
    vgChangeLyric: "vg-feature-change-lyric",
    vgExportVideo: "vg-feature-export-video",
  };

  Object.entries(featureDisplayMap).forEach(([key, elementId]) => {
    const element = document.getElementById(elementId);
    if (!element) return;
    element.style.display = webSettings[key] ? "flex" : "none";
  });
}

function syncWebDAVVisibility() {
  const fields = document.getElementById("webdav-settings-fields");
  if (fields) {
    fields.style.display = webSettings.webdavEnabled ? "block" : "none";
  }
}

function syncSearchFilterControls() {
  const versionToggle = document.getElementById(
    "setting-filter-version-keywords",
  );
  const keywordInput = document.getElementById(
    "setting-version-filter-keywords",
  );
  if (keywordInput) {
    keywordInput.disabled = !versionToggle?.checked;
  }
}

function bindSearchFilterSettingEvents() {
  const versionToggle = document.getElementById(
    "setting-filter-version-keywords",
  );
  if (versionToggle && versionToggle.dataset.bound !== "1") {
    versionToggle.dataset.bound = "1";
    versionToggle.addEventListener("change", syncSearchFilterControls);
  }
  syncSearchFilterControls();
}

function bindWebDAVSettingEvents() {
  const toggle = document.getElementById("setting-webdav-enabled");
  if (!toggle || toggle.dataset.bound === "1") return;
  toggle.dataset.bound = "1";
  toggle.addEventListener("change", () => {
    const fields = document.getElementById("webdav-settings-fields");
    if (fields) fields.style.display = toggle.checked ? "block" : "none";
    syncDownloadTargetHint();
  });
  const localToggle = document.getElementById("setting-webdav-direct-only");
  if (localToggle && localToggle.dataset.bound !== "1") {
    localToggle.dataset.bound = "1";
    localToggle.addEventListener("change", syncDownloadTargetHint);
  }
  const webdavUrlInput = document.getElementById("setting-webdav-url");
  if (webdavUrlInput && webdavUrlInput.dataset.bound !== "1") {
    webdavUrlInput.dataset.bound = "1";
    webdavUrlInput.addEventListener("input", syncDownloadTargetHint);
  }
}

function syncWordLyricExtensionControl() {
  const lyricFormat = document.getElementById("setting-lyric-save-format");
  const wordLyricExt = document.getElementById("setting-word-lyric-extension");
  const group = document.getElementById("setting-word-lyric-extension-group");
  if (!lyricFormat || !wordLyricExt) return;
  const enabled = lyricFormat.value === "word";
  wordLyricExt.disabled = !enabled;
  if (group) {
    group.style.opacity = enabled ? "1" : "0.6";
  }
}

function syncDownloadTargetHint() {
  const directToggle = document.getElementById("setting-webdav-direct-only");
  const hint = document.getElementById("download-target-hint");
  if (!hint) return;
  // 「仅直传 WebDAV」开关（webdavDirectOnly）：开启后音频不落本地磁盘。
  // WebDAV 未配置时开关不生效，下载保持原有本地保存 + 同步上传行为。
  const directOnly = directToggle ? directToggle.checked : false;
  const webdavToggle = document.getElementById("setting-webdav-enabled");
  const webdavEnabled = webdavToggle ? webdavToggle.checked : false;
  const webdavUrlInput = document.getElementById("setting-webdav-url");
  const webdavUrl = webdavUrlInput ? webdavUrlInput.value.trim() : "";
  const webdav = webdavEnabled && webdavUrl !== "";
  if (directOnly && !webdav) {
    hint.textContent = webdavEnabled
      ? "[注意] WebDAV 服务器地址未填写，下载将回落到本地目录保存。"
      : "[注意] 未启用 WebDAV，下载将回落到本地目录保存。";
    return;
  }
  if (directOnly && webdav) {
    hint.textContent = "当前配置：仅上传 WebDAV，不写入本地磁盘。";
  } else if (webdav) {
    hint.textContent = "当前配置：保存到本地目录，并同步上传 WebDAV。";
  } else {
    hint.textContent = "当前配置：仅保存到本地目录。";
  }
}

function floatingLyricsEnabled() {
  return !webSettings.disableFloatingLyrics;
}

function playbackLyricsEnabled() {
  return floatingLyricsEnabled() || !!window.musicDlDesktopLyrics?.enabled;
}

function syncFloatingLyricsSetting() {
  document.body.classList.toggle(
    "floating-lyrics-disabled",
    !floatingLyricsEnabled(),
  );
  if (!window.KaraokeLyrics) return;
  if (!playbackLyricsEnabled()) {
    window.KaraokeLyrics.hide();
    return;
  }
  if (window.ap?.list?.audios) {
    window.ap.list.audios.forEach((audio) => {
      if (!audio || audio.raw_lrc || audio.lrc || !audio.custom_id) return;
      const lyricURLs = lyricURLsForSong({
        id: audio.custom_id,
        source: audio.source || "",
        name: audio.name || "",
        artist: audio.artist || "",
        album: audio.album || "",
        duration: audio.duration || 0,
        extra: audio.extra || "",
      });
      audio.lrc = lyricURLs.line;
      audio.raw_lrc = lyricURLs.auto;
    });
  }
  if (window.ap?.audio && (!window.ap.audio.paused || window.musicDlDesktopLyrics?.enabled)) {
    window.KaraokeLyrics.load(getCurrentAPlayerAudio());
  }
}

function lyricURLsForPlayback(song) {
  if (!playbackLyricsEnabled()) {
    return { line: "", auto: "", download: lyricURLsForSong(song).download };
  }
  return lyricURLsForSong(song);
}

function syncDownloadDirPresetFromInput() {
  const presetSelect = document.getElementById("setting-download-dir-preset");
  const dirInput = document.getElementById("setting-download-dir");
  if (!presetSelect || !dirInput) return;

  const value = String(dirInput.value || "").trim();
  const normalizedValue = value.replace(/\\/g, "/");
  presetSelect.value = DOWNLOAD_DIR_PRESETS.has(normalizedValue)
    ? normalizedValue
    : DOWNLOAD_DIR_CUSTOM_VALUE;
}

function bindDownloadDirPresetEvents() {
  const presetSelect = document.getElementById("setting-download-dir-preset");
  const dirInput = document.getElementById("setting-download-dir");
  if (!presetSelect || !dirInput || presetSelect.dataset.bound === "1") return;

  presetSelect.dataset.bound = "1";
  presetSelect.addEventListener("change", () => {
    if (presetSelect.value === DOWNLOAD_DIR_CUSTOM_VALUE) {
      void pickDownloadFolder();
      return;
    }
    dirInput.value = presetSelect.value;
  });
  dirInput.addEventListener("input", syncDownloadDirPresetFromInput);
}

function normalizeShortcutKey(key) {
  const value = String(key || "").trim();
  if (!value) return "";

  const aliases = {
    space: "Space",
    spacebar: "Space",
    esc: "Escape",
    escape: "Escape",
    enter: "Enter",
    return: "Enter",
    tab: "Tab",
    backspace: "Backspace",
    delete: "Delete",
    del: "Delete",
    insert: "Insert",
    ins: "Insert",
    home: "Home",
    end: "End",
    pageup: "PageUp",
    pgup: "PageUp",
    pagedown: "PageDown",
    pgdn: "PageDown",
    arrowleft: "ArrowLeft",
    left: "ArrowLeft",
    arrowright: "ArrowRight",
    right: "ArrowRight",
    arrowup: "ArrowUp",
    up: "ArrowUp",
    arrowdown: "ArrowDown",
    down: "ArrowDown",
    mediaplaypause: "MediaPlayPause",
    mediatracknext: "MediaTrackNext",
    mediatrackprevious: "MediaTrackPrevious",
    mediastop: "MediaStop",
  };
  const lower = value.toLowerCase();
  if (aliases[lower]) return aliases[lower];

  if (/^key[a-z]$/i.test(value)) return value.slice(3).toUpperCase();
  if (/^digit[0-9]$/i.test(value)) return value.slice(5);
  if (/^f([1-9]|1[0-9]|2[0-4])$/i.test(value)) {
    return value.toUpperCase();
  }
  if (value.length === 1) return value.toUpperCase();
  return value.length <= 32 ? value : "";
}

function normalizeShortcutBinding(binding) {
  const raw = String(binding || "").trim();
  if (!raw) return "";

  const modifiers = new Set();
  let key = "";
  for (const part of raw.split("+")) {
    const value = part.trim();
    if (!value) return "";
    const lower = value.toLowerCase();
    if (lower === "ctrl" || lower === "control") {
      modifiers.add("Ctrl");
    } else if (lower === "alt" || lower === "option") {
      modifiers.add("Alt");
    } else if (lower === "shift") {
      modifiers.add("Shift");
    } else if (
      ["meta", "cmd", "command", "win", "super"].includes(lower)
    ) {
      modifiers.add("Meta");
    } else {
      if (key) return "";
      key = normalizeShortcutKey(value);
      if (!key) return "";
    }
  }
  if (!key) return "";

  return [
    ...["Ctrl", "Alt", "Shift", "Meta"].filter((modifier) =>
      modifiers.has(modifier),
    ),
    key,
  ].join("+");
}

function shortcutBindingFromKeyboardEvent(event) {
  const ignoredKeys = new Set(["Control", "Shift", "Alt", "Meta"]);
  if (ignoredKeys.has(event.key)) return "";

  const key = normalizeShortcutKey(event.code || event.key);
  if (!key || key === "Unidentified") return "";

  const modifiers = [];
  if (event.ctrlKey) modifiers.push("Ctrl");
  if (event.altKey) modifiers.push("Alt");
  if (event.shiftKey) modifiers.push("Shift");
  if (event.metaKey) modifiers.push("Meta");
  modifiers.push(key);
  return normalizeShortcutBinding(modifiers.join("+"));
}

function shortcutUsesPaginationKey(binding) {
  const parts = normalizeShortcutBinding(binding).split("+");
  const key = parts[parts.length - 1];
  return key === "PageUp" || key === "PageDown";
}

function normalizeLyricFontFamily(value) {
  const family = String(value || "").trim();
  return Object.prototype.hasOwnProperty.call(LYRIC_FONT_FAMILIES, family)
    ? family
    : DEFAULT_LYRIC_FONT_FAMILY;
}

function normalizeLyricFontSize(value) {
  const size = Number.parseInt(value, 10);
  if (!Number.isFinite(size)) return DEFAULT_LYRIC_FONT_SIZE;
  return Math.max(14, Math.min(48, size));
}

function normalizeThemeMode(value) {
  const normalized = String(value || "").trim().toLowerCase();
  return ["light", "dark", "system"].includes(normalized)
    ? normalized
    : DEFAULT_THEME_MODE;
}

function normalizeWebColor(value, fallback) {
  const normalized = String(value || "").trim().toLowerCase();
  return /^#[0-9a-f]{6}$/.test(normalized) ? normalized : fallback;
}

function resolvedThemeMode() {
  const mode = normalizeThemeMode(webSettings.themeMode);
  if (mode !== "system") return mode;
  return SYSTEM_THEME_QUERY?.matches ? "dark" : "light";
}

function applyThemeAppearance(appearance = webSettings) {
  const root = document.documentElement;
  const accent = normalizeWebColor(
    appearance.accentColor,
    DEFAULT_ACCENT_COLOR,
  );
  const lyricHighlight = normalizeWebColor(
    appearance.lyricHighlightColor,
    DEFAULT_LYRIC_HIGHLIGHT_COLOR,
  );
  const themeMode = normalizeThemeMode(appearance.themeMode);
  const theme =
    themeMode === "system"
      ? SYSTEM_THEME_QUERY?.matches
        ? "dark"
        : "light"
      : themeMode;
  const rgb = [1, 3, 5].map((offset) =>
    Number.parseInt(accent.slice(offset, offset + 2), 16),
  );
  // WebView 110 accepts color-mix() in a custom property but drops the
  // entire gradient when a button or the title actually uses that property.
  const mix = (weight, target = 0) =>
    rgb.map((channel) => Math.round(channel * weight + target * (1 - weight))).join(", ");
  const strongRGB = mix(0.82);
  const deepRGB = mix(0.7);
  const lightRGB = mix(0.76, 255);

  root.dataset.theme = theme;
  root.dataset.themeMode = themeMode;
  root.style.colorScheme = theme;
  root.style.setProperty("--primary-color", accent);
  root.style.setProperty("--primary-rgb", rgb.join(", "));
  root.style.setProperty("--primary-strong-rgb", strongRGB);
  root.style.setProperty("--primary-deep-rgb", deepRGB);
  root.style.setProperty("--primary-light-rgb", lightRGB);
  root.style.setProperty("--primary-strong", `rgb(${strongRGB})`);
  root.style.setProperty("--primary-deep", `rgb(${deepRGB})`);
  root.style.setProperty("--primary-light", `rgb(${lightRGB})`);
  root.style.setProperty("--primary-soft", `rgb(${mix(0.18, 255)})`);
  root.style.setProperty("--primary-faint", `rgb(${mix(0.08, 255)})`);
  root.style.setProperty("--primary-border", `rgb(${mix(0.34, 255)})`);
  root.style.setProperty(
    "--primary-gradient",
    `linear-gradient(135deg, rgb(${mix(0.72, 255)}) 0%, rgb(${mix(0.88)}) 100%)`,
  );
  root.style.setProperty("--lyric-highlight-color", lyricHighlight);

  document
    .querySelectorAll(
      ".aplayer-played, .aplayer-thumb, .aplayer-volume, .aplayer-list-cur",
    )
    .forEach((element) => {
      element.style.background = accent;
    });
  document.querySelectorAll(".aplayer-pic").forEach((element) => {
    if (!element.style.backgroundImage || element.style.backgroundImage === "none") {
      element.style.backgroundColor = accent;
    }
  });
}

function syncAppearanceControls(appearance = webSettings) {
  const themeInput = document.getElementById("setting-theme-mode");
  const accentInput = document.getElementById("setting-accent-color");
  const lyricColorInput = document.getElementById(
    "setting-lyric-highlight-color",
  );
  const accentValue = document.getElementById("setting-accent-color-value");
  const lyricColorValue = document.getElementById(
    "setting-lyric-highlight-color-value",
  );
  const themeMode = normalizeThemeMode(appearance.themeMode);
  const accent = normalizeWebColor(
    appearance.accentColor,
    DEFAULT_ACCENT_COLOR,
  );
  const lyricHighlight = normalizeWebColor(
    appearance.lyricHighlightColor,
    DEFAULT_LYRIC_HIGHLIGHT_COLOR,
  );

  if (themeInput) themeInput.value = themeMode;
  if (accentInput) accentInput.value = accent;
  if (lyricColorInput) lyricColorInput.value = lyricHighlight;
  if (accentValue) accentValue.textContent = accent;
  if (lyricColorValue) lyricColorValue.textContent = lyricHighlight;
  document.querySelectorAll("[data-accent-preset]").forEach((button) => {
    const selected =
      normalizeWebColor(button.dataset.accentPreset, "") === accent;
    button.classList.toggle("is-selected", selected);
    button.setAttribute("aria-pressed", String(selected));
  });
}

function appearanceSnapshot(settings = webSettings) {
  return {
    themeMode: normalizeThemeMode(settings.themeMode),
    accentColor: normalizeWebColor(
      settings.accentColor,
      DEFAULT_ACCENT_COLOR,
    ),
    lyricHighlightColor: normalizeWebColor(
      settings.lyricHighlightColor,
      DEFAULT_LYRIC_HIGHLIGHT_COLOR,
    ),
  };
}

function beginAppearancePreview(settings = webSettings) {
  appearancePreviewSettings = appearanceSnapshot(settings);
  applyThemeAppearance(appearancePreviewSettings);
  syncAppearanceControls(appearancePreviewSettings);
}

function updateAppearancePreview(patch) {
  appearancePreviewSettings = appearanceSnapshot({
    ...(appearancePreviewSettings || webSettings),
    ...patch,
  });
  applyThemeAppearance(appearancePreviewSettings);
  syncAppearanceControls(appearancePreviewSettings);
}

function endAppearancePreview() {
  appearancePreviewSettings = null;
  applyThemeAppearance(webSettings);
  syncAppearanceControls(webSettings);
}

function bindAppearanceSettingEvents() {
  const themeInput = document.getElementById("setting-theme-mode");
  const accentInput = document.getElementById("setting-accent-color");
  const lyricColorInput = document.getElementById(
    "setting-lyric-highlight-color",
  );

  if (themeInput && themeInput.dataset.bound !== "1") {
    themeInput.dataset.bound = "1";
    themeInput.addEventListener("change", () => {
      updateAppearancePreview({
        themeMode: normalizeThemeMode(themeInput.value),
      });
    });
  }
  if (accentInput && accentInput.dataset.bound !== "1") {
    accentInput.dataset.bound = "1";
    accentInput.addEventListener("input", () => {
      updateAppearancePreview({
        accentColor: normalizeWebColor(
          accentInput.value,
          DEFAULT_ACCENT_COLOR,
        ),
      });
    });
  }
  if (lyricColorInput && lyricColorInput.dataset.bound !== "1") {
    lyricColorInput.dataset.bound = "1";
    lyricColorInput.addEventListener("input", () => {
      updateAppearancePreview({
        lyricHighlightColor: normalizeWebColor(
          lyricColorInput.value,
          DEFAULT_LYRIC_HIGHLIGHT_COLOR,
        ),
      });
    });
  }
  document.querySelectorAll("[data-accent-preset]").forEach((button) => {
    if (button.dataset.bound === "1") return;
    button.dataset.bound = "1";
    button.addEventListener("click", () => {
      const accent = normalizeWebColor(
        button.dataset.accentPreset,
        DEFAULT_ACCENT_COLOR,
      );
      if (accentInput) accentInput.value = accent;
      updateAppearancePreview({ accentColor: accent });
    });
  });
  if (!document.documentElement.dataset.systemThemeBound && SYSTEM_THEME_QUERY) {
    document.documentElement.dataset.systemThemeBound = "1";
    const handleSystemThemeChange = () => {
      const appearance = appearancePreviewSettings || webSettings;
      if (normalizeThemeMode(appearance.themeMode) === "system") {
        applyThemeAppearance(appearance);
      }
    };
    if (typeof SYSTEM_THEME_QUERY.addEventListener === "function") {
      SYSTEM_THEME_QUERY.addEventListener("change", handleSystemThemeChange);
    } else if (typeof SYSTEM_THEME_QUERY.addListener === "function") {
      SYSTEM_THEME_QUERY.addListener(handleSystemThemeChange);
    }
  }
}

function lyricFontCSSValue(family) {
  return (
    LYRIC_FONT_FAMILIES[normalizeLyricFontFamily(family)] ||
    LYRIC_FONT_FAMILIES[DEFAULT_LYRIC_FONT_FAMILY]
  );
}

function applyLyricAppearance() {
  const family = lyricFontCSSValue(webSettings.lyricFontFamily);
  const size = normalizeLyricFontSize(webSettings.lyricFontSize);
  document.documentElement.style.setProperty("--lyric-font-family", family);
  document.documentElement.style.setProperty("--lyric-font-size", `${size}px`);
  applyThemeAppearance();
}

function updateLyricFontPreview(family, size) {
  const preview = document.getElementById("setting-lyric-font-preview");
  if (!preview) return;
  preview.style.fontFamily = lyricFontCSSValue(family);
  preview.style.fontSize = `${normalizeLyricFontSize(size)}px`;
}

function syncLyricAppearanceControls() {
  const familyInput = document.getElementById("setting-lyric-font-family");
  const sizeInput = document.getElementById("setting-lyric-font-size");
  const sizeValue = document.getElementById(
    "setting-lyric-font-size-value",
  );
  const family = normalizeLyricFontFamily(webSettings.lyricFontFamily);
  const size = normalizeLyricFontSize(webSettings.lyricFontSize);

  if (familyInput) familyInput.value = family;
  if (sizeInput) sizeInput.value = String(size);
  if (sizeValue) sizeValue.textContent = `${size} px`;
  updateLyricFontPreview(family, size);
  applyLyricAppearance();
}

function bindLyricFontSettingEvents() {
  const familyInput = document.getElementById("setting-lyric-font-family");
  const sizeInput = document.getElementById("setting-lyric-font-size");
  const sizeValue = document.getElementById(
    "setting-lyric-font-size-value",
  );
  if (!familyInput || !sizeInput || sizeInput.dataset.bound === "1") return;

  sizeInput.dataset.bound = "1";
  const preview = () => {
    const size = normalizeLyricFontSize(sizeInput.value);
    if (sizeValue) sizeValue.textContent = `${size} px`;
    updateLyricFontPreview(familyInput.value, size);
  };
  familyInput.addEventListener("change", preview);
  sizeInput.addEventListener("input", preview);
}

const PLAYBACK_SHORTCUT_FIELDS = Object.freeze([
  ["shortcutPlayPause", "setting-shortcut-play-pause", "播放 / 暂停"],
  ["shortcutPrevious", "setting-shortcut-previous", "上一首"],
  ["shortcutNext", "setting-shortcut-next", "下一首"],
  ["shortcutSeekBack", "setting-shortcut-seek-back", "后退 10 秒"],
  ["shortcutSeekForward", "setting-shortcut-seek-forward", "前进 10 秒"],
]);

function setShortcutCaptureStatus(message = "", isError = false) {
  const status = document.getElementById("setting-shortcut-status");
  if (!status) return;
  status.textContent =
    message ||
    "点击输入框后按下组合键；Backspace / Delete 清空，Esc 取消。PageUp / PageDown 保留给列表翻页。";
  status.classList.toggle("is-error", isError);
}

function handleShortcutCaptureKeydown(event) {
  if (event.key === "Tab") return;
  event.preventDefault();
  event.stopPropagation();
  const input = event.currentTarget;

  if (event.key === "Escape") {
    input.value = input.dataset.previousValue || "";
    setShortcutCaptureStatus();
    input.blur();
    return;
  }
  if (
    (event.key === "Backspace" || event.key === "Delete") &&
    !event.ctrlKey &&
    !event.altKey &&
    !event.metaKey
  ) {
    input.value = "";
    setShortcutCaptureStatus();
    return;
  }
  if (["Control", "Shift", "Alt", "Meta"].includes(event.key)) return;

  const binding = shortcutBindingFromKeyboardEvent(event);
  if (!binding) return;
  if (shortcutUsesPaginationKey(binding)) {
    setShortcutCaptureStatus(
      "PageUp / PageDown 已用于列表翻页，请换一个按键组合。",
      true,
    );
    return;
  }
  input.value = binding;
  setShortcutCaptureStatus(`已捕获：${binding}`);
}

function syncPlaybackShortcutControls() {
  PLAYBACK_SHORTCUT_FIELDS.forEach(([key, elementId]) => {
    const input = document.getElementById(elementId);
    if (input) input.value = normalizeShortcutBinding(webSettings[key]);
  });
}

function bindPlaybackShortcutSettingEvents() {
  document.querySelectorAll("[data-shortcut-input]").forEach((input) => {
    if (input.dataset.bound === "1") return;
    input.dataset.bound = "1";
    input.addEventListener("focus", () => {
      input.dataset.previousValue = input.value;
      setShortcutCaptureStatus("请按下新的快捷键组合…");
    });
    input.addEventListener("keydown", handleShortcutCaptureKeydown);
    input.addEventListener("blur", () => setShortcutCaptureStatus());
  });
  document.querySelectorAll("[data-shortcut-clear]").forEach((button) => {
    if (button.dataset.bound === "1") return;
    button.dataset.bound = "1";
    button.addEventListener("click", () => {
      const input = document.getElementById(button.dataset.shortcutClear);
      if (!input) return;
      input.value = "";
      setShortcutCaptureStatus();
      input.focus();
    });
  });
}

function readPlaybackShortcutSettingsFromForm() {
  const settings = {};
  const seen = new Map();
  for (const [key, elementId, label] of PLAYBACK_SHORTCUT_FIELDS) {
    const input = document.getElementById(elementId);
    const binding = normalizeShortcutBinding(input?.value || "");
    if (input) input.value = binding;
    settings[key] = binding;
    if (!binding) continue;
    if (shortcutUsesPaginationKey(binding)) {
      throw new Error(`${label} 不能使用 PageUp / PageDown，该按键保留给列表翻页。`);
    }
    if (seen.has(binding)) {
      throw new Error(
        `快捷键冲突：${seen.get(binding)} 和 ${label} 都使用了 ${binding}。`,
      );
    }
    seen.set(binding, label);
  }
  return settings;
}

function readAudioQualityDefaultsFromForm() {
  const defaults = {};
  document
    .querySelectorAll(
      'input[type="radio"][data-audio-quality-source]:checked:not(:disabled)',
    )
    .forEach((input) => {
      const source = String(input.dataset.audioQualitySource || "")
        .trim()
        .toLowerCase();
      const quality = canonicalAudioQuality(input.value);
      if (source && quality) defaults[source] = quality;
    });
  return defaults;
}

function updateArtistSeparatorPreview(input) {
  const separator = input.value;
  const invalid = /[\\/:*?"<>|\x00-\x1f\x7f-\x9f]/.test(separator) ||
    Array.from(separator).length > 16;
  input.setCustomValidity(invalid ? "最多 16 个字符，不能使用文件名禁用字符或控制字符。" : "");
  const preview = document.getElementById("artist-separator-preview");
  if (preview) {
    preview.value = invalid ? input.validationMessage :
      separator ? ["周华健", "成龙", "李宗盛"].join(separator) : preview.defaultValue;
  }
}

function applyWebSettings(settings, { keepQualityForm = false } = {}) {
  const wasAutoSwitchInvalidSourcesEnabled =
    isAutoSwitchInvalidSourcesEnabled();
  webSettings = normalizeWebSettings(settings);
  appearancePreviewSettings = null;
  persistWebSettingsCache();

  const requireAuthToggle = document.getElementById("setting-require-auth");
  if (requireAuthToggle) {
    requireAuthToggle.checked = webSettings.requireAuth;
    if (!requireAuthToggle.dataset.bound) {
      requireAuthToggle.dataset.bound = "1";
      requireAuthToggle.addEventListener("change", onRequireAuthToggle);
    }
  }
  const aiTokenToggle = document.getElementById("setting-ai-token-required");
  if (aiTokenToggle) {
    aiTokenToggle.checked = webSettings.aiTokenRequired;
    if (!aiTokenToggle.dataset.bound) {
      aiTokenToggle.dataset.bound = "1";
      aiTokenToggle.addEventListener("change", onAITokenRequiredToggle);
    }
  }
  syncAITokenSection();
  const embedToggle = document.getElementById("setting-embed-download");
  if (embedToggle) {
    embedToggle.checked = webSettings.embedDownload;
  }
  const webdavDirectOnlyToggle = document.getElementById(
    "setting-webdav-direct-only",
  );
  if (webdavDirectOnlyToggle) {
    webdavDirectOnlyToggle.checked = webSettings.webdavDirectOnly;
  }
  const lyricFormat = document.getElementById("setting-lyric-save-format");
  if (lyricFormat) {
    lyricFormat.value = webSettings.lyricSaveFormat;
    if (lyricFormat.dataset.boundWordExt !== "1") {
      lyricFormat.dataset.boundWordExt = "1";
      lyricFormat.addEventListener("change", syncWordLyricExtensionControl);
    }
  }
  const wordLyricExt = document.getElementById("setting-word-lyric-extension");
  if (wordLyricExt) {
    wordLyricExt.value = webSettings.wordLyricExtension;
  }
  syncWordLyricExtensionControl();
  const albumM3U8Toggle = document.getElementById("setting-generate-album-m3u8");
  if (albumM3U8Toggle) albumM3U8Toggle.checked = webSettings.generateAlbumM3U8;
  const downloadLyricsToggle = document.getElementById(
    "setting-download-lyrics-to-local",
  );
  if (downloadLyricsToggle) {
    downloadLyricsToggle.checked = webSettings.downloadLyricsToLocal;
  }
  if (!keepQualityForm) {
    // A fresh local read may belong to a different account than the last modal.
    const loadingQuality = !settings?.audioQualityOptions;
    if (loadingQuality) audioQualityOptions = {};
    applyAudioQualityRuntimeOptions(settings);
    const selectedDefaults = populateAudioQualityDefaults(
      webSettings.audioQualityDefaults,
      loadingQuality,
    );
    if (loadingQuality) {
      const hint = document.getElementById("setting-default-audio-quality-hint");
      if (hint) hint.textContent = "正在后台查询可用音质，其他设置可正常使用。";
    } else {
      webSettings.audioQualityDefaults = selectedDefaults;
    }
  }

  const webdavEnabledToggle = document.getElementById(
    "setting-webdav-enabled",
  );
  if (webdavEnabledToggle) {
    webdavEnabledToggle.checked = webSettings.webdavEnabled;
  }
  const webdavUrlInput = document.getElementById("setting-webdav-url");
  if (webdavUrlInput) {
    webdavUrlInput.value = webSettings.webdavUrl;
  }
  const webdavUsernameInput = document.getElementById(
    "setting-webdav-username",
  );
  if (webdavUsernameInput) {
    webdavUsernameInput.value = webSettings.webdavUsername;
  }
  const webdavPasswordInput = document.getElementById(
    "setting-webdav-password",
  );
  if (webdavPasswordInput) {
    webdavPasswordInput.value = webSettings.webdavPassword;
  }
  const webdavDirInput = document.getElementById("setting-webdav-dir");
  if (webdavDirInput) {
    webdavDirInput.value = webSettings.webdavDir;
  }
  syncDownloadTargetHint();
  const sodaSignerUrlInput = document.getElementById("setting-soda-signer-url");
  if (sodaSignerUrlInput) {
    sodaSignerUrlInput.value = webSettings.sodaSignerUrl;
  }
  const sodaSignerTokenInput = document.getElementById(
    "setting-soda-signer-token",
  );
  if (sodaSignerTokenInput) {
    sodaSignerTokenInput.value = "";
  }
  const sodaClientDirInput = document.getElementById("setting-soda-client-dir");
  if (sodaClientDirInput) {
    sodaClientDirInput.value = webSettings.sodaClientDir;
  }
  const sodaLocalSignerState = document.getElementById(
    "setting-soda-local-signer-state",
  );
  if (sodaLocalSignerState) {
    sodaLocalSignerState.textContent = webSettings.sodaLocalSignerAvailable
      ? "已检测到本机签名器：留空地址即可用。"
      : "未检测到本机签名器：请安装汽水官方客户端（或 Node.js），或填写下面的远程签名服务地址。";
  }
  bindWebDAVSettingEvents();
  syncWebDAVVisibility();

  const dirInput = document.getElementById("setting-download-dir");
  if (dirInput) {
    dirInput.value = webSettings.downloadDir;
    const preset = document.getElementById("setting-download-dir-preset");
    if (settings?.appDownloadDir && preset) {
      const dir = settings.appDownloadDir;
      if (!preset.querySelector("[data-app-default]")) {
        const option = new Option("系统默认：" + dir, dir);
        option.dataset.appDefault = "1";
        preset.options[0] = option;
        DOWNLOAD_DIR_PRESETS.add(dir);
      }
      dirInput.placeholder = dir;
      const hint = document.getElementById("setting-download-dir-hint");
      if (hint) hint.textContent = "默认目录为 " + dir + "。也可以填写其他有写入权限的音乐目录。";
    }
  }
  bindDownloadDirPresetEvents();
  syncDownloadDirPresetFromInput();

  const filenameTemplateInput = document.getElementById(
    "setting-download-filename-template",
  );
  if (filenameTemplateInput) {
    filenameTemplateInput.value = webSettings.downloadFilenameTemplate;
  }
  const separatorInput = document.getElementById("setting-download-artist-separator");
  if (separatorInput) {
    separatorInput.value = webSettings.downloadArtistSeparator;
    separatorInput.oninput = () => updateArtistSeparatorPreview(separatorInput);
    for (const preset of separatorInput.parentElement.querySelectorAll("[data-separator]")) {
      preset.onclick = () => {
        separatorInput.value = preset.dataset.separator;
        updateArtistSeparatorPreview(separatorInput);
      };
    }
    updateArtistSeparatorPreview(separatorInput);
  }

  const downloadTipDurationInput = document.getElementById(
    "setting-download-tip-duration",
  );
  if (downloadTipDurationInput) {
    downloadTipDurationInput.value = String(webSettings.downloadTipDuration);
  }

  const floatingLyricsToggle = document.getElementById(
    "setting-floating-lyrics",
  );
  if (floatingLyricsToggle) {
    floatingLyricsToggle.checked = !webSettings.disableFloatingLyrics;
  }
  const bluetoothLyricToggle = document.getElementById(
    "setting-bluetooth-lyric",
  );
  if (bluetoothLyricToggle) {
    bluetoothLyricToggle.checked = !!webSettings.bluetoothLyric;
  }
  window.musicDlBluetoothLyricEnabled = !!webSettings.bluetoothLyric;
  lastBluetoothLyricLine = "";
  syncMediaSession();
  const normalizeVolumeToggle = document.getElementById(
    "setting-normalize-playback-volume",
  );
  if (normalizeVolumeToggle) {
    normalizeVolumeToggle.checked = !!webSettings.normalizePlaybackVolume;
    if (useIOSMediaPlayback && !window.musicDlSetNormalization) {
      normalizeVolumeToggle.checked = false;
      normalizeVolumeToggle.disabled = true;
      const hint = normalizeVolumeToggle
        .closest(".setting-item")
        ?.querySelector(".setting-hint");
      if (hint) {
        hint.textContent =
          "为保持锁屏和后台播放，iOS 使用原生音频输出，不支持响度均衡和实时频谱。";
      }
    }
  }
  bindLyricFontSettingEvents();
  syncLyricAppearanceControls();
  bindAppearanceSettingEvents();
  syncAppearanceControls();
  applyThemeAppearance();
  bindPlaybackShortcutSettingEvents();
  syncPlaybackShortcutControls();

  const webPageSizeInput = document.getElementById("setting-web-page-size");
  if (webPageSizeInput) {
    webPageSizeInput.value = String(
      webSettings.webPageSize || DEFAULT_WEB_PAGE_SIZE,
    );
  }

  const cliPageSizeInput = document.getElementById("setting-cli-page-size");
  if (cliPageSizeInput) {
    cliPageSizeInput.value = String(
      webSettings.cliPageSize || DEFAULT_CLI_PAGE_SIZE,
    );
  }

  const autoSwitchInvalidSourcesToggle = document.getElementById(
    "setting-auto-switch-invalid-sources",
  );
  if (autoSwitchInvalidSourcesToggle) {
    autoSwitchInvalidSourcesToggle.checked =
      webSettings.autoSwitchInvalidSources;
  }

  const autoCacheOnPlayToggle = document.getElementById(
    "setting-auto-cache-on-play",
  );
  if (autoCacheOnPlayToggle) {
    autoCacheOnPlayToggle.checked = webSettings.autoCacheOnPlay;
  }

  const filterVersionToggle = document.getElementById(
    "setting-filter-version-keywords",
  );
  if (filterVersionToggle) {
    filterVersionToggle.checked = webSettings.filterVersionKeywords;
  }
  const versionFilterKeywordsInput = document.getElementById(
    "setting-version-filter-keywords",
  );
  if (versionFilterKeywordsInput) {
    versionFilterKeywordsInput.value = webSettings.versionFilterKeywords;
  }
  const filterShortTracksToggle = document.getElementById(
    "setting-filter-short-tracks",
  );
  if (filterShortTracksToggle) {
    filterShortTracksToggle.checked = webSettings.filterShortTracks;
  }
  const normalizeChineseVariantsToggle = document.getElementById(
    "setting-normalize-chinese-variants",
  );
  if (normalizeChineseVariantsToggle) {
    normalizeChineseVariantsToggle.checked =
      webSettings.normalizeChineseVariants;
  }
  bindSearchFilterSettingEvents();

  const vgChangeCoverToggle = document.getElementById(
    "setting-vg-change-cover",
  );
  if (vgChangeCoverToggle) {
    vgChangeCoverToggle.checked = webSettings.vgChangeCover;
  }

  const vgChangeAudioToggle = document.getElementById(
    "setting-vg-change-audio",
  );
  if (vgChangeAudioToggle) {
    vgChangeAudioToggle.checked = webSettings.vgChangeAudio;
  }

  const vgChangeLyricToggle = document.getElementById(
    "setting-vg-change-lyric",
  );
  if (vgChangeLyricToggle) {
    vgChangeLyricToggle.checked = webSettings.vgChangeLyric;
  }

  const concurrency = document.getElementById("setting-vg-concurrency");
  if (concurrency) concurrency.value = webSettings.vgConcurrency;
  window.VideoQueue?.setLimit(webSettings.vgConcurrency);
  const vgExportVideoToggle = document.getElementById(
    "setting-vg-export-video",
  );
  if (vgExportVideoToggle) {
    vgExportVideoToggle.checked = webSettings.vgExportVideo;
  }

  if (settings && typeof settings === "object" && settings.lanControl) {
    lanControlRuntime = settings.lanControl;
  }
  syncDesktopAndLanSettingsUI();

  applyVideoGenFeatureVisibility();
  syncFloatingLyricsSetting();
  if (typeof syncPlaybackVolumeNormalizer === "function") {
    syncPlaybackVolumeNormalizer();
  }
  refreshDownloadLinks();
  if (webSettings.autoSwitchInvalidSources) {
    if (!wasAutoSwitchInvalidSourcesEnabled) {
      autoSwitchInvalidLastKey = "";
    }
    scheduleAutoSwitchInvalidSources(0);
  } else {
    clearAutoSwitchInvalidTimer();
  }
}

function isLoopbackPageHost() {
  const host = String(window.location.hostname || "").toLowerCase();
  return host === "127.0.0.1" || host === "localhost" || host === "::1" || host === "[::1]";
}

function copyLanUrlText(url) {
  if (!url) return;
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(url).then(
      () => showToast("已复制地址", url, "success", 3000),
      () => showToast("请手动复制", url, "info", 4000),
    );
    return;
  }
  const input = document.createElement("input");
  input.value = url;
  document.body.appendChild(input);
  input.select();
  try {
    document.execCommand("copy");
    showToast("已复制地址", url, "success", 3000);
  } catch (_) {
    showToast("请手动复制", url, "info", 4000);
  } finally {
    input.remove();
  }
}

function renderLanControlBanner() {
  const existing = document.getElementById("lan-remote-quick-banner");
  const shouldShow =
    Boolean(lanControlRuntime?.desktopMode) &&
    Boolean(lanControlRuntime?.enabled) &&
    !isLoopbackPageHost() &&
    !sessionStorage.getItem("musicdl:lanBannerDismissed");

  if (!shouldShow) {
    existing?.remove();
    return;
  }
  if (existing) return;

  const banner = document.createElement("div");
  banner.id = "lan-remote-quick-banner";
  banner.className = "lan-remote-quick-banner";
  banner.innerHTML =
    '<span class="lan-remote-banner-text"><i class="fa-solid fa-tower-broadcast"></i> 正在通过局域网访问，切换到遥控器可直接控制宿主播放器</span>' +
    `<a class="lan-remote-banner-btn" href="${API_ROOT}/remote"><i class="fa-solid fa-gamepad"></i> 打开遥控器</a>` +
    '<button type="button" class="lan-remote-banner-close" aria-label="关闭提示"><i class="fa-solid fa-xmark"></i></button>';
  banner.querySelector(".lan-remote-banner-close")?.addEventListener("click", () => {
    sessionStorage.setItem("musicdl:lanBannerDismissed", "1");
    banner.remove();
  });
  document.body.prepend(banner);
}

function syncDesktopLyricsPreview() {
  const section = document.getElementById("desktop-lyrics-appearance");
  if (!section) return;
  const preview = section.querySelector(".desktop-lyrics-preview");
  const update = () => {
    for (const input of section.querySelectorAll("[data-lyrics-style]")) {
      const name = input.dataset.lyricsStyle;
      const unit = input.type === "color" ? "" : name === "outline" ? "px" : "%";
      input.closest("label").querySelector("output").textContent = input.value + unit;
      const value = name === "outline" ? input.valueAsNumber * 2 : input.value;
      preview.style.setProperty("--" + name, value + unit);
    }
    const family = document.getElementById("setting-lyric-font-family").value;
    const size = document.getElementById("setting-lyric-font-size").value;
    preview.style.fontFamily = lyricFontCSSValue(family);
    preview.style.fontSize = normalizeLyricFontSize(size) + "px";
  };
  update();
  if (section.dataset.bound) return;
  section.dataset.bound = "1";
  section.addEventListener("input", update);
  document.getElementById("setting-lyric-font-family").addEventListener("change", update);
  document.getElementById("setting-lyric-font-size").addEventListener("input", update);
}

function syncDesktopAndLanSettingsUI() {
  const section = document.getElementById("desktop-lan-settings-section");
  const winGroup = document.getElementById("windows-desktop-settings-group");
  const closeToTrayToggle = document.getElementById("setting-close-to-tray");
  const autoStartToggle = document.getElementById("setting-auto-start");
  const startMinimizedToggle = document.getElementById("setting-start-minimized");
  const lanToggle = document.getElementById("setting-lan-control-enabled");
  const urlsBox = document.getElementById("setting-lan-control-urls");

  const desktopLyrics = window.musicDlDesktopLyrics;
  if (desktopLyrics) {
    document.getElementById("desktop-lyrics-settings")?.removeAttribute("hidden");
    const toggle = document.getElementById("setting-desktop-lyrics");
    if (toggle) toggle.checked = desktopLyrics.enabled;
    desktopLyrics.style({
      family: lyricFontCSSValue(webSettings.lyricFontFamily),
      size: normalizeLyricFontSize(webSettings.lyricFontSize),
      color: webSettings.lyricHighlightColor,
    });
    syncDesktopLyricsPreview();
  }
  if (closeToTrayToggle) closeToTrayToggle.checked = !!webSettings.closeToTray;
  if (autoStartToggle) autoStartToggle.checked = !!webSettings.autoStart;
  if (startMinimizedToggle) startMinimizedToggle.checked = !!webSettings.startMinimized;
  if (lanToggle) lanToggle.checked = !!webSettings.lanControlEnabled;

  if (typeof window.musicDlDesktopSettings === "function") {
    try {
      window.musicDlDesktopSettings({
        closeToTray: !!webSettings.closeToTray,
        autoStart: !!webSettings.autoStart,
        startMinimized: !!webSettings.startMinimized,
        lanControlEnabled: !!webSettings.lanControlEnabled,
      });
    } catch (_) {}
  }

  const info = lanControlRuntime;
  if (section) {
    section.style.display = info?.desktopMode ? "block" : "none";
  }
  if (winGroup) {
    winGroup.style.display =
      info?.desktopMode && info?.platform === "windows" ? "block" : "none";
  }
  if (urlsBox) {
    urlsBox.replaceChildren();
    if (info?.desktopMode && webSettings.lanControlEnabled) {
      urlsBox.style.display = "flex";
      const remoteUrls = Array.isArray(info.remoteUrls) ? info.remoteUrls : [];
      const webUrls = Array.isArray(info.webUrls) ? info.webUrls : [];
      if (info.lastError) {
        const errEl = document.createElement("p");
        errEl.className = "lan-url-note is-error";
        errEl.textContent = info.lastError;
        urlsBox.appendChild(errEl);
      }
      if (remoteUrls.length) {
        remoteUrls.forEach((url, idx) => {
          const row = document.createElement("div");
          row.className = "lan-url-row";
          const meta = document.createElement("div");
          meta.className = "lan-url-meta";
          const label = document.createElement("span");
          label.className = "lan-url-label";
          label.textContent = idx === 0 ? "遥控控制地址（推荐手机打开）" : `备用遥控地址 #${idx + 1}`;
          const code = document.createElement("code");
          code.className = "lan-url-code";
          code.textContent = url;
          meta.append(label, code);

          const copyBtn = document.createElement("button");
          copyBtn.type = "button";
          copyBtn.className = "btn-pill lan-url-copy";
          copyBtn.innerHTML = '<i class="fa-regular fa-copy"></i> 复制';
          copyBtn.addEventListener("click", () => copyLanUrlText(url));
          row.append(meta, copyBtn);
          urlsBox.appendChild(row);
        });
        if (webUrls[0]) {
          const hint = document.createElement("p");
          hint.className = "lan-url-note";
          hint.textContent = `完整网页端：${webUrls[0]}（同局域网设备仅可浏览与遥控播放，无法修改本机 Cookie 与系统设置）`;
          urlsBox.appendChild(hint);
        }
      } else {
        const emptyEl = document.createElement("p");
        emptyEl.className = "lan-url-note";
        emptyEl.textContent = `未检测到局域网 IPv4 地址，请确认设备已连接 Wi-Fi 或有线局域网（端口 ${info.port || "37777"}）。`;
        urlsBox.appendChild(emptyEl);
      }
    } else {
      urlsBox.style.display = "none";
    }
  }
  renderLanControlBanner();
}

// Only retry reads while iOS restores the in-process loopback server.
async function fetchConfigRead(path, signal) {
  const localIOS = useIOSMediaPlayback && isLoopbackPageHost();
  const url = API_ROOT + path + (path === "/settings" ? "?local=1" : "");
  const delays = localIOS ? [150, 350, 700, 1200] : [];
  for (let i = 0; ; i++) {
    try {
      return await fetch(url, { signal, headers: { Accept: "application/json" } });
    } catch (error) {
      if (signal?.aborted || error.name === "AbortError" || i >= delays.length) throw error;
      await new Promise((resolve) => setTimeout(resolve, delays[i]));
      if (signal?.aborted) throw error;
    }
  }
}

async function refreshConfigQuality(sequence) {
  try {
    const response = await fetch(API_ROOT + "/settings");
    if (!response.ok) throw new Error("音质查询失败");
    const payload = await response.json();
    if (sequence !== systemConfigLoadSequence) return;
    // Do not overwrite fields edited while the providers were responding.
    const selected = readAudioQualityDefaultsFromForm();
    applyAudioQualityRuntimeOptions(payload);
    populateAudioQualityDefaults({...webSettings.audioQualityDefaults, ...selected});
  } catch (_) {
    if (sequence !== systemConfigLoadSequence) return;
    const hint = document.getElementById("setting-default-audio-quality-hint");
    if (hint) hint.textContent = "暂时无法查询可用音质，已保留原设置。";
  }
}

async function fetchWebSettings() {
  const sequence = systemConfigLoadSequence;
  try {
    const response = await fetchConfigRead("/settings");
    if (!response.ok) return;
    const data = await response.json();
    if (sequence !== systemConfigLoadSequence) return;
    applyWebSettings(data);
  } catch (_) {}
}

function systemConfigReturnURL() {
  const url = new URL(window.location.href);
  url.searchParams.set(OPEN_CONFIG_QUERY, "1");
  return url.pathname + url.search + url.hash;
}

function redirectToConfigAuth(setupRequired = false) {
  const next = encodeURIComponent(systemConfigReturnURL());
  window.location.href = `${API_ROOT}/${setupRequired ? "setup" : "login"}?next=${next}`;
}

function handleConfigAuthResponse(response, payload = null) {
  if (response.status !== 401) return false;
  redirectToConfigAuth(!!(payload && payload.setupRequired));
  return true;
}

function handleLocalDownloadAuthResponse(response, payload = null) {
  if (!response || response.status !== 401) return false;
  const setupRequired = !!(payload && payload.setupRequired);
  const next = encodeURIComponent(
    window.location.pathname + window.location.search + window.location.hash,
  );
  window.location.href = `${API_ROOT}/${setupRequired ? "setup" : "login"}?next=${next}`;
  return true;
}

function setAuthFloatLoggedIn(loggedIn) {
  const form = document.getElementById("auth-float-form");
  const icon = document.getElementById("auth-float-icon");
  if (!form || !icon) return;
  if (window.MUSIC_AUTH_DISABLED) loggedIn = false;
  form.dataset.loggedIn = loggedIn ? "1" : "0";
  form.title = window.MUSIC_AUTH_DISABLED ? "平台登录" : loggedIn ? "退出登录" : "登录";
  form.querySelector("button")?.setAttribute("aria-label", form.title);
  form.classList.toggle("auth-login", !loggedIn);
  form.classList.toggle("auth-logout", loggedIn);
  icon.className = loggedIn
    ? "fa-solid fa-arrow-right-from-bracket"
    : "fa-solid fa-right-to-bracket";
}

async function refreshAuthFloat() {
  try {
    if (window.MUSIC_AUTH_DISABLED) {
      setAuthFloatLoggedIn(false);
      return;
    }
    const response = await fetch(API_ROOT + "/cookies", {
      method: "HEAD",
      headers: { Accept: "application/json" },
    });
    setAuthFloatLoggedIn(response.ok);
  } catch (_) {
    setAuthFloatLoggedIn(false);
  }
}

function bindAuthFloat() {
  const form = document.getElementById("auth-float-form");
  if (!form || form.dataset.bound === "1") return;
  form.dataset.bound = "1";
  form.addEventListener("submit", function (event) {
    if (form.dataset.loggedIn === "1") return;
    event.preventDefault();
    if (window.MUSIC_AUTH_DISABLED) {
      openSystemConfig("cookies");
      return;
    }
    const { pathname, search, hash } = window.location;
    window.location.href = API_ROOT + "/login?next=" + encodeURIComponent(pathname + search + hash);
  });
}

function buildDownloadRequestURL(
  id,
  source,
  name,
  artist,
  album,
  cover,
  extra,
  options = {},
) {
  const params = new URLSearchParams({
    id: String(id || ""),
    source: String(source || ""),
    name: String(name || ""),
    artist: String(artist || ""),
  });

  const albumValue = String(album || "");
  if (albumValue !== "") {
    params.set("album", albumValue);
  }
  const coverValue = String(cover || "");
  if (coverValue !== "") {
    params.set("cover", coverValue);
  }
  const extraValue = String(extra || "");
  if (extraValue !== "" && extraValue !== "{}" && extraValue !== "null") {
    params.set("extra", extraValue);
  }
  if (options.embed) {
    params.set("embed", "1");
  }
  if (options.saveLocal) {
    params.set("save_local", "1");
  }
  if (options.stream) {
    params.set("stream", "1");
  }

  return `${API_ROOT}/download?${params.toString()}`;
}

function buildStreamURL(id, source, name, artist, album, cover, extra) {
  return buildDownloadRequestURL(
    id,
    source,
    name,
    artist,
    album,
    cover,
    extra,
    {
      stream: true,
    },
  );
}

function buildDownloadURL(id, source, name, artist, album, cover, extra) {
  return buildDownloadRequestURL(
    id,
    source,
    name,
    artist,
    album,
    cover,
    extra,
    {
      embed: webSettings.embedDownload,
      saveLocal: true,
    },
  );
}

function buildBrowserDownloadURL(
  id,
  source,
  name,
  artist,
  album,
  cover,
  extra,
) {
  return buildDownloadRequestURL(
    id,
    source,
    name,
    artist,
    album,
    cover,
    extra,
    {
      embed: webSettings.embedDownload,
    },
  );
}

function buildLyricRequestURL(song, endpoint = "lyric", format = "auto") {
  const params = new URLSearchParams({
    id: String(song?.id || ""),
    source: String(song?.source || ""),
    name: String(song?.name || ""),
    artist: String(song?.artist || ""),
    album: String(song?.album || ""),
    duration: String(song?.duration || 0),
    format: String(format || "auto"),
  });

  const extraValue =
    typeof song?.extra === "string"
      ? song.extra
      : JSON.stringify(song?.extra || {});
  if (extraValue && extraValue !== "{}" && extraValue !== "null") {
    params.set("extra", extraValue);
  }

  return `${API_ROOT}/${endpoint}?${params.toString()}`;
}

function lyricURLsForSong(song) {
  return {
    line: buildLyricRequestURL(song, "lyric", "line"),
    auto: buildLyricRequestURL(song, "lyric", "auto"),
    download: buildLyricRequestURL(song, "download_lrc", "export"),
  };
}

window.buildLyricRequestURL = buildLyricRequestURL;
window.lyricURLsForSong = lyricURLsForSong;

function updateDownloadButton(link) {
  if (!link) return;

  const card = link.closest(".song-card");
  if (!card) return;

  const ds = card.dataset;
  link.href = buildDownloadURL(
    ds.id,
    ds.source,
    ds.name,
    ds.artist,
    ds.album || "",
    ds.cover || "",
    ds.extra || "",
  );
  link.title = "保存到本地目录";
}

function updateBrowserDownloadButton(link) {
  if (!link) return;

  const card = link.closest(".song-card");
  if (!card) return;

  const ds = card.dataset;
  link.href = buildBrowserDownloadURL(
    ds.id,
    ds.source,
    ds.name,
    ds.artist,
    ds.album || "",
    ds.cover || "",
    ds.extra || "",
  );
  link.title = "浏览器下载";
}

function updateLyricButton(link) {
  if (!(link instanceof HTMLAnchorElement)) return;

  const card = link.closest(".song-card");
  const song = songFromCard(card);
  if (!song) return;

  link.href = lyricURLsForSong(song).download;
}

function buildCoverDownloadURL(song) {
  const source = String(song?.source || "");
  const params = new URLSearchParams();
  if (isLocalMusicSourceValue(source)) {
    params.set("id", String(song?.id || ""));
    params.set("download", "1");
    params.set("name", String(song?.name || ""));
    params.set("artist", String(song?.artist || ""));
    return `${API_ROOT}/local_music/cover?${params.toString()}`;
  }

  params.set(
    "url",
    String(song?.cover || "https://via.placeholder.com/600?text=No+Cover"),
  );
  params.set("name", String(song?.name || ""));
  params.set("artist", String(song?.artist || ""));
  return `${API_ROOT}/download_cover?${params.toString()}`;
}

function updateCoverButton(link) {
  if (!(link instanceof HTMLAnchorElement)) return;

  const card = link.closest(".song-card");
  const song = songFromCard(card);
  if (!song) return;

  link.href = buildCoverDownloadURL(song);
}

function refreshDownloadLinks(root = document) {
  root.querySelectorAll(".song-card").forEach((card) => {
    updateDownloadButton(card.querySelector(".btn-download"));
    updateBrowserDownloadButton(card.querySelector(".btn-browser-download"));
    updateLyricButton(card.querySelector(".btn-lyric"));
    updateCoverButton(card.querySelector(".btn-cover"));
  });
}

function withSaveLocalParam(url) {
  const target = new URL(String(url || ""), window.location.href);
  target.searchParams.set("save_local", "1");
  return target.toString();
}

async function requestLocalDownload(url) {
  window.musicDlCheckDownloadAccess?.(webSettings, false);
  const response = await fetch(withSaveLocalParam(url), {
    method: "POST",
    headers: {
      Accept: "application/json",
      "X-Requested-With": "XMLHttpRequest",
    },
  });
  const data = await response.json().catch(() => null);
  if (handleLocalDownloadAuthResponse(response, data)) {
    throw new Error((data && data.error) || "请先登录后再保存到本地目录");
  }
  if (!response.ok || !data || data.error) {
    throw new Error((data && data.error) || "保存失败");
  }
  return data;
}

async function handleLyricLocalSave(link) {
  if (!link) return false;
  link.style.pointerEvents = "none";
  link.style.opacity = "0.6";
  try {
    const result = await requestLocalDownload(link.href);
    showToast(
      "歌词已保存",
      result.path || result.filename || "已保存到本地目录",
      "success",
      downloadNoticeDuration(),
    );
    return true;
  } catch (error) {
    showToast(
      "歌词保存失败",
      error.message || "请稍后重试",
      "error",
      downloadNoticeDuration(),
    );
    return false;
  } finally {
    link.style.pointerEvents = "";
    link.style.opacity = "";
  }
}

function formatBatchSongLabel(song) {
  const name = song && song.name ? song.name : "Unknown";
  const artist = song && song.artist ? song.artist : "Unknown";
  return `${name} - ${artist}`;
}

function buildBatchFailureMessage(failures, title) {
  if (!failures || failures.length === 0) {
    return "";
  }

  let message = `\n\n${title} ${failures.length} 首：`;
  failures.forEach((item, index) => {
    const reason = item.reason ? `：${item.reason}` : "";
    message += `\n${index + 1}. ${formatBatchSongLabel(item.song)}${reason}`;
  });
  return message;
}

function downloadNoticeDuration() {
  const seconds = Number(webSettings.downloadTipDuration);
  return (Number.isFinite(seconds) && seconds > 0
    ? Math.min(seconds, 60)
    : DEFAULT_DOWNLOAD_TIP_DURATION) * 1000;
}

function showToast(title, message = "", type = "info", duration = 0) {
  let container = document.getElementById("app-toast-container");
  if (!container) {
    container = document.createElement("div");
    container.id = "app-toast-container";
    container.className = "app-toast-container";
    document.body.appendChild(container);
  }

  const toast = document.createElement("div");
  toast.className = `app-toast app-toast-${type}`;
  toast.innerHTML = [
    '<button type="button" class="app-toast-close" aria-label="关闭提示">&times;</button>',
    `<div class="app-toast-title">${escapeHTML(title)}</div>`,
    message
      ? `<div class="app-toast-message">${escapeHTML(message)}</div>`
      : "",
  ].join("");
  container.appendChild(toast);

  const close = (immediate = false) => {
    if (!toast.isConnected) return;
    if (immediate) {
      toast.remove();
      return;
    }
    toast.classList.add("app-toast-hide");
    window.setTimeout(() => toast.remove(), 220);
  };
  toast.querySelector(".app-toast-close")?.addEventListener("click", () => close());
  if (duration > 0) {
    window.setTimeout(close, duration);
  }
  return close;
}

function inferExtFromContentType(contentType) {
  const raw = String(contentType || "")
    .toLowerCase()
    .split(";")[0]
    .trim();
  switch (raw) {
    case "audio/flac":
    case "audio/x-flac":
      return "flac";
    case "audio/ogg":
    case "application/ogg":
      return "ogg";
    case "audio/mp4":
    case "audio/x-m4a":
    case "audio/aac":
    case "audio/aacp":
      return "m4a";
    case "audio/x-ms-wma":
    case "audio/wma":
      return "wma";
    default:
      return "mp3";
  }
}

function getDownloadFilenameFromResponse(response, song) {
  const disposition = response.headers.get("Content-Disposition") || "";
  const encodedMatch = disposition.match(/filename\*\s*=\s*utf-8''([^;]+)/i);
  if (encodedMatch && encodedMatch[1]) {
    try {
      return decodeURIComponent(encodedMatch[1].trim().replace(/^"|"$/g, ""));
    } catch (_) {}
  }

  const plainMatch =
    disposition.match(/filename\s*=\s*"([^"]+)"/i) ||
    disposition.match(/filename\s*=\s*([^;]+)/i);
  if (plainMatch && plainMatch[1]) {
    return plainMatch[1].trim().replace(/^"|"$/g, "");
  }

  return `${formatBatchSongLabel(song)}.${inferExtFromContentType(response.headers.get("Content-Type"))}`;
}

async function requestBrowserDownload(song) {
  const url = String(song?.url || "").trim();
  if (!url) {
    throw new Error("下载地址为空");
  }

  let frame = document.getElementById("browser-download-frame");
  if (!frame) {
    frame = document.createElement("iframe");
    frame.id = "browser-download-frame";
    frame.name = "browser-download-frame";
    frame.style.display = "none";
    document.body.appendChild(frame);
  }

  const link = document.createElement("a");

  link.href = url;
  link.target = frame.name;
  link.rel = "noopener";
  link.style.display = "none";
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);

  await new Promise((resolve) => window.setTimeout(resolve, 250));

  return {
    triggered: true,
    warning: "",
  };
}

async function handleDownloadClick(link) {
  if (!link) return false;
  link.style.pointerEvents = "none";
  link.style.opacity = "0.6";
  try {
    const result = await enqueueDownloadURLs([link.href], [link.closest(".song-card")?.dataset.duration]);
    showToast("下载队列", result.added ? "已加入等待队列，可在右侧“下载管理”查看。" : "此歌曲已在等待或下载中。", "success", downloadNoticeDuration());
    return true;
  } catch (error) {
    showToast("加入队列失败", error.message, "error", downloadNoticeDuration());
    return false;
  } finally {
    link.style.pointerEvents = "";
    link.style.opacity = "";
  }
}

let navigationAbortController = null;
let pageNavigationEventsBound = false;
let songSortMode = "default";
let songSortDirection = "desc";

function isAppRoute(pathname) {
  return pathname === API_ROOT || pathname.startsWith(`${API_ROOT}/`);
}

let activeSearchType = null;

function saveSelectedSources(type, root = document) {
  if (!type || !window.SourceSelection) return;
  try {
    window.SourceSelection.save(type, root.querySelectorAll(".source-checkbox"), window.localStorage);
  } catch (error) {
    showToast("搜索源记忆失败", "浏览器本地存储不可用，刷新页面后选择可能不会保留。", "error");
  }
}

function bindSourceSelectorButtons(root = document) {
  const checkboxes = root.querySelectorAll(".source-checkbox");
  checkboxes.forEach((checkbox) => {
    if (checkbox.dataset.sourceMemoryBound === "1") return;
    checkbox.dataset.sourceMemoryBound = "1";
    checkbox.addEventListener("change", () => saveSelectedSources(activeSearchType, root));
  });

  const btnAll = document.getElementById("btn-all");
  if (btnAll) {
    btnAll.onclick = () => {
      checkboxes.forEach((cb) => {
        if (!cb.disabled) cb.checked = true;
      });
      saveSelectedSources(activeSearchType, root);
    };
  }

  const btnNone = document.getElementById("btn-none");
  if (btnNone) {
    btnNone.onclick = () => {
      checkboxes.forEach((cb) => {
        if (!cb.disabled) cb.checked = false;
      });
      saveSelectedSources(activeSearchType, root);
    };
  }
}

function isMobileSourceSelectorViewport() {
  try {
    return window.matchMedia("(max-width: 720px)").matches;
  } catch (_) {
    return (window.innerWidth || 0) <= 720;
  }
}

function applySourceSelectorCollapsed(selector, collapsed) {
  if (!selector) return;
  selector.classList.toggle("is-collapsed", !!collapsed);
  const btn = selector.querySelector(".source-collapse-btn");
  if (btn) btn.setAttribute("aria-expanded", collapsed ? "false" : "true");
}

function toggleSourceSelector(force) {
  const selector = document.getElementById("source-selector");
  if (!selector) return;
  const collapsed =
    typeof force === "boolean"
      ? force
      : !selector.classList.contains("is-collapsed");
  applySourceSelectorCollapsed(selector, collapsed);
  try {
    sessionStorage.setItem("sourceSelectorCollapsed", collapsed ? "1" : "0");
  } catch (_) {}
}

function initSourceSelectorCollapse(root = document) {
  const scope =
    root && typeof root.querySelector === "function" ? root : document;
  const selector = scope.querySelector("#source-selector");
  if (!selector) return;
  if (selector.dataset.collapseInit === "1") return;
  selector.dataset.collapseInit = "1";

  const isMobile = isMobileSourceSelectorViewport();
  let collapsed;
  try {
    const stored = sessionStorage.getItem("sourceSelectorCollapsed");
    if (stored === "1" || stored === "0") {
      collapsed = stored === "1";
    }
  } catch (_) {}
  if (typeof collapsed !== "boolean") {
    collapsed = isMobile;
  }
  applySourceSelectorCollapsed(selector, collapsed);
}

let searchShortcutBound = false;
function ensureSearchFocusShortcut() {
  if (searchShortcutBound) return;
  searchShortcutBound = true;
  document.addEventListener("keydown", (event) => {
    if (
      event.key !== "/" ||
      event.ctrlKey ||
      event.metaKey ||
      event.altKey ||
      isEditableElement(event.target)
    ) {
      return;
    }
    const openModal = document.querySelector(
      '.modal-overlay.is-open, .modal-overlay[style*="display: flex"], .modal-overlay[style*="display:flex"], #vg-modal.active',
    );
    if (openModal) return;
    const input = document.getElementById("search-keyword");
    if (!input) return;
    event.preventDefault();
    input.focus();
    input.select();
  });
}

function spawnBrandNotes(anchor) {
  if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
    return;
  }
  const rect = anchor.getBoundingClientRect();
  const glyphs = ["♪", "♫", "♬"];
  const offsets = [
    { x: -24, dx: "-18px", dy: "-38px", rot: "-18deg" },
    { x: 0, dx: "4px", dy: "-46px", rot: "10deg" },
    { x: 24, dx: "22px", dy: "-34px", rot: "20deg" },
  ];
  offsets.forEach((cfg, idx) => {
    const el = document.createElement("span");
    el.className = "brand-floating-note";
    el.textContent = glyphs[idx % glyphs.length];
    el.style.left = `${rect.left + rect.width / 2 + cfg.x}px`;
    el.style.top = `${rect.top + 6}px`;
    el.style.setProperty("--note-dx", cfg.dx);
    el.style.setProperty("--note-dy", cfg.dy);
    el.style.setProperty("--note-rot", cfg.rot);
    document.body.appendChild(el);
    window.setTimeout(() => el.remove(), 820);
  });
}

function bindBrandTitleInteraction(root = document) {
  const scope = root && typeof root.querySelectorAll === "function" ? root : document;
  scope.querySelectorAll(".brand-title-link").forEach((link) => {
    if (link.dataset.brandBound === "1") return;
    link.dataset.brandBound = "1";
    link.addEventListener("click", () => {
      link.classList.remove("is-bouncing");
      void link.offsetWidth;
      link.classList.add("is-bouncing");
      spawnBrandNotes(link);
      window.setTimeout(() => link.classList.remove("is-bouncing"), 560);
    });
  });
}

function bindSearchForm(root = document) {
  bindBrandTitleInteraction(root);
  ensureSearchFocusShortcut();
  const searchForm = root.querySelector("#search-form");
  if (!searchForm) return;

  searchForm.onsubmit = async (event) => {
    event.preventDefault();
    if (searchForm.dataset.loading === "1") return;

    const submitButton = searchForm.querySelector(".search-btn");
    const submitIcon = submitButton?.querySelector("i");
    searchForm.dataset.loading = "1";
    searchForm.setAttribute("aria-busy", "true");
    if (submitButton) {
      submitButton.disabled = true;
      submitButton.title = "搜索中";
    }
    if (submitIcon) {
      submitIcon.className = "fa-solid fa-spinner fa-spin";
    }

    const pageInput = searchForm.querySelector('input[name="page"]');
    if (pageInput) {
      pageInput.value = "1";
    }

    const targetURL = new URL(searchForm.action, window.location.href);
    const params = new URLSearchParams();
    new FormData(searchForm).forEach((value, key) => {
      params.append(key, String(value));
    });
    targetURL.search = params.toString();

    try {
      await navigateTo(targetURL.toString(), { scrollToResults: true });
    } finally {
      if (searchForm.isConnected) {
        delete searchForm.dataset.loading;
        searchForm.removeAttribute("aria-busy");
        if (submitButton) {
          submitButton.disabled = false;
          submitButton.title = "搜索";
        }
        if (submitIcon) {
          submitIcon.className = "fa-solid fa-magnifying-glass";
        }
      }
    }
  };
}

function bindSongCardCovers(root = document) {
  const cards = root.querySelectorAll(".song-card");
  cards.forEach((card) => {
    if (songActionFoldMedia.matches) {
      ensureSongActionFold(card);
    }
    queueInspectSong(card);

    const coverWrap = card.querySelector(".cover-wrapper");
    if (!coverWrap) return;

    coverWrap.style.cursor = "pointer";
    coverWrap.title = "点击生成视频";
    coverWrap.onclick = (e) => {
      e.stopPropagation();
      if (window.VideoGen) {
        const img = coverWrap.querySelector("img");
        const currentCover = img ? img.src : card.dataset.cover || "";

        window.VideoGen.open({
          id: card.dataset.id,
          source: card.dataset.source,
          name: card.dataset.name,
          artist: card.dataset.artist,
          album: card.dataset.album || "",
          cover: currentCover,
          duration: parseInt(card.dataset.duration) || 0,
          extra: card.dataset.extra || "",
        });
      } else {
        console.error("VideoGen library not loaded.");
        alert("视频生成组件加载失败，请刷新页面重试");
      }
    };
  });
}

const songActionFoldMedia = window.matchMedia("(max-width: 768px)");
const refreshSongActionFolds = () => {
  if (!songActionFoldMedia.matches) return;
  document.querySelectorAll(".song-card").forEach(ensureSongActionFold);
};
if (typeof songActionFoldMedia.addEventListener === "function") {
  songActionFoldMedia.addEventListener("change", refreshSongActionFolds);
} else {
  songActionFoldMedia.addListener(refreshSongActionFolds);
}

function ensureSongActionFold(card) {
  const actions = card?.querySelector(".actions");
  if (!actions) return;

  let moreActions = actions.querySelector(".mobile-more-actions");
  if (!moreActions) {
    moreActions = document.createElement("div");
    moreActions.className = "mobile-more-actions";
    actions.appendChild(moreActions);
  }

  Array.from(actions.children).forEach((action) => {
    if (
      action.classList.contains("btn-dl") &&
      !action.classList.contains("btn-primary-download")
    ) {
      moreActions.appendChild(action);
    }
  });

  let toggle = actions.querySelector(".mobile-more-toggle");
  if (!toggle) {
    toggle = document.createElement("button");
    toggle.type = "button";
    toggle.className = "btn-circle mobile-more-toggle";
    toggle.title = "更多下载操作";
    toggle.setAttribute("aria-label", "更多下载操作");
    toggle.setAttribute("aria-expanded", "false");
    toggle.innerHTML =
      '<i class="fa-solid fa-ellipsis" aria-hidden="true"></i>';
    toggle.addEventListener("click", (event) => {
      event.stopPropagation();
      const expanded = !moreActions.classList.contains("is-open");
      moreActions.classList.toggle("is-open", expanded);
      toggle.setAttribute("aria-expanded", String(expanded));
      toggle.classList.toggle("is-open", expanded);
    });
    actions.appendChild(toggle);
  }

  const hasDownloadActions = Boolean(
    moreActions.querySelector(".btn-dl"),
  );
  toggle.hidden = !hasDownloadActions;
  if (!hasDownloadActions) {
    moreActions.classList.remove("is-open");
    toggle.setAttribute("aria-expanded", "false");
    toggle.classList.remove("is-open");
  }
}

// === 本地音乐匹配缓存 ===
function setSongActionMenuState(button, open) {
  const container = button?.closest(".action-more");
  const menu = container?.querySelector(".action-more-menu");
  if (!button || !menu) return;

  menu.hidden = !open;
  button.setAttribute("aria-expanded", String(open));
  button.classList.toggle("is-open", open);
  button.closest(".song-card")?.classList.toggle("menu-open", open);
}

function closeSongActionMenus(exceptButton = null) {
  document.querySelectorAll(".action-more-toggle").forEach((button) => {
    if (button !== exceptButton) setSongActionMenuState(button, false);
  });
}

function toggleSongActionMenu(button, event) {
  event?.preventDefault();
  event?.stopPropagation();
  if (!button) return;

  const shouldOpen =
    button.getAttribute("aria-expanded") !== "true" ||
    Boolean(button.closest(".action-more")?.querySelector(".action-more-menu")?.hidden);
  closeSongActionMenus(button);
  setSongActionMenuState(button, shouldOpen);
}

let localMusicMatchCache = {};
let batchMatchTimer = null;
let autoCachePending = {}; // 防止重复缓存请求
// This state is used by the DOM bootstrap below, so initialize it before any
// page lifecycle callback can access it.
let currentPlayingId = null;
window.currentPlayingId = null;

function isAutoCacheOnPlayEnabled() {
  return webSettings.autoCacheOnPlay === true;
}

function scheduleAutoCache(audio) {
  if (!isAutoCacheOnPlayEnabled()) return;
  const src = audio.source || "";
  if (src === "local" || src === "local-file") return;
  const key = audio.custom_id || audio.name || "";
  if (!key || autoCachePending[key] || localMusicMatchCache[audio.custom_id])
    return;

  autoCachePending[key] = true;
  setTimeout(() => autoCacheTrack(audio, key), 2000);
}

function scheduleAutoCacheMatch(audio, key, attempt = 0) {
  const delays = [1500, 3500, 6500];
  const delay = delays[attempt];
  if (!audio.custom_id || delay === undefined) {
    delete autoCachePending[key];
    return;
  }

  setTimeout(async () => {
    await batchMatchLocalMusic();
    if (localMusicMatchCache[audio.custom_id]) {
      delete autoCachePending[key];
      return;
    }
    scheduleAutoCacheMatch(audio, key, attempt + 1);
  }, delay);
}

async function autoCacheTrack(
  audio,
  key = audio.custom_id || audio.name || "",
) {
  if (
    !isAutoCacheOnPlayEnabled() ||
    !key ||
    localMusicMatchCache[audio.custom_id]
  ) {
    delete autoCachePending[key];
    return;
  }

  try {
    const resp = await fetch(API_ROOT + "/local_music/auto_cache", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Requested-With": "XMLHttpRequest",
      },
      body: JSON.stringify({
        id: audio.custom_id || "",
        source: audio.source || "",
        name: audio.name || "",
        artist: audio.artist || "",
        album: audio.album || "",
        cover: audio.cover || "",
        extra: audio.extra || {},
      }),
    });
    if (!resp.ok) return;
    const data = await resp.json();
    if (data.status === "started" || data.status === "in_progress") {
      scheduleAutoCacheMatch(audio, key);
      return;
    }
  } catch (_) {}
  delete autoCachePending[key];
}

function scheduleBatchLocalMusicMatch() {
  // 只对搜索结果页做匹配（本地音乐页不需要）
  if (isLocalMusicPageActive()) return;
  if (batchMatchTimer) clearTimeout(batchMatchTimer);
  batchMatchTimer = setTimeout(batchMatchLocalMusic, 300);
}

async function batchMatchLocalMusic() {
  const cards = Array.from(document.querySelectorAll(".song-card"));
  const onlineCards = cards.filter((card) => {
    const src = card.dataset.source || "";
    return src !== "local" && src !== "local-file";
  });
  if (onlineCards.length === 0) return;

  const queries = onlineCards.map((card) => ({
    name: card.dataset.name || "",
    artist: card.dataset.artist || "",
  }));

  try {
    const resp = await fetch(API_ROOT + "/local_music/batch_match", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(queries),
    });
    if (!resp.ok) return;
    const data = await resp.json();
    if (!data.matches || data.matches.length === 0) return;

    for (const m of data.matches) {
      const card = onlineCards[m.qi];
      if (!card) continue;
      // 缓存匹配结果（key = 歌曲id）
      localMusicMatchCache[card.dataset.id] = m;
      // 添加 "本地已有" 标签
      addLocalMatchBadge(card, m);
    }
  } catch (_) {
    // 静默失败
  }
}

function addLocalMatchBadge(card, match) {
  // 避免重复添加
  if (card.querySelector(".tag-local-match")) return;
  const tagsEl = card.querySelector(".tags");
  if (!tagsEl) return;
  const badge = document.createElement("span");
  badge.className = "tag tag-local-match";
  badge.title = `本地已有: ${match.ext || "音频"} (${formatSizeBytes(match.size || 0)})，播放将优先使用本地文件`;
  badge.textContent = "本地已有";
  badge.style.cssText = "background:#e3f2fd;color:#3182ce;cursor:default;";
  // 插入到 source tag 后面
  const srcTag = tagsEl.querySelector(".tag-src");
  if (srcTag && srcTag.nextSibling) {
    tagsEl.insertBefore(badge, srcTag.nextSibling);
  } else {
    tagsEl.appendChild(badge);
  }
}

function formatSizeBytes(bytes) {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024) return bytes + "B";
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + "KB";
  return (bytes / 1048576).toFixed(1) + "MB";
}

// Recommendation cards can still carry the provider's old count on back navigation.
// Keep only counts from successful details in this page session.
const loadedTrackCounts = new Map();

function syncPlaylistCardCounts(root) {
  for (const button of root.querySelectorAll("[data-external-id][data-track-count]")) {
    const { source, contentType, externalId, trackCount } = button.dataset;
    if (!source || !externalId) continue;
    const key = JSON.stringify([source, contentType, externalId]);
    const card = button.closest(".playlist-card");
    if (!card) {
      if (button.hasAttribute("data-loaded-count") && Number(trackCount) > 0) {
        loadedTrackCounts.set(key, trackCount);
      }
      continue;
    }
    const count = loadedTrackCounts.get(key);
    if (!count) continue;
    button.dataset.trackCount = count;
    const label = card.querySelector(".playlist-count");
    if (label) label.textContent = "共 " + count + " 首";
  }
}

function initializePageContent(root = document) {
  syncPlaylistCardCounts(root);
  resetAutoSwitchInvalidState();
  bindSourceSelectorButtons(root);
  initSourceSelectorCollapse(root);
  bindSearchForm(root);
  bindSongSortControls(root);
  bindSongListTools(root);

  const initialTypeEl = root.querySelector('input[name="type"]:checked');
  if (initialTypeEl) {
    toggleSearchType(initialTypeEl.value);
  }

  refreshDownloadLinks(root);
  bindSongCardCovers(root);
  updateBatchToolbar();
  highlightCard(currentPlayingId);
  syncAllPlayButtons();
  syncMediaSession();
  initializeLocalMusicPage(root);
  scheduleBatchLocalMusicMatch();
  syncTVFocusableElements(root);
  scheduleTVInitialFocus();
}

function setSongListToolsOpen(tools, isOpen) {
  if (!tools) return;
  const trigger = tools.querySelector(".song-list-tools-trigger");
  const popover = tools.querySelector(".song-list-tools-popover");
  if (!trigger || !popover) return;
  popover.hidden = !isOpen;
  trigger.setAttribute("aria-expanded", isOpen ? "true" : "false");
}

function closeSongListTools() {
  document.querySelectorAll(".song-list-tools").forEach((tools) => {
    setSongListToolsOpen(tools, false);
  });
}

function toggleSongListTools(event) {
  event?.stopPropagation();
  const tools = event?.currentTarget?.closest(".song-list-tools");
  if (!tools) return;
  const popover = tools.querySelector(".song-list-tools-popover");
  const isOpen = popover ? !popover.hidden : false;
  closeSongListTools();
  setSongListToolsOpen(tools, !isOpen);
}

function bindSongListTools(root = document) {
  const scope = root && typeof root.querySelectorAll === "function" ? root : document;
  scope.querySelectorAll(".song-list-tools").forEach((tools) => {
    if (tools.dataset.bound === "1") return;
    tools.dataset.bound = "1";
    setSongListToolsOpen(tools, false);
  });
}

function shouldHandleInternalNavigation(link, event) {
  if (!link || event.defaultPrevented) return false;
  if (
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  ) {
    return false;
  }
  if (link.hasAttribute("download")) return false;

  const hrefAttr = String(link.getAttribute("href") || "").trim();
  if (
    !hrefAttr ||
    hrefAttr.startsWith("#") ||
    hrefAttr.startsWith("javascript:") ||
    hrefAttr.startsWith("mailto:") ||
    hrefAttr.startsWith("tel:")
  ) {
    return false;
  }

  const targetAttr = String(link.getAttribute("target") || "")
    .trim()
    .toLowerCase();
  if (targetAttr && targetAttr !== "_self") {
    return false;
  }

  if (
    link.classList.contains("btn-download") ||
    link.classList.contains("btn-lyric") ||
    link.classList.contains("btn-cover")
  ) {
    return false;
  }

  let targetURL;
  try {
    targetURL = new URL(hrefAttr, window.location.href);
  } catch (_) {
    return false;
  }

  return (
    targetURL.origin === window.location.origin &&
    isAppRoute(targetURL.pathname)
  );
}

function syncRightToolbar(nextDoc, currentContainer) {
  const currentToolbar = document.querySelector(".right-toolbar");
  const nextToolbar = nextDoc.querySelector(".right-toolbar");

  if (!nextToolbar) {
    if (currentToolbar) currentToolbar.remove();
    return;
  }

  // 分页区由服务端按当前结果页生成，Ajax 导航时必须整体替换，避免保留上一页的按钮状态。
  if (currentToolbar) {
    currentToolbar.replaceWith(nextToolbar.cloneNode(true));
  } else if (currentContainer) {
    currentContainer.before(nextToolbar.cloneNode(true));
  }
  initializeRightToolbar();
  bindAuthFloat();
  refreshAuthFloat();
}

const RIGHT_TOOLBAR_STORAGE_KEY = "musicdl:rightToolbar";
const rightToolbarMobileMedia = window.matchMedia("(max-width: 768px)");

function readRightToolbarPreference() {
  try {
    const saved = JSON.parse(
      localStorage.getItem(RIGHT_TOOLBAR_STORAGE_KEY) || "null",
    );
    return saved && typeof saved === "object" ? saved : {};
  } catch (_) {
    return {};
  }
}

function persistRightToolbarPreference(toolbar, patch = {}) {
  const previous = readRightToolbarPreference();
  const next = {
    ...previous,
    collapsed: toolbar.classList.contains("is-collapsed"),
    top: Number.parseFloat(toolbar.style.getPropertyValue("--rt-mobile-top")) || null,
    ...patch,
  };
  try {
    localStorage.setItem(RIGHT_TOOLBAR_STORAGE_KEY, JSON.stringify(next));
  } catch (_) {}
}

function setRightToolbarCollapsed(toolbar, collapsed) {
  if (!toolbar) return;
  toolbar.classList.toggle("is-collapsed", Boolean(collapsed));
  const toggle = toolbar.querySelector(".right-toolbar-toggle");
  if (!toggle) return;
  toggle.setAttribute("aria-expanded", String(!collapsed));
  const label = collapsed
    ? "展开侧边工具栏（可拖动调整位置）"
    : "折叠侧边工具栏（可拖动调整位置）";
  toggle.title = label;
  toggle.setAttribute("aria-label", label);
  const icon = toggle.querySelector("i");
  if (icon) {
    icon.classList.toggle("fa-chevron-left", Boolean(collapsed));
    icon.classList.toggle("fa-chevron-right", !collapsed);
  }
}

function clampRightToolbarTop(value) {
  const min = 84;
  const max = Math.max(min, window.innerHeight - 84);
  return Math.min(max, Math.max(min, Number(value) || window.innerHeight / 2));
}

function initializeRightToolbar() {
  const toolbar = document.querySelector(".right-toolbar");
  const toggle = toolbar?.querySelector(".right-toolbar-toggle");
  if (!toolbar || !toggle) return;

  const saved = readRightToolbarPreference();
  if (Number.isFinite(Number(saved.top))) {
    toolbar.style.setProperty(
      "--rt-mobile-top",
      String(clampRightToolbarTop(saved.top)) + "px",
    );
  }
  const collapsed = rightToolbarMobileMedia.matches
    ? typeof saved.collapsed === "boolean"
      ? saved.collapsed
      : true
    : false;
  setRightToolbarCollapsed(toolbar, collapsed);
  if (toggle.dataset.toolbarBound === "1") return;
  toggle.dataset.toolbarBound = "1";

  let drag = null;
  let suppressToggleClickUntil = 0;
  toggle.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) return;
    const rect = toolbar.getBoundingClientRect();
    drag = {
      pointerId: event.pointerId,
      startY: event.clientY,
      startedTop: rect.top + rect.height / 2,
      moved: false,
    };
    toggle.setPointerCapture?.(event.pointerId);
    event.stopPropagation();
  });

  toggle.addEventListener("pointermove", (event) => {
    if (!drag || event.pointerId !== drag.pointerId) return;
    const delta = event.clientY - drag.startY;
    if (!drag.moved && Math.abs(delta) < 5) return;
    drag.moved = true;
    event.preventDefault();
    toolbar.classList.add("is-dragging");
    toolbar.style.setProperty(
      "--rt-mobile-top",
      String(clampRightToolbarTop(drag.startedTop + delta)) + "px",
    );
  });

  const finishDrag = (event, cancelled = false) => {
    if (!drag || event.pointerId !== drag.pointerId) return;
    const wasMoved = drag.moved;
    drag = null;
    toolbar.classList.remove("is-dragging");
    if (toggle.hasPointerCapture?.(event.pointerId)) {
      toggle.releasePointerCapture(event.pointerId);
    }
    if (!cancelled && wasMoved) {
      // Do not change layout during pointerup. On touch devices the browser can
      // retarget the compatibility click after the toolbar recenters, which
      // makes a collapse gesture activate whichever page button moves under it.
      suppressToggleClickUntil = performance.now() + 500;
    }
    persistRightToolbarPreference(toolbar);
  };

  toggle.addEventListener("pointerup", (event) => finishDrag(event));
  toggle.addEventListener("pointercancel", (event) =>
    finishDrag(event, true),
  );
  toggle.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (performance.now() < suppressToggleClickUntil) return;
    setRightToolbarCollapsed(
      toolbar,
      !toolbar.classList.contains("is-collapsed"),
    );
    persistRightToolbarPreference(toolbar);
  });
}

const handleRightToolbarViewportChange = () => {
  const toolbar = document.querySelector(".right-toolbar");
  if (!toolbar) return;
  if (!rightToolbarMobileMedia.matches) {
    setRightToolbarCollapsed(toolbar, false);
    return;
  }
  const saved = readRightToolbarPreference();
  setRightToolbarCollapsed(toolbar, saved.collapsed !== false);
};

if (typeof rightToolbarMobileMedia.addEventListener === "function") {
  rightToolbarMobileMedia.addEventListener(
    "change",
    handleRightToolbarViewportChange,
  );
} else {
  rightToolbarMobileMedia.addListener(handleRightToolbarViewportChange);
}

// 结果区顶部至少要有这么多像素可见，才认为用户已经能看到搜索结果。
const MIN_VISIBLE_RESULTS_PX = 120;

// 小屏（安卓 WebView）首屏几乎被搜索框与搜索源面板占满，搜索后若仍停在页面
// 顶部，结果列表会落在首屏之外，用户会误以为"搜索为空"。这里把结果区（无结果
// 时为空状态提示）滚到视口顶部。结果区已有足够高度可见时不滚动，避免桌面端
// 无谓跳动。只在搜索提交时调用，分页/播放列表等内部导航保持原行为。
function scrollToSearchResults() {
  const target =
    document.querySelector(".list-header") ||
    document.querySelector(".no-results");
  if (!target) {
    return;
  }

  const rect = target.getBoundingClientRect();
  if (rect.top >= 0 && window.innerHeight - rect.top >= MIN_VISIBLE_RESULTS_PX) {
    return;
  }

  window.scrollTo({
    top: Math.max(rect.top + window.scrollY - 12, 0),
    behavior: "auto",
  });
}

function navigateBack() {
  if (window.history.length > 1) {
    window.history.back();
    return;
  }
  void navigateTo(API_ROOT + "/");
}

let navProgressTimer = null;
function startNavProgress() {
  const bar = document.getElementById("nav-progress-bar");
  if (!bar) return;
  if (navProgressTimer) {
    clearTimeout(navProgressTimer);
    navProgressTimer = null;
  }
  bar.classList.remove("is-done");
  void bar.offsetWidth;
  bar.classList.add("is-active");
}
function finishNavProgress() {
  const bar = document.getElementById("nav-progress-bar");
  if (!bar) return;
  bar.classList.remove("is-active");
  bar.classList.add("is-done");
  navProgressTimer = setTimeout(() => {
    bar.classList.remove("is-done");
    navProgressTimer = null;
  }, 360);
}

async function navigateTo(url, options = {}) {
  let targetURL;
  try {
    targetURL = new URL(url, window.location.href);
  } catch (_) {
    return false;
  }

  if (
    targetURL.origin !== window.location.origin ||
    !isAppRoute(targetURL.pathname)
  ) {
    window.location.href = targetURL.toString();
    return false;
  }

  if (navigationAbortController) {
    navigationAbortController.abort();
  }

  const controller = new AbortController();
  navigationAbortController = controller;
  startNavProgress();

  try {
    const response = await fetch(targetURL.toString(), {
      headers: {
        "X-Requested-With": "XMLHttpRequest",
      },
      signal: controller.signal,
    });
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }

    const html = await response.text();
    const parser = new DOMParser();
    const nextDoc = parser.parseFromString(html, "text/html");
    const nextContainer = nextDoc.querySelector(".container");
    const currentContainer = document.querySelector(".container");

    if (!nextContainer || !currentContainer) {
      throw new Error("missing container");
    }

    cancelPendingSongInspections();
    currentContainer.innerHTML = nextContainer.innerHTML;
    syncRightToolbar(nextDoc, currentContainer);
    defaultDocumentTitle = nextDoc.title || defaultDocumentTitle;
    document.title = defaultDocumentTitle;

    const renderedPage = getRenderedSearchPageInfo(nextContainer);
    if (renderedPage.total && targetURL.searchParams.has("page")) {
      targetURL.searchParams.set("page", String(renderedPage.current));
    }

    const historyMode = options.historyMode || "push";
    if (historyMode === "replace") {
      window.history.replaceState(null, "", targetURL.toString());
    } else if (historyMode !== "none") {
      if (targetURL.toString() === window.location.href) {
        window.history.replaceState(null, "", targetURL.toString());
      } else {
        window.history.pushState(null, "", targetURL.toString());
      }
    }

    initializePageContent(currentContainer);
    updateFloatPageNav();

    if (options.scrollToResults) {
      scrollToSearchResults();
    } else if (options.scroll !== false) {
      window.scrollTo({ top: 0, behavior: "auto" });
    }

    return true;
  } catch (error) {
    if (error && error.name === "AbortError") {
      return false;
    }
    // WebView 可能不把 console 输出到 logcat，SPA 回退时把错误经桥接回传，
    // 便于在壳层日志里定位是哪一步在安卓端失败。
    try {
      if (globalThis.callback && typeof globalThis.callback.musicDlAppState === "function") {
        globalThis.callback.musicDlAppState(
          "spa_error:" + (error && error.message ? error.message : String(error))
        );
      }
    } catch (_) {}
    window.location.href = targetURL.toString();
    return false;
  } finally {
    if (navigationAbortController === controller) {
      navigationAbortController = null;
      finishNavProgress();
    }
  }
}

function refreshCurrentPageContent(options = {}) {
  if (isLocalMusicPageActive()) {
    return loadLocalMusicPage(getCurrentLocalMusicPage(), {
      force: true,
      updateHistory: false,
      scroll: options.scroll,
    });
  }
  return navigateTo(window.location.href, {
    historyMode: "replace",
    scroll: false,
    ...options,
  });
}

function isEditableElement(element) {
  if (!(element instanceof Element)) return false;
  if (element.isContentEditable) return true;
  return !!element.closest(
    '[contenteditable=""], [contenteditable="true"], input, textarea, select',
  );
}

function hasVisibleModalOverlay() {
  if (document.querySelector("dialog[open]")) return true;
  return Array.from(document.querySelectorAll(".modal-overlay")).some(
    (overlay) => {
      return window.getComputedStyle(overlay).display !== "none";
    },
  );
}

function getActivePaginationState() {
  const paginationBar = Array.from(
    document.querySelectorAll(
      ".pagination-bar[data-current-page][data-total-pages]",
    ),
  ).find((bar) => bar.offsetParent !== null);
  if (!paginationBar) return null;

  const currentPage = parsePositiveInt(paginationBar.dataset.currentPage, 1);
  const totalPages = parsePositiveInt(paginationBar.dataset.totalPages, 1);
  if (totalPages <= 1) return null;

  return { currentPage, totalPages };
}

function handlePaginationShortcut(event) {
  if (event.defaultPrevented || event.isComposing) return;
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  if (
    isEditableElement(event.target) ||
    isEditableElement(document.activeElement)
  )
    return;
  if (hasVisibleModalOverlay()) return;

  let delta = 0;
  if (event.key === "PageUp") {
    delta = -1;
  } else if (event.key === "PageDown") {
    delta = 1;
  }
  if (delta === 0) return;

  const state = getActivePaginationState();
  if (!state) return;

  const nextPage = state.currentPage + delta;
  if (nextPage < 1 || nextPage > state.totalPages) return;

  event.preventDefault();
  goToPage(nextPage);
}

function togglePlayback() {
  if (typeof ap === "undefined" || !ap || !ap.audio) return;
  if (!ap.list || !Array.isArray(ap.list.audios) || ap.list.audios.length === 0)
    return;
  if (ap.audio.paused) {
    ap.play();
  } else {
    ap.pause();
  }
}

function handlePlaybackShortcut(event) {
  if (event.defaultPrevented || event.isComposing) return;
  if (
    isEditableElement(event.target) ||
    isEditableElement(document.activeElement)
  )
    return;
  if (hasVisibleModalOverlay()) return;
  if (
    typeof ap === "undefined" ||
    !ap ||
    !ap.list ||
    !ap.list.audios ||
    ap.list.audios.length === 0
  )
    return;

  const binding = shortcutBindingFromKeyboardEvent(event);
  if (!binding) return;
  const actions = [
    [webSettings.shortcutPlayPause, togglePlayback],
    [webSettings.shortcutPrevious, () => switchTrackByOffset(-1)],
    [webSettings.shortcutNext, () => switchTrackByOffset(1)],
    [webSettings.shortcutSeekBack, () => adjustCurrentTrackPosition(-10)],
    [webSettings.shortcutSeekForward, () => adjustCurrentTrackPosition(10)],
  ];
  const action = actions.find(
    ([shortcut]) =>
      shortcut && normalizeShortcutBinding(shortcut) === binding,
  );
  if (!action) return;

  event.preventDefault();
  if (event.repeat && action[0] === webSettings.shortcutPlayPause) return;
  action[1]();
}

function bindPageNavigationEvents() {
  if (pageNavigationEventsBound) return;
  pageNavigationEventsBound = true;

  document.addEventListener("click", async function (event) {
    const link = event.target.closest(".btn-download");
    if (!link) return;
    event.preventDefault();
    await handleDownloadClick(link);
  });

  document.addEventListener("click", async function (event) {
    const link = event.target.closest(".btn-lyric");
    if (!link || !webSettings.downloadLyricsToLocal) return;
    event.preventDefault();
    await handleLyricLocalSave(link);
  });

  document.addEventListener("click", function (event) {
    if (!event.target.closest(".song-list-tools")) {
      closeSongListTools();
    }
  });

  document.addEventListener("click", function (event) {
    const menuAction = event.target.closest(
      ".action-more-menu a, .action-more-menu button",
    );
    if (menuAction) {
      window.setTimeout(() => closeSongActionMenus(), 0);
      return;
    }
    if (!event.target.closest(".action-more")) {
      closeSongActionMenus();
    }
  });

  document.addEventListener("keydown", function (event) {
    if (event.key !== "Escape") return;
    const openButton = document.querySelector(
      '.action-more-toggle[aria-expanded="true"]',
    );
    if (!openButton) return;
    closeSongActionMenus();
    openButton.focus();
  });

  document.addEventListener(
    "click",
    function (event) {
      const link = event.target.closest("a");
      if (!shouldHandleInternalNavigation(link, event)) return;

      event.preventDefault();
      navigateTo(link.href);
    },
    true,
  );

  document.addEventListener("keydown", handlePaginationShortcut);
  document.addEventListener("keydown", handlePlaybackShortcut);
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") closeSongListTools();
  });

  window.addEventListener("popstate", function () {
    navigateTo(window.location.href, {
      historyMode: "none",
      scroll: false,
    });
  });
}

const TV_UI_QUERY_PARAM = "tv";
const TV_FOCUSABLE_ATTRIBUTE = "data-tv-focusable";
const TV_FOCUSABLE_SELECTOR = '[data-tv-focusable="1"]';
const TV_INTERACTIVE_SELECTOR = [
  "a[href]",
  "button",
  "input:not([type='hidden'])",
  "select",
  "textarea",
  "summary",
  "[role='button']",
  "[role='tab']",
  "[role='link']",
  "[onclick]",
  ".type-option",
  ".source-option",
  ".playlist-card",
  ".song-card",
  ".setting-toggle",
  ".setting-link-row",
  ".collection-item",
  ".rt-btn",
  ".rt-page-num",
  ".aplayer-button",
  ".aplayer-list-toggle",
  ".vg-ctrl-icon",
  ".vg-close",
].join(",");

let tvUIEnabled = false;
let tvUIObserver = null;
let tvInitialFocusTimer = 0;
let tvActiveOverlay = null;
let tvRestoreFocusElement = null;
let tvKeyboardActive = false;

function detectTVUIMode() {
  const params = new URLSearchParams(window.location.search);
  const requested = String(params.get(TV_UI_QUERY_PARAM) || "").toLowerCase();
  if (requested === "1" || requested === "true" || requested === "yes") {
    return true;
  }
  if (requested === "0" || requested === "false" || requested === "no") {
    return false;
  }

  const ua = String(navigator.userAgent || "");
  if (
    /Android[ _-]?TV|Google[ _-]?TV|Fire[ _-]?TV|Smart[ _-]?TV|SMART-TV|BRAVIA|AFT[A-Z0-9]+|MiTV|MiBOX|NVIDIA[ _-]?SHIELD|Web0S|webOS\.TV/i.test(
      ua,
    )
  ) {
    return true;
  }

  try {
    return (
      window.matchMedia("(pointer: none)").matches &&
      window.matchMedia("(min-width: 900px)").matches
    );
  } catch (_) {
    return false;
  }
}

function tvElementVisible(element) {
  if (!element || !element.isConnected) return false;
  if (
    element.hidden ||
    element.matches(":disabled, [aria-disabled='true']") ||
    element.closest(
      "[hidden], [inert], [aria-hidden='true'], [aria-disabled='true']",
    )
  ) {
    return false;
  }
  if (
    element.matches(".source-option") &&
    element.querySelector(".source-checkbox:disabled")
  ) {
    return false;
  }

  const style = window.getComputedStyle(element);
  if (
    style.display === "none" ||
    style.visibility === "hidden" ||
    style.visibility === "collapse" ||
    style.pointerEvents === "none" ||
    Number(style.opacity) === 0
  ) {
    return false;
  }

  const rect = element.getBoundingClientRect();
  return rect.width > 1 && rect.height > 1;
}

function syncTVFocusableElements(root = document) {
  if (!tvUIEnabled || !root || typeof root.querySelectorAll !== "function") {
    return;
  }

  const elements = [];
  if (root.nodeType === Node.ELEMENT_NODE && root.matches(TV_INTERACTIVE_SELECTOR)) {
    elements.push(root);
  }
  root.querySelectorAll(TV_INTERACTIVE_SELECTOR).forEach((element) => {
    elements.push(element);
  });

  elements.forEach((element) => {
    if (
      element.matches("input[type='radio'], input[type='checkbox']") &&
      element.closest("label.type-option, label.setting-toggle")
    ) {
      return;
    }

    const forcedFocusTarget = element.matches("[data-settings-tab]");
    if (
      !forcedFocusTarget &&
      element.hasAttribute("tabindex") &&
      Number(element.getAttribute("tabindex")) < 0
    ) {
      return;
    }
    if (!element.hasAttribute("tabindex")) {
      element.tabIndex = 0;
    }
    element.setAttribute(TV_FOCUSABLE_ATTRIBUTE, "1");
  });
}

function visibleTVOverlays() {
  return Array.from(
    document.querySelectorAll(".modal-overlay, .vg-overlay"),
  ).filter(tvElementVisible);
}

function getActiveTVOverlay() {
  const overlays = visibleTVOverlays();
  return overlays.length ? overlays[overlays.length - 1] : null;
}

function getTVFocusCandidates() {
  syncTVFocusableElements(document);
  const overlay = getActiveTVOverlay();
  const scope = overlay || document;
  return Array.from(scope.querySelectorAll(TV_FOCUSABLE_SELECTOR)).filter(
    tvElementVisible,
  );
}

function activeTVFocusElement() {
  const active = document.activeElement;
  if (active && active.matches && active.matches(TV_FOCUSABLE_SELECTOR)) {
    return active;
  }
  if (active && active.closest) {
    return active.closest(TV_FOCUSABLE_SELECTOR);
  }
  return null;
}

function centerOfRect(rect) {
  return {
    x: rect.left + rect.width / 2,
    y: rect.top + rect.height / 2,
  };
}

function overlapLength(aStart, aEnd, bStart, bEnd) {
  return Math.max(0, Math.min(aEnd, bEnd) - Math.max(aStart, bStart));
}

function bestTVFocusCandidate(direction, current, candidates) {
  const currentRect = current.getBoundingClientRect();
  const currentCenter = centerOfRect(currentRect);
  let best = null;
  let bestScore = Number.POSITIVE_INFINITY;

  candidates.forEach((candidate) => {
    if (candidate === current || !tvElementVisible(candidate)) return;
    const rect = candidate.getBoundingClientRect();
    const center = centerOfRect(rect);
    const dx = center.x - currentCenter.x;
    const dy = center.y - currentCenter.y;

    let primary = 0;
    let perpendicular = 0;
    let overlap = 0;
    if (direction === "left") {
      if (dx >= -4) return;
      primary = -dx;
      perpendicular = Math.abs(dy);
      overlap = overlapLength(currentRect.top, currentRect.bottom, rect.top, rect.bottom);
    } else if (direction === "right") {
      if (dx <= 4) return;
      primary = dx;
      perpendicular = Math.abs(dy);
      overlap = overlapLength(currentRect.top, currentRect.bottom, rect.top, rect.bottom);
    } else if (direction === "up") {
      if (dy >= -4) return;
      primary = -dy;
      perpendicular = Math.abs(dx);
      overlap = overlapLength(currentRect.left, currentRect.right, rect.left, rect.right);
    } else if (direction === "down") {
      if (dy <= 4) return;
      primary = dy;
      perpendicular = Math.abs(dx);
      overlap = overlapLength(currentRect.left, currentRect.right, rect.left, rect.right);
    } else {
      return;
    }

    let score = primary + perpendicular * 1.55 - overlap * 0.55;
    if (overlap <= 0) {
      score += 120;
    }
    if (primary < perpendicular * 0.22) {
      score += 240;
    }
    if (score < bestScore) {
      best = candidate;
      bestScore = score;
    }
  });

  return best;
}

function scrollTVFocusIntoView(element) {
  if (!element || !tvElementVisible(element)) return;
  const rect = element.getBoundingClientRect();
  const topSafe = 54;
  const bottomSafe = Math.max(180, window.innerHeight - 170);
  if (rect.top >= topSafe && rect.bottom <= bottomSafe) {
    return;
  }
  try {
    element.scrollIntoView({
      block: "center",
      inline: "nearest",
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
        ? "auto"
        : "smooth",
    });
  } catch (_) {
    element.scrollIntoView();
  }
}

function markTVKeyboardNavigation() {
  tvKeyboardActive = true;
  document.body.classList.add("tv-keyboard-active");
}

function focusTVElement(element) {
  if (!element || !tvElementVisible(element)) return false;
  try {
    element.focus({ preventScroll: true });
  } catch (_) {
    element.focus();
  }
  markTVKeyboardNavigation();
  scrollTVFocusIntoView(element);
  return document.activeElement === element;
}

function navigateTVFocus(direction) {
  if (!tvUIEnabled) return false;
  const candidates = getTVFocusCandidates();
  if (!candidates.length) return false;

  const current = activeTVFocusElement();
  if (!current) {
    focusTVElement(defaultTVFocusTarget(candidates));
    return true;
  }
  const next = bestTVFocusCandidate(direction, current, candidates);
  if (!next) return false;
  return focusTVElement(next);
}

function firstTVFocusMatch(scope, selectors) {
  for (const selector of selectors) {
    const match = scope.querySelector(selector);
    if (match && tvElementVisible(match)) {
      return match;
    }
  }
  return null;
}

function defaultTVFocusTarget(candidates) {
  const overlay = getActiveTVOverlay();
  const preferred = overlay
    ? firstTVFocusMatch(overlay, [
        "[data-tv-autofocus]",
        ".settings-tab.is-active",
        ".modal-close",
        "button",
        "a[href]",
        "input:not([type='hidden'])",
        "select",
      ])
    : firstTVFocusMatch(document, [
        "[data-tv-default-focus]",
        ".type-option",
        ".source-option",
        "#search-keyword",
        "button",
        "a[href]",
      ]);
  if (preferred && candidates.includes(preferred)) {
    return preferred;
  }
  return candidates[0];
}

function scheduleTVInitialFocus() {
  if (!tvUIEnabled) return;
  window.clearTimeout(tvInitialFocusTimer);
  tvInitialFocusTimer = window.setTimeout(() => {
    syncTVFocusableElements(document);
    const overlay = getActiveTVOverlay();
    const active = activeTVFocusElement();
    const activeBelongsInScope =
      active && (!overlay || overlay.contains(active));
    if (!activeBelongsInScope) {
      focusTVElement(defaultTVFocusTarget(getTVFocusCandidates()));
    }
  }, 80);
}

function activateTVElement(element) {
  if (!element || !tvElementVisible(element)) return false;
  if (element.matches(".song-card")) {
    const playButton = element.querySelector(".btn-play");
    if (playButton) {
      playButton.click();
      return true;
    }
  }
  if (element.matches(".collection-item")) {
    const clickable = element.querySelector(".col-clickable-area");
    if (clickable) {
      clickable.click();
      return true;
    }
  }
  element.click();
  return true;
}

function closeTVTopLayer() {
  if (!tvUIEnabled) return false;

  const videoOverlay = document.getElementById("vg-modal");
  if (
    videoOverlay &&
    tvElementVisible(videoOverlay) &&
    window.VideoGen &&
    typeof window.VideoGen.close === "function"
  ) {
    window.VideoGen.close();
    return true;
  }

  const overlay = getActiveTVOverlay();
  if (overlay) {
    const closeButton = overlay.querySelector(
      "[data-tv-back], .modal-close, [onclick*='style.display = \"none\"'], [onclick*=\"style.display = 'none'\"]",
    );
    if (closeButton) {
      closeButton.click();
    } else {
      overlay.style.display = "none";
    }
    if (tvRestoreFocusElement && tvElementVisible(tvRestoreFocusElement)) {
      window.setTimeout(() => focusTVElement(tvRestoreFocusElement), 0);
    }
    return true;
  }

  const openTools = Array.from(
    document.querySelectorAll(".song-list-tools-popover"),
  ).find((popover) => !popover.hidden);
  if (openTools) {
    closeSongListTools();
    return true;
  }
  return false;
}

function handleTVMediaKey(key) {
  if (
    key === "MediaPlayPause" ||
    key === "PlayPause" ||
    key === "MediaPlay" ||
    key === "MediaPause"
  ) {
    togglePlayback();
    return true;
  }
  if (key === "MediaTrackNext" || key === "MediaFastForward") {
    switchTrackByOffset(1);
    return true;
  }
  if (key === "MediaTrackPrevious" || key === "MediaRewind") {
    switchTrackByOffset(-1);
    return true;
  }
  return false;
}

function handleTVNavigationAction(action) {
  if (!tvUIEnabled) return false;
  if (
    action === "up" ||
    action === "down" ||
    action === "left" ||
    action === "right"
  ) {
    return navigateTVFocus(action);
  }
  if (action === "enter") {
    return activateTVElement(document.activeElement);
  }
  if (action === "back") {
    return closeTVTopLayer();
  }
  if (handleTVMediaKey(action)) {
    return true;
  }
  return false;
}

function handleTVKeyboardEvent(event) {
  if (!tvUIEnabled || event.defaultPrevented || event.isComposing) return;
  if (event.altKey || event.ctrlKey || event.metaKey) return;

  const directionMap = {
    ArrowUp: "up",
    ArrowDown: "down",
    ArrowLeft: "left",
    ArrowRight: "right",
  };
  const direction = directionMap[event.key];
  const current = document.activeElement;
  const currentTag = current ? String(current.tagName || "").toLowerCase() : "";
  const selectingControl =
    currentTag === "select" ||
    (current &&
      current.matches &&
      current.matches("input[type='range'], input[type='file']"));
  const editingText =
    current &&
    current.matches &&
    current.matches(
      "input:not([type='button']):not([type='submit']):not([type='checkbox']):not([type='radio']):not([type='range']), textarea, [contenteditable='true']",
    );

  if (direction) {
    if (
      selectingControl ||
      (editingText &&
        currentTag === "textarea" &&
        (direction === "up" || direction === "down" || direction === "left" || direction === "right")) ||
      (editingText &&
        currentTag === "input" &&
        (direction === "left" || direction === "right"))
    ) {
      return;
    }
    if (handleTVNavigationAction(direction)) {
      event.preventDefault();
      event.stopPropagation();
    }
    return;
  }

  if (event.key === "Enter" || event.key === "NumpadEnter") {
    if (editingText || selectingControl || currentTag === "textarea") {
      return;
    }
    if (handleTVNavigationAction("enter")) {
      event.preventDefault();
      event.stopPropagation();
    }
    return;
  }

  if (event.key === "Escape" || event.key === "BrowserBack") {
    if (handleTVNavigationAction("back")) {
      event.preventDefault();
      event.stopPropagation();
    }
    return;
  }

  if (handleTVMediaKey(event.key)) {
    event.preventDefault();
    event.stopPropagation();
  }
}

function initializeTVMode() {
  tvUIEnabled = detectTVUIMode();
  if (!tvUIEnabled) return;

  document.documentElement.classList.add("tv-ui");
  document.body.classList.add("tv-ui");
  syncTVFocusableElements(document);
  document.addEventListener("keydown", handleTVKeyboardEvent, true);
  document.addEventListener(
    "pointerdown",
    () => {
      tvKeyboardActive = false;
      document.body.classList.remove("tv-keyboard-active");
    },
    { passive: true },
  );
  tvUIObserver = new MutationObserver(() => {
    syncTVFocusableElements(document);
    const nextOverlay = getActiveTVOverlay();
    if (nextOverlay !== tvActiveOverlay) {
      if (nextOverlay && !tvActiveOverlay) {
        tvRestoreFocusElement = activeTVFocusElement();
      }
      tvActiveOverlay = nextOverlay;
      scheduleTVInitialFocus();
    }
  });
  tvUIObserver.observe(document.body, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["class", "hidden", "style", "aria-hidden"],
  });

  window.__musicDlTVNavigate = navigateTVFocus;
  window.__musicDlTVHandleKey = handleTVNavigationAction;
  window.__musicDlHandleBack = closeTVTopLayer;
  scheduleTVInitialFocus();
}

document.addEventListener("DOMContentLoaded", function () {
  initializeTVMode();
  loadWebSettingsFromCache();
  applyWebSettings(webSettings);
  initializeRightToolbar();
  bindSettingsTabs();
  bindAuthFloat();
  refreshAuthFloat();
  fetchWebSettings().finally(() => maybeAutoCheckUpdate());
  setInterval(maybeAutoCheckUpdate, UPDATE_CHECK_INTERVAL);
  bindPageNavigationEvents();
  initializePageContent(document);
  syncTVFocusableElements(document);
  scheduleTVInitialFocus();
  updateFloatPageNav();
  // 直接打开搜索结果链接，或 SPA 失败回退到整页加载时，同样把结果滚入视口。
  // 仅在 URL 带搜索词时触发，普通页面加载不受影响。
  if (new URLSearchParams(window.location.search).get("q")) {
    scrollToSearchResults();
  }
  if (
    new URLSearchParams(window.location.search).get(OPEN_CONFIG_QUERY) === "1"
  ) {
    const url = new URL(window.location.href);
    url.searchParams.delete(OPEN_CONFIG_QUERY);
    window.history.replaceState(null, "", url.toString());
    openSystemConfig();
  }
  return;
  /*

    const cards = document.querySelectorAll('.song-card');
    cards.forEach((card, index) => {
        queueInspectSong(card, index * INSPECT_REQUEST_DELAY_MS);
    });

    cards.forEach(card => {
        const coverWrap = card.querySelector('.cover-wrapper');
        if (!coverWrap) return;
        
        coverWrap.style.cursor = 'pointer';
        coverWrap.title = '点击生成视频';
        
        coverWrap.onclick = (e) => {
            e.stopPropagation();
            if (window.VideoGen) {
                const img = coverWrap.querySelector('img');
                const currentCover = img ? img.src : (card.dataset.cover || '');

                window.VideoGen.open({
                    id: card.dataset.id,
                    source: card.dataset.source,
                    name: card.dataset.name,
                    artist: card.dataset.artist,
                    cover: currentCover,
                    duration: parseInt(card.dataset.duration) || 0
                });
            } else {
                console.error("VideoGen library not loaded.");
                alert("视频生成组件加载失败，请刷新页面重试");
            }
        };
    });

    document.addEventListener('click', async function(event) {
        const link = event.target.closest('.btn-download');
        if (!link) return;
        // 直传模式（仅上传 WebDAV 不落本地）由后端队列分支处理，前端统一入队。
        event.preventDefault();
        await handleDownloadClick(link);
    });

    updateBatchToolbar();

    syncAllPlayButtons();
    */
});

function toggleSearchType(type) {
  const checkboxes = document.querySelectorAll(".source-checkbox");
  const initialSelection = activeSearchType === null;
  const sourceSelector = document.getElementById("source-selector");
  const explicitSelection =
    sourceSelector?.dataset.selectedSourcesExplicit === "true";
  const currentSelection = Array.from(checkboxes)
    .filter((checkbox) => checkbox.checked)
    .map((checkbox) => checkbox.value);
  if (activeSearchType && activeSearchType !== type) saveSelectedSources(activeSearchType);

  const searchInput = document.getElementById("search-keyword");
  const placeholders = {
    song: "搜索歌曲、歌手，或直接粘贴分享链接",
    playlist: "搜索歌单、创建者，或直接粘贴歌单链接",
    album: "搜索专辑、歌手，或直接粘贴专辑链接",
  };
  if (searchInput && placeholders[type]) searchInput.placeholder = placeholders[type];

  let restoredSelection = currentSelection;
  if (window.SourceSelection) {
    try {
      restoredSelection = window.SourceSelection.restore(
        type,
        checkboxes,
        window.localStorage,
        initialSelection,
        initialSelection && explicitSelection,
      );
    } catch (error) {
      console.warn("Failed to restore search source selection:", error);
    }
  }
  activeSearchType = type;

  // A bare /search URL has no sources for the server to use. If localStorage
  // has a different selection, reload once with explicit sources so the result
  // list and the restored checkboxes describe the same search.
  if (
    initialSelection &&
    !explicitSelection &&
    searchInput &&
    String(urlPathWithoutTrailingSlash(window.location.pathname)) ===
      `${urlPathWithoutTrailingSlash(API_ROOT)}/search` &&
    new URL(window.location.href).searchParams.get("q")
  ) {
    let stored = null;
    try {
      stored = window.localStorage.getItem(window.SourceSelection.key(type));
    } catch (_) {}
    if (stored !== null && !sameSourceSelection(currentSelection, restoredSelection)) {
      const url = new URL(window.location.href);
      url.searchParams.delete("sources");
      url.searchParams.set("sources_present", "1");
      for (const source of restoredSelection) {
        url.searchParams.append("sources", source);
      }
      window.location.replace(url.toString());
    }
  }
}

function sameSourceSelection(left, right) {
  if (!Array.isArray(left) || !Array.isArray(right) || left.length !== right.length) {
    return false;
  }
  const leftSorted = [...left].sort();
  const rightSorted = [...right].sort();
  return leftSorted.every((value, index) => value === rightSorted[index]);
}

function urlPathWithoutTrailingSlash(value) {
  return String(value || "").replace(/\/+$/, "");
}

function goToRecommend() {
  const supported = ["netease", "qq", "kugou", "kuwo"];
  const selected = [];
  document.querySelectorAll(".source-checkbox:checked").forEach((cb) => {
    if (supported.includes(cb.value)) {
      selected.push(cb.value);
    }
  });

  if (selected.length === 0) {
    navigateTo(API_ROOT + "/recommend?sources=" + supported.join("&sources="));
  } else {
    navigateTo(API_ROOT + "/recommend?sources=" + selected.join("&sources="));
  }
}

function switchCategorySource(tab) {
  if (!tab) return;
  const panelId = tab.getAttribute("data-target");
  if (!panelId) return;
  const scope = tab.closest(".category-panel") || document;
  scope.querySelectorAll(".category-source-tab").forEach(function (t) {
    t.classList.toggle("is-active", t === tab);
  });
  scope.querySelectorAll(".category-source-panel").forEach(function (p) {
    p.classList.toggle("is-active", p.id === panelId);
  });
}

function goToPlaylistCategories() {
  const selected = [];
  document.querySelectorAll(".source-checkbox:checked").forEach((cb) => {
    if (cb.dataset.categorySupported === "true") {
      selected.push(cb.value);
    }
  });

  if (selected.length === 0) {
    navigateTo(API_ROOT + "/playlist_categories");
  } else {
    navigateTo(
      API_ROOT +
        "/playlist_categories?sources=" +
        selected.map(encodeURIComponent).join("&sources="),
    );
  }
}

function goToUserPlaylists() {
  const selected = [];
  document.querySelectorAll(".source-checkbox:checked").forEach((cb) => {
    if (cb.dataset.userPlaylistSupported === "true") {
      selected.push(cb.value);
    }
  });

  if (selected.length === 0) {
    navigateTo(API_ROOT + "/user_playlists");
  } else {
    navigateTo(
      API_ROOT +
        "/user_playlists?sources=" +
        selected.map(encodeURIComponent).join("&sources="),
    );
  }
}

function goToTopLists() {
  const selected = [];
  document.querySelectorAll(".source-checkbox:checked").forEach((cb) => {
    if (cb.dataset.toplistSupported === "true") {
      selected.push(cb.value);
    }
  });

  if (selected.length === 0) {
    navigateTo(API_ROOT + "/toplists");
  } else {
    navigateTo(
      API_ROOT +
        "/toplists?sources=" +
        selected.map(encodeURIComponent).join("&sources="),
    );
  }
}

function submitPageJump(event, form, onPageChange = goToPage) {
  event.preventDefault();
  const input = form.querySelector("input");
  if (!input || !input.reportValidity()) return false;
  const page = Number(input.value);
  if (Number.isInteger(page) && page >= 1) onPageChange(page);
  return false;
}

function renderPageJump(page, totalPages, onPageChange = "goToPage") {
  return `<form class="page-jump" onsubmit="return submitPageJump(event,this,${onPageChange})"><label>跳至 <input type="number" min="1" max="${totalPages}" step="1" value="${page}" required aria-label="目标页码" inputmode="numeric"> 页</label><button type="submit" class="utility-modal-page-button" aria-label="跳转到指定页">跳转</button></form>`;
}

function goToPage(page, pageSize) {
  const target = parseInt(page, 10);
  if (!Number.isFinite(target) || target < 1) return;
  if (isLocalMusicPageActive()) {
    loadLocalMusicPage(target, {
      updateHistory: true,
      scroll: true,
    });
    return;
  }
  const url = new URL(window.location.href);
  url.searchParams.set("page", String(target));
  const ps = parseInt(pageSize, 10);
  if (Number.isFinite(ps) && ps > 0) {
    url.searchParams.set("page_size", String(ps));
  }
  navigateTo(url.toString());
}

function changePageSize(size) {
  // 同时更新隐藏的 form 输入和下拉框
  const hiddenInput = document.getElementById("page-size-hidden");
  if (hiddenInput) hiddenInput.value = String(size);

  const dropdown = document.getElementById("page-size-select");
  if (dropdown) dropdown.value = String(size);

  // 本地音乐页：走 AJAX 分页
  if (isLocalMusicPageActive()) {
    // 更新工具栏的 pageSize 数据
    const toolbar = document.getElementById("batch-toolbar");
    if (toolbar) toolbar.dataset.pageSize = String(size);
    // 也更新 webSettings 中的值
    webSettings.webPageSize = parseInt(size, 10);
    persistWebSettingsCache();
    void loadLocalMusicPage(1, { updateHistory: true, scroll: true });
    return;
  }

  // 其他页面：完整刷新
  const url = new URL(window.location.href);
  url.searchParams.set("page_size", String(size));
  url.searchParams.set("page", "1");
  window.location.href = url.toString();
}

function parsePositiveInt(value, fallbackValue) {
  const parsed = Number.parseInt(String(value || ""), 10);
  if (!Number.isFinite(parsed) || parsed <= 0) {
    return fallbackValue;
  }
  return parsed;
}

function parseSizeToBytes(value) {
  const raw = String(value || "")
    .trim()
    .toLowerCase();
  if (!raw || raw === "-" || raw === "无效" || raw === "检测失败") return 0;
  const match = raw.match(/([\d.]+)\s*([kmgt]?i?b|[kmgt])?/i);
  if (!match) return parsePositiveInt(raw, 0);
  const number = Number.parseFloat(match[1]);
  if (!Number.isFinite(number) || number <= 0) return 0;
  const unit = String(match[2] || "b").toLowerCase();
  const multipliers = {
    b: 1,
    k: 1024,
    kb: 1024,
    kib: 1024,
    m: 1024 ** 2,
    mb: 1024 ** 2,
    mib: 1024 ** 2,
    g: 1024 ** 3,
    gb: 1024 ** 3,
    gib: 1024 ** 3,
    t: 1024 ** 4,
    tb: 1024 ** 4,
    tib: 1024 ** 4,
  };
  return Math.round(number * (multipliers[unit] || 1));
}

function parseBitrateToKbps(value) {
  const raw = String(value || "")
    .trim()
    .toLowerCase();
  if (!raw || raw === "-") return 0;
  const match = raw.match(/([\d.]+)\s*(k|kbps|kbit\/s|m|mbps|mbit\/s)?/i);
  if (!match) return parsePositiveInt(raw, 0);
  const number = Number.parseFloat(match[1]);
  if (!Number.isFinite(number) || number <= 0) return 0;
  const unit = String(match[2] || "kbps").toLowerCase();
  return unit.startsWith("m") ? Math.round(number * 1000) : Math.round(number);
}

function ensureSongSortIndexes(root = document) {
  const scope =
    root && typeof root.querySelectorAll === "function" ? root : document;
  const cards = Array.from(
    scope.matches && scope.matches(".result-list")
      ? scope.querySelectorAll(".song-card")
      : scope.querySelectorAll(".result-list .song-card"),
  );
  cards.forEach((card, index) => {
    if (!card.dataset.sortIndex) {
      card.dataset.sortIndex = String(index);
    }
    const sortDuration = String(parsePositiveInt(card.dataset.duration, 0));
    if (card.dataset.sortDuration !== sortDuration) {
      card.dataset.sortDuration = sortDuration;
    }
    const sortSize = String(parseSizeToBytes(card.dataset.sortSize || ""));
    if (card.dataset.sortSize !== sortSize) {
      card.dataset.sortSize = sortSize;
    }
    const sortBitrate = String(
      parseBitrateToKbps(card.dataset.sortBitrate || ""),
    );
    if (card.dataset.sortBitrate !== sortBitrate) {
      card.dataset.sortBitrate = sortBitrate;
    }
  });
}

function songSortValue(card, mode) {
  switch (mode) {
    case "quality":
      return parsePositiveInt(card.dataset.sortBitrate, 0);
    case "size":
      return parsePositiveInt(card.dataset.sortSize, 0);
    case "duration":
      return parsePositiveInt(
        card.dataset.sortDuration || card.dataset.duration,
        0,
      );
    default:
      return parsePositiveInt(card.dataset.sortIndex, 0);
  }
}

function applySongSort(root = document) {
  const scope =
    root && typeof root.querySelector === "function" ? root : document;
  const list =
    scope.matches && scope.matches(".result-list")
      ? scope
      : scope.querySelector(".result-list") ||
        document.querySelector(".result-list");
  if (!list) return;
  ensureSongSortIndexes(list);

  const cards = Array.from(list.querySelectorAll(".song-card"));
  const direction = songSortDirection === "asc" ? 1 : -1;
  const sortedCards = cards.slice().sort((a, b) => {
    if (songSortMode === "default") {
      return (
        parsePositiveInt(a.dataset.sortIndex, 0) -
        parsePositiveInt(b.dataset.sortIndex, 0)
      );
    }
    const delta =
      songSortValue(a, songSortMode) - songSortValue(b, songSortMode);
    if (delta !== 0) return delta * direction;
    return (
      parsePositiveInt(a.dataset.sortIndex, 0) -
      parsePositiveInt(b.dataset.sortIndex, 0)
    );
  });
  if (cards.every((card, index) => card === sortedCards[index])) {
    return;
  }

  const fragment = document.createDocumentFragment();
  sortedCards.forEach((card) => fragment.appendChild(card));
  list.appendChild(fragment);
}

function syncSongSortControls(root = document) {
  const scope =
    root && typeof root.querySelector === "function" ? root : document;
  const select =
    scope.querySelector("#song-sort-select") ||
    document.getElementById("song-sort-select");
  if (select) select.value = songSortMode;

  const button =
    scope.querySelector("#song-sort-direction") ||
    document.getElementById("song-sort-direction");
  if (!button) return;
  const descending = songSortDirection !== "asc";
  button.title = descending ? "降序" : "升序";
  button.innerHTML = descending
    ? '<i class="fa-solid fa-arrow-down-wide-short"></i>'
    : '<i class="fa-solid fa-arrow-up-wide-short"></i>';
}

function setSongSortMode(mode) {
  songSortMode = ["default", "quality", "size", "duration"].includes(mode)
    ? mode
    : "default";
  syncSongSortControls();
  applySongSort();
}

function toggleSongSortDirection() {
  songSortDirection = songSortDirection === "asc" ? "desc" : "asc";
  syncSongSortControls();
  applySongSort();
}

function bindSongSortControls(root = document) {
  ensureSongSortIndexes(root);
  syncSongSortControls(root);
  applySongSort(root);
}

function isLocalMusicPageActive(root = document) {
  const scope =
    root && typeof root.querySelector === "function" ? root : document;
  return !!scope.querySelector(
    '#localMusicPageList[data-local-music-page="true"]',
  );
}

function getCurrentLocalMusicPage() {
  const bar = document.getElementById("localMusicPagePagination");
  if (bar) {
    return parsePositiveInt(bar.dataset.currentPage, 1);
  }
  try {
    return parsePositiveInt(
      new URL(window.location.href).searchParams.get("page"),
      1,
    );
  } catch (_) {
    return 1;
  }
}

function getLocalMusicPageSize() {
  return Math.min(
    parsePositiveInt(webSettings.webPageSize, DEFAULT_WEB_PAGE_SIZE),
    200,
  );
}

let queuedLocalMusicPageLoad = null;

function buildLocalMusicPageURL(params) {
  const apiRoot = String(window.API_ROOT || "").replace(/\/+$/, "");
  const url = new URL(`${apiRoot}/local_music`, window.location.origin);
  url.search = params.toString();
  return url.toString();
}

function shouldRetryLocalMusicPageRequest(error) {
  if (!error) return false;
  const message = String(error.message || "");
  return error.name === "TypeError" || /failed to fetch|network/i.test(message);
}

async function fetchLocalMusicPagePayload(params) {
  const requestURL = buildLocalMusicPageURL(params);
  let lastError = null;

  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      const response = await fetch(requestURL, {
        headers: { Accept: "application/json" },
        credentials: "same-origin",
        cache: "no-store",
      });
      const payload = await response.json().catch(() => null);
      if (!response.ok || !payload || payload.error) {
        throw new Error((payload && payload.error) || "加载本地音乐失败");
      }
      return payload;
    } catch (error) {
      lastError = error;
      if (attempt === 0 && shouldRetryLocalMusicPageRequest(error)) {
        await new Promise((resolve) => setTimeout(resolve, 180));
        continue;
      }
    }
  }

  if (shouldRetryLocalMusicPageRequest(lastError)) {
    console.warn("Local music page request failed", lastError);
    throw new Error("本地音乐列表连接失败，请稍后重试");
  }
  throw lastError || new Error("加载本地音乐失败");
}

function setLocalMusicPageHint(message, isError = false) {
  const hint = document.getElementById("localMusicPageHint");
  if (!hint) return;
  hint.textContent = message || "";
  hint.classList.toggle("error", !!isError);
  hint.style.display = message ? "block" : "none";
}

function normalizeSongExtra(extra) {
  if (!extra) return {};
  if (typeof extra === "object" && !Array.isArray(extra)) return extra;
  if (typeof extra === "string") {
    try {
      const parsed = JSON.parse(extra);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        return parsed;
      }
    } catch (_) {}
  }
  return {};
}

function serializeSongExtra(extra) {
  return JSON.stringify(normalizeSongExtra(extra));
}

function localMusicSongFromTrack(track) {
  const extra = normalizeSongExtra(track?.extra);
  return {
    id: String(track?.id || ""),
    source: String(track?.source || LOCAL_MUSIC_SOURCE),
    name: String(track?.name || track?.filename || "未命名音乐"),
    artist: String(track?.artist || "未知歌手"),
    album: String(track?.album || ""),
    cover: String(track?.cover || ""),
    duration: parsePositiveInt(track?.duration, 0),
    extra,
  };
}

function renderLocalMusicPageCardBase(track, options = {}) {
  const song = localMusicSongFromTrack(track);
  const extraJSON = serializeSongExtra(song.extra);
  const album = song.album || "";
  const cover = song.cover || "";
  const revealButton = options.showReveal
    ? `<button type="button" class="btn-circle btn-dl btn-reveal-local" title="打开文件目录"
                        aria-label="打开文件目录：${escapeHTML(song.name)}" onclick="revealLocalMusicFileFromButton(this)">
                    <i class="fa-solid fa-folder-open"></i>
                </button>`
    : "";
  const coverHTML = cover
    ? `<img src="${escapeHTML(cover)}" alt="${escapeHTML(song.name)}" loading="lazy" onerror="this.src='https://via.placeholder.com/150?text=Music'">`
    : `<div style="width:100%;height:100%;display:flex;align-items:center;justify-content:center;color:#ccc;font-size:24px;">♪</div><img src="https://via.placeholder.com/150?text=Music" style="display:none;">`;

  const lyricButton =
    song.extra && song.extra.lyric
      ? `<a href="${escapeHTML(lyricURLsForSong({ ...song, extra: extraJSON }).download)}" id="lrc-${escapeHTML(song.id)}" class="btn-circle btn-dl btn-lyric" title="下载歌词" target="_blank"><i class="fa-solid fa-file-lines"></i></a>`
      : "";
  const coverButton = cover
    ? `<a href="${escapeHTML(buildCoverDownloadURL({ ...song, extra: extraJSON }))}" class="btn-circle btn-dl btn-cover" title="下载封面" target="_blank"><i class="fa-regular fa-image"></i></a>`
    : "";

  return `
        <li class="song-card"
            data-id="${escapeHTML(song.id)}"
            data-source="${escapeHTML(song.source)}"
            data-album-id=""
            data-album="${escapeHTML(album)}"
            data-duration="${song.duration}"
            data-name="${escapeHTML(song.name)}"
            data-artist="${escapeHTML(song.artist)}"
            data-cover="${escapeHTML(cover)}"
            data-sort-size="${parsePositiveInt(track?.size, 0)}"
            data-sort-bitrate="${parsePositiveInt(song.extra?.bitrate, 0)}"
            data-extra='${escapeHTML(extraJSON)}'>
            <div class="checkbox-wrapper">
                <input type="checkbox" class="song-checkbox" onclick="event.stopPropagation(); updateBatchToolbar();">
            </div>
            <div class="cover-wrapper">${coverHTML}</div>
            <div class="song-info">
                <h3>${escapeHTML(song.name)}</h3>
                <div class="artist-line">${renderArtistLineHTML(song)}</div>
                <div class="tags">
                    <span class="tag tag-local">本地</span>
                    <span class="tag tag-duration">${formatDuration(song.duration)}</span>
                    <span class="tag tag-loading" id="size-${escapeHTML(song.id)}">-</span>
                    <span class="tag tag-loading" id="bitrate-${escapeHTML(song.id)}">-</span>
                </div>
            </div>
            <div class="actions">
                <button type="button" class="btn-circle btn-play" title="播放" onclick="playAllAndJumpTo(this)">
                    <i class="fa-solid fa-play"></i>
                </button>
                ${revealButton}
                <button type="button" class="btn-circle btn-fav" title="收藏到自制歌单" onclick="openAddToCollectionModal(this)">
                    <i class="fa-regular fa-heart"></i>
                </button>
                <div class="action-more">
                    <button type="button" class="btn-circle action-more-toggle" title="更多操作"
                            aria-label="更多本地歌曲操作" aria-haspopup="menu" aria-expanded="false"
                            onclick="toggleSongActionMenu(this, event)">
                        <i class="fa-solid fa-ellipsis" aria-hidden="true"></i>
                    </button>
                    <div class="action-more-menu" role="menu" hidden>
                        ${lyricButton || '<span class="btn-circle btn-dl btn-lyric is-disabled" title="暂无歌词" aria-disabled="true"><i class="fa-solid fa-file-lines"></i></span>'}
                        ${coverButton || '<span class="btn-circle btn-dl btn-cover is-disabled" title="暂无封面" aria-disabled="true"><i class="fa-regular fa-image"></i></span>'}
                        <button type="button" class="btn-circle btn-dl" title="导入 LRC" aria-label="导入 LRC" onclick="importTrackLyrics(this)"><i class="fa-solid fa-file-import"></i></button>
                        <button type="button" class="btn-circle btn-dl" title="刮削歌曲信息" aria-label="刮削歌曲信息" onclick="openTrackScraper(this)"><i class="fa-solid fa-wand-magic-sparkles"></i></button>
                        <button type="button" class="btn-circle btn-delete-local" title="删除本地音乐" onclick="deleteLocalMusicFromButton(this)">
                            <i class="fa-solid fa-trash"></i>
                        </button>
                    </div>
                </div>
            </div>
        </li>
    `;
}

function renderLocalMusicPageCard(track) {
  return renderLocalMusicPageCardBase(track, {showReveal: true});
}

function ensureLocalMusicPaginationBar() {
  let bar = document.getElementById("localMusicPagePagination");
  if (bar) return bar;
  const list = document.getElementById("localMusicPageList");
  if (!list) return null;
  bar = document.createElement("div");
  bar.id = "localMusicPagePagination";
  bar.className = "pagination-bar";
  bar.dataset.shortcutHint = "PgUp / PgDn";
  bar.title = "Shortcut: PgUp / PgDn";
  list.insertAdjacentElement("afterend", bar);
  return bar;
}

function renderLocalMusicPagePagination(page, totalPages) {
  const bar = ensureLocalMusicPaginationBar();
  if (!bar) return;
  if (totalPages <= 1) {
    bar.style.display = "none";
    bar.dataset.currentPage = String(page);
    bar.dataset.totalPages = String(totalPages);
    return;
  }

  bar.style.display = "flex";
  bar.dataset.currentPage = String(page);
  bar.dataset.totalPages = String(totalPages);
  bar.innerHTML = `
        <button type="button" class="ctrl-btn primary" onclick="goToPage(${page - 1})" ${page <= 1 ? "disabled" : ""}>
            <i class="fa-solid fa-chevron-left"></i> 上一页
        </button>
        <span class="pagination-text">第 ${page} / ${totalPages} 页</span>
        ${renderPageJump(page, totalPages)}
        <span class="pagination-shortcut-hint">PgUp / PgDn</span>
        <button type="button" class="ctrl-btn primary" onclick="goToPage(${page + 1})" ${page >= totalPages ? "disabled" : ""}>
            下一页 <i class="fa-solid fa-chevron-right"></i>
        </button>
    `;
}

function updateLocalMusicPageURL(page, replace = false) {
  const url = new URL(window.location.href);
  url.searchParams.set("page", String(page));
  if (replace) {
    window.history.replaceState(null, "", url.toString());
  } else {
    window.history.pushState(null, "", url.toString());
  }
}

async function loadLocalMusicPage(page = 1, options = {}) {
  const list = document.getElementById("localMusicPageList");
  if (!list) return false;
  if (list.dataset.loading === "1") {
    queuedLocalMusicPageLoad = { page, options: { ...options } };
    return false;
  }

  const targetPage = Math.max(1, parsePositiveInt(page, 1));
  const pageSize = getLocalMusicPageSize();
  const offset = (targetPage - 1) * pageSize;
  const params = new URLSearchParams({
    offset: String(offset),
    limit: String(pageSize),
  });
  if (options.force) {
    params.set("refresh", "1");
  }

  list.dataset.loading = "1";
  setLocalMusicPageHint("正在加载本地音乐...");
  try {
    const payload = await fetchLocalMusicPagePayload(params);

    const total = parsePositiveInt(payload.total, 0);
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (total > 0 && targetPage > totalPages) {
      list.dataset.loading = "0";
      return loadLocalMusicPage(totalPages, {
        ...options,
        updateHistory: true,
        replaceHistory: true,
      });
    }

    const totalEl = document.getElementById("localMusicPageTotal");
    if (totalEl) totalEl.textContent = String(total);

    const toolbar = document.getElementById("batch-toolbar");
    if (toolbar && toolbar.dataset.localMusic === "true") {
      toolbar.dataset.currentPage = String(targetPage);
      toolbar.dataset.totalPages = String(totalPages);
      toolbar.dataset.totalCount = String(total);
      toolbar.dataset.pageSize = String(pageSize);
    }

    const tracks = Array.isArray(payload.tracks) ? payload.tracks : [];
    cancelPendingSongInspections();
    list.innerHTML = tracks.map(renderLocalMusicPageCard).join("");

    if (!payload.exists) {
      setLocalMusicPageHint("下载目录还不存在。上传音乐后会自动创建该目录。");
    } else if (total === 0) {
      setLocalMusicPageHint(
        "下载目录里还没有支持的音频文件，可上传 mp3、flac、m4a、ogg、wav、wma、aac。",
      );
    } else if (payload.refreshing) {
      setLocalMusicPageHint("正在后台刷新本地音乐列表，当前显示上次扫描结果。");
    } else {
      setLocalMusicPageHint("");
    }

    renderLocalMusicPagePagination(targetPage, totalPages);
    updateFloatPageNav();
    refreshDownloadLinks(list);
    bindSongSortControls(list);
    bindSongCardCovers(list);
    updateBatchToolbar();
    highlightCard(currentPlayingId);
    syncAllPlayButtons();
    syncMediaSession();

    if (options.updateHistory) {
      updateLocalMusicPageURL(targetPage, !!options.replaceHistory);
    }
    if (options.scroll) {
      window.scrollTo({ top: 0, behavior: "auto" });
    }
    return true;
  } catch (error) {
    setLocalMusicPageHint(error.message || "加载本地音乐失败", true);
    return false;
  } finally {
    list.dataset.loading = "0";
    const queued = queuedLocalMusicPageLoad;
    queuedLocalMusicPageLoad = null;
    if (queued && list.isConnected) {
      setTimeout(() => {
        void loadLocalMusicPage(queued.page, queued.options);
      }, 0);
    }
  }
}

function initializeLocalMusicPage(root = document) {
  if (!isLocalMusicPageActive(root)) return;
  const list = document.getElementById("localMusicPageList");
  if (!list || list.dataset.initialized === "1") return;
  list.dataset.initialized = "1";
  loadLocalMusicPage(getCurrentLocalMusicPage(), {
    updateHistory: false,
  });
}

const DUPLICATE_GROUP_PAGE_SIZE = 10;
let activeDuplicatePage = 1;

async function checkDuplicateSongs(page = 1) {
  // 显示 loading 弹窗
  showDuplicateModal(null, true);
  try {
    const params = new URLSearchParams({
      page: String(Math.max(1, parsePositiveInt(page, 1))),
      page_size: String(DUPLICATE_GROUP_PAGE_SIZE),
    });
    const resp = await fetch(`${API_ROOT}/local_music/duplicates?${params}`);
    if (!resp.ok) throw new Error("API error");
    const data = await resp.json();
    activeDuplicatePage = Math.max(1, parsePositiveInt(data.page, 1));
    showDuplicateModal(data.groups || [], false, {
      page: activeDuplicatePage,
      total: Math.max(0, parsePositiveInt(data.total, 0)),
      totalPages: Math.max(1, parsePositiveInt(data.total_pages, 1)),
    });
  } catch (_) {
    showDuplicateModal([], false, { page: 1, total: 0, totalPages: 1 });
  }
}

async function refreshLocalMusicPageAfterMutation() {
  if (isLocalMusicPageActive()) {
    return loadLocalMusicPage(getCurrentLocalMusicPage(), {
      updateHistory: true,
      replaceHistory: true,
      scroll: false,
    });
  }
  return refreshCurrentPageContent({ scroll: false });
}

function showDuplicateModal(groups, loading, pagination = {}) {
  const old = document.getElementById("duplicate-modal-overlay");
  if (old) old.remove();

  const overlay = document.createElement("div");
  overlay.id = "duplicate-modal-overlay";
  overlay.className = "modal-overlay utility-modal-overlay is-open";
  overlay.onclick = (e) => {
    if (e.target === overlay) overlay.remove();
  };

  const modal = document.createElement("div");
  modal.className = "modal utility-modal duplicate-modal";
  const header = document.createElement("div");
  header.className = "modal-header";
  header.innerHTML = [
    '<div><h3><i class="fa-solid fa-triangle-exclamation"></i> 重复歌曲检测</h3><p class="utility-modal-subtitle">按歌曲名和歌手聚合本地音乐</p></div>',
    '<button type="button" class="modal-close" aria-label="关闭重复检测"><i class="fa-solid fa-xmark"></i></button>',
  ].join("");
  header.querySelector(".modal-close")?.addEventListener("click", () => overlay.remove());
  modal.appendChild(header);

  const body = document.createElement("div");
  body.className = "modal-body duplicate-content";

  if (loading) {
    body.innerHTML = '<div class="duplicate-state is-loading"><div><i class="fa-solid fa-spinner fa-spin"></i><br>正在扫描本地音乐...</div></div>';
  } else if (!groups || groups.length === 0) {
    body.innerHTML = '<div class="duplicate-state is-clean"><div><i class="fa-solid fa-circle-check"></i><br>未发现重复歌曲</div></div>';
  } else {
    groups.forEach((g, gi) => {
      const gp = document.createElement("div");
      gp.className = "duplicate-group";
      const firstNumber = ((pagination.page || 1) - 1) * DUPLICATE_GROUP_PAGE_SIZE + gi + 1;
      gp.innerHTML = `<div class="duplicate-group-title">${firstNumber}. ${escapeHTML(g.name)} · ${escapeHTML(g.artist)}</div>`;

      g.songs.forEach((s) => {
        const sizeStr = s.size ? (s.size / 1048576).toFixed(1) + "MB" : "?";
        const durStr = s.duration
          ? Math.floor(s.duration / 60) +
            ":" +
            String(s.duration % 60).padStart(2, "0")
          : "?";
        const row = document.createElement("div");
        row.className = "duplicate-row";
        row.innerHTML = `<span class="duplicate-meta">${escapeHTML(s.ext || "?")} · ${sizeStr} · ${durStr}</span><span class="duplicate-actions"></span>`;
        const actions = row.querySelector(".duplicate-actions");

        const playBtn = document.createElement("button");
        playBtn.type = "button";
        playBtn.className = "btn-pill btn-pill-primary";
        playBtn.innerHTML = '<i class="fa-solid fa-play"></i> 播放';
        playBtn.onclick = () => {
          ap.list.clear();
          ap.list.add([
            {
              name: s.name,
              artist: s.artist,
              url: buildStreamURL(s.id, "local", s.name, s.artist, "", "", ""),
              cover: "",
              lrc: "",
              theme: webSettings.accentColor,
              custom_id: s.id,
              source: "local",
              duration: s.duration || 0,
            },
          ]);
          ap.play();
        };

        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "btn-pill btn-pill-danger";
        delBtn.innerHTML = '<i class="fa-solid fa-trash"></i> 删除';
        delBtn.onclick = async () => {
          if (!confirm(`确定删除 "${s.name}"?`)) return;
          const originalHTML = delBtn.innerHTML;
          delBtn.disabled = true;
          delBtn.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i>';
          try {
            await deleteLocalMusic(s.id);
            stopDeletedLocalMusicPlayback(new Set([s.id]));
            await refreshLocalMusicPageAfterMutation();
            await checkDuplicateSongs(activeDuplicatePage);
          } catch (error) {
            alert(error.message || "删除失败");
          } finally {
            if (delBtn.isConnected) {
              delBtn.innerHTML = originalHTML;
              delBtn.disabled = false;
            }
          }
        };

        actions.appendChild(playBtn);
        actions.appendChild(delBtn);
        gp.appendChild(row);
      });
      body.appendChild(gp);
    });
    body.insertAdjacentHTML(
      "beforeend",
      renderUtilityModalPagination(
        pagination.page || 1,
        pagination.totalPages || 1,
        "checkDuplicateSongs",
      ),
    );
  }

  modal.appendChild(body);
  overlay.appendChild(modal);
  document.body.appendChild(overlay);
}

function songFromCard(card) {
  if (!card) return null;
  const ds = card.dataset;
  if (!ds.id || !ds.source) return null;

  let coverUrl = ds.cover || "";
  const imgEl = card.querySelector(".cover-wrapper img");
  if (imgEl && imgEl.src) {
    coverUrl = imgEl.src;
  }

  return {
    id: ds.id,
    source: ds.source,
    name: ds.name || "",
    artist: ds.artist || "",
    album: ds.album || "",
    duration: parsePositiveInt(ds.duration, 0),
    cover: coverUrl,
    extra: ds.extra || "",
  };
}

function setSongInspectLoading(card, loading) {
  if (!card) return;
  const sizeTag =
    document.getElementById(`size-${card.dataset.id}`) ||
    card.querySelector('[id^="size-"]');
  const bitrateTag =
    document.getElementById(`bitrate-${card.dataset.id}`) ||
    card.querySelector('[id^="bitrate-"]');

  if (loading) {
    if (sizeTag) {
      sizeTag.className = "tag tag-loading";
      sizeTag.innerHTML = '<i class="fa fa-spinner fa-spin"></i>';
    }
    if (bitrateTag) {
      bitrateTag.className = "tag tag-loading";
      bitrateTag.innerHTML = '<i class="fa fa-circle-notch fa-spin"></i>';
    }
    return;
  }

  if (sizeTag?.querySelector(".fa-spin")) {
    sizeTag.textContent = "-";
    sizeTag.className = "tag";
  }
  if (bitrateTag?.querySelector(".fa-spin")) {
    bitrateTag.textContent = "-";
    bitrateTag.className = "tag";
  }
}

async function inspectSong(card, controller = null) {
  if (!card) return;
  const signal = controller ? controller.signal : undefined;
  const id = card.dataset.id;
  const source = card.dataset.source;
  const duration = card.dataset.duration;
  const extra = card.dataset.extra || "";
  const requestInspectKey = card.dataset.inspectKey || "";
  let retryDelay = 0;

  const params = new URLSearchParams({
    id: String(id || ""),
    source: String(source || ""),
    duration: String(duration || ""),
  });
  if (extra !== "" && extra !== "{}" && extra !== "null") {
    params.set("extra", extra);
  }

  try {
    const response = await fetch(`${API_ROOT}/inspect?${params.toString()}`, {
      signal,
    });
    if (signal && signal.aborted) return;
    if (!response.ok) {
      const error = new Error(`HTTP ${response.status}`);
      error.httpStatus = response.status;
      error.retryAfterMs = parseInspectRetryAfter(
        response.headers.get("Retry-After"),
      );
      throw error;
    }

    const data = await response.json();
    if (
      (signal && signal.aborted) ||
      !card.isConnected ||
      card.dataset.inspectKey !== requestInspectKey ||
      !data ||
      typeof data !== "object"
    ) {
      return;
    }
    if (typeof data.valid !== "boolean") {
      throw new Error("invalid inspect response");
    }

    if (data.song && typeof data.song === "object") {
      updateCardWithSong(card, data.song, { inspect: false });
    }

    const currentId = card.dataset.id || id;
    const sizeTag =
      document.getElementById(`size-${currentId}`) ||
      card.querySelector('[id^="size-"]');
    const bitrateTag =
      document.getElementById(`bitrate-${currentId}`) ||
      card.querySelector('[id^="bitrate-"]');

    if (data.valid) {
      const previewOnly = data.preview_only === true;
      inspectRetryCounts.delete(card);
      delete card.dataset.inspectRetryable;
      delete card.dataset.autoSwitchRetryable;
      card.dataset.inspectCompleted = "1";
      if (previewOnly) {
        card.dataset.previewOnly = "1";
      } else {
        delete card.dataset.previewOnly;
      }
      if (sizeTag) {
        sizeTag.textContent = previewOnly
          ? `${data.size || "-"} · 试听`
          : data.size;
        sizeTag.className = previewOnly
          ? "tag tag-success tag-preview"
          : "tag tag-success";
        if (previewOnly) {
          sizeTag.title = "Spotify 仅提供试听片段";
        } else {
          sizeTag.removeAttribute("title");
        }
      }
      if (bitrateTag) {
        bitrateTag.textContent = previewOnly ? "试听" : data.bitrate;
        bitrateTag.className = previewOnly ? "tag tag-preview" : "tag";
        if (previewOnly) {
          bitrateTag.title = "试听可用，不会自动换源";
        } else {
          bitrateTag.removeAttribute("title");
        }
      }
      card.dataset.sortSize = String(parseSizeToBytes(data.size));
      card.dataset.sortBitrate = String(parseBitrateToKbps(data.bitrate));
      if (data.duration) {
        card.dataset.sortDuration = String(
          parsePositiveInt(
            data.duration,
            parsePositiveInt(card.dataset.duration, 0),
          ),
        );
      }
      recordInspectSourceSuccess(source);
    } else if (data.retryable === true || data.status === "retryable") {
      delete card.dataset.previewOnly;
      const suggestedDelay = Math.max(
        parsePositiveInt(data.retry_after_ms, 0),
        parseInspectRetryAfter(response.headers.get("Retry-After")),
      );
      retryDelay = recordInspectSourcePressure(source, suggestedDelay);
      card.dataset.inspectRetryable = "1";
      const retryReason = String(data.reason || "").toLowerCase();
      if (retryReason === "rate_limited") {
        delete card.dataset.autoSwitchRetryable;
      } else {
        card.dataset.autoSwitchRetryable = "1";
      }
      if (sizeTag) {
        sizeTag.textContent = "稍后重试";
        sizeTag.className = "tag tag-loading";
        sizeTag.title = data.reason
          ? `平台暂不可用：${data.reason}`
          : "平台暂不可用";
      }
      if (bitrateTag) {
        bitrateTag.textContent = "-";
        bitrateTag.className = "tag";
      }
    } else {
      delete card.dataset.previewOnly;
      inspectRetryCounts.delete(card);
      delete card.dataset.inspectRetryable;
      delete card.dataset.autoSwitchRetryable;
      card.dataset.inspectCompleted = "1";
      if (sizeTag) {
        sizeTag.textContent = "无效";
        sizeTag.className = "tag tag-fail";
      }
      if (bitrateTag) {
        bitrateTag.textContent = "-";
        bitrateTag.className = "tag";
      }
      card.dataset.sortSize = "0";
      card.dataset.sortBitrate = "0";
    }
    if (songSortMode !== "default") {
      applySongSort();
    }
  } catch (error) {
    if (
      error &&
      (error.name === "AbortError" || signal?.aborted || !card.isConnected)
    ) {
      return;
    }
    if (card.dataset.inspectKey !== requestInspectKey) {
      return;
    }
    retryDelay = recordInspectSourcePressure(
      source,
      parsePositiveInt(error?.retryAfterMs, 0),
    );
    delete card.dataset.previewOnly;
    const el = card.querySelector('[id^="size-"]');
    if (el) el.textContent = "检测失败";
  } finally {
    setSongInspectLoading(card, false);
    delete card.dataset.inspectPending;
    if (
      retryDelay > 0 &&
      card.isConnected &&
      (!signal || !signal.aborted)
    ) {
      const preparedRetryDelay = prepareInspectRetry(card, retryDelay);
      if (preparedRetryDelay > 0) {
        scheduleInspectRetry(card, preparedRetryDelay);
      } else if (card.dataset.inspectRetryable === "1") {
        card.dataset.autoSwitchRetryable = "1";
      }
    }
    if (controller) {
      finishInspectSong(controller);
    }
    const requestIsStale =
      card.isConnected && card.dataset.inspectKey !== requestInspectKey;
    if (
      requestIsStale &&
      (!signal || !signal.aborted) &&
      card.dataset.inspectCompleted !== "1"
    ) {
      queueInspectSong(card, 0);
    }
    if (
      card.isConnected &&
      (!signal || !signal.aborted) &&
      card.dataset.inspectKey === requestInspectKey &&
      (document.querySelector(".tag-fail") ||
        card.dataset.autoSwitchRetryable === "1")
    ) {
      scheduleAutoSwitchInvalidSources();
    }
  }
}

const inspectReadyQueue = [];
const inspectPendingTimers = new Set();
const inspectPendingCards = new Set();
const inspectActiveRequests = new Map();
const inspectSourceStates = new Map();
let inspectRetryCounts = new WeakMap();
let inspectPumpTimer = 0;
let inspectPumpAt = 0;

function inspectNow() {
  return window.performance && typeof window.performance.now === "function"
    ? window.performance.now()
    : Date.now();
}

function parseInspectRetryAfter(value) {
  if (value === null || value === undefined || value === "") return 0;
  const numeric = Number(value);
  if (Number.isFinite(numeric) && numeric >= 0) {
    return Math.min(INSPECT_RETRY_MAX_DELAY_MS, Math.round(numeric * 1000));
  }
  const timestamp = Date.parse(String(value));
  if (!Number.isFinite(timestamp)) return 0;
  return Math.max(
    0,
    Math.min(INSPECT_RETRY_MAX_DELAY_MS, timestamp - Date.now()),
  );
}

function getInspectSourceState(source) {
  const key = String(source || "unknown");
  let state = inspectSourceStates.get(key);
  if (!state) {
    const local = isLocalMusicSourceValue(key);
    state = {
      active: 0,
      maxConcurrency: local
        ? INSPECT_MAX_CONCURRENCY
        : INSPECT_SOURCE_MAX_CONCURRENCY,
      nextAvailableAt: 0,
      cooldownUntil: 0,
      successStreak: 0,
      failureCount: 0,
    };
    inspectSourceStates.set(key, state);
  }
  return state;
}

function recordInspectSourceSuccess(source) {
  const state = getInspectSourceState(source);
  state.failureCount = 0;
  state.successStreak++;
  if (
    !isLocalMusicSourceValue(source) &&
    state.maxConcurrency < INSPECT_SOURCE_MAX_CONCURRENCY &&
    state.successStreak >= 5
  ) {
    state.maxConcurrency++;
    state.successStreak = 0;
  }
}

function recordInspectSourcePressure(source, requestedDelay = 0) {
  if (isLocalMusicSourceValue(source)) return 0;
  const state = getInspectSourceState(source);
  state.successStreak = 0;
  const now = inspectNow();
  if (now >= state.cooldownUntil) {
    state.failureCount = Math.min(5, state.failureCount + 1);
    state.maxConcurrency = Math.max(
      INSPECT_SOURCE_MIN_CONCURRENCY,
      Math.floor(state.maxConcurrency / 2),
    );
    const exponentialDelay = Math.min(
      INSPECT_RETRY_MAX_DELAY_MS,
      INSPECT_RETRY_BASE_DELAY_MS * 2 ** (state.failureCount - 1),
    );
    const delay = Math.max(
      parsePositiveInt(requestedDelay, 0),
      exponentialDelay + Math.floor(Math.random() * 350),
    );
    state.cooldownUntil = now + delay;
  } else if (requestedDelay > 0) {
    state.cooldownUntil = Math.max(
      state.cooldownUntil,
      now + parsePositiveInt(requestedDelay, 0),
    );
  }
  state.nextAvailableAt = Math.max(state.nextAvailableAt, state.cooldownUntil);
  return Math.max(0, state.cooldownUntil - now);
}

function prepareInspectRetry(card, requestedDelay) {
  if (!card || !card.isConnected) return 0;
  const retries = inspectRetryCounts.get(card) || 0;
  if (retries >= INSPECT_MAX_RETRIES) return 0;
  inspectRetryCounts.set(card, retries + 1);
  card.dataset.inspectRetryAttempt = String(retries + 1);
  return Math.min(
    INSPECT_RETRY_MAX_DELAY_MS,
    Math.max(
      parsePositiveInt(requestedDelay, 0),
      INSPECT_RETRY_BASE_DELAY_MS * 2 ** retries,
    ) + Math.floor(Math.random() * 350),
  );
}

function scheduleInspectRetry(card, delay) {
  if (!card || delay <= 0) return;
  const timer = window.setTimeout(() => {
    inspectPendingTimers.delete(timer);
    if (!card.isConnected) return;
    queueInspectSong(card, 0);
  }, delay);
  inspectPendingTimers.add(timer);
}

function pumpInspectQueue() {
  while (
    inspectActiveRequests.size < INSPECT_MAX_CONCURRENCY &&
    inspectReadyQueue.length > 0
  ) {
    const now = inspectNow();
    let selectedIndex = -1;
    let selectedSource = "";
    let earliestWait = Infinity;

    for (let index = 0; index < inspectReadyQueue.length; index++) {
      const candidate = inspectReadyQueue[index];
      if (!candidate?.isConnected) {
        if (candidate) {
          delete candidate.dataset.inspectPending;
          inspectPendingCards.delete(candidate);
        }
        inspectReadyQueue.splice(index, 1);
        index--;
        continue;
      }

      const source = candidate.dataset.source || "unknown";
      const state = getInspectSourceState(source);
      if (state.active >= state.maxConcurrency) continue;
      const availableAt = Math.max(
        state.cooldownUntil,
        state.nextAvailableAt,
      );
      if (availableAt > now) {
        earliestWait = Math.min(earliestWait, availableAt - now);
        continue;
      }
      selectedIndex = index;
      selectedSource = source;
      break;
    }

    if (selectedIndex < 0) {
      if (Number.isFinite(earliestWait)) {
        scheduleInspectPump(earliestWait);
      }
      return;
    }

    const card = inspectReadyQueue.splice(selectedIndex, 1)[0];
    const state = getInspectSourceState(selectedSource);
    const controller = new AbortController();
    inspectActiveRequests.set(controller, {
      card,
      source: selectedSource,
    });
    state.active++;
    state.nextAvailableAt = now + INSPECT_REQUEST_DELAY_MS;
    setSongInspectLoading(card, true);
    void inspectSong(card, controller);
  }
}

function scheduleInspectPump(delay = 0) {
  const now = inspectNow();
  const at = now + Math.max(0, delay);
  if (inspectPumpTimer && inspectPumpAt <= at) return;
  if (inspectPumpTimer) {
    window.clearTimeout(inspectPumpTimer);
  }
  inspectPumpAt = at;
  inspectPumpTimer = window.setTimeout(() => {
    inspectPumpTimer = 0;
    inspectPumpAt = 0;
    pumpInspectQueue();
  }, Math.max(0, delay));
}

function finishInspectSong(controller) {
  const task = inspectActiveRequests.get(controller);
  if (!task) return;
  inspectActiveRequests.delete(controller);
  inspectPendingCards.delete(task.card);
  const state = getInspectSourceState(task.source);
  state.active = Math.max(0, state.active - 1);
  pumpInspectQueue();
}

function cancelPendingSongInspections() {
  inspectPendingTimers.forEach((timer) => window.clearTimeout(timer));
  inspectPendingTimers.clear();

  inspectPendingCards.forEach((card) => {
    delete card.dataset.inspectPending;
  });
  inspectPendingCards.clear();
  inspectReadyQueue.length = 0;
  inspectRetryCounts = new WeakMap();

  if (inspectPumpTimer) {
    window.clearTimeout(inspectPumpTimer);
    inspectPumpTimer = 0;
    inspectPumpAt = 0;
  }

  inspectActiveRequests.forEach((task, controller) => {
    const card = task.card;
    delete card.dataset.inspectPending;
    setSongInspectLoading(card, false);
    controller.abort();
  });
  inspectActiveRequests.clear();
  inspectSourceStates.forEach((state) => {
    state.active = 0;
  });
}

function queueInspectSong(card, delay = 0) {
  if (
    !card ||
    !card.isConnected
  ) {
    return;
  }
  const inspectKey = [
    card.dataset.source || "",
    card.dataset.id || "",
    card.dataset.extra || "",
  ].join(":");
  if (card.dataset.inspectKey !== inspectKey) {
    card.dataset.inspectKey = inspectKey;
    delete card.dataset.inspectCompleted;
    delete card.dataset.inspectRetryable;
    delete card.dataset.autoSwitchRetryable;
    inspectRetryCounts.delete(card);
  }
  if (card.dataset.inspectPending === "1") return;
  if (card.dataset.inspectCompleted === "1") return;

  card.dataset.inspectPending = "1";
  inspectPendingCards.add(card);
  if (delay <= 0) {
    inspectReadyQueue.push(card);
    scheduleInspectPump(0);
    return;
  }
  const timer = window.setTimeout(() => {
    inspectPendingTimers.delete(timer);
    if (!card.isConnected) {
      inspectPendingCards.delete(card);
      delete card.dataset.inspectPending;
      return;
    }
    inspectReadyQueue.push(card);
    scheduleInspectPump(0);
  }, Math.max(0, delay));
  inspectPendingTimers.add(timer);
}

const QR_LOGIN_SOURCES = new Set(["netease", "qq", "qq_wx", "kugou", "bilibili", "soda"]);
const QR_LOGIN_COOKIE_SOURCES = {
  qq_wx: "qq",
};
const QR_LOGIN_POLL_INTERVAL_MS = {
  soda: 2000,
};

let qrLoginState = {
  source: "",
  key: "",
  baseKey: "",
  pollTimer: 0,
  pollBusy: false,
  smsBusy: false,
  sms: {
    encryptUID: "",
    verifyParams: "",
    codeSent: false,
    mode: "",
    upSMSMobile: "",
    upSMSContent: "",
  },
};

function qrLoginSourceLabel(source) {
  return source === "qq_wx" ? sourceDisplayName("qq") + "微信" : sourceDisplayName(source);
}

function qrLoginCookieSource(source) {
  return QR_LOGIN_COOKIE_SOURCES[source] || source;
}

function clearQRLoginPoll() {
  if (qrLoginState.pollTimer) {
    window.clearInterval(qrLoginState.pollTimer);
    qrLoginState.pollTimer = 0;
  }
  qrLoginState.pollBusy = false;
}

function setQRLoginStatus(message, type = "") {
  const el = document.getElementById("qrLoginStatus");
  if (!el) return;
  el.textContent = message || "";
  el.className = "qr-login-status" + (type ? ` ${type}` : "");
}

function setQRLoginLoading(show, message = "正在生成二维码...") {
  const el = document.getElementById("qrLoginLoading");
  if (!el) return;
  el.textContent = message;
  el.style.display = show ? "flex" : "none";
}

function resetQRLoginSMSView() {
  const panel = document.getElementById("qrLoginSMSPanel");
  const input = document.getElementById("qrLoginSMSCode");
  const sendBtn = document.getElementById("qrLoginSendSMSBtn");
  const validateBtn = document.getElementById("qrLoginValidateSMSBtn");
  if (panel) panel.style.display = "none";
  if (input) {
    if (!input.dataset.qrSmsBound) {
      input.addEventListener("keydown", (event) => {
        if (event.key === "Enter") validateSodaSMSCode();
      });
      input.dataset.qrSmsBound = "true";
    }
    input.value = "";
    input.disabled = false;
    input.style.display = "";
  }
  if (sendBtn) {
    sendBtn.disabled = false;
    sendBtn.textContent = "发送验证码";
  }
  if (validateBtn) {
    validateBtn.disabled = false;
    validateBtn.style.display = "";
    validateBtn.textContent = "确认登录";
  }
}

function qrLoginResultExtra(result) {
  const extra = result?.extra || result?.Extra || {};
  return extra && typeof extra === "object" ? extra : {};
}

function qrLoginExtraFlag(extra, key) {
  return String(extra?.[key] || "").toLowerCase() === "true";
}

function resetQRLoginView(source) {
  const title = document.getElementById("qrLoginTitle");
  const canvas = document.getElementById("qrLoginCanvas");
  const image = document.getElementById("qrLoginImage");
  if (title) title.textContent = `${qrLoginSourceLabel(source)}扫码登录`;
  if (canvas) canvas.style.display = "none";
  if (image) {
    image.style.display = "none";
    image.removeAttribute("src");
  }
  setQRLoginLoading(true);
  setQRLoginStatus(
    source === "qq_wx" ? "请使用微信扫码登录" : "请使用对应音乐 App 扫码登录",
  );
  resetQRLoginSMSView();
}

function closeQRLoginModal() {
  clearQRLoginPoll();
  resetQRLoginSMSView();
  const modal = document.getElementById("qrLoginModal");
  if (modal) modal.style.display = "none";
}

function restartQRLogin() {
  if (!qrLoginState.source) return;
  startQRLogin(qrLoginState.source);
}

function startQRLogin(source) {
  source = String(source || "").trim();
  if (!QR_LOGIN_SOURCES.has(source)) {
    showToast(
      "扫码登录不可用",
      `${sourceDisplayName(source) || "当前平台"}暂不支持扫码登录`,
      "warning",
    );
    return;
  }

  clearQRLoginPoll();
  qrLoginState = {
    source,
    key: "",
    baseKey: "",
    pollTimer: 0,
    pollBusy: false,
    smsBusy: false,
    sms: {
      encryptUID: "",
      verifyParams: "",
      codeSent: false,
      mode: "",
      upSMSMobile: "",
      upSMSContent: "",
    },
  };
  const modal = document.getElementById("qrLoginModal");
  if (modal) modal.style.display = "flex";
  resetQRLoginView(source);

  fetch(`${API_ROOT}/qr_login/${encodeURIComponent(source)}`, {
    method: "POST",
  })
    .then(async (response) => {
      const data = await response.json().catch(() => null);
      if (handleConfigAuthResponse(response, data)) {
        return null;
      }
      if (!response.ok || !data) {
        throw new Error((data && data.error) || "二维码创建失败");
      }
      return data;
    })
    .then((session) => {
      if (!session) return;
      qrLoginState.key = String(session.key || "");
      qrLoginState.baseKey = qrLoginState.key;
      renderQRLoginSession(session);
      setQRLoginStatus(
        source === "qq_wx"
          ? "二维码已生成，请打开微信扫码"
          : "二维码已生成，请打开 App 扫码",
      );
      const pollInterval = QR_LOGIN_POLL_INTERVAL_MS[source] || 2200;
      pollQRLogin();
      qrLoginState.pollTimer = window.setInterval(pollQRLogin, pollInterval);
    })
    .catch((error) => {
      setQRLoginLoading(false);
      setQRLoginStatus(error.message || "二维码创建失败", "error");
      showToast("二维码创建失败", error.message || "请稍后重试", "error");
    });
}

function renderQRLoginSession(session) {
  const canvas = document.getElementById("qrLoginCanvas");
  const image = document.getElementById("qrLoginImage");
  const imageURL = String(session.image_url || session.imageURL || "").trim();
  const loginURL = String(session.url || session.URL || "").trim();

  if (imageURL && image) {
    image.src = imageURL;
    image.style.display = "block";
    if (canvas) canvas.style.display = "none";
    setQRLoginLoading(false);
    return;
  }

  if (!loginURL || !canvas) {
    throw new Error("二维码内容为空");
  }

  drawQRCodeToCanvas(loginURL, canvas);
  canvas.style.display = "block";
  if (image) image.style.display = "none";
  setQRLoginLoading(false);
}

function cookieFromQRLoginResult(result) {
  const direct = String(result?.cookie || "").trim();
  if (direct) return direct;
  const cookies = result?.cookies;
  if (!cookies || typeof cookies !== "object") return "";
  return Object.keys(cookies)
    .filter(
      (key) => String(key || "").trim() && String(cookies[key] || "").trim(),
    )
    .sort()
    .map((key) => `${key}=${cookies[key]}`)
    .join("; ");
}

function handleQRLoginSuccess(result) {
  clearQRLoginPoll();
  const cookie = cookieFromQRLoginResult(result);
  const source = qrLoginCookieSource(qrLoginState.source);
  if (source === "qq" && !cookie) {
    setQRLoginStatus("未收到 QQ 音乐登录凭据，请重新扫码", "error");
    return;
  }
  const input = document.getElementById(
    `cookie-${source}`,
  );
  if (input && cookie) input.value = cookie;
  if (source === "qq") {
    // Ignore any pending settings response that used the previous login.
    void refreshConfigQuality(++systemConfigLoadSequence);
  }
  setQRLoginStatus("登录成功，Cookie 已保存", "success");
  showToast(
    "扫码登录成功",
    `${qrLoginSourceLabel(qrLoginState.source)} Cookie 已保存`,
    "success",
  );
  window.setTimeout(closeQRLoginModal, 900);
}

function showSodaSMSLogin(result) {
  clearQRLoginPoll();
  const extra = qrLoginResultExtra(result);
  const upSMSMobile = String(extra.up_sms_mobile || "").trim();
  const upSMSContent = String(extra.up_sms_content || "").trim();
  const smsMode =
    qrLoginExtraFlag(extra, "need_user_sms") ||
    String(extra.sms_mode || "").toLowerCase() === "up"
      ? "up"
      : "";
  qrLoginState.sms = {
    encryptUID: String(extra.encrypt_uid || qrLoginState.sms.encryptUID || ""),
    verifyParams: String(
      extra.verify_params || qrLoginState.sms.verifyParams || "",
    ),
    codeSent:
      qrLoginExtraFlag(extra, "need_sms_code") || qrLoginState.sms.codeSent,
    mode: smsMode || qrLoginState.sms.mode || "",
    upSMSMobile: upSMSMobile || qrLoginState.sms.upSMSMobile || "",
    upSMSContent: upSMSContent || qrLoginState.sms.upSMSContent || "",
  };
  const panel = document.getElementById("qrLoginSMSPanel");
  const input = document.getElementById("qrLoginSMSCode");
  const sendBtn = document.getElementById("qrLoginSendSMSBtn");
  const validateBtn = document.getElementById("qrLoginValidateSMSBtn");
  if (panel) panel.style.display = "block";
  if (sendBtn) sendBtn.disabled = false;
  if (validateBtn) validateBtn.disabled = false;

  const mobile = String(extra.mobile || "").trim();
  if (qrLoginState.sms.mode === "up") {
    if (input) {
      input.value = "";
      input.disabled = true;
      input.style.display = "none";
    }
    if (validateBtn) validateBtn.style.display = "none";
    if (sendBtn) sendBtn.textContent = "我已发送";
    const target = qrLoginState.sms.upSMSMobile || "指定号码";
    const content = qrLoginState.sms.upSMSContent || "指定内容";
    const from = mobile ? `请使用绑定手机号 ${mobile} ` : "请使用绑定手机号 ";
    setQRLoginStatus(
      `${from}发送短信 ${content} 到 ${target}，发送后点击“我已发送”`,
      "warning",
    );
    return;
  }
  if (qrLoginState.sms.codeSent) {
    setQRLoginStatus(
      mobile
        ? `验证码已发送至 ${mobile}，请输入后确认`
        : "验证码已发送，请输入后确认",
      "warning",
    );
    if (input) input.focus();
    return;
  }

  setQRLoginStatus(
    mobile
      ? `扫码成功，请点击发送验证码到 ${mobile}`
      : "扫码成功，请点击发送验证码",
    "warning",
  );
}

function sodaSMSActionKey(action, code = "") {
  const token = String(qrLoginState.baseKey || qrLoginState.key || "").trim();
  const encryptUID = String(qrLoginState.sms.encryptUID || "").trim();
  const verifyParams = String(qrLoginState.sms.verifyParams || "").trim();
  if (!token || !encryptUID) return "";
  const parts = [token, action, encryptUID, verifyParams];
  if (action === "validate") parts.push(code);
  return parts.join("|");
}

function fetchQRLoginCheck(source, key) {
  return fetch(
    `${API_ROOT}/qr_login/${encodeURIComponent(source)}?key=${encodeURIComponent(key)}`,
  ).then(async (response) => {
    const data = await response.json().catch(() => null);
    if (handleConfigAuthResponse(response, data)) {
      return null;
    }
    if (!response.ok || !data) {
      throw new Error((data && data.error) || "登录状态检查失败");
    }
    return data;
  });
}

function sendSodaSMSCode() {
  if (qrLoginState.source !== "soda" || qrLoginState.smsBusy) return;
  const isUpSMS = qrLoginState.sms.mode === "up";
  const key = sodaSMSActionKey(isUpSMS ? "up_sms" : "send_code");
  if (!key) {
    setQRLoginStatus("缺少短信验证参数，请刷新二维码重试", "error");
    return;
  }

  qrLoginState.smsBusy = true;
  const sendBtn = document.getElementById("qrLoginSendSMSBtn");
  if (sendBtn) {
    sendBtn.disabled = true;
    sendBtn.textContent = isUpSMS ? "确认中..." : "发送中...";
  }
  setQRLoginStatus(isUpSMS ? "正在确认上行短信..." : "正在发送验证码...");

  fetchQRLoginCheck("soda", key)
    .then((result) => {
      if (!result) return;
      const status = String(result.status || "");
      if (status === "success") {
        handleQRLoginSuccess(result);
        return;
      }
      if (status === "failed") {
        setQRLoginStatus(
          String(result.message || "").trim() ||
            (isUpSMS ? "上行短信确认失败" : "验证码发送失败"),
          "error",
        );
        return;
      }
      showSodaSMSLogin(result);
    })
    .catch((error) => {
      setQRLoginStatus(
        error.message || (isUpSMS ? "上行短信确认失败" : "验证码发送失败"),
        "error",
      );
    })
    .finally(() => {
      qrLoginState.smsBusy = false;
      if (sendBtn) {
        sendBtn.disabled = false;
        sendBtn.textContent = isUpSMS ? "我已发送" : "重新发送";
      }
    });
}

function validateSodaSMSCode() {
  if (qrLoginState.source !== "soda" || qrLoginState.smsBusy) return;
  const input = document.getElementById("qrLoginSMSCode");
  const code = String(input?.value || "").trim();
  if (!code) {
    setQRLoginStatus("请输入验证码", "warning");
    if (input) input.focus();
    return;
  }
  const key = sodaSMSActionKey("validate", code);
  if (!key) {
    setQRLoginStatus("缺少短信验证参数，请刷新二维码重试", "error");
    return;
  }

  qrLoginState.smsBusy = true;
  const validateBtn = document.getElementById("qrLoginValidateSMSBtn");
  if (validateBtn) {
    validateBtn.disabled = true;
    validateBtn.textContent = "验证中...";
  }
  setQRLoginStatus("正在验证...");

  fetchQRLoginCheck("soda", key)
    .then((result) => {
      if (!result) return;
      const status = String(result.status || "");
      if (status === "success") {
        handleQRLoginSuccess(result);
        return;
      }
      setQRLoginStatus(
        String(result.message || "").trim() || "验证码错误，请重试",
        status === "failed" ? "error" : "warning",
      );
    })
    .catch((error) => {
      setQRLoginStatus(error.message || "验证码验证失败", "error");
    })
    .finally(() => {
      qrLoginState.smsBusy = false;
      if (validateBtn) {
        validateBtn.disabled = false;
        validateBtn.textContent = "确认登录";
      }
    });
}

function pollQRLogin() {
  if (!qrLoginState.source || !qrLoginState.key || qrLoginState.pollBusy)
    return;
  qrLoginState.pollBusy = true;

  fetchQRLoginCheck(qrLoginState.source, qrLoginState.key)
    .then((result) => {
      if (!result) return;
      const status = String(result.status || "");
      const message = String(result.message || "").trim();
      if (status === "success") {
        handleQRLoginSuccess(result);
        return;
      }
      if (status === "scanned") {
        const extra = qrLoginResultExtra(result);
        if (
          qrLoginState.source === "soda" &&
          qrLoginExtraFlag(extra, "need_sms")
        ) {
          showSodaSMSLogin(result);
          return;
        }
        setQRLoginStatus(message || "已扫码，请在手机上确认", "warning");
        return;
      }
      if (status === "waiting") {
        setQRLoginStatus(message || "等待扫码中");
        return;
      }
      if (status === "expired") {
        clearQRLoginPoll();
        setQRLoginStatus(message || "二维码已过期，请刷新", "warning");
        return;
      }
      clearQRLoginPoll();
      setQRLoginStatus(message || "登录失败，请刷新重试", "error");
    })
    .catch((error) => {
      clearQRLoginPoll();
      setQRLoginStatus(error.message || "登录状态检查失败", "error");
    })
    .finally(() => {
      qrLoginState.pollBusy = false;
    });
}

function qrUtf8Bytes(text) {
  if (window.TextEncoder) {
    return Array.from(new TextEncoder().encode(text));
  }
  return Array.from(unescape(encodeURIComponent(text)), (ch) =>
    ch.charCodeAt(0),
  );
}

function qrAppendBits(bits, value, length) {
  for (let i = length - 1; i >= 0; i--) {
    bits.push(((value >>> i) & 1) !== 0);
  }
}

const QR_VERSION_SPECS = [
  null,
  { data: 19, ecc: 7, blocks: 1, align: [] },
  { data: 34, ecc: 10, blocks: 1, align: [6, 18] },
  { data: 55, ecc: 15, blocks: 1, align: [6, 22] },
  { data: 80, ecc: 20, blocks: 1, align: [6, 26] },
  { data: 108, ecc: 26, blocks: 1, align: [6, 30] },
  { data: 136, ecc: 18, blocks: 2, align: [6, 34] },
];

function qrPickVersion(byteLength) {
  for (let version = 1; version < QR_VERSION_SPECS.length; version++) {
    if (
      byteLength <= Math.floor((QR_VERSION_SPECS[version].data * 8 - 12) / 8)
    ) {
      return version;
    }
  }
  throw new Error("二维码内容过长，请刷新重试");
}

function qrGfMul(x, y) {
  let z = 0;
  for (let i = 7; i >= 0; i--) {
    z = ((z << 1) ^ ((z >>> 7) * 0x11d)) & 0xff;
    if (((y >>> i) & 1) !== 0) z ^= x;
  }
  return z;
}

function qrRsGenerator(degree) {
  const result = new Array(degree).fill(0);
  result[degree - 1] = 1;
  let root = 1;
  for (let i = 0; i < degree; i++) {
    for (let j = 0; j < degree; j++) {
      result[j] = qrGfMul(result[j], root);
      if (j + 1 < degree) result[j] ^= result[j + 1];
    }
    root = qrGfMul(root, 2);
  }
  return result;
}

function qrRsRemainder(data, generator) {
  const result = new Array(generator.length).fill(0);
  data.forEach((value) => {
    const factor = value ^ result.shift();
    result.push(0);
    for (let i = 0; i < result.length; i++) {
      result[i] ^= qrGfMul(generator[i], factor);
    }
  });
  return result;
}

function qrCodewords(text) {
  const bytes = qrUtf8Bytes(text);
  const version = qrPickVersion(bytes.length);
  const spec = QR_VERSION_SPECS[version];
  const bits = [];
  qrAppendBits(bits, 0x4, 4);
  qrAppendBits(bits, bytes.length, 8);
  bytes.forEach((value) => qrAppendBits(bits, value, 8));
  const maxBits = spec.data * 8;
  if (bits.length > maxBits) throw new Error("二维码内容过长");
  for (let i = 0, n = Math.min(4, maxBits - bits.length); i < n; i++)
    bits.push(false);
  while (bits.length % 8 !== 0) bits.push(false);

  const data = [];
  for (let i = 0; i < bits.length; i += 8) {
    let value = 0;
    for (let j = 0; j < 8; j++) value = (value << 1) | (bits[i + j] ? 1 : 0);
    data.push(value);
  }
  for (let pad = 0xec; data.length < spec.data; pad ^= 0xfd) {
    data.push(pad);
  }

  const generator = qrRsGenerator(spec.ecc);
  const blockLen = spec.data / spec.blocks;
  const blocks = [];
  for (let i = 0; i < spec.blocks; i++) {
    const block = data.slice(i * blockLen, (i + 1) * blockLen);
    blocks.push({ data: block, ecc: qrRsRemainder(block, generator) });
  }

  const result = [];
  for (let i = 0; i < blockLen; i++) {
    blocks.forEach((block) => result.push(block.data[i]));
  }
  for (let i = 0; i < spec.ecc; i++) {
    blocks.forEach((block) => result.push(block.ecc[i]));
  }
  return { version, codewords: result };
}

function qrSetModule(qr, x, y, dark, fixed = false) {
  if (x < 0 || y < 0 || x >= qr.size || y >= qr.size) return;
  qr.modules[y][x] = !!dark;
  if (fixed) qr.fixed[y][x] = true;
}

function qrAddFinder(qr, cx, cy) {
  for (let dy = -4; dy <= 4; dy++) {
    for (let dx = -4; dx <= 4; dx++) {
      const dist = Math.max(Math.abs(dx), Math.abs(dy));
      qrSetModule(qr, cx + dx, cy + dy, dist !== 2 && dist !== 4, true);
    }
  }
}

function qrAddAlignment(qr, cx, cy) {
  for (let dy = -2; dy <= 2; dy++) {
    for (let dx = -2; dx <= 2; dx++) {
      const dist = Math.max(Math.abs(dx), Math.abs(dy));
      qrSetModule(qr, cx + dx, cy + dy, dist === 0 || dist === 2, true);
    }
  }
}

function qrFormatBits(mask) {
  const data = (1 << 3) | mask;
  let bits = data << 10;
  for (let i = 14; i >= 10; i--) {
    if (((bits >>> i) & 1) !== 0) bits ^= 0x537 << (i - 10);
  }
  return ((data << 10) | (bits & 0x3ff)) ^ 0x5412;
}

function qrPlaceFormat(qr, mask) {
  const bits = qrFormatBits(mask);
  const n = qr.size;
  for (let i = 0; i <= 5; i++)
    qrSetModule(qr, 8, i, ((bits >>> i) & 1) !== 0, true);
  qrSetModule(qr, 8, 7, ((bits >>> 6) & 1) !== 0, true);
  qrSetModule(qr, 8, 8, ((bits >>> 7) & 1) !== 0, true);
  qrSetModule(qr, 7, 8, ((bits >>> 8) & 1) !== 0, true);
  for (let i = 9; i < 15; i++)
    qrSetModule(qr, 14 - i, 8, ((bits >>> i) & 1) !== 0, true);
  for (let i = 0; i < 8; i++)
    qrSetModule(qr, n - 1 - i, 8, ((bits >>> i) & 1) !== 0, true);
  for (let i = 8; i < 15; i++)
    qrSetModule(qr, 8, n - 15 + i, ((bits >>> i) & 1) !== 0, true);
  qrSetModule(qr, 8, n - 8, true, true);
}

function qrBuildMatrix(text) {
  const { version, codewords } = qrCodewords(text);
  const size = 17 + version * 4;
  const qr = {
    size,
    modules: Array.from({ length: size }, () => new Array(size).fill(false)),
    fixed: Array.from({ length: size }, () => new Array(size).fill(false)),
  };
  qrAddFinder(qr, 3, 3);
  qrAddFinder(qr, size - 4, 3);
  qrAddFinder(qr, 3, size - 4);
  for (let i = 8; i < size - 8; i++) {
    qrSetModule(qr, i, 6, i % 2 === 0, true);
    qrSetModule(qr, 6, i, i % 2 === 0, true);
  }
  QR_VERSION_SPECS[version].align.forEach((cy) => {
    QR_VERSION_SPECS[version].align.forEach((cx) => {
      if (!qr.fixed[cy][cx]) qrAddAlignment(qr, cx, cy);
    });
  });
  for (let i = 0; i < 9; i++) {
    if (i !== 6) {
      qrSetModule(qr, 8, i, false, true);
      qrSetModule(qr, i, 8, false, true);
    }
  }
  for (let i = 0; i < 8; i++) qrSetModule(qr, size - 1 - i, 8, false, true);
  for (let i = 0; i < 7; i++) qrSetModule(qr, 8, size - 1 - i, false, true);
  qrSetModule(qr, 8, size - 8, true, true);

  const bits = [];
  codewords.forEach((value) => qrAppendBits(bits, value, 8));
  let bitIndex = 0;
  let upward = true;
  for (let right = size - 1; right >= 1; right -= 2) {
    if (right === 6) right--;
    for (let vert = 0; vert < size; vert++) {
      const y = upward ? size - 1 - vert : vert;
      for (let j = 0; j < 2; j++) {
        const x = right - j;
        if (qr.fixed[y][x]) continue;
        let dark = bitIndex < bits.length ? bits[bitIndex] : false;
        bitIndex++;
        if ((x + y) % 2 === 0) dark = !dark;
        qrSetModule(qr, x, y, dark, false);
      }
    }
    upward = !upward;
  }
  qrPlaceFormat(qr, 0);
  return qr;
}

function drawQRCodeToCanvas(text, canvas) {
  const qr = qrBuildMatrix(text);
  const logicalSize = 260;
  const dpr = Math.max(1, window.devicePixelRatio || 1);
  canvas.width = logicalSize * dpr;
  canvas.height = logicalSize * dpr;
  canvas.style.width = `${logicalSize}px`;
  canvas.style.height = `${logicalSize}px`;
  const ctx = canvas.getContext("2d");
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, logicalSize, logicalSize);
  const border = 4;
  const scale = Math.max(1, Math.floor(logicalSize / (qr.size + border * 2)));
  const offset =
    Math.floor((logicalSize - (qr.size + border * 2) * scale) / 2) +
    border * scale;
  ctx.fillStyle = "#0f172a";
  for (let y = 0; y < qr.size; y++) {
    for (let x = 0; x < qr.size; x++) {
      if (qr.modules[y][x])
        ctx.fillRect(offset + x * scale, offset + y * scale, scale, scale);
    }
  }
}

const UPDATE_CHECK_INTERVAL = 6 * 60 * 60 * 1000;
let installingUpdate = false;
let updateInstalled = false;
let notifiedVersion = "";

async function checkAppUpdate(options = {}) {
  const status = document.getElementById("updateCheckStatus");
  const repoURL =
    options.repoURL || webSettings.updateRepoUrl || DEFAULT_UPDATE_REPO_URL;
  // 版本检测默认与镜像并发竞速，谁先返回用谁；不绑定下载侧的 webSettings.githubProxyEnabled。
  const proxyEnabled = options.proxyEnabled ?? true;
  const proxyURL =
    options.proxyURL || webSettings.githubProxyUrl || DEFAULT_GITHUB_PROXY_URL;
  const params = new URLSearchParams({
    repo: repoURL,
    use_proxy: proxyEnabled ? "1" : "0",
    proxy: proxyURL,
  });

  if (status) {
    status.textContent = "正在检查...";
    status.className = "setting-inline-status";
  }
  try {
    const response = await fetch(
      `${API_ROOT}/app_update/check?${params.toString()}`,
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "检查更新失败");
    }
    if (installingUpdate || updateInstalled) return payload;
    if (status) {
      status.textContent = payload.update_available
        ? `发现新版本 v${payload.latest_version}`
        : `已是最新版本 v${payload.current_version}`;
      status.className = `setting-inline-status ${payload.update_available ? "success" : ""}`;
    }
    if (options.showNoUpdate || (payload.update_available && payload.latest_version !== notifiedVersion)) {
      notifiedVersion = payload.latest_version;
      openUpdateModal(payload);
    }
    return payload;
  } catch (error) {
    if (status) {
      status.textContent = error.message || "检查更新失败";
      status.className = "setting-inline-status error";
    }
    if (!options.silent) {
      showToast("检查更新失败", error.message || "检查更新失败", "error");
    }
    return null;
  }
}

function maybeAutoCheckUpdate() {
  if (!webSettings.autoCheckUpdate || installingUpdate || updateInstalled) return;
  const key = "musicdl:update_checked_at";
  const now = Date.now();
  try {
    const last = Number(localStorage.getItem(key) || "0");
    if (Number.isFinite(last) && now - last < UPDATE_CHECK_INTERVAL) {
      return;
    }
    localStorage.setItem(key, String(now));
  } catch (_) {}
  checkAppUpdate({ silent: true });
}

function openUpdateModal(updateInfo = null) {
  const modal = document.getElementById("appUpdateModal");
  if (!modal) return;

  const details = document.getElementById("release-details");
  if (details) {
    const notes = String(updateInfo?.body || "").trim();
    details.hidden = !notes;
    details.open = false;
    details.querySelector("div").textContent = notes;
  }
  if (updateInfo) {
    modal.dataset.rawDownloadUrl =
      updateInfo.download_url || updateInfo.release_url || "";
    modal.dataset.downloadUrl =
      updateInfo.proxied_url ||
      updateInfo.download_url ||
      updateInfo.release_url ||
      "";
    modal.dataset.releaseUrl = updateInfo.release_url || "";
    modal.dataset.version = updateInfo.latest_version || "";
    const mode = updateInfo.install_mode || "";
    modal.dataset.mode = mode;
    modal.dataset.composeProject = updateInfo.compose_project || "";
    modal.dataset.updateCommand = updateInfo.update_command || "";
    updateInstalled = !!updateInfo.restart_required;
    const external = ["ios", "compose", "cli"].includes(mode);
    showInstallAction((updateInfo.can_install || external) && !updateInstalled);
    const button = document.getElementById("appUpdateInstallBtn");
    const copy = mode === "compose" || mode === "cli";
    button.innerHTML = copy
      ? '<i class="fa-solid fa-copy"></i> 复制更新命令'
      : mode === "ios"
        ? '<i class="fa-solid fa-download"></i> 下载 IPA'
        : '<i class="fa-solid fa-download"></i> 下载并安装';
    const title = document.getElementById("appUpdateTitle");
    const summary = document.getElementById("appUpdateSummary");
    if (title) {
      title.textContent = updateInfo.update_available && mode
        ? `发现新版本 v${updateInfo.latest_version}`
        : "关于 go-music-dl";
    }
    if (summary) {
      const size = updateInfo.install_size ? ` · 更新包 ${updateInfo.install_size}` : "";
      summary.textContent = `当前版本 v${updateInfo.current_version || "-"}${size}`;
    }
    if (mode) {
      const composeProject = String(updateInfo.compose_project || "").trim();
      const hint = {
        ios: "下载未签名的 IPA 后，请使用原签名工具重新签名安装。",
        compose: composeProject
          ? `请在宿主机的 Compose 项目目录执行更新命令（已附带 -p ${composeProject}），服务会短暂中断。`
          : "请在宿主机的 Compose 项目目录执行更新命令，服务会短暂中断。若项目名与目录名不一致，请在 compose 后加 -p <项目名>（可用 docker compose ls 查看）。",
        cli: "请在服务器上执行更新命令，然后重启 Web 服务。",
        android: "下载后请在 Android 系统安装界面确认更新。",
        package: "下载后请在系统安装器中确认更新。",
      };
      document.getElementById("updateCheckStatus").textContent =
        hint[mode] || "安装后重新打开应用即可生效。";
    }
    if (updateInstalled) showUpdateInstalled();
  }

  modal.style.display = "flex";
}

function showInstallAction(available) {
  document.getElementById("appUpdateInstallBtn").hidden = !available;
  document.getElementById("appUpdateCloseBtn").hidden = !!available;
  const release = document.getElementById("appUpdateOpenRepoBtn");
  release.classList.toggle("btn-pill-primary", !available);
  release.classList.toggle("btn-pill-dl", !!available);
}

function showUpdateInstalled() {
  document.getElementById("appUpdateTitle").textContent = "更新已安装";
  const status = document.getElementById("updateCheckStatus");
  status.className = "setting-inline-status success";
  status.textContent = document.getElementById("appUpdateModal").dataset.mode === "windows"
    ? "请从托盘退出应用后重新打开，新版本即可生效。"
    : "请退出应用后重新打开，新版本即可生效。";
}

async function installUpdateFromModal() {
  const modal = document.getElementById("appUpdateModal");
  const button = document.getElementById("appUpdateInstallBtn");
  if (installingUpdate || updateInstalled || button.hidden) return;
  const mode = modal.dataset.mode;
  const status = document.getElementById("updateCheckStatus");
  if (mode === "ios") {
    return openClientExternalURL(modal.dataset.rawDownloadUrl);
  }
  if (mode === "compose" || mode === "cli") {
    const command =
      modal.dataset.updateCommand ||
      (mode === "compose"
        ? "docker compose up -d --pull always --no-deps music-dl"
        : "music-dl update");
    try {
      await copyTextToClipboard(command);
      showToast("已复制更新命令", command, "success");
    } catch (_) {
      status.textContent = command;
    }
    return;
  }
  installingUpdate = true;
  button.disabled = true;
  button.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i> 更新中';
  status.className = "setting-inline-status";
  status.textContent = "正在核实官方版本，请勿退出应用。";
  const progressTimer = setInterval(async () => {
    try {
      const response = await fetch(`${API_ROOT}/app_update/progress`, { cache: "no-store" });
      const { percent } = await response.json();
      if (installingUpdate && percent > 0) {
        status.textContent = percent < 100
          ? `正在下载更新包 ${percent}%，请勿退出应用。`
          : "下载完成，正在校验并准备安装。";
      }
    } catch (_) {}
  }, 1000);
  try {
    const version = encodeURIComponent(modal.dataset.version);
    const response = await fetch(`${API_ROOT}/app_update/install?version=${version}`, {
      method: "POST",
      referrerPolicy: "same-origin",
      headers: { "X-Requested-With": "XMLHttpRequest" },
    });
    const result = await response.json();
    if (response.ok && result.installer_opened) {
      status.textContent = "已打开安装包，请在系统安装器中完成更新。";
      status.className = "setting-inline-status success";
      if (modal.style.display === "none") showToast("安装包已就绪", status.textContent, "success");
      return;
    }
    if (!response.ok || !result.restart_required) {
      throw new Error(result.error || "安装更新失败，请重试或打开发布页手动下载");
    }
    updateInstalled = true;
    showInstallAction(false);
    showUpdateInstalled();
    if (modal.style.display === "none") showToast("更新已安装", status.textContent, "success");
  } catch (error) {
    status.className = "setting-inline-status error";
    status.textContent = error.message || "安装更新失败，请稍后重试";
    if (modal.style.display === "none") showToast("更新失败", status.textContent, "error");
  } finally {
    clearInterval(progressTimer);
    installingUpdate = false;
    button.disabled = false;
    button.innerHTML = '<i class="fa-solid fa-download"></i> 下载并安装';
  }
}

async function openAboutAppModal() {
  if (installingUpdate || updateInstalled) return openUpdateModal();
  showInstallAction(false);
  const title = document.getElementById("appUpdateTitle");
  if (title) title.textContent = "关于 go-music-dl";
  const summary = document.getElementById("appUpdateSummary");
  if (summary) summary.textContent = "正在读取 GitHub 版本信息...";
  openUpdateModal();
  const result = await checkAppUpdate({ showNoUpdate: true, silent: true });
  if (!result && summary) summary.textContent = "暂时无法读取 GitHub 版本信息";
}

function closeUpdateModal() {
  const modal = document.getElementById("appUpdateModal");
  if (modal) modal.style.display = "none";
}

// ==========================================
// 下载记录
// ==========================================

let downloadQueuePage = 1;
let downloadQueueLoading = false;
let downloadQueueLastPoll = 0;
let downloadQueueRenderKey = "";
let downloadQueueFilter = "";
let downloadManagerTab = "queue";

function createDownloadRequestID() {
  const cryptoAPI = globalThis.crypto;
  if (typeof cryptoAPI?.randomUUID === "function") return cryptoAPI.randomUUID();

  const bytes = new Uint8Array(16);
  if (typeof cryptoAPI?.getRandomValues === "function") {
    cryptoAPI.getRandomValues(bytes);
  } else {
    for (let index = 0; index < bytes.length; index += 1) {
      bytes[index] = Math.floor(Math.random() * 256);
    }
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

async function enqueueDownloadURLs(urls, durations = []) {
  window.musicDlCheckDownloadAccess?.(webSettings);
  const songs = urls.map((raw, index) => {
    const params = new URL(raw, window.location.href).searchParams;
    return Object.fromEntries(["id", "source", "name", "artist", "album", "cover", "extra"].map(key => [key, params.get(key) || ""]).concat([["duration", parsePositiveInt(durations[index] || params.get("duration"), 0)], ["embed", params.get("embed") === "1"]]));
  });
  const response = await fetch(`${API_ROOT}/api/downloads/queue`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Requested-With": "XMLHttpRequest" },
    body: JSON.stringify({ request_id: createDownloadRequestID(), songs }),
  });
  const data = await response.json().catch(() => null);
  if (handleLocalDownloadAuthResponse(response, data)) {
    throw new Error((data && data.error) || "请先登录后再下载到本地目录");
  }
  if (!response.ok || !data || data.error) throw new Error((data && data.error) || "加入队列失败");
  void loadDownloadQueue();
  return data;
}

async function switchDownloadManagerTab(tab) {
  downloadManagerTab = tab;
  document.getElementById("download-video-panel").hidden = tab !== "video";
  const subtitle = document.querySelector(".download-records-subtitle");
  if (subtitle) subtitle.textContent = tab === "video"
    ? "视频任务保留在当前页面。导出前请勿刷新或关闭应用。"
    : "任务自动保存，重启后继续；中断歌曲会重新下载。";
  document.getElementById("download-queue-panel").hidden = tab !== "queue";
  document.getElementById("download-history-panel").hidden = tab !== "history";
  document.querySelectorAll("[data-download-tab]").forEach(button => {
    button.setAttribute("aria-selected", String(button.dataset.downloadTab === tab));
  });
  if (tab === "video") window.VideoQueue?.refresh();
  else if (tab === "queue") await loadDownloadQueue();
  else await loadDownloadRecordsPage(1);
}

async function loadDownloadQueue(page = downloadQueuePage) {
  if (downloadQueueLoading) return;
  downloadQueueLoading = true;
  downloadQueueLastPoll = Date.now();
  const list = document.getElementById("download-queue-list");
  const summary = document.getElementById("download-queue-summary");
  try {
    const params = new URLSearchParams({page: String(page), status: downloadQueueFilter});
    const response = await fetch(`${API_ROOT}/api/downloads/queue?${params}`, {cache:"no-store"});
    const data = await response.json();
    if (!response.ok || data.error) throw new Error(data.error || "读取队列失败");
    downloadQueuePage = data.page;
    const c = data.counts || {};
    const active = (c.waiting || 0) + (c.downloading || 0);
    const finished = (c.success || 0) + (c.skipped || 0) + (c.failed || 0) + (c.canceled || 0);
    const total = active + finished;
    setDownloadRecordsButtonState(active ? "downloading" : "idle");
    const badge = document.getElementById("download-queue-badge");
    if (badge) { badge.textContent = active > 999 ? "999+" : active; badge.hidden = !active; }
    if (summary) summary.innerHTML = `<div class="queue-overview"><strong>${finished}<small> / ${total} 已处理</small></strong><span>下载中 ${c.downloading || 0} · 等待 ${c.waiting || 0}</span></div><progress max="${total || 1}" value="${finished}" aria-label="队列总体进度"></progress><div class="queue-outcomes">成功 ${c.success || 0} · 跳过 ${c.skipped || 0} · 失败 ${c.failed || 0} · 已取消 ${c.canceled || 0}</div>`;
    const retrySync = document.getElementById("retry-sync-all");
    if (retrySync) retrySync.hidden = downloadQueueFilter !== "sync" || !data.total;
    const renderKey = JSON.stringify([data.page, downloadQueueFilter, data.tasks]);
    if (list && renderKey !== downloadQueueRenderKey) {
      downloadQueueRenderKey = renderKey;
      const labels = {waiting:"等待下载", downloading:"正在下载", success:"下载成功", skipped:"已下载，跳过", failed:"下载失败", canceled:"已取消"};
      list.innerHTML = (data.tasks || []).map(task => {
        // 本地文件已保存仍可能伴随 WebDAV 或元数据失败，不能显示无条件成功。
        const hasWarning = task.Status === "success" && !!String(task.Warning || "").trim();
        const statusClass = hasWarning ? "warning" : task.Status;
        const statusLabel = task.SyncQueued ? "已排队补传" : task.SyncPending ? "WebDAV 待补传" : hasWarning ? "下载完成，有警告" : labels[task.Status] || "未知状态";
        const action = task.SyncPending && !task.SyncQueued
          ? '<button type="button" class="btn-pill btn-pill-dl" onclick="downloadQueueAction(' + task.ID + ',\'sync\')">' + (task.SyncPending === 'lyric' ? '补传歌词' : '补传') + '</button>'
          : task.Status === "waiting" ? `<button type="button" class="btn-pill queue-secondary-action" onclick="downloadQueueAction(${task.ID},'cancel')">取消</button>` : ["failed","canceled"].includes(task.Status) ? `<button type="button" class="btn-pill queue-secondary-action" onclick="downloadQueueAction(${task.ID},'retry')">重试</button>` : "";
        // reveal 按钮只在任务保存了真实本地路径时可用；直传任务 Path 为空、只有 RemotePath。
        const hasLocalPath = ["success","skipped"].includes(task.Status) && !!String(task.Path || "").trim() && !String(task.Path).startsWith("WebDAV:");
        const reveal = hasLocalPath ? `<button type="button" class="btn-pill queue-reveal-button" data-reveal-download-queue="${task.ID}" onclick="revealDownloadFile('queue',${task.ID})" title="打开文件目录" aria-label="打开文件目录：${escapeHtml(task.Name || "未知歌曲")}"><i class="fa-solid fa-folder-open" aria-hidden="true"></i></button>` : "";
        // 路径展示：本地与云端并存时两行分别展示（RemotePath 为云端，Path 为本地）
        const pathParts = [];
        if (String(task.RemotePath || "").trim() !== "") pathParts.push(task.RemotePath);
        if (String(task.Path || "").trim() !== "") pathParts.push(task.Path);
        const detail = task.Error || task.Warning || (pathParts.join(" | ") || (task.Status === "downloading"
          ? (webSettings.webdavEnabled && webSettings.webdavDirectOnly && (webSettings.webdavUrl || "").trim() !== ""
            ? "WebDAV:" + (webSettings.webdavDir || "") + "/…"
            : (task.Directory || "") + "/…")
          : task.Directory || ""));
        const detailHTML = String(detail).split(" | ").map((s) => escapeHtml(s)).join("<br>");
        return `<article class="queue-task"><div class="queue-task-main"><strong>${escapeHtml(task.Name || "未知歌曲")}</strong><span>${escapeHtml(task.Artist || "未知歌手")} · ${escapeHtml(sourceDisplayName(task.Source) + (task.ActualSource && task.ActualSource !== task.Source ? " → " + sourceDisplayName(task.ActualSource) : ""))}</span><small>${detailHTML}</small></div><div class="queue-task-action"><span class="queue-status queue-status-${escapeHtml(statusClass)}">${statusLabel}</span><div class="queue-task-buttons">${reveal}${action}<button type="button" class="queue-delete-button" onclick="removeDownloadQueueTask(${task.ID})" title="删除任务" aria-label="删除任务：${escapeHtml(task.Name || "未知歌曲")}"><i class="fa-solid fa-trash-can" aria-hidden="true"></i></button></div></div></article>`;
      }).join("") || '<div class="download-records-empty">暂无任务。选择歌曲后点击“批量下载”即可加入队列。</div>';
    }
    const pagination = document.getElementById("download-queue-pagination");
    if (pagination) pagination.innerHTML = renderUtilityModalPagination(data.page, Math.max(1,data.total_pages), "loadDownloadQueue");
    // Status changes may empty the last page of a filter. Move back on the next poll.
    if (data.page > Math.max(1,data.total_pages)) downloadQueuePage = Math.max(1,data.total_pages);
    const error = document.getElementById("download-queue-error");
    if (error) error.textContent = "";
  } catch (error) {
    const el = document.getElementById("download-queue-error");
    if (el) el.textContent = `队列暂不可读取：${error.message}。将自动重试，已保存任务不会被清空。`;
  } finally {
    downloadQueueLoading = false;
  }
}

async function downloadQueueAction(id, action) {
  try {
    if (action === "retry") window.musicDlCheckDownloadAccess?.(webSettings);
    if (action === "sync" && !(await confirmAppAction({
      title: id === "all" ? "补传全部失败项" : "补传失败项",
      message: "将读取原始本地文件并上传到当前设置的 WebDAV 目录。已成功的音频不会重复上传。",
      confirmLabel: "开始补传",
    }))) return;
    const response = await fetch(`${API_ROOT}/api/downloads/queue/${id}/${action}`, {method:"POST", headers:{"X-Requested-With":"XMLHttpRequest"}});
    const data = await response.json();
    if (!response.ok || data.error) throw new Error(data.error || "操作失败");
    await loadDownloadQueue();
  } catch (error) { showToast("队列操作失败", error.message, "error", downloadNoticeDuration()); }
}

async function revealDownloadFile(kind, id) {
  const numericID = Number(id);
  if (!Number.isInteger(numericID) || numericID <= 0) return;
  const endpoints = {
    queue: `${API_ROOT}/api/downloads/queue/${numericID}/reveal`,
    record: `${API_ROOT}/api/downloads/records/${numericID}/reveal`,
  };
  const url = endpoints[kind];
  if (!url) return;

  const button = document.querySelector(`[data-reveal-download-${kind}="${numericID}"]`);
  if (button?.disabled) return;
  if (button) {
    button.disabled = true;
    button.setAttribute("aria-busy", "true");
  }
  try {
    const response = await fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Requested-With": "XMLHttpRequest",
      },
      body: "{}",
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.error) {
      throw new Error(payload.error || "当前环境无法定位下载文件");
    }
    showDownloadLocation(payload, "下载文件", "已在文件管理器中定位");
  } catch (error) {
    showToast(
      "无法打开文件目录",
      String(error?.message || error),
      "error",
      6000,
    );
  } finally {
    if (button) {
      button.disabled = false;
      button.removeAttribute("aria-busy");
    }
  }
}

async function revealLocalMusicFileFromButton(button) {
  const card = button?.closest(".song-card");
  const id = String(card?.dataset.id || "").trim();
  if (!id || button?.disabled) return;

  button.disabled = true;
  button.setAttribute("aria-busy", "true");
  try {
    const response = await fetch(
      `${API_ROOT}/local_music/reveal?id=${encodeURIComponent(id)}`,
      {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Requested-With": "XMLHttpRequest",
        },
        body: "{}",
      },
    );
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.error) {
      throw new Error(payload.error || "当前环境无法定位本地音乐文件");
    }
    showDownloadLocation(
      payload,
      card?.dataset.name || "本地音乐",
      "已在文件管理器中定位",
    );
  } catch (error) {
    showToast(
      "无法打开文件目录",
      String(error?.message || error),
      "error",
      6000,
    );
  } finally {
    button.disabled = false;
    button.removeAttribute("aria-busy");
  }
}

async function removeDownloadQueueTask(id) {
  await deleteDownloadQueue(`${API_ROOT}/api/downloads/queue/${id}`);
}

async function clearDownloadQueue() {
  if (!(await confirmAppAction({title:"清空下载队列", message:"确定清空全部任务？等待任务将停止排队；正在下载的一首会完成写入。已下载文件和下载记录会保留。", confirmLabel:"清空队列", destructive:true}))) return;
  await deleteDownloadQueue(`${API_ROOT}/api/downloads/queue`);
}

async function deleteDownloadQueue(url) {
  try {
    const response = await fetch(url, {method:"DELETE", headers:{"X-Requested-With":"XMLHttpRequest"}});
    const data = await response.json();
    if (!response.ok || data.error) throw new Error(data.error || "删除失败");
    downloadQueuePage = 1;
    downloadQueueRenderKey = "";
    await loadDownloadQueue(1);
  } catch (error) { showToast("队列操作失败", error.message, "error", downloadNoticeDuration()); }
}

// Only for view refreshes. Playback commands, lyric sync and scheduled wakes
// must keep their own lifetimes even when the Android WebView is hidden.
function startViewRefresh(refresh, interval) {
  if (!window.MusicDLNative) {
    window.setInterval(refresh, interval);
    return;
  }
  let timer = null;
  function syncVisibility() {
    if (document.hidden) {
      if (timer !== null) window.clearInterval(timer);
      timer = null;
    } else if (timer === null) {
      timer = window.setInterval(refresh, interval);
      refresh();
    }
  }
  document.addEventListener("visibilitychange", syncVisibility);
  if (!document.hidden) timer = window.setInterval(refresh, interval);
}

startViewRefresh(() => {
  if (document.hidden) return;
  const modal = document.getElementById("downloadRecordsModal");
  if ((modal && modal.style.display === "flex" && downloadManagerTab === "queue") || Date.now() - downloadQueueLastPoll >= 10000) void loadDownloadQueue();
}, 2000);
document.addEventListener("DOMContentLoaded", () => { void loadDownloadQueue(); });

const DOWNLOAD_RECORDS_PAGE_SIZE = 20;
let activeDownloadRecordsPage = 1;

function renderUtilityModalPagination(page, totalPages, onPageChange) {
  if (totalPages <= 1) return "";
  return `<button type="button" class="utility-modal-page-button" onclick="${onPageChange}(${page - 1})" ${page <= 1 ? "disabled" : ""} aria-label="上一页"><i class="fa-solid fa-chevron-left"></i></button>
    <span class="utility-modal-page-status">第 ${page} / ${totalPages} 页</span>
    <button type="button" class="utility-modal-page-button" onclick="${onPageChange}(${page + 1})" ${page >= totalPages ? "disabled" : ""} aria-label="下一页"><i class="fa-solid fa-chevron-right"></i></button>${renderPageJump(page, totalPages, onPageChange)}`;
}

async function openDownloadRecordsModal(tab = "queue") {
  const modal = document.getElementById("downloadRecordsModal");
  if (!modal) return;
  setDownloadRecordsButtonState("idle");
  modal.style.display = "flex";

  await switchDownloadManagerTab(tab);
}

function setDownloadRecordsButtonState(state = "idle") {
  const button = document.getElementById("download-records-button");
  if (!button) return;

  const downloading = state === "downloading";
  const updated = state === "updated";
  button.classList.toggle("is-downloading", downloading);
  button.classList.toggle("has-download-updates", updated);

  const label = downloading
    ? "下载管理，队列执行中"
    : updated
      ? "下载管理，有新的下载结果"
      : "下载管理";
  button.title = label;
  button.setAttribute("aria-label", label);
}

async function refreshOpenDownloadRecords() {
  const modal = document.getElementById("downloadRecordsModal");
  if (!modal || modal.style.display !== "flex") return false;
  await loadDownloadRecordsPage(1);
  return true;
}

async function loadDownloadRecordsPage(page = 1) {
  const countEl = document.getElementById("download-records-count");
  const listEl = document.getElementById("download-records-list");
  const paginationEl = document.getElementById("download-records-pagination");
  if (countEl) countEl.textContent = "加载中...";
  if (listEl) listEl.innerHTML = "";
  if (paginationEl) paginationEl.innerHTML = "";

  const params = new URLSearchParams({
    page: String(Math.max(1, parsePositiveInt(page, 1))),
    page_size: String(DOWNLOAD_RECORDS_PAGE_SIZE),
  });

  try {
    const resp = await fetch(`${API_ROOT}/api/downloads/records?${params}`);
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const data = await resp.json();
    const records = data.records || [];
    activeDownloadRecordsPage = Math.max(1, parsePositiveInt(data.page, 1));
    const total = Math.max(0, parsePositiveInt(data.total, 0));
    const totalPages = Math.max(1, parsePositiveInt(data.total_pages, 1));

    if (countEl) {
      const success = records.filter(r => r.Status === "success").length;
      const skipped = records.filter(r => r.Status === "skipped").length;
      const failed = records.filter(r => r.Status === "failed").length;
      countEl.textContent = `共 ${total} 条  ·  本页成功 ${success}  ·  跳过 ${skipped}  ·  失败 ${failed}`;
    }

    if (records.length === 0) {
      if (listEl) listEl.innerHTML = '<div class="download-records-empty"><div><i class="fa-solid fa-download"></i><br>暂无下载记录</div></div>';
      return;
    }

    let html = `<table class="download-records-table">
      <thead><tr>
        <th>歌曲</th>
        <th>歌手</th>
        <th>来源</th>
        <th>状态</th>
        <th>时间</th>
        <th class="download-record-actions-col">操作</th>
      </tr></thead><tbody>`;

    for (const r of records) {
      const status = r.Status === "success"
        ? { className: "is-success", icon: "fa-check", label: "成功" }
        : r.Status === "skipped"
          ? { className: "is-skipped", icon: "fa-forward", label: "跳过" }
          : { className: "is-failed", icon: "fa-xmark", label: "失败" };
      const errHint = r.Error ? ` title="${escapeHtml(r.Error)}"` : "";
      const created = r.CreatedAt ? new Date(r.CreatedAt) : null;
      const time = created && Number.isFinite(created.getTime()) ? created : null;
      const dateText = time ? time.toLocaleDateString("zh-CN") : "—";
      const clockText = time ? time.toLocaleTimeString("zh-CN", { hour12: false }) : "";
      const source = escapeHtml(sourceDisplayName(r.Source));
      const artist = escapeHtml(r.Artist || "");
      const mobileMeta = [artist, source].filter(Boolean).join(" · ");
      // 直传 WebDAV 的记录没有本地文件路径，不显示「打开文件目录」
      const reveal = ["success","skipped"].includes(r.Status) && r.LocalRevealable !== false && (String(r.RelPath || "").trim() !== "" || r.LocalRevealable === true)
        ? `<button type="button" class="download-record-reveal" data-reveal-download-record="${r.ID}" onclick="revealDownloadFile('record',${r.ID})" title="打开文件目录" aria-label="打开文件目录：${escapeHtml(r.Name || "")}"><i class="fa-solid fa-folder-open" aria-hidden="true"></i></button>`
        : '<span class="download-record-unavailable" title="没有可定位的下载文件">-</span>';
      html += `<tr${errHint}>
        <td>
          <div class="download-record-name" title="${escapeHtml(r.Name || "")}">${escapeHtml(r.Name || "")}</div>
          <div class="download-record-mobile-meta" title="${mobileMeta}">${mobileMeta}</div>
        </td>
        <td><div class="download-record-artist" title="${artist}">${artist}</div></td>
        <td><span class="download-record-source" title="${source}">${source}</span></td>
        <td><span class="download-record-status ${status.className}"><i class="fa-solid ${status.icon}"></i>${status.label}</span></td>
        <td class="download-record-time" title="${time ? time.toLocaleString() : ""}">${dateText}<br>${clockText}</td>
        <td class="download-record-actions-col">${reveal}</td>
      </tr>`;
    }

    html += "</tbody></table>";
    if (listEl) listEl.innerHTML = html;
    if (paginationEl) {
      paginationEl.innerHTML = renderUtilityModalPagination(
        activeDownloadRecordsPage,
        totalPages,
        "loadDownloadRecordsPage",
      );
    }
  } catch (err) {
    if (countEl) countEl.textContent = "加载失败";
    if (listEl) listEl.innerHTML = `<div class="download-records-error">加载失败: ${escapeHtml(err.message)}</div>`;
  }
}

function closeDownloadRecordsModal() {
  const modal = document.getElementById("downloadRecordsModal");
  if (modal) modal.style.display = "none";
}

async function clearDownloadRecords() {
  const confirmed = await confirmAppAction({
    title: "清空下载记录",
    message: "确定清空所有下载记录？此操作不可撤销。",
    confirmLabel: "清空记录",
    destructive: true,
  });
  if (!confirmed) return;

  try {
    const resp = await fetch(`${API_ROOT}/api/downloads/records`, { method: "DELETE" });
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const countEl = document.getElementById("download-records-count");
    const listEl = document.getElementById("download-records-list");
    const paginationEl = document.getElementById("download-records-pagination");
    if (countEl) countEl.textContent = "已清空";
    if (listEl) listEl.innerHTML = '<div class="download-records-empty"><div><i class="fa-solid fa-download"></i><br>暂无下载记录</div></div>';
    if (paginationEl) paginationEl.innerHTML = "";
    activeDownloadRecordsPage = 1;
  } catch (err) {
    alert("清空失败: " + err.message);
  }
}

const PLAYBACK_HISTORY_STORAGE_KEY = "musicdl:playback-history";
const PLAYBACK_HISTORY_LIMIT = 100;
const PLAYBACK_HISTORY_PAGE_SIZE = 10;
let activePlaybackHistoryEntries = [];
let activePlaybackHistoryPage = 1;
let lastPlaybackHistoryKey = "";
let lastPlaybackHistoryAt = 0;

function readPlaybackHistory() {
  try {
    const parsed = JSON.parse(localStorage.getItem(PLAYBACK_HISTORY_STORAGE_KEY) || "[]");
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter((entry) => entry && entry.name && entry.source && entry.id)
      .slice(0, PLAYBACK_HISTORY_LIMIT);
  } catch (_) {
    return [];
  }
}

function writePlaybackHistory(entries) {
  try {
    localStorage.setItem(
      PLAYBACK_HISTORY_STORAGE_KEY,
      JSON.stringify(entries.slice(0, PLAYBACK_HISTORY_LIMIT)),
    );
  } catch (_) {
    // 本地存储不可用时，播放本身不受影响。
  }
}

function playbackHistoryKey(entry) {
  return `${entry.source}\u0000${entry.id}`;
}

function rememberPlaybackHistory(audio) {
  const id = String(getPlaybackCardID(audio) || "").trim();
  const source = String(audio?.source || "").trim();
  const name = String(audio?.name || "").trim();
  if (!id || !source || !name) return;

  const now = Date.now();
  const entry = {
    id,
    source,
    name,
    artist: String(audio?.artist || "").trim(),
    album: String(audio?.album || "").trim(),
    cover: String(audio?.cover || "").trim(),
    duration: Number(audio?.duration || 0) || 0,
    extra: typeof audio?.extra === "string" ? audio.extra : serializeSongExtra(audio?.extra),
    playedAt: now,
  };
  const key = playbackHistoryKey(entry);
  if (key === lastPlaybackHistoryKey && now - lastPlaybackHistoryAt < 10_000) {
    return;
  }
  lastPlaybackHistoryKey = key;
  lastPlaybackHistoryAt = now;

  const records = readPlaybackHistory().filter(
    (item) => playbackHistoryKey(item) !== key,
  );
  records.unshift(entry);
  writePlaybackHistory(records);
}

function formatPlaybackHistoryTime(value) {
  const date = new Date(Number(value || 0));
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleString();
}

function renderPlaybackHistory(page = activePlaybackHistoryPage) {
  const countEl = document.getElementById("playback-history-count");
  const listEl = document.getElementById("playback-history-list");
  const paginationEl = document.getElementById("playback-history-pagination");
  if (!listEl) return;

  activePlaybackHistoryEntries = readPlaybackHistory();
  const total = activePlaybackHistoryEntries.length;
  const totalPages = Math.max(1, Math.ceil(total / PLAYBACK_HISTORY_PAGE_SIZE));
  activePlaybackHistoryPage = Math.min(
    Math.max(1, parsePositiveInt(page, 1)),
    totalPages,
  );
  if (countEl) {
    countEl.textContent = total
      ? `最近播放 ${total} 首`
      : "暂无播放记录";
  }

  if (total === 0) {
    listEl.innerHTML = '<div class="utility-empty-state"><div><i class="fa-regular fa-clock"></i><br>开始播放歌曲后，记录会显示在这里</div></div>';
    if (paginationEl) paginationEl.innerHTML = "";
    return;
  }

  const offset = (activePlaybackHistoryPage - 1) * PLAYBACK_HISTORY_PAGE_SIZE;
  const currentEntries = activePlaybackHistoryEntries.slice(
    offset,
    offset + PLAYBACK_HISTORY_PAGE_SIZE,
  );
  listEl.innerHTML = currentEntries
    .map((entry, index) => {
      const cover = entry.cover
        ? `<img src="${escapeHTML(entry.cover)}" alt="">`
        : '<i class="fa-solid fa-music"></i>';
      const artist = escapeHTML(entry.artist || "未知歌手");
      return `<div class="playback-history-item">
        <div class="playback-history-cover">${cover}</div>
        <div class="playback-history-main">
          <div class="playback-history-name">${escapeHTML(entry.name)}</div>
          <div class="playback-history-meta">${artist}</div>
          <div class="playback-history-time">${escapeHTML(formatPlaybackHistoryTime(entry.playedAt))}</div>
        </div>
        <button type="button" class="playback-history-play" onclick="playPlaybackHistoryItem(${offset + index})"><i class="fa-solid fa-play"></i> 播放</button>
      </div>`;
    })
    .join("");
  if (paginationEl) {
    paginationEl.innerHTML = renderUtilityModalPagination(
      activePlaybackHistoryPage,
      totalPages,
      "renderPlaybackHistory",
    );
  }
}

function openPlaybackHistoryModal() {
  const modal = document.getElementById("playbackHistoryModal");
  if (!modal) return;
  renderPlaybackHistory(1);
  modal.style.display = "flex";
}

function closePlaybackHistoryModal() {
  const modal = document.getElementById("playbackHistoryModal");
  if (modal) modal.style.display = "none";
}

function clearPlaybackHistory() {
  if (!confirm("确定清空播放历史？")) return;
  try {
    localStorage.removeItem(PLAYBACK_HISTORY_STORAGE_KEY);
  } catch (_) {}
  activePlaybackHistoryEntries = [];
  activePlaybackHistoryPage = 1;
  renderPlaybackHistory(1);
}

function playPlaybackHistoryItem(index) {
  const entry = activePlaybackHistoryEntries[index];
  if (!entry || !ap?.list) return;

  const song = {
    id: entry.id,
    source: entry.source,
    name: entry.name,
    artist: entry.artist || "",
    album: entry.album || "",
    cover: entry.cover || "",
    duration: Number(entry.duration || 0) || 0,
    extra: entry.extra || "",
  };
  const lyricURLs = lyricURLsForPlayback(song);
  ap.list.clear();
  ap.list.add([{
    name: song.name,
    artist: song.artist,
    album: song.album,
    url: buildStreamURL(song.id, song.source, song.name, song.artist, song.album, song.cover, song.extra),
    cover: song.cover,
    lrc: lyricURLs.line,
    raw_lrc: lyricURLs.auto,
    theme: normalizeWebColor(webSettings.accentColor, DEFAULT_ACCENT_COLOR),
    custom_id: song.id,
    source: song.source,
    duration: song.duration,
    extra: song.extra,
  }]);
  ap.play();
  closePlaybackHistoryModal();
}

function escapeHtml(str) {
  if (!str) return "";
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

// Native desktop selection returns an absolute path usable by the local server.
async function pickDownloadFolder() {
  const input = document.getElementById("setting-download-dir");
  if (!input) return;
  try {
    if (typeof window.musicDlPickDownloadFolder !== "function") {
      input.focus();
      showToast("自定义下载目录", "当前浏览器无法获取服务器上的完整目录，请粘贴或输入目录路径。", "info");
      return;
    }
    const path = await window.musicDlPickDownloadFolder();
    if (!path) return;
    input.value = path;
    syncDownloadDirPresetFromInput();
    input.dispatchEvent(new Event("input", {bubbles:true}));
    input.focus();
  } catch (err) {
    showToast("选择目录失败", String(err.message || err), "error");
  }
}

let openDownloadDirectoryInFlight = false;

function showDownloadLocation(payload, fallback, title) {
  if (payload.opened === false) {
    showToast("请在系统文件管理器中查看", payload.path || fallback, "info", 8000);
    return;
  }
  showToast(payload.opened ? "已打开下载目录" : title, payload.path || fallback, "success", 4000);
}

async function openDownloadDirectory() {
  if (openDownloadDirectoryInFlight) return;
  openDownloadDirectoryInFlight = true;
  const buttons = Array.from(
    document.querySelectorAll('[onclick="openDownloadDirectory()"]'),
  );
  buttons.forEach((button) => {
    button.disabled = true;
    button.setAttribute("aria-busy", "true");
  });
  showToast("正在打开下载目录", "正在请求本机打开下载文件夹", "info", 1800);
  try {
    const response = await fetch(`${API_ROOT}/open_download_dir`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Requested-With": "XMLHttpRequest",
      },
      body: "{}",
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(payload.error || "当前环境无法打开下载目录");
    }
    showDownloadLocation(payload, webSettings.downloadDir, "已打开下载目录");
  } catch (error) {
    showToast(
      "无法打开下载目录",
      String(error?.message || error),
      "error",
      6000,
    );
  } finally {
    openDownloadDirectoryInFlight = false;
    buttons.forEach((button) => {
      button.disabled = false;
      button.removeAttribute("aria-busy");
    });
  }
}

function proxiedGithubURL(rawURL, proxyURL, enabled) {
  if (!enabled || !rawURL || !rawURL.startsWith("https://github.com/")) {
    return rawURL;
  }
  return `${(proxyURL || "").replace(/\/$/, "")}/${rawURL}`;
}

function desktopExternalOpenCallback() {
  try {
    if (
      typeof globalThis !== "undefined" &&
      globalThis.callback &&
      typeof globalThis.callback.musicDlOpenDownload === "function"
    ) {
      return globalThis.callback.musicDlOpenDownload;
    }
  } catch (_) {}
  return null;
}

function openClientExternalURL(url, popup = null) {
  if (window.musicDlExternal) {
    window.musicDlExternal(url);
    return true;
  }
  const callback = desktopExternalOpenCallback();
  if (callback) {
    callback(url);
    if (popup && !popup.closed) {
      popup.close();
    }
    return true;
  }

  if (popup && !popup.closed) {
    try {
      popup.opener = null;
    } catch (_) {}
    popup.location.href = url;
    return true;
  }

  const opened = window.open(url, "_blank", "noopener,noreferrer");
  if (opened) {
    return true;
  }

  window.location.href = url;
  return false;
}

async function openLatestUpdatePage(target = "download") {
  const modal = document.getElementById("appUpdateModal");
  const repoURL = webSettings.updateRepoUrl || DEFAULT_UPDATE_REPO_URL;
  const proxyEnabled = !!webSettings.githubProxyEnabled;
  const proxyURL = webSettings.githubProxyUrl || DEFAULT_GITHUB_PROXY_URL;
  const callback = desktopExternalOpenCallback();
  const popup = callback || window.musicDlExternal ? null : window.open("about:blank", "_blank");

  let downloadURL = modal?.dataset.rawDownloadUrl || "";
  let releaseURL = modal?.dataset.releaseUrl || "";
  if (!downloadURL || !releaseURL) {
    const payload = await checkAppUpdate({
      repoURL,
      proxyEnabled,
      proxyURL,
      showNoUpdate: true,
      silent: true,
    });
    if (payload) {
      downloadURL = payload.download_url || payload.release_url || downloadURL;
      releaseURL = payload.release_url || releaseURL;
      if (modal) {
        modal.dataset.rawDownloadUrl = downloadURL;
        modal.dataset.releaseUrl = releaseURL;
      }
    }
  }

  let url =
    target === "release"
      ? releaseURL || downloadURL
      : downloadURL || releaseURL;
  if (!url) {
    if (popup && !popup.closed) {
      popup.close();
    }
    showToast("无法打开下载页", "没有可用的 GitHub 链接", "error");
    return;
  }
  url = proxiedGithubURL(url, proxyURL, proxyEnabled);
  openClientExternalURL(url, popup);
}

let systemConfigLoadSequence = 0;
let systemConfigLoadController = null;
let cookieQualityRefreshRequired = false;

function setSystemConfigLoading(loading, loadingText = "正在加载设置...") {
  const modal = document.getElementById("cookieModal");
  const saveButton = document.getElementById("settings-save-button");
  if (modal) {
    modal.setAttribute("aria-busy", String(loading));
  }
  if (!saveButton) return;
  saveButton.disabled = loading;
  saveButton.setAttribute("aria-busy", String(loading));
  saveButton.textContent = loading ? loadingText : "保存设置";
}

function syncSavedCookieBaselines(cookies = {}) {
  cookieQualityRefreshRequired = false;
  document.querySelectorAll('input[id^="cookie-"]').forEach((input) => {
    const source = String(input.id || "").replace(/^cookie-/, "");
    const value = Object.prototype.hasOwnProperty.call(cookies, source)
      ? String(cookies[source] ?? "")
      : "";
    input.value = value;
    input.dataset.savedCookie = value;
  });
}

function changedCookieAudioQualitySources(cookies = {}) {
  const changed = new Set();
  document.querySelectorAll('input[id^="cookie-"]').forEach((input) => {
    const source = String(input.id || "")
      .replace(/^cookie-/, "")
      .trim()
      .toLowerCase();
    const value = String(cookies[source] ?? "");
    const savedValue = String(input.dataset.savedCookie ?? "");
    if (source && value !== savedValue) {
      changed.add(source);
    }
  });
  return [...changed];
}

function closeSystemConfig() {
  systemConfigLoadController?.abort();
  systemConfigLoadController = null;
  systemConfigLoadSequence++;
  endAppearancePreview();
  const modal = document.getElementById("cookieModal");
  if (modal) modal.style.display = "none";
  setSystemConfigLoading(false);
}

async function openSystemConfig(initialTab = "general") {
  const modal = document.getElementById("cookieModal");
  const requestSequence = ++systemConfigLoadSequence;
  systemConfigLoadController?.abort();
  const controller = new AbortController();
  systemConfigLoadController = controller;

  // Open from the cached settings immediately. Auto source switching can keep
  // the same-origin request slots busy, but it must not delay this dialog.
  if (modal) modal.style.display = "flex";
  beginAppearancePreview(webSettings);
  bindSettingsTabs();
  setSettingsTab(initialTab);
  setSystemConfigLoading(true);

  try {
    const [cookiesResponse, settingsResponse] = await Promise.all([
      fetchConfigRead("/cookies", controller.signal),
      fetchConfigRead("/settings", controller.signal),
    ]);
    const cookies = await cookiesResponse.json().catch(() => null);
    const settings = await settingsResponse.json().catch(() => null);
    if (requestSequence !== systemConfigLoadSequence) return;
    if (handleConfigAuthResponse(cookiesResponse, cookies)) {
      closeSystemConfig();
      return;
    }
    if (!cookiesResponse.ok || !settingsResponse.ok) {
      throw new Error("加载系统配置失败");
    }
    applyWebSettings(settings);
    beginAppearancePreview(webSettings);
    syncSavedCookieBaselines(cookies || {});
    bindSettingsTabs();
    setAuthFloatLoggedIn(true);
    if (!settings?.audioQualityOptions) {
      void refreshConfigQuality(requestSequence);
    }
  } catch (error) {
    if (
      requestSequence !== systemConfigLoadSequence ||
      error?.name === "AbortError"
    ) {
      return;
    }
    closeSystemConfig();
    showToast("系统配置加载失败", error.message || "请稍后重试", "error");
  } finally {
    if (requestSequence === systemConfigLoadSequence) {
      systemConfigLoadController = null;
      setSystemConfigLoading(false);
    }
  }
}

function openCookieModal() {
  openSystemConfig();
}

// ===== 敏感操作：二次密码确认 + AI 访问密钥 =====
let pendingSensitiveAction = null;

function showPasswordConfirm(title, desc, action) {
  pendingSensitiveAction = action;
  const modal = document.getElementById("passwordConfirmModal");
  if (!modal) return;
  const t = document.getElementById("pwdConfirmTitle");
  const d = document.getElementById("pwdConfirmDesc");
  const err = document.getElementById("pwdConfirmError");
  const input = document.getElementById("pwdConfirmInput");
  if (t) t.textContent = title || "请输入管理员密码";
  if (d) d.textContent = desc || "此操作需要再次验证身份";
  if (err) { err.style.display = "none"; err.textContent = ""; }
  if (input) { input.value = ""; }
  modal.style.display = "flex";
  if (input && !input.dataset.enterBound) {
    input.dataset.enterBound = "1";
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); submitPasswordConfirm(); }
    });
  }
  setTimeout(() => input && input.focus(), 50);
}

function closePasswordConfirm() {
  const modal = document.getElementById("passwordConfirmModal");
  if (modal) modal.style.display = "none";
  pendingSensitiveAction = null;
}

async function postSensitive(url, body) {
  const resp = await fetch(API_ROOT + url, {
    method: "POST",
    headers: {"Content-Type": "application/json", Accept: "application/json", "X-Requested-With": "XMLHttpRequest"},
    body: JSON.stringify(body || {}),
  });
  const payload = await resp.json().catch(() => null);
  if (!resp.ok || (payload && payload.error)) {
    throw new Error((payload && payload.error) || "操作失败");
  }
  return payload;
}

async function submitPasswordConfirm() {
  const input = document.getElementById("pwdConfirmInput");
  const err = document.getElementById("pwdConfirmError");
  const password = input ? input.value : "";
  if (!password) {
    if (err) { err.textContent = "请输入密码"; err.style.display = "block"; }
    return;
  }
  const action = pendingSensitiveAction;
  if (!action) return;
  const btn = document.querySelector("#passwordConfirmModal .auth-submit");
  if (btn) btn.disabled = true;
  try {
    if (action.type === "require-auth") {
      await postSensitive("/auth/require-auth", {password, enabled: action.enabled});
      webSettings.requireAuth = action.enabled;
      const cb = document.getElementById("setting-require-auth");
      if (cb) cb.checked = action.enabled;
      syncAITokenSection();
      showToast(action.enabled ? "已开启远程访问密码" : "已关闭远程访问密码", "", "success");
    } else if (action.type === "ai-token-toggle") {
      await postSensitive("/auth/ai-token-toggle", {password, enabled: action.enabled});
      webSettings.aiTokenRequired = action.enabled;
      const cb = document.getElementById("setting-ai-token-required");
      if (cb) cb.checked = action.enabled;
      syncAITokenSection();
      showToast(action.enabled ? "已开启 AI 接口密钥" : "已关闭 AI 接口密钥", "", "success");
    } else if (action.type === "token-view" || action.type === "token-refresh") {
      const url = action.type === "token-view" ? "/auth/ai-token/view" : "/auth/ai-token/refresh";
      const payload = await postSensitive(url, {password});
      const box = document.getElementById("ai-token-value");
      if (box) { box.style.display = "block"; box.textContent = payload.token || ""; }
      showToast(action.type === "token-view" ? "密钥已显示" : "密钥已刷新，旧密钥已失效", "", "success");
    }
    closePasswordConfirm();
  } catch (e) {
    if (err) { err.textContent = e.message || "验证失败"; err.style.display = "block"; }
    if (action.type === "require-auth") {
      const cb = document.getElementById("setting-require-auth");
      if (cb) cb.checked = !action.enabled;
    } else if (action.type === "ai-token-toggle") {
      const cb = document.getElementById("setting-ai-token-required");
      if (cb) cb.checked = !action.enabled;
    }
  } finally {
    if (btn) btn.disabled = false;
  }
}

function requestAIToken(kind) {
  if (kind === "view") {
    showPasswordConfirm("查看 AI 密钥", "再次输入管理员密码以显示密钥明文", {type: "token-view"});
  } else if (kind === "refresh") {
    showPasswordConfirm("刷新 AI 密钥", "刷新后旧密钥立即失效，再次输入管理员密码确认", {type: "token-refresh"});
  }
}

function onRequireAuthToggle() {
  const cb = document.getElementById("setting-require-auth");
  if (!cb) return;
  const next = cb.checked;
  cb.checked = webSettings.requireAuth;
  showPasswordConfirm(
    next ? "开启远程访问密码" : "关闭远程访问密码",
    (next ? "开启后全站需登录。" : "关闭后恢复免登录。") + "再次输入管理员密码确认",
    {type: "require-auth", enabled: next}
  );
}

function onAITokenRequiredToggle() {
  const cb = document.getElementById("setting-ai-token-required");
  if (!cb) return;
  const next = cb.checked;
  cb.checked = webSettings.aiTokenRequired;
  showPasswordConfirm(
    next ? "开启 AI 接口密钥" : "关闭 AI 接口密钥",
    (next ? "开启后 AI 专属接口必须带密钥。" : "关闭后 AI 接口恢复免密钥。") + "再次输入管理员密码确认",
    {type: "ai-token-toggle", enabled: next}
  );
}

function syncAITokenSection() {
  const section = document.getElementById("ai-token-section");
  if (!section) return;
  section.style.display = webSettings.aiTokenRequired ? "block" : "none";
  if (!webSettings.aiTokenRequired) {
    const box = document.getElementById("ai-token-value");
    if (box) { box.style.display = "none"; box.textContent = ""; }
  }
}

async function saveCookies() {
  const separatorInput = document.getElementById("setting-download-artist-separator");
  if (separatorInput && !separatorInput.checkValidity()) {
    document.getElementById("settings-tab-download")?.click();
    separatorInput.reportValidity();
    return;
  }
  const webPageSizeInput = document.getElementById("setting-web-page-size");
  const cliPageSizeInput = document.getElementById("setting-cli-page-size");
  const normalizeVolumeToggle = document.getElementById("setting-normalize-playback-volume");
  const previousSearchFilters = {
    filterVersionKeywords: webSettings.filterVersionKeywords,
    versionFilterKeywords: webSettings.versionFilterKeywords,
    filterShortTracks: webSettings.filterShortTracks,
  };

  let nextSettings;
  try {
    nextSettings = normalizeWebSettings({
      // requireAuth / aiTokenRequired 不随普通设置保存，只走各自的二次密码验证接口
      requireAuth: webSettings.requireAuth,
      aiTokenRequired: webSettings.aiTokenRequired,
      embedDownload: !!document.getElementById("setting-embed-download")
        ?.checked,
      lyricSaveFormat: document.getElementById("setting-lyric-save-format")
        ?.value ?? webSettings.lyricSaveFormat,
      wordLyricExtension: document.getElementById("setting-word-lyric-extension")
        ?.value ?? webSettings.wordLyricExtension,
      generateAlbumM3U8: document.getElementById("setting-generate-album-m3u8")
        ?.checked ?? webSettings.generateAlbumM3U8,
      downloadLyricsToLocal: !!document.getElementById(
        "setting-download-lyrics-to-local",
      )?.checked,
      webdavDirectOnly: !!document.getElementById("setting-webdav-direct-only")
        ?.checked,
      downloadDir: document.getElementById("setting-download-dir")?.value || "",
      downloadFilenameTemplate:
        document.getElementById("setting-download-filename-template")?.value ||
        "",
      downloadArtistSeparator: separatorInput?.value ?? webSettings.downloadArtistSeparator,
      downloadTipDuration: parsePositiveInt(
        document.getElementById("setting-download-tip-duration")?.value,
        DEFAULT_DOWNLOAD_TIP_DURATION,
      ),
      defaultAudioQuality: normalizeAudioQuality(webSettings.defaultAudioQuality),
      audioQualityDefaults: {
        ...webSettings.audioQualityDefaults,
        ...readAudioQualityDefaultsFromForm(),
      },
      webdavEnabled: !!document.getElementById("setting-webdav-enabled")
        ?.checked,
      webdavUrl: document.getElementById("setting-webdav-url")?.value || "",
      webdavUsername:
        document.getElementById("setting-webdav-username")?.value || "",
      webdavPassword:
        document.getElementById("setting-webdav-password")?.value || "",
      webdavDir: document.getElementById("setting-webdav-dir")?.value || "",
      disableFloatingLyrics: !document.getElementById(
        "setting-floating-lyrics",
      )?.checked,
      bluetoothLyric: !!document.getElementById("setting-bluetooth-lyric")
        ?.checked,
      webPageSize: parsePositiveInt(
        webPageSizeInput?.value,
        DEFAULT_WEB_PAGE_SIZE,
      ),
      cliPageSize: parsePositiveInt(
        cliPageSizeInput?.value,
        DEFAULT_CLI_PAGE_SIZE,
      ),
      autoCheckUpdate: webSettings.autoCheckUpdate,
      autoSwitchInvalidSources: !!document.getElementById(
        "setting-auto-switch-invalid-sources",
      )?.checked,
      autoCacheOnPlay: !!document.getElementById("setting-auto-cache-on-play")
        ?.checked,
      filterVersionKeywords: !!document.getElementById(
        "setting-filter-version-keywords",
      )?.checked,
      versionFilterKeywords:
        document.getElementById("setting-version-filter-keywords")?.value ||
        "Live, Remix, Demo",
      filterShortTracks: !!document.getElementById(
        "setting-filter-short-tracks",
      )?.checked,
      normalizeChineseVariants: !!document.getElementById(
        "setting-normalize-chinese-variants",
      )?.checked,
      updateRepoUrl: webSettings.updateRepoUrl || DEFAULT_UPDATE_REPO_URL,
      githubProxyEnabled: !!webSettings.githubProxyEnabled,
      githubProxyUrl: webSettings.githubProxyUrl || DEFAULT_GITHUB_PROXY_URL,
      sodaSignerUrl:
        document.getElementById("setting-soda-signer-url")?.value || "",
      sodaSignerToken:
        document.getElementById("setting-soda-signer-token")?.value || "",
      sodaClientDir:
        document.getElementById("setting-soda-client-dir")?.value || "",
      vgChangeCover: !!document.getElementById("setting-vg-change-cover")
        ?.checked,
      vgChangeAudio: !!document.getElementById("setting-vg-change-audio")
        ?.checked,
      vgChangeLyric: !!document.getElementById("setting-vg-change-lyric")
        ?.checked,
      vgConcurrency: Math.min(8, Math.max(1, Math.trunc(Number(document.getElementById("setting-vg-concurrency")?.value ?? webSettings.vgConcurrency)) || 1)),
      vgExportVideo: !!document.getElementById("setting-vg-export-video")
        ?.checked,
      ...readPlaybackShortcutSettingsFromForm(),
      lyricFontFamily: normalizeLyricFontFamily(
        document.getElementById("setting-lyric-font-family")?.value,
      ),
      lyricFontSize: normalizeLyricFontSize(
        document.getElementById("setting-lyric-font-size")?.value,
      ),
      themeMode: normalizeThemeMode(
        document.getElementById("setting-theme-mode")?.value,
      ),
      accentColor: normalizeWebColor(
        document.getElementById("setting-accent-color")?.value,
        DEFAULT_ACCENT_COLOR,
      ),
      lyricHighlightColor: normalizeWebColor(
        document.getElementById("setting-lyric-highlight-color")?.value,
        DEFAULT_LYRIC_HIGHLIGHT_COLOR,
      ),
      closeToTray: document.getElementById("setting-close-to-tray")
        ? !!document.getElementById("setting-close-to-tray").checked
        : webSettings.closeToTray,
      autoStart: document.getElementById("setting-auto-start")
        ? !!document.getElementById("setting-auto-start").checked
        : webSettings.autoStart,
      startMinimized: document.getElementById("setting-start-minimized")
        ? !!document.getElementById("setting-start-minimized").checked
        : webSettings.startMinimized,
      lanControlEnabled: document.getElementById("setting-lan-control-enabled")
        ? !!document.getElementById("setting-lan-control-enabled").checked
        : webSettings.lanControlEnabled,
      normalizePlaybackVolume:
        normalizeVolumeToggle && !normalizeVolumeToggle.disabled
          ? normalizeVolumeToggle.checked
          : webSettings.normalizePlaybackVolume,
    });
  } catch (error) {
    setShortcutCaptureStatus(error.message, true);
    alert(error.message || "快捷键设置无效");
    return;
  }

  const data = {};
  document.querySelectorAll('input[id^="cookie-"]').forEach((input) => {
    data[input.id.replace("cookie-", "")] = input.value;
  });
  const changedCookieSources = changedCookieAudioQualitySources(data);
  // Cookies and settings are separate writes. A failed save can leave the
  // server and the displayed qualities ahead of the last successful baseline.
  const refreshQuality = cookieQualityRefreshRequired || changedCookieSources.length > 0;
  // Clearing a cookie changes availability but must not upgrade quality.
  const newCookieSources = changedCookieSources.filter((source) => data[source]?.trim());

  // Ignore a background quality lookup that used the previous cookies.
  if (refreshQuality) {
    cookieQualityRefreshRequired = true;
    systemConfigLoadSequence++;
  }
  setSystemConfigLoading(true, refreshQuality ? "正在探测可用音质..." : "正在保存设置...");
  try {
    const [cookiesResponse, settingsResponse] = await (async () => {
      const cookiesResponse = await fetch(API_ROOT + "/cookies", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify(data),
      });
      const cookiesPayload = await cookiesResponse.json().catch(() => null);
      if (handleConfigAuthResponse(cookiesResponse, cookiesPayload)) {
        return [cookiesResponse, null];
      }
      if (!cookiesResponse.ok) {
        throw new Error(cookiesPayload?.error || "保存 Cookie 失败，请稍后重试");
      }

      if (refreshQuality) {
        const qualityResponse = await fetch(API_ROOT + "/settings", {
          headers: {Accept: "application/json"},
        });
        const qualityPayload = await qualityResponse.json().catch(() => null);
        if (!qualityResponse.ok || !qualityPayload) {
          throw new Error(qualityPayload?.error || "读取可用音质失败");
        }
        applyAudioQualityRuntimeOptions(qualityPayload);
        nextSettings.audioQualityDefaults =
          applyHighestAvailableAudioQualityDefaults(
            nextSettings.audioQualityDefaults,
            newCookieSources,
          );
        nextSettings.audioQualityDefaults = populateAudioQualityDefaults(
          nextSettings.audioQualityDefaults,
        );
        nextSettings = normalizeWebSettings(nextSettings);
      }

      const path = refreshQuality ? "/settings" : "/settings?local=1";
      const settingsResponse = await fetch(API_ROOT + path, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify(nextSettings),
      });
      return [cookiesResponse, settingsResponse];
    })();
    const cookiesPayload = await cookiesResponse.json().catch(() => null);
    const savedSettings = await settingsResponse.json().catch(() => null);
    if (
      handleConfigAuthResponse(cookiesResponse, cookiesPayload) ||
      handleConfigAuthResponse(settingsResponse, savedSettings)
    )
      return;
    if (!cookiesResponse.ok || !settingsResponse.ok) {
      throw new Error(
        savedSettings?.error || cookiesPayload?.error || "保存失败，请稍后重试",
      );
    }
    const desktopLyricsToggle = document.getElementById("setting-desktop-lyrics");
    if (desktopLyricsToggle) {
      window.musicDlDesktopLyrics?.saveStyle();
      window.musicDlDesktopLyrics?.setEnabled(desktopLyricsToggle.checked);
    }
    // Local saves must not reset a pending, completed or failed lookup.
    applyWebSettings(savedSettings || nextSettings, {
      keepQualityForm: !refreshQuality && !savedSettings?.audioQualityOptions,
    });
    const filtersChanged =
      previousSearchFilters.filterVersionKeywords !==
        webSettings.filterVersionKeywords ||
      previousSearchFilters.versionFilterKeywords !==
        webSettings.versionFilterKeywords ||
      previousSearchFilters.filterShortTracks !==
        webSettings.filterShortTracks;
    if (filtersChanged && document.querySelector(".container")) {
      await refreshCurrentPageContent({ scroll: false });
    }
    setAuthFloatLoggedIn(true);
    syncSavedCookieBaselines(data);
    const upgradedSourceLabels = newCookieSources
      .filter(
        (source) =>
          Object.prototype.hasOwnProperty.call(audioQualityOptions, source) &&
          audioQualityOptions[source]?.length,
      )
      .map((source) => sourceDisplayName(source));
    showToast(
      "设置已保存",
      upgradedSourceLabels.length
        ? `已将 ${upgradedSourceLabels.join("、")} 的默认音质切换为当前可用最高档位。`
        : "Cookie 与设置已保存。",
      "success",
      5000,
    );
  } catch (error) {
    showToast(
      "保存失败",
      error.message || "保存失败，请稍后重试",
      "error",
      6000,
    );
  } finally {
    setSystemConfigLoading(false);
  }
}

window.addEventListener("scroll", () => {
  const topBtn = document.getElementById("back-to-top");
  if (topBtn) {
    if (window.scrollY > 300) {
      topBtn.classList.add("show");
    } else {
      topBtn.classList.remove("show");
    }
  }
  syncCurrentTrackLocator();
});

function scrollToTop() {
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function findSongCardById(songId) {
  if (!songId) return null;
  const targetId = String(songId);
  return (
    Array.from(document.querySelectorAll(".song-card")).find(
      (card) => card.dataset.id === targetId,
    ) || null
  );
}

function findCurrentPlayingCard() {
  return findSongCardById(currentPlayingId);
}

function syncCurrentTrackLocator() {
  const button = document.getElementById("locate-current-track");
  if (!button) return;
  button.hidden = !findCurrentPlayingCard();
}

function scrollToCurrentPlaying() {
  const card = findCurrentPlayingCard();
  if (!card) {
    syncCurrentTrackLocator();
    showToast("当前播放歌曲不在本页", "可返回原列表或翻到歌曲所在页。", "info");
    return;
  }
  card.scrollIntoView({ behavior: "smooth", block: "center" });
  card.classList.add("locate-flash");
  window.setTimeout(() => card.classList.remove("locate-flash"), 900);
}

// ==========================================
// 浮动翻页键
// ==========================================

function updateFloatPageNav() {
  const numEl = document.getElementById("float-page-num");
  if (!numEl) return;

  // 本地音乐页
  if (isLocalMusicPageActive()) {
    const bar = document.getElementById("localMusicPagePagination");
    if (!bar) {
      setFloatPageNumber(numEl, 1);
      return;
    }
    const cur = parseInt(bar.dataset.currentPage, 10);
    if (Number.isFinite(cur)) setFloatPageNumber(numEl, cur);
    return;
  }

  const { current } = getRenderedSearchPageInfo();
  setFloatPageNumber(numEl, current);
}

function setFloatPageNumber(element, page) {
  if (element.tagName === "INPUT") {
    element.value = String(page);
  } else {
    element.textContent = String(page);
  }
}

function getRenderedSearchPageInfo(root = document) {
  const summary = root.querySelector(".page-summary[data-current-page][data-total-pages]");
  if (!summary) {
    const page = new URLSearchParams(window.location.search).get("page");
    return { current: parsePositiveInt(page, 1), total: null };
  }
  return {
    current: parsePositiveInt(summary.dataset.currentPage, 1),
    total: parsePositiveInt(summary.dataset.totalPages, null),
  };
}

function floatPageUp() {
  if (isLocalMusicPageActive()) {
    const bar = document.getElementById("localMusicPagePagination");
    if (!bar) return;
    const cur = parseInt(bar.dataset.currentPage, 10);
    if (cur > 1) goToPage(cur - 1);
  } else {
    const { current } = getRenderedSearchPageInfo();
    if (current > 1) goToPage(current - 1);
  }
}

function floatPageDown() {
  if (isLocalMusicPageActive()) {
    const bar = document.getElementById("localMusicPagePagination");
    if (!bar) return;
    const cur = parseInt(bar.dataset.currentPage, 10);
    const total = parseInt(bar.dataset.totalPages, 10);
    if (cur < total) goToPage(cur + 1);
  } else {
    const { current, total } = getRenderedSearchPageInfo();
    if (total && current < total) goToPage(current + 1);
  }
}

// 点击页数 → 输入框 → Enter/blur 跳转
function floatPageNumClick() {
  const numEl = document.getElementById("float-page-num");
  if (!numEl) return;
  if (isLocalMusicPageActive()) {
    if (!document.getElementById("localMusicPagePagination")) return;
  } else if (!getRenderedSearchPageInfo().total) {
    return;
  }
  const currentVal = numEl.textContent.trim();
  // 如果已经是输入框则忽略
  if (numEl.tagName === "INPUT") return;

  const input = document.createElement("input");
  input.type = "number";
  input.min = "1";
  input.value = currentVal;
  input.className = numEl.className;
  input.id = numEl.id;
  input.style.width = "40px";
  input.style.height = "28px";
  input.style.textAlign = "center";
  input.style.fontSize = "13px";
  input.style.fontWeight = "700";
  input.style.color = webSettings.accentColor;
  input.style.border = `2px solid ${webSettings.accentColor}`;
  input.style.borderRadius = "6px";
  input.style.outline = "none";
  input.style.background = "white";

  let submitted = false;
  const restore = () => {
    if (input.parentNode) input.parentNode.replaceChild(numEl, input);
  };
  const jump = () => {
    if (submitted) return;
    submitted = true;
    const val = parseInt(input.value, 10);
    restore();
    if (Number.isFinite(val) && val > 0) goToPage(val);
  };

  input.onkeydown = function(e) {
    if (e.key === "Enter") {
      e.preventDefault();
      jump();
    }
    if (e.key === "Escape") {
      submitted = true;
      restore();
    }
  };
  input.onblur = jump;

  numEl.parentNode.replaceChild(input, numEl);
  input.focus();
  input.select();
}

let defaultDocumentTitle = document.title;
let mediaSessionSyncTimer = 0;
let mediaSessionSyncVersion = 0;
let lastBluetoothLyricLine = "";
const mediaSessionCoverCache = new Map();

function mediaSessionControllerSupported() {
  return typeof navigator !== "undefined" && !!navigator.mediaSession;
}

function mediaSessionMetadataSupported() {
  return (
    mediaSessionControllerSupported() &&
    typeof window.MediaMetadata === "function"
  );
}

function getCurrentAPlayerAudio() {
  if (!ap || !ap.list || !Array.isArray(ap.list.audios)) return null;
  const index = ap.list.index;
  if (typeof index !== "number" || index < 0) return null;
  return ap.list.audios[index] || null;
}

function syncCurrentMediaDuration() {
  const playerAudio = getCurrentAPlayerAudio();
  const duration = Number(ap?.audio?.duration);
  if (
    !playerAudio ||
    !Number.isFinite(duration) ||
    duration <= 0 ||
    duration > 24 * 60 * 60
  ) {
    return;
  }

  playerAudio.duration = duration;
  const card = findSongCardById(getPlaybackCardID(playerAudio));
  if (card) {
    card.dataset.duration = String(duration);
    card.dataset.sortDuration = String(Math.round(duration));
    const tag = card.querySelector(".tag-duration");
    if (tag) tag.textContent = formatDuration(duration);
  }
  if (
    window.VideoGen?.data &&
    window.VideoGen.data.id ===
      String(playerAudio.custom_id || playerAudio.original_id || "")
  ) {
    window.VideoGen.data.duration = duration;
  }
}

function getPlaybackCardID(audio) {
  return String(audio?.original_id || audio?.custom_id || "").trim();
}

function buildMediaSessionTrackKey(audio = getCurrentAPlayerAudio()) {
  if (!audio) return "";

  const customId = String(audio.custom_id || "").trim();
  if (customId) return customId;

  const source = String(audio.source || "").trim();
  const name = String(audio.name || "").trim();
  const artist = String(audio.artist || "").trim();
  if (!source && !name && !artist) return "";

  return `${source}::${name}::${artist}`;
}

function normalizeMediaSessionURL(value) {
  const raw = String(value || "").trim();
  if (!raw) return "";

  try {
    return new URL(raw, window.location.href).toString();
  } catch (_) {
    return raw;
  }
}

function isTransientMediaSessionURL(value) {
  const lowered = String(value || "")
    .trim()
    .toLowerCase();
  return lowered.startsWith("data:") || lowered.startsWith("blob:");
}

function extractURLFromBackgroundImage(value) {
  const raw = String(value || "").trim();
  if (!raw) return "";

  const match = raw.match(/^url\((['"]?)(.*)\1\)$/i);
  if (!match || !match[2]) return "";
  return match[2].trim();
}

function buildMediaSessionCoverURL(audio = getCurrentAPlayerAudio()) {
  const candidates = [];
  const trackKey = buildMediaSessionTrackKey(audio);

  if (audio) {
    candidates.push({
      url: audio.cover,
      source: audio.source || "",
    });
  }

  const currentId =
    getPlaybackCardID(audio) || String(currentPlayingId || "").trim();
  if (currentId) {
    const card = Array.from(document.querySelectorAll(".song-card")).find(
      (item) => item?.dataset?.id === currentId,
    );
    if (card) {
      const imgEl = card.querySelector(".cover-wrapper img");
      if (imgEl && imgEl.src) {
        candidates.unshift({
          url: imgEl.src,
          source: card.dataset.source || audio?.source || "",
        });
      }

      if (card.dataset.cover) {
        candidates.push({
          url: card.dataset.cover,
          source: card.dataset.source || audio?.source || "",
        });
      }
    }
  }

  const apPic = document.querySelector(".aplayer-pic");
  if (apPic?.style?.backgroundImage) {
    const playerCover = extractURLFromBackgroundImage(
      apPic.style.backgroundImage,
    );
    if (playerCover) {
      candidates.unshift({
        url: playerCover,
        source: audio?.source || "",
      });
    }
  }

  const fallbackCandidates = [];
  const seen = new Set();
  for (const candidate of candidates) {
    const normalized = normalizeMediaSessionURL(candidate?.url);
    if (!normalized || seen.has(normalized)) continue;
    seen.add(normalized);

    if (isTransientMediaSessionURL(normalized)) {
      fallbackCandidates.push(normalized);
      continue;
    }

    try {
      const parsed = new URL(normalized, window.location.href);
      if (
        parsed.origin === window.location.origin &&
        parsed.pathname === `${API_ROOT}/cover_proxy`
      ) {
        const resolved = parsed.toString();
        if (trackKey) {
          mediaSessionCoverCache.set(trackKey, resolved);
        }
        return resolved;
      }

      const proxy = new URL(`${API_ROOT}/cover_proxy`, window.location.href);
      proxy.searchParams.set("url", parsed.toString());
      const sourceValue = String(candidate?.source || "").trim();
      if (sourceValue) {
        proxy.searchParams.set("source", sourceValue);
      }
      const resolved = proxy.toString();
      if (trackKey) {
        mediaSessionCoverCache.set(trackKey, resolved);
      }
      return resolved;
    } catch (_) {
      if (trackKey) {
        mediaSessionCoverCache.set(trackKey, normalized);
      }
      return normalized;
    }
  }

  if (trackKey) {
    const cached = mediaSessionCoverCache.get(trackKey);
    if (cached) {
      return cached;
    }
  }

  // Do not expose transient blob/data artwork URLs to MediaSession.
  // They often expire quickly and cause a visible "flash then disappear" effect on MPRIS clients.
  if (fallbackCandidates.length > 0 && trackKey) {
    const cached = mediaSessionCoverCache.get(trackKey);
    if (cached && !isTransientMediaSessionURL(cached)) {
      return cached;
    }
  }

  return "";
}

function buildMediaSessionArtwork(audio = getCurrentAPlayerAudio()) {
  const src = buildMediaSessionCoverURL(audio);
  if (!src) return [];

  return [{ src }];
}

function updateDocumentTitleForMedia(audio) {
  if (!audio || !audio.name) {
    document.title = defaultDocumentTitle;
    return;
  }

  const parts = [audio.name];
  if (audio.artist) {
    parts.push(audio.artist);
  }
  document.title = `${parts.join(" - ")} | music-dl`;
}

function shouldPreserveMediaSessionMetadata() {
  return !!ap?.list?.audios?.length;
}

// 车机蓝牙通常只读取系统媒体信息的 title/artist。开启后把当前歌词行放到
// title，原歌曲信息放到 artist；默认关闭，避免影响普通媒体通知。
function currentBluetoothLyricLine() {
  if (!webSettings.bluetoothLyric) return "";
  const node = document.querySelector(".aplayer-lrc-current");
  if (!node) return "";
  const text = String(node.textContent || "")
    .replace(/\s+/g, " ")
    .trim();
  return text.length > 160 ? `${text.slice(0, 157)}...` : text;
}

function bluetoothLyricMediaArtist(audio) {
  const name = String(audio?.name || "").trim();
  const artist = String(audio?.artist || "").trim();
  if (!name) return artist;
  return artist ? `${name} - ${artist}` : name;
}

function syncBluetoothLyricMediaSession() {
  if (!webSettings.bluetoothLyric) return;
  const line = currentBluetoothLyricLine();
  if (line === lastBluetoothLyricLine) return;
  lastBluetoothLyricLine = line;
  syncMediaSession();
}

function updateMediaSessionMetadata(audio = getCurrentAPlayerAudio()) {
  if (!mediaSessionControllerSupported()) return;

  if (!audio) {
    if (shouldPreserveMediaSessionMetadata()) {
      return;
    }
    if (mediaSessionMetadataSupported()) {
      navigator.mediaSession.metadata = null;
    }
    updateDocumentTitleForMedia(null);
    return;
  }

  if (!mediaSessionMetadataSupported()) {
    updateDocumentTitleForMedia(audio);
    return;
  }

  const lyricLine = currentBluetoothLyricLine();
  const metadata = {
    title: lyricLine || audio.name || "music-dl",
    artist: lyricLine ? bluetoothLyricMediaArtist(audio) : audio.artist || "",
  };

  if (audio.album) {
    metadata.album = audio.album;
  }

  const artwork = buildMediaSessionArtwork(audio);
  if (artwork.length > 0) {
    metadata.artwork = artwork;
  }

  navigator.mediaSession.metadata = new MediaMetadata(metadata);
  updateDocumentTitleForMedia(audio);
}

function updateMediaSessionPlaybackState() {
  if (!mediaSessionControllerSupported()) return;

  const audio = getCurrentAPlayerAudio();
  if (!ap?.audio || !audio) {
    navigator.mediaSession.playbackState = "none";
    return;
  }

  navigator.mediaSession.playbackState = ap.audio.paused ? "paused" : "playing";
}

function updateMediaSessionPositionState() {
  if (!mediaSessionControllerSupported()) return;
  if (
    !ap?.audio ||
    typeof navigator.mediaSession.setPositionState !== "function"
  )
    return;

  const duration = Number(ap.audio.duration);
  const position = Number(ap.audio.currentTime);
  const playbackRate = Number(ap.audio.playbackRate) || 1;

  if (!Number.isFinite(duration) || duration <= 0) return;
  if (!Number.isFinite(position) || position < 0) return;

  try {
    navigator.mediaSession.setPositionState({
      duration,
      playbackRate,
      position: Math.min(position, duration),
    });
  } catch (_) {}
}

function syncMediaSession(audio = getCurrentAPlayerAudio()) {
  if (!mediaSessionControllerSupported()) return;
  updateMediaSessionMetadata(audio);
  updateMediaSessionPlaybackState();
  updateMediaSessionPositionState();
}

function scheduleMediaSessionSync(
  audio = getCurrentAPlayerAudio(),
  delayMs = 160,
) {
  if (!mediaSessionControllerSupported()) return;

  const expectedId = String(audio?.custom_id || "").trim();
  const syncVersion = ++mediaSessionSyncVersion;

  if (mediaSessionSyncTimer) {
    clearTimeout(mediaSessionSyncTimer);
  }

  mediaSessionSyncTimer = setTimeout(
    () => {
      if (syncVersion !== mediaSessionSyncVersion) return;

      const currentAudio = getCurrentAPlayerAudio();
      if (
        expectedId &&
        currentAudio &&
        String(currentAudio.custom_id || "").trim() !== expectedId
      ) {
        return;
      }

      syncMediaSession(currentAudio || audio);
    },
    Math.max(0, Number(delayMs) || 0),
  );
}

function clearMediaSession() {
  if (!mediaSessionControllerSupported()) return;
  mediaSessionSyncVersion++;
  if (mediaSessionSyncTimer) {
    clearTimeout(mediaSessionSyncTimer);
    mediaSessionSyncTimer = 0;
  }
  if (mediaSessionMetadataSupported()) {
    navigator.mediaSession.metadata = null;
  }
  navigator.mediaSession.playbackState = "none";
  updateDocumentTitleForMedia(null);
}

function switchTrackByOffset(offset) {
  if (!ap?.list?.audios?.length) return;

  const total = ap.list.audios.length;
  const currentIndex =
    typeof ap.list.index === "number" && ap.list.index >= 0 ? ap.list.index : 0;
  const nextIndex = (currentIndex + offset + total) % total;

  ap.list.switch(nextIndex);
  ap.play();
}

function seekCurrentTrack(position) {
  if (!ap?.audio) return;

  const duration = Number(ap.audio.duration);
  if (!Number.isFinite(duration) || duration <= 0) return;

  const target = Math.max(0, Math.min(duration, Number(position) || 0));
  try {
    if (typeof ap.audio.fastSeek === "function") {
      ap.audio.fastSeek(target);
    } else {
      ap.audio.currentTime = target;
    }
  } catch (_) {
    ap.audio.currentTime = target;
  }

  updateMediaSessionPositionState();
}

function adjustCurrentTrackPosition(offset) {
  if (!ap?.audio) return;
  seekCurrentTrack((Number(ap.audio.currentTime) || 0) + offset);
}

function registerMediaSessionAction(action, handler) {
  if (!mediaSessionControllerSupported()) return;
  try {
    navigator.mediaSession.setActionHandler(action, handler);
  } catch (_) {}
}

function bindMediaSessionAudioEvents() {
  if (!ap?.audio || ap.audio.dataset.mediaSessionBound === "1") return;

  ap.audio.dataset.mediaSessionBound = "1";
  const syncPosition = () => updateMediaSessionPositionState();
  const syncState = () => {
    updateMediaSessionPlaybackState();
    updateMediaSessionPositionState();
  };

  [
    "timeupdate",
    "durationchange",
    "loadedmetadata",
    "seeked",
    "ratechange",
  ].forEach((eventName) => {
    ap.audio.addEventListener(eventName, syncPosition);
  });
  ["play", "pause"].forEach((eventName) => {
    ap.audio.addEventListener(eventName, syncState);
  });
  ap.audio.addEventListener("timeupdate", syncBluetoothLyricMediaSession);
  ap.audio.addEventListener("loadedmetadata", () => {
    syncMediaSession();
    scheduleMediaSessionSync(getCurrentAPlayerAudio(), 180);
  });
}

function setupMediaSession() {
  if (!mediaSessionControllerSupported()) return;

  bindMediaSessionAudioEvents();

  registerMediaSessionAction("play", () => {
    if (!ap?.list?.audios?.length) return;
    resumeVideoGenAudioRouting();
    ap.play();
  });
  registerMediaSessionAction("pause", () => {
    ap?.pause();
  });
  registerMediaSessionAction("stop", () => {
    ap?.pause();
    seekCurrentTrack(0);
    syncMediaSession();
  });
  registerMediaSessionAction("previoustrack", () => {
    switchTrackByOffset(-1);
  });
  registerMediaSessionAction("nexttrack", () => {
    switchTrackByOffset(1);
  });
  registerMediaSessionAction("seekbackward", (details) => {
    adjustCurrentTrackPosition(-(Number(details?.seekOffset) || 10));
  });
  registerMediaSessionAction("seekforward", (details) => {
    adjustCurrentTrackPosition(Number(details?.seekOffset) || 10);
  });
  registerMediaSessionAction("seekto", (details) => {
    if (!details || typeof details.seekTime !== "number") return;
    seekCurrentTrack(details.seekTime);
  });

  bindMediaKeyFallback();
  syncMediaSession();
}

let mediaKeysBound = false;

// bindMediaKeyFallback 监听 WebView 经 DOM 下发的媒体键（部分车机/头机会把方向盘
// 媒体键作为 KeyboardEvent 送进网页），作为系统 MediaSession 之外的兜底切歌途径。
function bindMediaKeyFallback() {
  if (mediaKeysBound) return;
  mediaKeysBound = true;

  document.addEventListener("keydown", function (event) {
    if (event.defaultPrevented || event.isComposing) return;
    if (
      typeof ap === "undefined" ||
      !ap ||
      !ap.list ||
      !ap.list.audios ||
      ap.list.audios.length === 0
    )
      return;

    switch (event.key) {
      case "MediaTrackNext":
        event.preventDefault();
        switchTrackByOffset(1);
        break;
      case "MediaTrackPrevious":
        event.preventDefault();
        switchTrackByOffset(-1);
        break;
      case "MediaPlayPause":
        event.preventDefault();
        togglePlayback();
        break;
      case "MediaStop":
        event.preventDefault();
        if (ap.audio) ap.pause();
        break;
      default:
        break;
    }
  });
}

const KaraokeLyrics = (() => {
  const timeRe = /\[(\d+):(\d+)(?:[.:](\d{1,3}))?\]/g;
  const fallbackLineDuration = 1200;
  let container = null;
  let body = null;
  let currentKey = "";
  let parsed = null;
  let timeline = null;
  let animationFrame = 0;

  function getProgress(ms, start, end) {
    if (ms <= start) return 0;
    if (!Number.isFinite(end) || end <= start) return 1;
    return Math.max(0, Math.min(1, (ms - start) / (end - start)));
  }

  function getLyricHost() {
    return (
      document.querySelector(".aplayer.aplayer-fixed .aplayer-lrc") ||
      document.querySelector(".aplayer-lrc") ||
      document.querySelector(
        ".aplayer.aplayer-fixed .aplayer-lrc .aplayer-lrc-contents",
      ) ||
      document.querySelector(".aplayer-lrc .aplayer-lrc-contents") ||
      document.body
    );
  }

  function ensureContainer() {
    const host = getLyricHost();
    if (!container) {
      container = document.createElement("div");
      container.id = "karaoke-lyrics";
      container.className = "karaoke-lyrics";
      container.hidden = true;
      container.innerHTML = '<div class="karaoke-lyrics-body"></div>';
      body = container.querySelector(".karaoke-lyrics-body");
    }
    if (container.parentElement !== host) {
      host.appendChild(container);
    }
    container.dataset.fallback = host === document.body ? "true" : "false";
    return container;
  }

  function stopLoop() {
    if (animationFrame) {
      cancelAnimationFrame(animationFrame);
      animationFrame = 0;
    }
  }

  function canRender() {
    return timeline && floatingLyricsEnabled() && !document.hidden && !document.body.classList.contains("vg-open") &&
      !container.parentElement?.classList.contains("aplayer-lrc-hide");
  }

  function animationTick() {
    animationFrame = 0;
    if (!canRender()) return;
    timeline(Math.max(0, ap.audio.currentTime * 1000));
    if (!ap.audio.paused && ap.audio.readyState >= 2) {
      animationFrame = requestAnimationFrame(animationTick);
    }
  }

  function refresh() {
    stopLoop();
    if (canRender() && ap?.audio) animationTick();
  }

  globalThis.document?.addEventListener("visibilitychange", refresh);

  function timeToMs(parts) {
    const minute = Number(parts[1]) || 0;
    const second = Number(parts[2]) || 0;
    let ms = String(parts[3] || "0");
    if (ms.length === 1) ms += "00";
    if (ms.length === 2) ms += "0";
    return minute * 60000 + second * 1000 + Number(ms.slice(0, 3));
  }

  function parseLine(line) {
    line = line.replace(/<(\d+:\d+(?:[.:]\d{1,3})?)>/g, "[$1]");
    timeRe.lastIndex = 0;
    const matches = Array.from(line.matchAll(timeRe));
    if (matches.length === 0) return null;
    const start = timeToMs(matches[0]);
    const words = [];
    for (let i = 0; i < matches.length; i++) {
      const textStart = matches[i].index + matches[i][0].length;
      const textEnd =
        i + 1 < matches.length ? matches[i + 1].index : line.length;
      const text = line.slice(textStart, textEnd);
      if (!text) continue;
      words.push({
        start: timeToMs(matches[i]),
        end: i + 1 < matches.length ? timeToMs(matches[i + 1]) : null,
        text,
      });
    }
    const text = line.replace(timeRe, "").trim();
    return { start, words, text, verbatim: matches.length > 1 };
  }

  function normalizeGroupWords(
    sourceWords,
    groupStart,
    groupEnd,
    fallbackText,
  ) {
    const words =
      Array.isArray(sourceWords) && sourceWords.length > 0
        ? sourceWords
        : [{ text: fallbackText || "", start: groupStart, end: groupEnd }];
    return words
      .map((word, index) => {
        const start = Number(word?.start);
        const nextStart =
          index + 1 < words.length ? Number(words[index + 1]?.start) : NaN;
        let end = Number(word?.end);
        const safeStart = Number.isFinite(start) ? start : groupStart;
        if (!Number.isFinite(end) || end <= safeStart) {
          end =
            Number.isFinite(nextStart) && nextStart > safeStart
              ? nextStart
              : groupEnd;
        }
        return {
          text: String(word?.text || ""),
          start: safeStart,
          end,
        };
      })
      .filter((word) => word.text !== "");
  }

  function normalizeGroups(rawGroups) {
    return (rawGroups || [])
      .map((group, index, list) => {
        const start = Number(group?.start || 0);
        const nextStart =
          index + 1 < list.length ? Number(list[index + 1]?.start || 0) : 0;
        const end =
          nextStart > start ? nextStart : start + fallbackLineDuration;
        const lines = (group?.lines || []).map((line) => ({
          ...line,
          text: String(line?.text || ""),
          words: normalizeGroupWords(line?.words, start, end, line?.text),
        }));
        return { start, end, lines };
      })
      .filter((group) => group.lines.some((line) => line.text));
  }

  function parse(raw) {
    const map = new Map();
    let hasVerbatim = false;
    String(raw || "")
      .split(/\r?\n/)
      .forEach((rawLine) => {
        const line = rawLine.trim();
        if (!line || /^\[[A-Za-z]+:[^\]]*\]$/.test(line)) return;
        const parsed = parseLine(line);
        if (!parsed || !parsed.text) return;
        hasVerbatim = hasVerbatim || parsed.verbatim;
        if (!map.has(parsed.start)) {
          map.set(parsed.start, { start: parsed.start, lines: [] });
        }
        map.get(parsed.start).lines.push(parsed);
      });
    const result = normalizeGroups(
      Array.from(map.values()).sort((a, b) => a.start - b.start),
    );
    const hasMultiLang = result.some((group) => group.lines.length > 1);
    return {
      type: hasVerbatim || hasMultiLang ? "karaoke" : "line",
      groups: result,
    };
  }

  function looksLikeRomajiLine(line) {
    const text = String(line?.text || "").trim();
    if (!text) return false;
    const latinCount = (text.match(/[A-Za-z]/g) || []).length;
    const cjkOrKanaCount = (text.match(/[\u3040-\u30ff\u3400-\u9fff]/g) || [])
      .length;
    return latinCount > 0 && latinCount >= cjkOrKanaCount;
  }

  function splitGroupLines(lines) {
    const [orig, ...extras] = lines || [];
    let roma = null;
    let trans = null;
    extras.forEach((line) => {
      if (!roma && looksLikeRomajiLine(line)) {
        roma = line;
        return;
      }
      if (!trans) {
        trans = line;
        return;
      }
      if (!roma) {
        roma = line;
      }
    });
    return { orig, roma, trans };
  }

  function renderGroup(group, index) {
    const { orig, roma, trans } = splitGroupLines(group.lines);
    const renderWords = (words, fallbackStart, fallbackEnd) =>
      (words || [])
        .map((word) =>
          [
            `<span class="karaoke-word" data-start="${word.start || fallbackStart}" data-end="${word.end || fallbackEnd}" style="--karaoke-progress:0%;">`,
            `<span class="karaoke-word-base">${escapeHTML(word.text)}</span>`,
            `<span class="karaoke-word-fill">${escapeHTML(word.text)}</span>`,
            "</span>",
          ].join(""),
        )
        .join("");
    const renderLine = (line, className, useWordProgress) => {
      if (!line?.text) return "";
      const content =
        useWordProgress && Array.isArray(line.words) && line.words.length > 0
          ? renderWords(line.words, group.start, group.end)
          : escapeHTML(line.text);
      return `<div class="${className}">${content}</div>`;
    };
    return [
      `<div class="karaoke-group" data-index="${index}" data-start="${group.start}">`,
      renderLine(orig, "karaoke-orig", true),
      renderLine(roma, "karaoke-roma", !!roma?.verbatim),
      renderLine(trans, "karaoke-trans", !!trans?.verbatim),
      "</div>",
    ].join("");
  }

  // Floating lyrics and the detail view share the same timeline. Look up a
  // line only when leaving the current interval, including backwards seeks.
  function createTimeline(groups, selectLine, selector) {
    let index = -1, words = [], lastTime = -1;
    return (ms) => {
      if (ms === lastTime) return;
      lastTime = ms;
      if ((index >= 0 && ms < groups[index].start) ||
          (index + 1 < groups.length && ms >= groups[index + 1].start)) {
        let lo = 0, hi = groups.length;
        while (lo < hi) {
          const mid = (lo + hi) >>> 1;
          if (groups[mid].start <= ms) lo = mid + 1;
          else hi = mid;
        }
        const previous = index;
        index = lo - 1;
        const line = selectLine(index, previous);
        words = line && selector ? Array.from(line.querySelectorAll(selector), node => ({
          node, start: Number(node.dataset.start), end: Number(node.dataset.end), progress: -1,
        })) : [];
      }
      for (const word of words) {
        const progress = getProgress(ms, word.start, word.end);
        if (progress === word.progress) continue;
        // Extend the completed fill past the glyph's outline.
        word.node.style.setProperty("--karaoke-progress",
          progress === 1 ? "calc(100% + 8px)" : `${(progress * 100).toFixed(3)}%`);
        const active = progress > 0 && progress < 1;
        if (word.progress < 0 || active !== (word.progress > 0 && word.progress < 1)) {
          word.node.classList.toggle("is-active", active);
        }
        word.progress = progress;
      }
    };
  }

  function show(groups) {
    ensureContainer();
    // Only one floating line is visible. Don't build a DOM tree for the song.
    timeline = createTimeline(groups, index => {
      body.innerHTML = index < 0 ? "" : renderGroup(groups[index], index);
      const line = body.firstElementChild;
      line?.classList.add("active");
      return line;
    }, ".karaoke-word");
    container.hidden = false;
    document.body.classList.add("karaoke-lyrics-active");
    refresh();
  }

  function hide() {
    stopLoop();
    timeline = null;
    if (!container) return;
    body.innerHTML = "";
    container.hidden = true;
    document.body.classList.remove("karaoke-lyrics-active");
  }

  function reset() {
    currentKey = "";
    parsed = null;
    window.musicDlDesktopLyrics?.track(null);
    hide();
  }

  function displayParsed() {
    if (!parsed) return;
    window.musicDlDesktopLyrics?.track(parsed.groups);
    if (!floatingLyricsEnabled() || parsed.type !== "karaoke") {
      if (timeline) hide();
      return;
    }
    if (!timeline) show(parsed.groups);
    else refresh();
  }

  async function load(audio) {
    ensureContainer();
    if (!playbackLyricsEnabled() || !audio) return reset();
    const key = `${audio?.source || ""}:${audio?.custom_id || ""}:${audio?.raw_lrc || audio?.lrc || ""}`;
    if (key === currentKey) return displayParsed();
    reset();
    currentKey = key;

    const url = audio.raw_lrc || audio.lrc;
    if (!url) return;
    try {
      const response = await fetch(url);
      if (!response.ok) {
        if (key === currentKey) reset();
        return;
      }
      const raw = await response.text();
      if (key !== currentKey) return;
      if (!playbackLyricsEnabled()) return reset();
      parsed = parse(raw);
      displayParsed();
    } catch (_) {
      if (key === currentKey) reset();
    }
  }

  function update() {
    if (canRender() && ap?.audio) timeline(Math.max(0, ap.audio.currentTime * 1000));
  }

  function onTimeUpdate() {
    if (!animationFrame && timeline) refresh();
  }

  function suspend() {
    stopLoop();
    update();
  }

  return { load, update, onTimeUpdate, refresh, suspend, hide: reset, parse, createTimeline };
})();

window.KaraokeLyrics = KaraokeLyrics;

// APlayer Config. APlayer is bundled with the app. Guard initialization so
// a player failure cannot interrupt the rest of the page.
let ap = null;
try {
  if (typeof APlayer === "undefined") {
    throw new Error("APlayer 资源未加载");
  }
  ap = new APlayer({
    container: document.getElementById("aplayer"),
    fixed: true,
    autoplay: false,
    theme: webSettings.accentColor,
    loop: "all",
    order: "list",
    preload: "metadata",
    volume: 0.7,
    listFolded: false,
    lrcType: 3,
    audio: [],
  });
} catch (error) {
  console.warn("[music-dl] APlayer 初始化失败，播放器功能不可用:", error);
}

if (ap) window.musicDlAttachPlayer?.(ap);
window.ap = ap;

let scheduledPlayback = null;
let scheduledPlaybackTimer = null;
let scheduledPlaybackRefreshStarted = false;
let scheduledPlaybackTriggering = false;
let scheduledPlaybackPresetNextAt = 0;
let scheduledPlaybackEditingPresetMinutes = 0;
let scheduledPlaybackWaitingForTrackEnd = false;
let scheduledPlaybackWaitingEndedHandler = null;
let scheduledPlaybackWaitingTargetAt = 0;

function parseScheduledPlaybackTime(value) {
  const match = String(value || "")
    .trim()
    .match(/^([01]\d|2[0-3]):([0-5]\d)$/);
  if (!match) return null;
  const hour = Number(match[1]);
  const minute = Number(match[2]);
  return {
    hour,
    minute,
    time: `${String(hour).padStart(2, "0")}:${String(minute).padStart(2, "0")}`,
  };
}

function nextScheduledPlaybackTimestamp(timeValue, from = Date.now()) {
  const parsed = parseScheduledPlaybackTime(timeValue);
  if (!parsed) return 0;
  const candidate = new Date(from);
  candidate.setHours(parsed.hour, parsed.minute, 0, 0);
  if (candidate.getTime() <= from) {
    candidate.setDate(candidate.getDate() + 1);
  }
  return candidate.getTime();
}

function normalizeScheduledPlayback(raw, now = Date.now()) {
  if (!raw || typeof raw !== "object") return null;
  const parsed = parseScheduledPlaybackTime(raw.time);
  if (!parsed) return null;
  const nextAt = Number(raw.nextAt);
  if (!Number.isFinite(nextAt) || nextAt <= now) return null;
  const presetMinutes = Number(raw.presetMinutes);
  return {
    time: parsed.time,
    nextAt,
    ...([5, 15, 30, 60].includes(presetMinutes) ? { presetMinutes } : {}),
  };
}

function readScheduledPlayback() {
  let raw = null;
  try {
    raw = JSON.parse(
      localStorage.getItem(SCHEDULED_PLAYBACK_STORAGE_KEY) || "null",
    );
  } catch (_) {
    return null;
  }
  if (!raw) return null;
  const normalized = normalizeScheduledPlayback(raw);
  if (!normalized) {
    try {
      localStorage.removeItem(SCHEDULED_PLAYBACK_STORAGE_KEY);
    } catch (_) {
      // Ignore storage cleanup failures; the invalid schedule is already inactive.
    }
  }
  return normalized;
}

function persistScheduledPlayback() {
  try {
    if (scheduledPlayback) {
      localStorage.setItem(
        SCHEDULED_PLAYBACK_STORAGE_KEY,
        JSON.stringify(scheduledPlayback),
      );
    } else {
      localStorage.removeItem(SCHEDULED_PLAYBACK_STORAGE_KEY);
    }
  } catch (error) {
    console.warn("[music-dl] 无法保存定时停止设置:", error);
  }
}

function formatScheduledPlaybackDate(timestamp) {
  const target = new Date(timestamp);
  const now = new Date();
  const time = `${String(target.getHours()).padStart(2, "0")}:${String(
    target.getMinutes(),
  ).padStart(2, "0")}`;
  const targetDay = Date.UTC(
    target.getFullYear(),
    target.getMonth(),
    target.getDate(),
  );
  const nowDay = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const dayOffset = Math.round((targetDay - nowDay) / 86400000);
  if (dayOffset === 0) return `今天 ${time}`;
  if (dayOffset === 1) return `明天 ${time}`;
  return `${target.getMonth() + 1}月${target.getDate()}日 ${time}`;
}

function formatScheduledPlaybackCountdown(timestamp) {
  const totalSeconds = Math.max(0, Math.ceil((timestamp - Date.now()) / 1000));
  if (totalSeconds >= 3600) {
    const hours = Math.floor(totalSeconds / 3600);
    const minutes = Math.floor((totalSeconds % 3600) / 60);
    return `${hours} 小时 ${minutes} 分钟`;
  }
  if (totalSeconds >= 60) {
    const minutes = Math.floor(totalSeconds / 60);
    return `${minutes} 分 ${totalSeconds % 60} 秒`;
  }
  return `${totalSeconds} 秒`;
}

function formatScheduledPlaybackBadge(timestamp) {
  const totalSeconds = Math.max(0, Math.ceil((timestamp - Date.now()) / 1000));
  if (totalSeconds >= 3600) return `${Math.ceil(totalSeconds / 3600)}h`;
  if (totalSeconds >= 60) return `${Math.ceil(totalSeconds / 60)}m`;
  return `${totalSeconds}s`;
}

function syncScheduledPlaybackPresetButtons() {
  const presetMinutes = Number(
    scheduledPlaybackEditingPresetMinutes ||
      scheduledPlayback?.presetMinutes ||
      0,
  );
  document
    .querySelectorAll("[data-scheduled-playback-minutes]")
    .forEach((button) => {
      const selected =
        Number(button.dataset.scheduledPlaybackMinutes) === presetMinutes;
      button.setAttribute("aria-pressed", String(selected));
    });
}

function updateScheduledPlaybackUI() {
  const waiting = scheduledPlaybackWaitingForTrackEnd;
  const active = Boolean(scheduledPlayback) || waiting;
  const button = document.getElementById("scheduled-playback-toolbar-button");
  const badge = document.getElementById("scheduled-playback-toolbar-badge");
  const status = document.querySelector(".scheduled-playback-status");
  const statusTitle = document.getElementById("scheduled-playback-status-title");
  const statusCopy = document.getElementById("scheduled-playback-status-copy");
  const activePanel = document.getElementById("scheduled-playback-active");
  const activeTarget = document.getElementById("scheduled-playback-active-target");
  const activeCountdown = document.getElementById(
    "scheduled-playback-active-countdown",
  );

  if (button) {
    button.classList.toggle("is-scheduled", active);
    button.classList.toggle("is-waiting", waiting);
    button.setAttribute("aria-pressed", String(active));
    const label = waiting
      ? "定时停止：等待当前歌曲播放结束后暂停"
      : active
        ? "定时停止：" +
          formatScheduledPlaybackDate(scheduledPlayback.nextAt) +
          "，还有 " +
          formatScheduledPlaybackCountdown(scheduledPlayback.nextAt)
        : "定时停止";
    button.title = label;
    button.setAttribute("aria-label", label);
  }
  if (badge) {
    badge.hidden = !active;
    badge.textContent = waiting
      ? "等待"
      : active
        ? formatScheduledPlaybackBadge(scheduledPlayback.nextAt)
        : "";
  }
  status?.classList.toggle("is-waiting", waiting);
  if (statusTitle && statusCopy) {
    statusTitle.textContent = waiting
      ? "等待当前歌曲结束"
      : active
        ? "已设置定时停止"
        : "尚未设置定时停止";
    statusCopy.textContent = waiting
      ? "定时时间已到；当前歌曲自然播放结束后将自动暂停。"
      : active
        ? formatScheduledPlaybackDate(scheduledPlayback.nextAt) +
          "到达后，当前歌曲播放完毕再暂停"
        : "选择时间后，到点时会等当前歌曲播放完毕再暂停，播放清单会保留。";
  }
  if (activePanel) activePanel.hidden = !active;
  if (activeTarget && activeCountdown && active) {
    if (waiting) {
      activeTarget.textContent = "等待当前歌曲播放结束";
      activeCountdown.textContent = scheduledPlaybackWaitingTargetAt
        ? "定时时间 " +
          formatScheduledPlaybackDate(scheduledPlaybackWaitingTargetAt) +
          " 已到"
        : "播放停止后，定时任务结束";
    } else {
      activeTarget.textContent = formatScheduledPlaybackDate(
        scheduledPlayback.nextAt,
      );
      activeCountdown.textContent =
        "还有 " +
        formatScheduledPlaybackCountdown(scheduledPlayback.nextAt);
    }
  }
  syncScheduledPlaybackPresetButtons();
}

function scheduleScheduledPlaybackWake() {
  if (scheduledPlaybackTimer) {
    clearTimeout(scheduledPlaybackTimer);
    scheduledPlaybackTimer = null;
  }
  if (!scheduledPlayback) return;
  const untilTrigger = Math.max(0, scheduledPlayback.nextAt - Date.now());
  const delay = Math.min(untilTrigger, SCHEDULED_PLAYBACK_WAKE_INTERVAL_MS);
  scheduledPlaybackTimer = window.setTimeout(() => {
    scheduledPlaybackTimer = null;
    checkScheduledPlayback();
  }, delay);
}

function checkScheduledPlayback() {
  if (!scheduledPlayback || scheduledPlaybackTriggering) return;
  if (Date.now() < scheduledPlayback.nextAt) {
    scheduleScheduledPlaybackWake();
    updateScheduledPlaybackUI();
    return;
  }
  void triggerScheduledPlayback();
}

function clearScheduledPlaybackWait() {
  if (scheduledPlaybackWaitingEndedHandler && ap?.audio) {
    ap.audio.removeEventListener(
      "ended",
      scheduledPlaybackWaitingEndedHandler,
      true,
    );
  }
  scheduledPlaybackWaitingEndedHandler = null;
  scheduledPlaybackWaitingForTrackEnd = false;
  scheduledPlaybackWaitingTargetAt = 0;
}

function triggerScheduledPlayback() {
  if (!scheduledPlayback || scheduledPlaybackTriggering) return;
  scheduledPlaybackTriggering = true;
  const scheduledTargetAt = scheduledPlayback.nextAt;
  scheduledPlayback = null;
  persistScheduledPlayback();
  scheduleScheduledPlaybackWake();
  updateScheduledPlaybackUI();

  try {
    if (!ap?.audio) {
      throw new Error("播放器尚未准备好");
    }
    const wasPlaying = !ap.audio.paused && !ap.audio.ended;
    if (wasPlaying) {
      clearScheduledPlaybackWait();
      scheduledPlaybackWaitingForTrackEnd = true;
      scheduledPlaybackWaitingTargetAt = scheduledTargetAt;
      const audio = ap.audio;
      const handleEnded = (event) => {
        event.preventDefault();
        event.stopImmediatePropagation();
        audio.removeEventListener("ended", handleEnded, true);
        scheduledPlaybackWaitingEndedHandler = null;
        scheduledPlaybackWaitingForTrackEnd = false;
        scheduledPlaybackWaitingTargetAt = 0;
        try {
          ap.pause();
        } catch (_) {}
        currentPlayingId = null;
        window.currentPlayingId = null;
        highlightCard(null);
        syncAllPlayButtons();
        syncTaskbarPlaybackState();
        scheduleMediaSessionSync(getCurrentAPlayerAudio(), 180);
        KaraokeLyrics.hide();
        updateScheduledPlaybackUI();
        showToast(
          "定时停止已执行",
          "当前歌曲已经播放完毕，播放器已暂停，播放清单会保留。",
          "success",
          5000,
        );
      };
      scheduledPlaybackWaitingEndedHandler = handleEnded;
      audio.addEventListener("ended", handleEnded, {
        capture: true,
        once: true,
      });
      showToast(
        "等待当前歌曲结束",
        "定时时间已到；当前歌曲播放结束后会自动暂停。",
        "info",
        5000,
      );
    } else {
      ap.pause();
      showToast(
        "定时停止已触发",
        "播放器当前已经处于暂停状态。",
        "info",
        5000,
      );
    }
  } catch (error) {
    clearScheduledPlaybackWait();
    showToast(
      "定时停止失败",
      error?.message || "无法暂停播放器，请手动点击暂停按钮。",
      "error",
      9000,
    );
  } finally {
    scheduledPlaybackTriggering = false;
    scheduleScheduledPlaybackWake();
    updateScheduledPlaybackUI();
  }
}

function defaultScheduledPlaybackTime() {
  const target = new Date(Date.now() + 30 * 60 * 1000);
  return `${String(target.getHours()).padStart(2, "0")}:${String(
    target.getMinutes(),
  ).padStart(2, "0")}`;
}

function applyScheduledPlaybackPreset(minutes) {
  const duration = Math.min(
    24 * 60,
    Math.max(1, Number(minutes) || 0),
  );
  const target = new Date(Date.now() + duration * 60 * 1000);
  const input = document.getElementById("scheduled-playback-time");
  if (!input) return;
  scheduledPlaybackPresetNextAt = target.getTime();
  scheduledPlaybackEditingPresetMinutes = duration;
  input.value = `${String(target.getHours()).padStart(2, "0")}:${String(
    target.getMinutes(),
  ).padStart(2, "0")}`;
  document
    .querySelectorAll("[data-scheduled-playback-minutes]")
    .forEach((button) => {
      button.setAttribute(
        "aria-pressed",
        String(Number(button.dataset.scheduledPlaybackMinutes) === duration),
      );
    });
}

function openScheduledPlaybackModal() {
  const modal = document.getElementById("scheduledPlaybackModal");
  const timeInput = document.getElementById("scheduled-playback-time");
  scheduledPlaybackPresetNextAt = 0;
  scheduledPlaybackEditingPresetMinutes = 0;
  if (timeInput) {
    timeInput.value =
      scheduledPlayback?.time || timeInput.value || defaultScheduledPlaybackTime();
  }
  updateScheduledPlaybackUI();
  if (modal) modal.style.display = "flex";
  window.setTimeout(() => timeInput?.focus(), 0);
}

function closeScheduledPlaybackModal() {
  const modal = document.getElementById("scheduledPlaybackModal");
  if (modal) modal.style.display = "none";
}

function saveScheduledPlayback(event) {
  event?.preventDefault();
  const timeValue = document.getElementById("scheduled-playback-time")?.value;
  const parsed = parseScheduledPlaybackTime(timeValue);
  if (!parsed) {
    showToast("时间格式不正确", "请选择有效的停止时间。", "error");
    return false;
  }
  const nextAt =
    scheduledPlaybackPresetNextAt > Date.now()
      ? scheduledPlaybackPresetNextAt
      : nextScheduledPlaybackTimestamp(parsed.time);
  const selectedPreset = Array.from(
    document.querySelectorAll("[data-scheduled-playback-minutes]"),
  ).find((button) => button.getAttribute("aria-pressed") === "true");
  const presetMinutes =
    scheduledPlaybackPresetNextAt > Date.now() && selectedPreset
      ? Number(selectedPreset.dataset.scheduledPlaybackMinutes)
      : 0;
  scheduledPlayback = {
    time: parsed.time,
    nextAt,
    ...(presetMinutes > 0 ? { presetMinutes } : {}),
  };
  scheduledPlaybackPresetNextAt = 0;
  scheduledPlaybackEditingPresetMinutes = 0;
  persistScheduledPlayback();
  scheduleScheduledPlaybackWake();
  updateScheduledPlaybackUI();
  closeScheduledPlaybackModal();
  showToast(
    "定时停止已设置",
    formatScheduledPlaybackDate(scheduledPlayback.nextAt) +
      "到达后，当前歌曲播放完毕再暂停。请保持页面运行。",
    "success",
    5000,
  );
  return false;
}

function cancelScheduledPlayback(showFeedback = true) {
  clearScheduledPlaybackWait();
  scheduledPlayback = null;
  scheduledPlaybackPresetNextAt = 0;
  scheduledPlaybackEditingPresetMinutes = 0;
  persistScheduledPlayback();
  scheduleScheduledPlaybackWake();
  updateScheduledPlaybackUI();
  if (showFeedback) {
    showToast("定时停止已取消", "播放器不会再按原计划自动暂停。", "info", 3500);
  }
}

function initializeScheduledPlayback() {
  try {
    localStorage.removeItem(SCHEDULED_PLAYBACK_LEGACY_STORAGE_KEY);
  } catch (_) {
    // Legacy schedules are ignored even if local storage is unavailable.
  }
  scheduledPlayback = readScheduledPlayback();
  scheduleScheduledPlaybackWake();
  updateScheduledPlaybackUI();
  if (!scheduledPlaybackRefreshStarted) {
    scheduledPlaybackRefreshStarted = true;
    startViewRefresh(updateScheduledPlaybackUI, 1000);
  }

  document
    .querySelectorAll("[data-scheduled-playback-minutes]")
    .forEach((button) => {
      button.addEventListener("click", () => {
        applyScheduledPlaybackPreset(
          Number(button.dataset.scheduledPlaybackMinutes),
        );
      });
    });

  document
      .getElementById("scheduled-playback-time")
      ?.addEventListener("input", () => {
        scheduledPlaybackPresetNextAt = 0;
        scheduledPlaybackEditingPresetMinutes = 0;
        document
          .querySelectorAll("[data-scheduled-playback-minutes]")
          .forEach((button) => button.setAttribute("aria-pressed", "false"));
      });

  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) checkScheduledPlayback();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    const modal = document.getElementById("scheduledPlaybackModal");
    if (!modal || window.getComputedStyle(modal).display === "none") return;
    event.preventDefault();
    closeScheduledPlaybackModal();
  });
  window.addEventListener("focus", checkScheduledPlayback);
  window.addEventListener("pageshow", checkScheduledPlayback);
}

window.musicDlScheduledStop = {
  open: openScheduledPlaybackModal,
  cancel: cancelScheduledPlayback,
  getState: () => ({
    schedule: scheduledPlayback ? { ...scheduledPlayback } : null,
    waitingForTrackEnd: scheduledPlaybackWaitingForTrackEnd,
  }),
};

initializeScheduledPlayback();

function resumeVideoGenAudioRouting() {
  const videoGen = window.VideoGen;
  if (videoGen && typeof videoGen.resumeAudioRouting === "function") {
    videoGen.resumeAudioRouting();
  }
}

// Resume the prepared Web Audio graph during the user's gesture, before
// APlayer starts playback. This avoids rerouting active audio when the user
// later opens the player-cover detail view.
document.addEventListener("pointerdown", resumeVideoGenAudioRouting, {
  capture: true,
  passive: true,
});
document.addEventListener("keydown", resumeVideoGenAudioRouting, {
  capture: true,
});

const VOLUME_NORM_TARGET_RMS = 0.16;
const VOLUME_NORM_SILENCE_RMS = 0.008;
const VOLUME_NORM_MIN_GAIN = 0.35;
const VOLUME_NORM_MAX_GAIN = 3.0;
const VOLUME_NORM_TICK_MS = 100;
const VOLUME_NORM_CACHE_LIMIT = 200;

let volumeNormTimer = null;
let volumeNormBuffer = null;
let volumeNormTrackKey = "";
let volumeNormEmaRms = 0;
let volumeNormSamples = 0;
let volumeNormCurrentGain = 1;
const volumeNormTrackGainCache = new Map();

function currentVolumeNormTrackKey() {
  const audio = getCurrentAPlayerAudio();
  if (!audio) return "";
  const id = String(audio.custom_id || audio.original_id || "").trim();
  const source = String(audio.source || audio.original_source || "").trim();
  if (id || source) return `${source}:${id}`;
  return String(audio.url || ap?.audio?.currentSrc || "").trim();
}

function resetVolumeNormalizerForTrack(trackKey) {
  volumeNormTrackKey = trackKey || "";
  volumeNormEmaRms = 0;
  volumeNormSamples = 0;
  const cached = trackKey ? volumeNormTrackGainCache.get(trackKey) : null;
  volumeNormCurrentGain =
    typeof cached === "number" && Number.isFinite(cached) ? cached : 1;
  if (
    !window.musicDlSetNormalization &&
    webSettings.normalizePlaybackVolume &&
    window.VideoGen &&
    typeof window.VideoGen.setNormalizationGain === "function"
  ) {
    window.VideoGen.setNormalizationGain(volumeNormCurrentGain, 0.16);
  }
}

function rememberVolumeNormTrackGain(trackKey, gain) {
  if (!trackKey || !Number.isFinite(gain)) return;
  if (
    !volumeNormTrackGainCache.has(trackKey) &&
    volumeNormTrackGainCache.size >= VOLUME_NORM_CACHE_LIMIT
  ) {
    const oldest = volumeNormTrackGainCache.keys().next().value;
    if (oldest !== undefined) volumeNormTrackGainCache.delete(oldest);
  }
  volumeNormTrackGainCache.set(trackKey, gain);
}

function measureAnalyserRMS(analyser) {
  if (!analyser) return 0;
  const size = analyser.fftSize || 2048;
  if (!volumeNormBuffer || volumeNormBuffer.length !== size) {
    volumeNormBuffer = new Float32Array(size);
  }
  if (typeof analyser.getFloatTimeDomainData === "function") {
    analyser.getFloatTimeDomainData(volumeNormBuffer);
  } else {
    const bytes = new Uint8Array(size);
    analyser.getByteTimeDomainData(bytes);
    for (let i = 0; i < size; i++) {
      volumeNormBuffer[i] = (bytes[i] - 128) / 128;
    }
  }
  let sumSquares = 0;
  for (let i = 0; i < size; i++) {
    const sample = volumeNormBuffer[i];
    sumSquares += sample * sample;
  }
  return Math.sqrt(sumSquares / size);
}

function stepPlaybackVolumeNormalizer() {
  if (!webSettings.normalizePlaybackVolume) return;
  const videoGen = window.VideoGen;
  if (!videoGen || !ap?.audio || ap.audio.paused || ap.audio.ended) return;

  if (!videoGen._audioRoutingConnected && typeof videoGen.prepareAudioRouting === "function") {
    videoGen.prepareAudioRouting({ resume: true });
  }
  if (!videoGen.analyser || typeof videoGen.setNormalizationGain !== "function") {
    return;
  }

  const trackKey = currentVolumeNormTrackKey();
  if (trackKey !== volumeNormTrackKey) {
    resetVolumeNormalizerForTrack(trackKey);
  }

  const mediaVolume = ap.audio.muted ? 0 : Number(ap.audio.volume);
  if (!Number.isFinite(mediaVolume) || mediaVolume < 0.02) return;

  const measuredRms = measureAnalyserRMS(videoGen.analyser);
  const sourceRms = measuredRms / mediaVolume;
  if (!Number.isFinite(sourceRms) || sourceRms < VOLUME_NORM_SILENCE_RMS) {
    return;
  }

  volumeNormSamples += 1;
  const fastLock = volumeNormSamples <= 15;
  const alpha = fastLock ? 0.28 : 0.06;
  volumeNormEmaRms =
    volumeNormEmaRms > 0
      ? volumeNormEmaRms * (1 - alpha) + sourceRms * alpha
      : sourceRms;

  const desiredGain = Math.min(
    VOLUME_NORM_MAX_GAIN,
    Math.max(VOLUME_NORM_MIN_GAIN, VOLUME_NORM_TARGET_RMS / volumeNormEmaRms),
  );
  volumeNormCurrentGain = desiredGain;
  videoGen.setNormalizationGain(desiredGain, fastLock ? 0.25 : 0.85);
  if (volumeNormSamples >= 25 && trackKey) {
    rememberVolumeNormTrackGain(trackKey, desiredGain);
  }
}

function syncPlaybackVolumeNormalizer() {
  if (window.musicDlSetNormalization) {
    window.musicDlSetNormalization(!!webSettings.normalizePlaybackVolume);
    return;
  }
  const enabled = !useIOSMediaPlayback && !!webSettings.normalizePlaybackVolume;
  const videoGen = window.VideoGen;
  if (videoGen && typeof videoGen.setVolumeNormalizationEnabled === "function") {
    videoGen.setVolumeNormalizationEnabled(enabled);
  }
  if (enabled) {
    const trackKey = currentVolumeNormTrackKey();
    if (trackKey !== volumeNormTrackKey) {
      resetVolumeNormalizerForTrack(trackKey);
    } else if (
      videoGen &&
      typeof videoGen.setNormalizationGain === "function"
    ) {
      videoGen.setNormalizationGain(volumeNormCurrentGain, 0.2);
    }
    if (!volumeNormTimer) {
      volumeNormTimer = setInterval(
        stepPlaybackVolumeNormalizer,
        VOLUME_NORM_TICK_MS,
      );
    }
  } else {
    if (volumeNormTimer) {
      clearInterval(volumeNormTimer);
      volumeNormTimer = null;
    }
  }
}

if (ap?.audio) {
  ap.audio.addEventListener("loadedmetadata", () => {
    const trackKey = currentVolumeNormTrackKey();
    if (trackKey !== volumeNormTrackKey) {
      resetVolumeNormalizerForTrack(trackKey);
    }
  });
  ap.audio.addEventListener("play", () => {
    if (webSettings.normalizePlaybackVolume) {
      syncPlaybackVolumeNormalizer();
    }
  });
}
if (ap && typeof ap.on === "function") {
  ap.on("listswitch", () => {
    resetVolumeNormalizerForTrack(currentVolumeNormTrackKey());
  });
}
syncPlaybackVolumeNormalizer();

let lastTaskbarPlaybackState = "";

function currentPlayerActionSong(audio = getCurrentAPlayerAudio()) {
  if (!audio) return null;
  const playbackSource = String(audio.source || "").trim();
  const originalSource = String(audio.original_source || "").trim();
  const preferOriginal =
    isLocalMusicSourceValue(playbackSource) &&
    originalSource &&
    !isLocalMusicSourceValue(originalSource);
  const id = String(
    preferOriginal
      ? audio.original_id || audio.custom_id || ""
      : audio.custom_id || audio.original_id || "",
  ).trim();
  const source = preferOriginal
    ? originalSource
    : playbackSource || originalSource;
  if (!id || !source) return null;

  return {
    id,
    source,
    name: audio.name || "",
    artist: audio.artist || "",
    album: audio.album || "",
    cover: audio.cover || "",
    duration: Number(audio.duration) || 0,
    extra: normalizeSongExtra(audio.extra),
  };
}

function ensurePlayerTrackActions(player) {
  let actions = player.querySelector(".player-track-actions");
  if (actions) return actions;

  actions = document.createElement("div");
  actions.className = "player-track-actions";

  const favorite = document.createElement("button");
  favorite.type = "button";
  favorite.className = "player-track-action player-track-favorite";
  favorite.title = "收藏当前歌曲";
  favorite.setAttribute("aria-label", "收藏当前歌曲");
  favorite.innerHTML = '<i class="fa-regular fa-heart" aria-hidden="true"></i>';
  favorite.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    const song = currentPlayerActionSong();
    if (song) openAddToCollectionForSong(song);
  });

  const download = document.createElement("a");
  download.className = "player-track-action player-track-download btn-download";
  download.target = "_blank";
  download.rel = "noopener";
  download.innerHTML = '<i class="fa-solid fa-download" aria-hidden="true"></i>';
  download.addEventListener("click", (event) => {
    if (download.getAttribute("aria-disabled") !== "true") return;
    event.preventDefault();
    event.stopPropagation();
  });

  actions.append(favorite, download);
  (player.querySelector(".aplayer-body") || player).appendChild(actions);
  return actions;
}

function syncPlayerTrackActions(player) {
  const actions = ensurePlayerTrackActions(player);
  const favorite = actions.querySelector(".player-track-favorite");
  const download = actions.querySelector(".player-track-download");
  const song = currentPlayerActionSong();
  const canDownload = Boolean(song && !isLocalMusicSourceValue(song.source));

  favorite.disabled = !song;
  favorite.setAttribute("aria-disabled", String(!song));
  favorite.title = song ? "收藏当前歌曲" : "当前没有可收藏的歌曲";
  favorite.setAttribute("aria-label", favorite.title);

  if (canDownload) {
    download.href = buildDownloadURL(
      song.id,
      song.source,
      song.name,
      song.artist,
      song.album,
      song.cover,
      serializeSongExtra(song.extra),
    );
    download.title = "下载当前歌曲";
    download.setAttribute("aria-label", "下载当前歌曲");
    download.setAttribute("aria-disabled", "false");
    download.removeAttribute("tabindex");
  } else {
    download.removeAttribute("href");
    download.title = song ? "本地歌曲无需下载" : "当前没有可下载的歌曲";
    download.setAttribute("aria-label", download.title);
    download.setAttribute("aria-disabled", "true");
    download.setAttribute("tabindex", "-1");
  }
}

function ensureAplayerVolumeTooltip(player) {
  const volumeWrap = player?.querySelector(".aplayer-volume-wrap");
  const barWrap = volumeWrap?.querySelector(".aplayer-volume-bar-wrap");
  const bar = barWrap?.querySelector(".aplayer-volume-bar");
  if (!volumeWrap || !barWrap || !bar) return;

  let tooltip = barWrap.querySelector(".aplayer-volume-tooltip");
  if (!tooltip) {
    tooltip = document.createElement("span");
    tooltip.className = "aplayer-volume-tooltip";
    tooltip.setAttribute("aria-hidden", "true");
    tooltip.textContent = Math.round((Number(ap?.audio?.volume) || 0) * 100) + "%";
    barWrap.appendChild(tooltip);
  }
  if (barWrap.dataset.volumeTooltipBound === "1") return;
  barWrap.dataset.volumeTooltipBound = "1";

  let pointerId = null;
  const updateTooltip = (event) => {
    const rect = bar.getBoundingClientRect();
    if (!rect.height) return;
    const ratio = Math.min(
      1,
      Math.max(0, 1 - (event.clientY - rect.top) / rect.height),
    );
    tooltip.textContent = Math.round(ratio * 100) + "%";
  };
  const finishVolumeDrag = (event) => {
    if (pointerId !== null && event.pointerId !== pointerId) return;
    if (barWrap.hasPointerCapture?.(event.pointerId)) {
      barWrap.releasePointerCapture(event.pointerId);
    }
    pointerId = null;
    volumeWrap.classList.remove("is-adjusting");
  };

  barWrap.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) return;
    pointerId = event.pointerId;
    volumeWrap.classList.add("is-adjusting");
    barWrap.setPointerCapture?.(event.pointerId);
    updateTooltip(event);
  });
  barWrap.addEventListener("pointermove", (event) => {
    if (pointerId === null || event.pointerId !== pointerId) return;
    updateTooltip(event);
  });
  barWrap.addEventListener("pointerup", finishVolumeDrag);
  barWrap.addEventListener("pointercancel", finishVolumeDrag);
  barWrap.addEventListener("lostpointercapture", finishVolumeDrag);
}

function syncPlayerTrackControls() {
  const player = document.querySelector(".aplayer.aplayer-fixed");
  const hasTracks = Boolean(ap?.list?.audios?.length);
  player?.classList.toggle("is-empty", !hasTracks);
  if (!player) return;
  ensureAplayerVolumeTooltip(player);
  syncPlayerTrackActions(player);
  syncPlaybackQueueControls(player);

  const controls = [
    [".aplayer-icon-back", "上一首"],
    [".aplayer-icon-forward", "下一首"],
    [".aplayer-icon-order", "切换播放模式"],
    [".aplayer-icon-loop", "切换播放模式"],
    [".aplayer-icon-menu", "播放列表"],
    [".aplayer-icon-volume-down", "调整音量"],
    [".aplayer-icon-volume-up", "调整音量"],
    [".aplayer-icon-volume-off", "调整音量"],
    [".aplayer-icon-lrc", "显示或隐藏歌词"],
  ];
  controls.forEach(([selector, label]) => {
    const button = player.querySelector(selector);
    if (!button) return;
    button.title = label;
    button.setAttribute("aria-label", label);
  });

  const playButton = player.querySelector(".aplayer-icon-play");
  if (playButton) {
    const label = ap?.audio && !ap.audio.paused ? "暂停" : "播放";
    playButton.title = label;
    playButton.setAttribute("aria-label", label);
  }
}

function syncTaskbarPlaybackState() {
  const hasTracks = Boolean(ap?.list?.audios?.length);
  const isPlaying = Boolean(
    hasTracks && ap?.audio && !ap.audio.paused && !ap.audio.ended,
  );
  const nextState = `${hasTracks}:${isPlaying}`;
  if (nextState === lastTaskbarPlaybackState) return;
  if (typeof window.musicDlTaskbarState !== "function") return;

  lastTaskbarPlaybackState = nextState;
  Promise.resolve(window.musicDlTaskbarState(hasTracks, isPlaying)).catch(
    () => {
      lastTaskbarPlaybackState = "";
    },
  );
}

window.musicDlTaskbarControl = function (action, value) {
  switch (action) {
    case "previous":
      switchTrackByOffset(-1);
      return true;
    case "toggle":
      togglePlayback();
      return true;
    case "next":
      switchTrackByOffset(1);
      return true;
    case "play":
      if (!ap?.list?.audios?.length) return false;
      resumeVideoGenAudioRouting();
      ap.play();
      return true;
    case "pause":
      ap?.pause();
      return true;
    case "stop":
      ap?.pause();
      seekCurrentTrack(0);
      currentPlayingId = null;
      window.currentPlayingId = null;
      highlightCard(null);
      syncAllPlayButtons();
      return true;
    case "seek": {
      const positionSeconds = (Number(value) || 0) / 1000;
      seekCurrentTrack(positionSeconds);
      return true;
    }
    default:
      return false;
  }
};

const AI_PLAYER_PATH = `${API_ROOT}/api/ai/player`;
const AI_PLAYER_CLIENT_ID =
  typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
    ? crypto.randomUUID()
    : `player-${Date.now()}-${Math.random().toString(36).slice(2)}`;

let aiPlayerEventSource = null;
let aiPlayerStatePublishing = false;
let aiPlayerLastPlaybackError = "";

function aiPlayerCurrentSongPayload() {
  const song = currentPlayerActionSong();
  if (!song) return null;
  return {
    id: String(song.id || ""),
    source: String(song.source || ""),
    name: String(song.name || ""),
    artist: String(song.artist || ""),
    album: String(song.album || ""),
    duration: Number(song.duration) || 0,
    extra: normalizeSongExtra(song.extra),
  };
}

function aiPlayerStatePayload() {
  const audio = ap?.audio;
  const currentIndex = Number(ap?.list?.index);
  return {
    client_id: AI_PLAYER_CLIENT_ID,
    ready: Boolean(audio && ap?.list && Array.isArray(ap.list.audios)),
    playing: Boolean(audio && !audio.paused && !audio.ended),
    current: aiPlayerCurrentSongPayload(),
    position: Math.max(0, Number(audio?.currentTime) || 0),
    duration: Math.max(0, Number(audio?.duration) || 0),
    volume: Math.min(1, Math.max(0, Number(audio?.volume) || 0)),
    playback_rate: Number(audio?.playbackRate) || 1,
    queue_length: ap?.list?.audios?.length || 0,
    queue_index: Number.isInteger(currentIndex)
      ? currentIndex
      : ap?.list?.audios?.length
        ? 0
        : -1,
    page_visible: document.visibilityState !== "hidden",
    last_error: aiPlayerLastPlaybackError,
  };
}

async function publishAIPlayerState() {
  if (aiPlayerStatePublishing) return;
  aiPlayerStatePublishing = true;
  try {
    await fetch(`${AI_PLAYER_PATH}/state`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Requested-With": "XMLHttpRequest",
      },
      body: JSON.stringify(aiPlayerStatePayload()),
      cache: "no-store",
    });
  } catch (_) {
    // The event stream will reconnect automatically when the server returns.
  } finally {
    aiPlayerStatePublishing = false;
  }
}

function requestAIPlayerPlayback() {
  if (!ap?.list?.audios?.length || !ap.audio) return false;
  aiPlayerLastPlaybackError = "";
  resumeVideoGenAudioRouting();
  try {
    const result = ap.play();
    if (result && typeof result.catch === "function") {
      result.catch((error) => {
        aiPlayerLastPlaybackError =
          error?.message || "browser blocked or failed playback";
        void publishAIPlayerState();
      });
    }
    return true;
  } catch (error) {
    aiPlayerLastPlaybackError = error?.message || "playback failed";
    return false;
  }
}

function playAIPlayerSong(song) {
  if (!ap?.list || !ap.audio || !song?.id || !song?.source) return false;
  const normalizedSong = {
    ...song,
    id: String(song.id),
    source: String(song.source),
    name: String(song.name || ""),
    artist: String(song.artist || ""),
    album: String(song.album || ""),
    duration: Number(song.duration) || 0,
    extra: serializeSongExtra(song.extra),
  };

  let index = ap.list.audios.findIndex(
    (audio) =>
      String(audio.original_id || audio.custom_id || "") === normalizedSong.id &&
      String(audio.original_source || audio.source || "") ===
        normalizedSong.source,
  );
  if (index < 0) {
    ap.list.add([playbackEntryFromSong(normalizedSong)]);
    index = ap.list.audios.findIndex(
      (audio) =>
        String(audio.original_id || audio.custom_id || "") ===
          normalizedSong.id &&
        String(audio.original_source || audio.source || "") ===
          normalizedSong.source,
    );
  }
  if (index < 0) return false;

  ap.list.switch(index);
  currentPlayingId = normalizedSong.id;
  highlightCard(currentPlayingId);
  syncAllPlayButtons();
  return requestAIPlayerPlayback();
}

window.musicDlAIPlayerControl = function (command) {
  const action = String(command?.action || "").toLowerCase();
  switch (action) {
    case "play_song":
      return playAIPlayerSong(command.song);
    case "play":
      return requestAIPlayerPlayback();
    case "pause":
      if (!ap?.audio) return false;
      ap.pause();
      return true;
    case "toggle":
      if (!ap?.audio || !ap.list?.audios?.length) return false;
      if (ap.audio.paused) return requestAIPlayerPlayback();
      ap.pause();
      return true;
    case "stop":
      if (!ap?.audio) return false;
      ap.pause();
      seekCurrentTrack(0);
      currentPlayingId = null;
      window.currentPlayingId = null;
      highlightCard(null);
      syncAllPlayButtons();
      return true;
    case "next":
      switchTrackByOffset(1);
      return Boolean(ap?.list?.audios?.length);
    case "previous":
      switchTrackByOffset(-1);
      return Boolean(ap?.list?.audios?.length);
    case "seek":
      if (!ap?.audio || !Number.isFinite(Number(command.position))) {
        return false;
      }
      seekCurrentTrack(Number(command.position));
      return true;
    case "volume": {
      const volume = Number(command.volume);
      if (!ap?.audio || !Number.isFinite(volume)) return false;
      const normalized = Math.min(1, Math.max(0, volume));
      if (typeof ap.volume === "function") ap.volume(normalized, true);
      else ap.audio.volume = normalized;
      return true;
    }
    case "rate": {
      const rate = Number(command.rate);
      if (!PLAYER_SPEEDS.includes(rate)) return false;
      setPlayerPlaybackRate(rate);
      return true;
    }
    default:
      return false;
  }
};

function handleAIPlayerCommand(command) {
  const target = String(command?.client_id || "").trim();
  if (target && target !== AI_PLAYER_CLIENT_ID) return;
  const handled = window.musicDlAIPlayerControl(command);
  if (!handled) {
    aiPlayerLastPlaybackError =
      `player command failed: ${String(command?.action || "unknown")}`;
  }
  void publishAIPlayerState();
  setTimeout(publishAIPlayerState, 350);
}

function connectAIPlayerEvents() {
  if (aiPlayerEventSource || typeof EventSource === "undefined") return;
  const source = new EventSource(
    `${AI_PLAYER_PATH}/events?client_id=${encodeURIComponent(AI_PLAYER_CLIENT_ID)}`,
  );
  aiPlayerEventSource = source;
  source.addEventListener("player_command", (event) => {
    try {
      handleAIPlayerCommand(JSON.parse(event.data));
    } catch (error) {
      aiPlayerLastPlaybackError =
        error?.message || "invalid player command payload";
      void publishAIPlayerState();
    }
  });
}

if (ap?.audio) {
  for (const eventName of [
    "play",
    "playing",
    "pause",
    "ended",
    "seeked",
    "volumechange",
    "ratechange",
    "loadedmetadata",
  ]) {
    ap.audio.addEventListener(eventName, () => {
      if (eventName === "playing") aiPlayerLastPlaybackError = "";
      setTimeout(publishAIPlayerState, 120);
    });
  }
  ap.audio.addEventListener("error", () => {
    aiPlayerLastPlaybackError = "audio stream failed to load or play";
    void publishAIPlayerState();
  });
}

setInterval(publishAIPlayerState, 2000);
connectAIPlayerEvents();
publishAIPlayerState();

startViewRefresh(syncPlayerTrackControls, 500);
if (!window.MusicDLNative || window.musicDlTaskbarState) {
  setInterval(syncTaskbarPlaybackState, 500);
}
syncPlayerTrackControls();
syncTaskbarPlaybackState();

const PLAYER_SPEEDS = Object.freeze([
  0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 2.75, 3,
]);
const PLAYER_SPEED_MARKS = Object.freeze([0.5, 1, 1.5, 2, 2.5, 3]);
let playerSpeed = (() => {
  const saved = Number(localStorage.getItem("musicdl:playbackRate"));
  return PLAYER_SPEEDS.includes(saved) ? saved : 1;
})();

window.PLAYER_SPEEDS = PLAYER_SPEEDS;
window.PLAYER_SPEED_MARKS = PLAYER_SPEED_MARKS;
window.playerSpeed = playerSpeed;
window.getPlayerPlaybackRate = () => playerSpeed;

function playerSpeedProgress(rate) {
  const index = PLAYER_SPEEDS.indexOf(Number(rate));
  if (index < 0 || PLAYER_SPEEDS.length < 2) return 0;
  return (index / (PLAYER_SPEEDS.length - 1)) * 100;
}

function playerSpeedScaleMarkup(className) {
  const min = PLAYER_SPEEDS[0];
  const max = PLAYER_SPEEDS[PLAYER_SPEEDS.length - 1];
  const range = max - min;
  return (
    `<div class="${className}" aria-hidden="true">` +
    PLAYER_SPEED_MARKS.map((rate) => {
      const position = range > 0 ? ((rate - min) / range) * 100 : 0;
      return `<span style="--speed-position:${position}%">${rate}x</span>`;
    }).join("") +
    "</div>"
  );
}

window.playerSpeedScaleMarkup = playerSpeedScaleMarkup;

function applyPlayerPlaybackRate(rate) {
  const normalized = Number(rate) || 1;
  if (ap?.audio) {
    ap.audio.playbackRate = normalized;
  }
  if (window.VideoGen?.isLocalAudio && window.VideoGen?.localAudio) {
    window.VideoGen.localAudio.playbackRate = normalized;
  }
  const btn = document.querySelector(".player-speed-btn");
  if (btn) btn.textContent = `${normalized}x`;
  const speedIndex = Math.max(0, PLAYER_SPEEDS.indexOf(normalized));
  const speedProgress = playerSpeedProgress(normalized);
  document
    .querySelectorAll(".player-speed-slider, #vg-speed-slider")
    .forEach((slider) => {
      slider.value = String(speedIndex);
      slider.style.setProperty("--speed-progress", `${speedProgress}%`);
      slider.setAttribute("aria-valuetext", `${normalized}x`);
    });
  document
    .querySelectorAll(".player-speed-value, #vg-speed-value")
    .forEach((output) => {
      output.textContent = `${normalized}x`;
    });
  document.querySelectorAll(".player-speed-option").forEach((option) => {
    option.classList.toggle(
      "active",
      Number(option.dataset.rate) === normalized,
    );
  });
  const vgBtn = document.getElementById("vg-speed-button");
  if (vgBtn) vgBtn.textContent = `${normalized}x`;
  document.querySelectorAll("#vg-speed-menu .vg-speed-option").forEach(
    (option) => {
      option.classList.toggle(
        "active",
        Number(option.dataset.rate) === normalized,
      );
    },
  );
  if (ap?.audio) {
    syncMediaSession();
  }
}

function setPlayerPlaybackRate(rate) {
  const normalized = Number(rate);
  if (!PLAYER_SPEEDS.includes(normalized)) return;
  playerSpeed = normalized;
  window.playerSpeed = normalized;
  localStorage.setItem("musicdl:playbackRate", String(normalized));
  if (window.VideoGen) {
    window.VideoGen.playbackRate = normalized;
  }
  applyPlayerPlaybackRate(normalized);
}

window.setPlayerPlaybackRate = setPlayerPlaybackRate;
window.applyPlayerPlaybackRate = applyPlayerPlaybackRate;

(function initPlayerSpeedControl() {
  let attempts = 0;

  function tryInject() {
    attempts++;
    if (attempts > 30) return;

    const apFixed = document.querySelector(".aplayer.aplayer-fixed");
    if (!apFixed) {
      setTimeout(tryInject, 100);
      return;
    }
    if (document.querySelector(".player-speed-wrap")) return;

    const wrap = document.createElement("div");
    wrap.className = "player-speed-wrap";

    const button = document.createElement("button");
    button.type = "button";
    button.className = "player-speed-btn";
    button.textContent = `${playerSpeed}x`;
    button.title = "播放速度";
    button.setAttribute("aria-label", "播放速度");
    button.setAttribute("aria-haspopup", "true");
    button.setAttribute("aria-expanded", "false");

    const menu = document.createElement("div");
    menu.className = "player-speed-menu";
    menu.hidden = true;
    menu.innerHTML =
      '<div class="player-speed-header"><span>播放速度</span>' +
      '<output class="player-speed-value">' +
      playerSpeed +
      'x</output></div>' +
      '<input class="player-speed-slider" type="range" min="0" max="' +
      (PLAYER_SPEEDS.length - 1) +
      '" step="1" value="' +
      Math.max(0, PLAYER_SPEEDS.indexOf(playerSpeed)) +
      '" aria-label="播放速度">' +
      playerSpeedScaleMarkup("player-speed-scale");

    button.addEventListener("click", (event) => {
      event.stopPropagation();
      const nextHidden = !menu.hidden;
      menu.hidden = nextHidden;
      button.setAttribute("aria-expanded", String(!nextHidden));
    });

    menu.addEventListener("click", (event) => {
      event.stopPropagation();
    });
    const slider = menu.querySelector(".player-speed-slider");
    slider?.addEventListener("input", () => {
      const rate = PLAYER_SPEEDS[Number(slider.value)];
      if (rate) setPlayerPlaybackRate(rate);
    });

    document.addEventListener("click", (event) => {
      if (!wrap.contains(event.target)) {
        menu.hidden = true;
        button.setAttribute("aria-expanded", "false");
      }
    });

    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !menu.hidden) {
        menu.hidden = true;
        button.setAttribute("aria-expanded", "false");
      }
    });

    wrap.append(button, menu);
    apFixed.appendChild(wrap);
    applyPlayerPlaybackRate(playerSpeed);
    syncPlayerTrackControls();
  }

  setTimeout(tryInject, 100);
})();

applyPlayerPlaybackRate(playerSpeed);

setupMediaSession();
if (ap?.audio) {
  window.musicDlDesktopLyrics?.attach(ap.audio, syncFloatingLyricsSetting);
  ap.audio.addEventListener("timeupdate", KaraokeLyrics.onTimeUpdate);
  // APlayer notifies listeners before changing its visibility class.
  ap.on("lrcshow", () => queueMicrotask(KaraokeLyrics.refresh));
  ap.on("lrchide", () => queueMicrotask(KaraokeLyrics.refresh));
  ap.audio.addEventListener("seeked", () => KaraokeLyrics.update());
  ap.audio.addEventListener("loadedmetadata", () => {
    syncCurrentMediaDuration();
    KaraokeLyrics.load(getCurrentAPlayerAudio());
    applyPlayerPlaybackRate(playerSpeed);
  });
  ap.audio.addEventListener("durationchange", syncCurrentMediaDuration);
  ap.audio.addEventListener("emptied", () => {
    applyPlayerPlaybackRate(playerSpeed);
  });
  ap.audio.addEventListener("playing", KaraokeLyrics.refresh);
  for (const event of ["waiting", "pause", "ended"]) {
    ap.audio.addEventListener(event, KaraokeLyrics.suspend);
  }
}

// === 播放模式切换按钮 ===
(function initPlayModeToggle() {
  const MODES = [
    { order: "list", loop: "all", cls: "mode-order", label: "顺序播放" },
    { order: "random", loop: "all", cls: "mode-random", label: "随机播放" },
    { order: "list", loop: "one", cls: "mode-one", label: "单曲循环" },
  ];

  let modeIndex = parseInt(localStorage.getItem("musicdl:playmode") || "0", 10);
  if (![0, 1, 2].includes(modeIndex)) modeIndex = 0;

  function applyMode(idx) {
    const m = MODES[idx];
    if (ap && ap.options) {
      ap.options.order = m.order;
      ap.options.loop = m.loop;
    }
  }

  let attempts = 0;
  function tryInject() {
    attempts++;
    // 尝试注入，最多重试 30 次 (约 3 秒)
    if (attempts > 30) return;

    const apFixed = document.querySelector(".aplayer.aplayer-fixed");
    if (!apFixed) {
      setTimeout(tryInject, 100);
      return;
    }

    if (document.querySelector(".playmode-toggle-btn")) return;

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "playmode-toggle-btn";

    function refresh() {
      const m = MODES[modeIndex];
      const icons = {
        "mode-order": "fa-list-ol",
        "mode-random": "fa-shuffle",
        "mode-one": "fa-repeat",
      };
      btn.innerHTML = `<i class="fa-solid ${icons[m.cls]}" aria-hidden="true"></i>`;
      btn.title = m.label;
      btn.setAttribute("aria-label", m.label);
    }

    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      e.preventDefault();
      modeIndex = (modeIndex + 1) % MODES.length;
      localStorage.setItem("musicdl:playmode", modeIndex);
      applyMode(modeIndex);
      refresh();
    });

    apFixed.appendChild(btn);
    refresh();
    if (modeIndex !== 0) applyMode(modeIndex);
    syncPlayerTrackControls();
  }

  // 等 APlayer 渲染出来后再注入
  setTimeout(tryInject, 100);
})();

setTimeout(() => {
  const apPic = document.querySelector(".aplayer-pic");
  if (apPic) {
    apPic.style.cursor = "pointer";
    apPic.title = "点击打开详情/生成视频";

    apPic.addEventListener(
      "click",
      (e) => {
        if (
          e.target.closest(".aplayer-button") ||
          e.target.closest(".aplayer-play")
        ) {
          return;
        }
        e.stopPropagation();
        e.preventDefault();

        const idx = ap.list.index;
        const audio = ap.list.audios[idx];

        if (audio && audio.custom_id && window.VideoGen) {
          window.VideoGen.open({
            id: audio.custom_id,
            source: audio.source || "netease",
            name: audio.name,
            artist: audio.artist,
            album: audio.album || "",
            cover: audio.cover,
            duration: parseInt(audio.duration) || 0,
            extra: audio.extra || "",
          });
        }
      },
      true,
    );
  }
}, 800);

if (ap && typeof ap.on === "function") {
  ap.on("listswitch", (e) => {
    const index = e.index;
    applyPlayerPlaybackRate(playerSpeed);
    const newAudio = ap.list.audios[index];
    const playbackCardID = getPlaybackCardID(newAudio);
    if (playbackCardID) {
      currentPlayingId = playbackCardID;
      window.currentPlayingId = currentPlayingId;
      highlightCard(currentPlayingId);
      syncAllPlayButtons();

      const vgModal = document.getElementById("vg-modal");
      if (vgModal && vgModal.classList.contains("active") && window.VideoGen) {
        if (
          !window.VideoGen.data ||
          window.VideoGen.data.id !== newAudio.custom_id
        ) {
          window.VideoGen.open({
            id: newAudio.custom_id,
            source: newAudio.source || "netease",
            name: newAudio.name,
            artist: newAudio.artist,
            album: newAudio.album || "",
            cover: newAudio.cover,
            duration: parseInt(newAudio.duration) || 0,
            extra: newAudio.extra || "",
          });
        }
      }
    }
    if (
      newAudio &&
      newAudio.source !== "local" &&
      newAudio.source !== "local-file"
    ) {
      if (!restoringPlaybackSession) scheduleAutoCache(newAudio);
    }
    syncMediaSession(newAudio || getCurrentAPlayerAudio());
    scheduleMediaSessionSync(newAudio || getCurrentAPlayerAudio(), 180);
    KaraokeLyrics.load(newAudio || getCurrentAPlayerAudio());
  });

  ap.on("play", () => {
    resumeVideoGenAudioRouting();
    applyPlayerPlaybackRate(playerSpeed);
    syncTaskbarPlaybackState();
    const idx = ap?.list?.index;
    const audio = typeof idx === "number" ? ap.list.audios[idx] : null;
    rememberPlaybackHistory(audio);
    const playbackCardID = getPlaybackCardID(audio);
    if (playbackCardID) {
      currentPlayingId = playbackCardID;
      window.currentPlayingId = currentPlayingId;
      highlightCard(currentPlayingId);
    }
    syncAllPlayButtons();
    syncMediaSession(audio || getCurrentAPlayerAudio());
    scheduleMediaSessionSync(audio || getCurrentAPlayerAudio(), 180);
    KaraokeLyrics.load(audio || getCurrentAPlayerAudio());

    if (audio && audio.source !== "local" && audio.source !== "local-file") {
      scheduleAutoCache(audio);
    }

    if (window.VideoGen && window.VideoGen.updatePlayBtnState) {
      window.VideoGen.updatePlayBtnState(true);
    }
  });

  ap.on("pause", () => {
    syncTaskbarPlaybackState();
    syncAllPlayButtons();
    syncMediaSession();
    if (window.VideoGen && window.VideoGen.updatePlayBtnState) {
      window.VideoGen.updatePlayBtnState(false);
    }
  });

  ap.on("ended", () => {
    syncTaskbarPlaybackState();
    currentPlayingId = null;
    window.currentPlayingId = null;
    highlightCard(null);
    syncAllPlayButtons();
    scheduleMediaSessionSync(getCurrentAPlayerAudio(), 180);
    KaraokeLyrics.hide();
  });
}

function highlightCard(targetId) {
  document
    .querySelectorAll(".song-card")
    .forEach((c) => c.classList.remove("playing-active"));
  const target = findSongCardById(targetId);
  target?.classList.add("playing-active");
  syncCurrentTrackLocator();
}

function setPlayButtonState(card, isPlaying) {
  if (!card) return;
  const btn = card.querySelector(".btn-play");
  if (!btn) return;
  const icon = btn.querySelector("i");
  if (!icon) return;
  if (
    btn.classList.contains("is-stop") === isPlaying &&
    icon.classList.contains(isPlaying ? "fa-stop" : "fa-play")
  ) {
    return;
  }

  icon.classList.remove("fa-play", "fa-stop");
  icon.classList.add(isPlaying ? "fa-stop" : "fa-play");
  btn.title = isPlaying ? "停止" : "播放";
  btn.setAttribute("aria-label", isPlaying ? "停止" : "播放");
  btn.classList.toggle("is-stop", isPlaying);
}

function syncAllPlayButtons() {
  const isActuallyPlaying = ap?.audio && !ap.audio.paused;
  document.querySelectorAll(".song-card").forEach((card) => {
    const id = card.dataset.id;
    const active =
      isActuallyPlaying && currentPlayingId && id === currentPlayingId;
    setPlayButtonState(card, active);
  });
}

function formatDuration(seconds) {
  const s = Number(seconds || 0);
  if (!s || s <= 0) return "-";
  const min = Math.floor(s / 60);
  const sec = Math.floor(s % 60);
  return `${String(min).padStart(2, "0")}:${String(sec).padStart(2, "0")}`;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => {
    switch (char) {
      case "&":
        return "&amp;";
      case "<":
        return "&lt;";
      case ">":
        return "&gt;";
      case '"':
        return "&quot;";
      case "'":
        return "&#39;";
      default:
        return char;
    }
  });
}

function containsEastAsianChar(value) {
  return /[\u3040-\u30ff\u3400-\u9fff\uf900-\ufaff\uac00-\ud7af]/.test(
    String(value || ""),
  );
}

function trimArtistToken(value) {
  return String(value || "")
    .trim()
    .replace(/^[-_·|\\/,，、；;&\s]+|[-_·|\\/,，、；;&\s]+$/g, "")
    .trim();
}

function splitArtistTokens(artist) {
  const rawArtist = String(artist || "").trim();
  if (!rawArtist) return [];

  let normalized = rawArtist.replace(
    /\s+(feat(?:uring)?\.?|ft\.?|with|x)\s+/gi,
    "|",
  );
  normalized = normalized.replace(/[、，；;]/g, "|");

  if (containsEastAsianChar(rawArtist)) {
    normalized = normalized.replace(/[\/&]/g, "|");
  } else {
    normalized = normalized.replace(/\s+(?:\/|&|\+)\s+/g, "|");
  }

  const tokens = [];
  const seen = new Set();
  normalized.split("|").forEach((item) => {
    const token = trimArtistToken(item);
    const key = token.toLowerCase().replace(/\s+/g, " ").trim();
    if (!key || seen.has(key)) return;
    seen.add(key);
    tokens.push(token);
  });

  return tokens.length > 0 ? tokens : [rawArtist];
}

function buildArtistSearchURL(source, artist) {
  const params = new URLSearchParams({
    q: String(artist || ""),
    type: "song",
    exact_artist: String(artist || ""),
    sources: String(source || ""),
  });
  return `${API_ROOT}/search?${params.toString()}`;
}

function buildAlbumDetailURL(source, albumId) {
  const params = new URLSearchParams({
    id: String(albumId || ""),
    source: String(source || ""),
  });
  return `${API_ROOT}/album?${params.toString()}`;
}

function buildAlbumJumpURL(source, album, artist) {
  const params = new URLSearchParams({
    name: String(album || ""),
    artist: String(artist || ""),
    source: String(source || ""),
  });
  return `${API_ROOT}/album_jump?${params.toString()}`;
}

function getSongAlbumId(song) {
  if (song && song.album_id) return String(song.album_id);
  if (song && song.albumId) return String(song.albumId);
  if (
    song &&
    song.extra &&
    typeof song.extra === "object" &&
    song.extra.album_id
  ) {
    return String(song.extra.album_id);
  }
  return "";
}

function renderArtistLineHTML(song) {
  const artists = splitArtistTokens(song.artist || "");
  const parts = ['<i class="fa-regular fa-user artist-icon"></i>'];

  if (isLocalMusicSourceValue(song.source)) {
    parts.push(`<span>${escapeHTML(song.artist || "未知歌手")}</span>`);
    if (song.album) {
      parts.push('<span class="meta-separator">&middot;</span>');
      parts.push(
        `<span class="meta-link-disabled album-link">${escapeHTML(song.album)}</span>`,
      );
    }
    return parts.join("");
  }

  if (artists.length > 0) {
    artists.forEach((artist, index) => {
      if (index > 0) {
        parts.push('<span class="meta-separator">/</span>');
      }
      parts.push(
        `<a href="${buildArtistSearchURL(song.source, artist)}" class="meta-link artist-link">${escapeHTML(artist)}</a>`,
      );
    });
  } else {
    parts.push("<span>-</span>");
  }

  if (song.album) {
    const albumId = getSongAlbumId(song);
    parts.push('<span class="meta-separator">&middot;</span>');
    const href = albumId
      ? buildAlbumDetailURL(song.source, albumId)
      : buildAlbumJumpURL(song.source, song.album, song.artist || "");
    parts.push(
      `<a href="${href}" class="meta-link album-link">${escapeHTML(song.album)}</a>`,
    );
  }

  return parts.join("");
}

function syncLocalSongActionButtons(card, song) {
  if (!card || !song || !isLocalMusicSourceValue(song.source)) return;
  const actions = card.querySelector(".actions");
  if (!actions) return;

  const extra = normalizeSongExtra(song.extra);
  const menu = actions.querySelector(".action-more-menu") || actions;
  const insertBefore = (node) => {
    const deleteBtn = menu.querySelector(".btn-delete-local");
    if (deleteBtn) {
      menu.insertBefore(node, deleteBtn);
    } else {
      menu.appendChild(node);
    }
  };

  let lyric = menu.querySelector(".btn-lyric");
  if (extra.lyric && !(lyric instanceof HTMLAnchorElement)) {
    const nextLyric = document.createElement("a");
    nextLyric.id = `lrc-${song.id}`;
    nextLyric.className = "btn-circle btn-dl btn-lyric";
    nextLyric.title = "下载歌词";
    nextLyric.target = "_blank";
    nextLyric.rel = "noopener";
    nextLyric.href = lyricURLsForSong(song).download;
    nextLyric.innerHTML = '<i class="fa-solid fa-file-lines"></i>';
    const coverBtn = menu.querySelector(".btn-cover");
    if (coverBtn?.parentNode) {
      coverBtn.parentNode.insertBefore(nextLyric, coverBtn);
      lyric?.remove();
    } else if (lyric) {
      lyric.replaceWith(nextLyric);
    } else {
      insertBefore(nextLyric);
    }
    lyric = nextLyric;
  } else if (lyric instanceof HTMLAnchorElement) {
    lyric.href = lyricURLsForSong(song).download;
  }

  let cover = menu.querySelector(".btn-cover");
  if (song.cover && !(cover instanceof HTMLAnchorElement)) {
    const disabledCover = cover;
    const nextCover = document.createElement("a");
    nextCover.className = "btn-circle btn-dl btn-cover";
    nextCover.title = "下载封面";
    nextCover.target = "_blank";
    nextCover.rel = "noopener";
    nextCover.href = buildCoverDownloadURL(song);
    nextCover.innerHTML = '<i class="fa-regular fa-image"></i>';
    if (disabledCover) {
      disabledCover.replaceWith(nextCover);
    } else {
      insertBefore(nextCover);
    }
  } else if (cover instanceof HTMLAnchorElement) {
    cover.href = buildCoverDownloadURL(song);
  }
  ensureSongActionFold(card);
}

function updateCardWithSong(card, song, options = {}) {
  if (!card || !song) return;
  const oldId = card.dataset.id;
  const oldSource = card.dataset.source;
  const shouldInspect = options.inspect !== false;
  delete card.dataset.previewOnly;

  card.dataset.id = song.id;
  card.dataset.source = song.source;
  card.dataset.albumId = getSongAlbumId(song);
  card.dataset.album = song.album || "";
  card.dataset.duration = song.duration || 0;
  card.dataset.sortDuration = String(parsePositiveInt(song.duration, 0));
  card.dataset.name = song.name || card.dataset.name;
  card.dataset.artist = song.artist || card.dataset.artist;
  card.dataset.cover = song.cover || "";
  card.dataset.extra = serializeSongExtra(song.extra);

  const titleEl = card.querySelector(".song-info h3");
  if (titleEl) {
    if (song.link) {
      titleEl.innerHTML = `<a href="${song.link}" target="_blank" class="song-title-link" title="打开原始链接">${song.name || ""}</a>`;
    } else {
      titleEl.textContent = song.name || "";
    }
  }

  const artistLine = card.querySelector(".artist-line");
  if (artistLine) {
    artistLine.innerHTML = renderArtistLineHTML(song);
  }

  const sourceTag = card.querySelector(".tag-src, .tag-local");
  if (sourceTag) {
    const isLocal = isLocalMusicSourceValue(song.source);
    sourceTag.textContent = isLocal ? "本地" : sourceDisplayName(song.source);
    sourceTag.classList.toggle("tag-local", isLocal);
    sourceTag.classList.toggle("tag-src", !isLocal);
  }

  const durationTag = card.querySelector(".tag-duration");
  if (durationTag) {
    durationTag.textContent = formatDuration(song.duration);
  }

  const coverWrap = card.querySelector(".cover-wrapper");
  if (coverWrap) {
    let imgEl = coverWrap.querySelector("img");
    if (!imgEl) {
      imgEl = document.createElement("img");
      coverWrap.innerHTML = "";
      coverWrap.appendChild(imgEl);
    }
    imgEl.src = song.cover || "https://via.placeholder.com/150?text=Music";
    imgEl.alt = song.name || "";

    coverWrap.onclick = (e) => {
      e.stopPropagation();
      if (window.VideoGen) {
        window.VideoGen.open({
          id: card.dataset.id,
          source: card.dataset.source,
          name: card.dataset.name,
          artist: card.dataset.artist,
          album: card.dataset.album || "",
          cover: imgEl.src,
          duration: parseInt(card.dataset.duration) || 0,
          extra: card.dataset.extra || "",
        });
      }
    };
  }

  const dl = card.querySelector(".btn-download");
  if (dl) {
    dl.href = buildDownloadURL(
      song.id,
      song.source,
      song.name,
      song.artist,
      song.album || "",
      song.cover || "",
      card.dataset.extra || "",
    );
    dl.id = `dl-${song.id}`;
    dl.title = "保存到本地目录";
  }

  const browserDl = card.querySelector(".btn-browser-download");
  if (browserDl) {
    browserDl.href = buildBrowserDownloadURL(
      song.id,
      song.source,
      song.name,
      song.artist,
      song.album || "",
      song.cover || "",
      card.dataset.extra || "",
    );
    browserDl.id = `browser-dl-${song.id}`;
    browserDl.title = "浏览器下载";
  }

  const lrc = card.querySelector(".btn-lyric");
  if (lrc) {
    lrc.href = lyricURLsForSong(song).download;
    lrc.id = `lrc-${song.id}`;
  }

  const coverBtn = card.querySelector(".btn-cover");
  if (coverBtn) {
    coverBtn.href = buildCoverDownloadURL(song);
  }
  syncLocalSongActionButtons(card, {
    ...song,
    extra: normalizeSongExtra(song.extra),
  });

  const sizeTag = card.querySelector('[id^="size-"]');
  if (sizeTag) {
    sizeTag.id = `size-${song.id}`;
    sizeTag.className = "tag tag-loading";
    sizeTag.innerHTML = '<i class="fa fa-spinner fa-spin"></i>';
  }
  const bitrateTag = card.querySelector('[id^="bitrate-"]');
  if (bitrateTag) {
    bitrateTag.id = `bitrate-${song.id}`;
    bitrateTag.className = "tag tag-loading";
    bitrateTag.innerHTML = '<i class="fa fa-circle-notch fa-spin"></i>';
  }

  if (currentPlayingId === oldId) {
    currentPlayingId = song.id;
  }

  syncAllPlayButtons();
  if (shouldInspect) {
    queueInspectSong(card);
  }
  if (!options.preservePlayback) syncSongToAPlayer(oldId, song, oldSource);
  if (currentPlayingId === song.id) {
    syncMediaSession();
  }
}

function syncSongToAPlayer(oldId, newSong, oldSource) {
  if (!ap || !ap.list || !ap.list.audios) return;
  const index = ap.list.audios.findIndex(
    (a) =>
      (a.custom_id === oldId && (!oldSource || a.source === oldSource)) ||
      (a.original_id === oldId && (!oldSource || (a.original_source || a.source) === oldSource)),
  );
  if (index !== -1) {
    const audio = ap.list.audios[index];
    audio.name = newSong.name;
    audio.artist = newSong.artist;
    audio.album = newSong.album || "";
    audio.cover = newSong.cover;
    audio.url = buildStreamURL(
      newSong.id,
      newSong.source,
      newSong.name,
      newSong.artist,
      newSong.album || "",
      newSong.cover || "",
      serializeSongExtra(newSong.extra),
    );
    const lyricURLs = lyricURLsForPlayback(newSong);
    audio.lrc = lyricURLs.line;
    audio.raw_lrc = lyricURLs.auto;
    audio.custom_id = newSong.id;
    audio.original_id = newSong.id;
    audio.original_source = newSong.source;
    audio.source = newSong.source;
    audio.duration = newSong.duration || 0;
    audio.extra = serializeSongExtra(newSong.extra);
    schedulePlaybackSessionSave();
    window.musicDlSyncQueue?.();

    if (ap.list.index === index) {
      ap.list.switch(index);
      if (ap.audio.paused) {
        ap.play();
      }
    }
  }
}

function switchSource(btn, options = {}) {
  const card = btn.closest(".song-card");
  if (!card) return Promise.resolve(false);

  const ds = card.dataset;
  const name = ds.name || "";
  const artist = ds.artist || "";
  const source = ds.source || "";
  if (!name || !source) return Promise.resolve(false);

  btn.disabled = true;
  btn.style.opacity = "0.6";

  const duration = ds.duration || "";
  const url = `${API_ROOT}/switch_source?auto=${options.auto ? 1 : 0}&name=${encodeURIComponent(name)}&artist=${encodeURIComponent(artist)}&source=${encodeURIComponent(source)}&duration=${encodeURIComponent(duration)}`;
  return fetch(url)
    .then((r) => (r.ok ? r.json() : Promise.reject()))
    .then(async (song) => {
      if (!options.auto && (song.score < 0.98 || (duration && song.duration && Math.abs(Number(duration) - song.duration) > 3))) {
        if (!(await confirmAppAction({
          title: "请核对换源版本",
          message: "原曲为「" + artist + " - " + name + "」，是否换为「" + song.artist + " - " + song.name + "」？",
          confirmLabel: "确认换源",
        }))) return false;
      }
      updateCardWithSong(card, song);
      clearSongCardSelection(card, { deferToolbar: !!options.deferToolbar });
      return true;
    })
    .catch(() => {
      if (!options.silent) {
        alert("换源失败，请稍后重试");
      }
      return false;
    })
    .finally(() => {
      btn.disabled = false;
      btn.style.opacity = "1";
    });
}

let playbackExpansionController = null;

function cancelPlaybackExpansion() {
  playbackExpansionController?.abort();
  playbackExpansionController = null;
}

if (ap?.on) ap.on("listclear", cancelPlaybackExpansion);

function playbackEntryFromSong(song) {
  const localMatch = localMusicMatchCache[song.id];
  const playback = localMatch?.id ? {...song, id:localMatch.id, source:"local", name:localMatch.name || song.name, artist:localMatch.artist || song.artist} : song;
  const lyrics = lyricURLsForPlayback(playback);
  return {
    name:playback.name, artist:playback.artist, album:playback.album || "",
    url:buildStreamURL(playback.id, playback.source, playback.name, playback.artist, playback.album || "", playback.cover || "", playback.extra || ""),
    cover:song.cover || "", lrc:lyrics.line, raw_lrc:lyrics.auto, theme:webSettings.accentColor,
    custom_id:playback.id, original_id:song.id, original_source:song.source,
    source:playback.source, duration:playback.duration || 0, extra:playback.extra || "",
  };
}

// Keep the selected song playing while extending its queue across result pages.
// A new playlist aborts this request so delayed pages cannot mix into it.
async function expandPlaybackQueue({local, url, totalPages}) {
  cancelPlaybackExpansion();
  if (!local && totalPages <= 1) return;
  const controller = new AbortController();
  playbackExpansionController = controller;
  const key = song => JSON.stringify([song.original_source || song.source, String(song.original_id || song.custom_id)]);
  const seen = new Set(ap.list.audios.map(key));
  const append = songs => {
    if (controller.signal.aborted || playbackExpansionController !== controller) return;
    for (const entry of ap.list.audios) seen.add(key(entry));
    const additions = [];
    for (const song of songs) {
      const entry = playbackEntryFromSong(song);
      const identity = key(entry);
      if (!seen.has(identity)) { seen.add(identity); additions.push(entry); }
    }
    if (additions.length) ap.list.add(additions);
  };
  try {
    showToast("正在补齐播放列表", "其他分页将自动加入，随机播放覆盖加载后的完整列表。", "info", 2500);
    if (local) {
      let offset = 0;
      while (!controller.signal.aborted) {
        const response = await fetch(`${API_ROOT}/local_music?offset=${offset}&limit=500`, {signal:controller.signal, cache:"no-store"});
        const data = await response.json();
        if (!response.ok || data.error) throw new Error(data.error || "读取本地音乐失败");
        if (data.offset !== offset) throw new Error("服务器返回的分页起点不一致，请重启应用后重试");
        const tracks = data.tracks || [];
        append(tracks.map(localMusicSongFromTrack));
        offset += tracks.length;
        if (!data.has_more) break;
        if (!tracks.length) throw new Error("本地音乐分页未返回后续曲目");
      }
    } else {
      const target = new URL(url);
      target.searchParams.set("page_size", "500");
      let pages = 1;
      for (let page = 1; page <= pages; page++) {
        target.searchParams.set("page", String(page));
        const response = await fetch(target.toString(), {signal:controller.signal, headers:{"X-Requested-With":"XMLHttpRequest"}});
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const doc = new DOMParser().parseFromString(await response.text(), "text/html");
        const cards = Array.from(doc.querySelectorAll(".song-card"));
        if (!cards.length) throw new Error("后续分页未返回歌曲");
        append(cards.map(songFromCard).filter(Boolean));
        pages = parsePositiveInt(doc.querySelector(".pagination-bar")?.dataset.totalPages, 1);
      }
    }
    if (!controller.signal.aborted) showToast("播放列表已补齐", `共 ${ap.list.audios.length} 首，随机播放不再局限当前页。`, "success", 3000);
  } catch (error) {
    if (!controller.signal.aborted) showToast("播放列表未加载完整", `${error.message}，已加载歌曲仍可播放；重新点击歌曲可重试。`, "error");
  } finally {
    if (playbackExpansionController === controller) playbackExpansionController = null;
  }
}

function playAllAndJumpTo(btn) {
  const currentCard = btn.closest(".song-card");
  const allCards = Array.from(document.querySelectorAll(".song-card"));
  const clickedIndex = allCards.indexOf(currentCard);

  if (clickedIndex === -1) return;

  const clickedId = currentCard.dataset.id;
  const isActuallyPlaying = ap?.audio && !ap.audio.paused;

  if (currentPlayingId && currentPlayingId === clickedId && isActuallyPlaying) {
    ap.pause();
    try {
      ap.seek(0);
    } catch (e) {}
    currentPlayingId = null;
    highlightCard(null);
    syncAllPlayButtons();
    syncMediaSession();
    return;
  }

  ap.list.clear();
  const playlist = [];

  allCards.forEach((card) => {
    const song = songFromCard(card);
    if (song) playlist.push(playbackEntryFromSong(song));
  });

  ap.list.add(playlist);
  ap.list.switch(playlist.findIndex(song => song.original_id === clickedId && song.original_source === currentCard.dataset.source));
  ap.play();
  void expandPlaybackQueue({local: isLocalMusicPageActive(), url: window.location.href, totalPages: getActivePaginationState()?.totalPages || 1});

  currentPlayingId = clickedId;
  highlightCard(currentPlayingId);
  syncAllPlayButtons();
}

window.playAllAndJumpToId = function (songId) {
  const targetCard = document.querySelector(`.song-card[data-id="${songId}"]`);
  if (targetCard) {
    const btn = targetCard.querySelector(".btn-play");
    if (btn) {
      playAllAndJumpTo(btn);
    }
  }
};

let isBatchMode = false;
let autoSwitchInvalidTimer = 0;
let autoSwitchInvalidInProgress = false;
let autoSwitchInvalidPending = false;
let autoSwitchInvalidLastKey = "";

function clearAutoSwitchInvalidTimer() {
  if (autoSwitchInvalidTimer) {
    window.clearTimeout(autoSwitchInvalidTimer);
    autoSwitchInvalidTimer = 0;
  }
  autoSwitchInvalidPending = false;
}

function resetAutoSwitchInvalidState() {
  clearAutoSwitchInvalidTimer();
  autoSwitchInvalidInProgress = false;
  autoSwitchInvalidLastKey = "";
}

function isAutoSwitchInvalidSourcesEnabled() {
  return webSettings.autoSwitchInvalidSources !== false;
}

function getInvalidSongCards(root = document) {
  const seen = new Set();
  const cards = [];
  root.querySelectorAll(".song-card").forEach((card) => {
    const hasInvalidTag = !!card.querySelector(".tag-fail");
    const hasRetryableInspection =
      card.dataset.autoSwitchRetryable === "1";
    if (
      (!hasInvalidTag && !hasRetryableInspection) ||
      seen.has(card) ||
      card.dataset.previewOnly === "1" ||
      isLocalMusicSourceValue(card.dataset.source)
    )
      return;
    if (card.dataset.autoSwitchInvalidAttempted === "1" && root === document)
      return;
    seen.add(card);
    cards.push(card);
  });
  return cards;
}

function getManualInvalidSongCards(root = document) {
  const seen = new Set();
  const cards = [];
  root.querySelectorAll(".tag-fail").forEach((tag) => {
    const card = tag.closest(".song-card");
    if (!card || seen.has(card) || isLocalMusicSourceValue(card.dataset.source))
      return;
    seen.add(card);
    cards.push(card);
  });
  return cards;
}

function invalidSongCardsKey(cards) {
  return cards
    .map((card) => `${card.dataset.source || ""}:${card.dataset.id || ""}`)
    .sort()
    .join("|");
}

function clearSongCardSelection(card, options = {}) {
  if (!card) return false;
  const cb = card.querySelector(".song-checkbox");
  if (!cb || !cb.checked) return false;
  cb.checked = false;
  card.classList.remove("selected");
  if (!options.deferToolbar) {
    updateBatchToolbar();
  }
  return true;
}

function selectInvalidSongCards(options = {}) {
  const invalidCards = Array.isArray(options.cards)
    ? options.cards
    : getManualInvalidSongCards();
  if (invalidCards.length === 0) {
    if (!options.silent) {
      alert("当前列表中没有检测到无效歌曲");
    }
    return 0;
  }

  let changed = 0;
  const invalidSet = new Set(invalidCards);
  document.querySelectorAll(".song-checkbox").forEach((checkbox) => {
    const card = checkbox.closest(".song-card");
    const shouldCheck = invalidSet.has(card);
    if (!shouldCheck && options.clearExisting !== false) {
      if (checkbox.checked) {
        checkbox.checked = false;
        changed++;
      }
      return;
    }
    if (!shouldCheck) return;
    if (!checkbox.checked) {
      checkbox.checked = true;
      changed++;
    }
  });

  updateBatchToolbar();
  if (!options.silent && changed === 0) {
    alert("无效歌曲已全部选中");
  }
  return invalidCards.length;
}

function scheduleAutoSwitchInvalidSources(
  delay = AUTO_SWITCH_INVALID_DELAY_MS,
) {
  if (!isAutoSwitchInvalidSourcesEnabled()) return;
  if (autoSwitchInvalidInProgress) {
    autoSwitchInvalidPending = true;
    return;
  }
  if (autoSwitchInvalidTimer) return;
  autoSwitchInvalidTimer = window.setTimeout(
    () => {
      autoSwitchInvalidTimer = 0;
      autoSwitchInvalidSources();
    },
    Math.max(0, delay),
  );
}

async function autoSwitchInvalidSources() {
  if (!isAutoSwitchInvalidSourcesEnabled()) return false;
  if (autoSwitchInvalidInProgress) {
    autoSwitchInvalidPending = true;
    return false;
  }
  const invalidCards = getInvalidSongCards();
  if (invalidCards.length === 0) return false;

  const key = invalidSongCardsKey(invalidCards);
  if (key && key === autoSwitchInvalidLastKey) return false;
  autoSwitchInvalidLastKey = key;
  invalidCards.forEach((card) => {
    card.dataset.autoSwitchInvalidAttempted = "1";
  });

  selectInvalidSongCards({ silent: true, cards: invalidCards });
  autoSwitchInvalidInProgress = true;
  showToast(
    "自动换源",
    `检测到 ${invalidCards.length} 首无效歌曲，正在批量换源`,
    "info",
    3500,
  );
  try {
    await batchSwitchSource({
      skipConfirm: true,
      silent: true,
      auto: true,
      cards: invalidCards,
    });
    return true;
  } finally {
    autoSwitchInvalidInProgress = false;
    if (autoSwitchInvalidPending) {
      autoSwitchInvalidPending = false;
      scheduleAutoSwitchInvalidSources();
    }
  }
}

function toggleBatchMode() {
  isBatchMode = !isBatchMode;
  document.body.classList.toggle("batch-mode", isBatchMode);
  const btn = document.getElementById("btn-batch-toggle");
  const toolbar = document.getElementById("batch-toolbar");

  if (!btn || !toolbar) return;

  if (isBatchMode) {
    btn.innerHTML = '<i class="fa-solid fa-xmark"></i> 退出批量';
    btn.classList.add("is-active");
    btn.setAttribute("aria-pressed", "true");
    toolbar.classList.add("active");
  } else {
    btn.innerHTML = '<i class="fa-solid fa-list-check"></i> 批量操作';
    btn.classList.remove("is-active");
    btn.setAttribute("aria-pressed", "false");
    toolbar.classList.remove("active");
    document
      .querySelectorAll(".song-checkbox")
      .forEach((cb) => (cb.checked = false));
    updateBatchToolbar();
  }
}

function updateBatchToolbar() {
  const checkedBoxes = document.querySelectorAll(".song-checkbox:checked");
  const count = checkedBoxes.length;
  const selectAllCb = document.getElementById("select-all-checkbox");
  const batchSwitch = document.getElementById("btn-batch-switch");
  const batchDl = document.getElementById("btn-batch-dl");
  const batchDeleteLocal = document.getElementById("btn-batch-delete-local");
  const batchFavLocal = document.getElementById("btn-batch-fav-local");
  const batchFav = document.getElementById("btn-batch-fav");
  const batchRemoveCollection = document.getElementById(
    "btn-batch-remove-collection",
  );
  const batchCopy = document.getElementById("btn-batch-copy-urls");

  if (document.getElementById("selected-count")) {
    document.getElementById("selected-count").textContent = count;
  }

  const allBoxes = document.querySelectorAll(".song-checkbox");
  if (allBoxes.length > 0 && selectAllCb) {
    selectAllCb.checked = allBoxes.length === count;
  }

  const selectedSongs = getSelectedSongs();
  const nonLocalCount = selectedSongs.filter(
    (song) => !isLocalMusicSourceValue(song.source),
  ).length;
  const localCount = selectedSongs.filter((song) =>
    isLocalMusicSourceValue(song.source),
  ).length;

  if (count > 0) {
    if (batchSwitch) batchSwitch.disabled = nonLocalCount === 0;
    if (batchDl) batchDl.disabled = nonLocalCount === 0;
    if (batchCopy) batchCopy.disabled = nonLocalCount === 0;
    if (batchDeleteLocal) batchDeleteLocal.disabled = localCount === 0;
    if (batchFavLocal) batchFavLocal.disabled = localCount === 0;
    if (batchFav) batchFav.disabled = false;
    if (batchRemoveCollection) batchRemoveCollection.disabled = false;
  } else {
    if (batchSwitch) batchSwitch.disabled = true;
    if (batchDl) batchDl.disabled = true;
    if (batchCopy) batchCopy.disabled = !pageHasNonLocalSongs();
    if (batchDeleteLocal) batchDeleteLocal.disabled = true;
    if (batchFavLocal) batchFavLocal.disabled = true;
    if (batchFav) batchFav.disabled = true;
    if (batchRemoveCollection) batchRemoveCollection.disabled = true;
  }

  document
    .querySelectorAll(".song-card")
    .forEach((card) => card.classList.remove("selected"));
  checkedBoxes.forEach((cb) => {
    cb.closest(".song-card").classList.add("selected");
  });
}

function toggleSelectAll(mainCb) {
  const checkboxes = document.querySelectorAll(".song-checkbox");
  checkboxes.forEach((cb) => (cb.checked = mainCb.checked));
  updateBatchToolbar();
}

function selectInvalidSongs() {
  selectInvalidSongCards();
}

function getSelectedSongs() {
  const checkedBoxes = document.querySelectorAll(".song-checkbox:checked");
  const songs = [];
  checkedBoxes.forEach((cb) => {
    const card = cb.closest(".song-card");
    if (card) {
      const song = songFromCard(card);
      if (!song) return;
      const lyricURLs = lyricURLsForSong(song);

      songs.push({
        id: song.id,
        source: song.source,
        name: song.name,
        artist: song.artist,
        duration: song.duration,
        extra: song.extra,
        url: buildDownloadURL(
          song.id,
          song.source,
          song.name,
          song.artist,
          song.album || "",
          song.cover || "",
          song.extra || "",
        ),
        cover: song.cover,
        lrc: lyricURLs.line,
        raw_lrc: lyricURLs.auto,
        theme: webSettings.accentColor,
      });
    }
  });
  return songs;
}

function pageHasNonLocalSongs() {
  const cards = document.querySelectorAll(".song-card");
  for (const card of cards) {
    const song = songFromCard(card);
    if (song && !isLocalMusicSourceValue(song.source)) return true;
  }
  return false;
}

function toAbsoluteDownloadURL(url) {
  const value = String(url || "");
  if (!value) return value;
  if (/^https?:\/\//i.test(value) || value.startsWith("//")) return value;
  try {
    return new URL(value, window.location.href).href;
  } catch (_) {
    return value;
  }
}

async function copyTextToClipboard(text) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return;
    } catch (_) {
      // Fall through to the legacy path for webviews without clipboard permission.
    }
  }

  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.top = "0";
  textarea.style.left = "0";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);
  textarea.focus();
  textarea.select();
  textarea.setSelectionRange(0, text.length);
  const copied = document.execCommand && document.execCommand("copy");
  document.body.removeChild(textarea);
  if (!copied) {
    throw new Error("当前环境不支持剪贴板");
  }
}

async function batchCopyDownloadUrls() {
  const selectedSongs = getSelectedSongs().filter(
    (song) => !isLocalMusicSourceValue(song.source),
  );

  let songs = selectedSongs;
  if (songs.length === 0) {
    songs = [];
    document.querySelectorAll(".song-card").forEach((card) => {
      const song = songFromCard(card);
      if (song && !isLocalMusicSourceValue(song.source)) {
        songs.push(song);
      }
    });
  }

  if (songs.length === 0) {
    showToast("没有可复制的下载地址", "当前列表没有可下载的歌曲。", "info");
    return;
  }

  const urls = songs.map((song) =>
    toAbsoluteDownloadURL(
      buildBrowserDownloadURL(
        song.id,
        song.source,
        song.name,
        song.artist,
        song.album || "",
        song.cover || "",
        song.extra || "",
      ),
    ),
  );
  const text = urls.join("\n");

  try {
    await copyTextToClipboard(text);
    const scope =
      selectedSongs.length > 0
        ? `已选 ${selectedSongs.length} 首`
        : `当前页 ${songs.length} 首`;
    showToast(
      "下载地址已复制",
      `${scope}歌曲的下载链接已写入剪贴板，可直接粘贴到 aria2。`,
      "success",
      downloadNoticeDuration(),
    );
  } catch (err) {
    showToast(
      "复制失败",
      err && err.message ? err.message : "请手动复制。",
      "warning",
    );
  }
}

// Use an in-page dialog: macOS WebView does not provide window.confirm panels.
function confirmBatchDownload(count) {
  return confirmAppAction({
    title: "确认批量下载",
    message: `将当前页选中的 ${count} 首歌曲加入下载队列？已有任务会继续执行，新歌曲将排队等待。`,
    confirmLabel: "开始下载",
  });
}

function confirmAppAction({title, message, confirmLabel, destructive = false}) {
  return new Promise((resolve) => {
    const previousFocus = document.activeElement;
    const dialog = document.createElement("dialog");
    dialog.className = "modal utility-modal batch-download-confirm";
    dialog.setAttribute("aria-labelledby", "app-confirm-title");
    dialog.setAttribute("aria-describedby", "app-confirm-message");
    dialog.innerHTML = `
      <div class="modal-header"><h3 id="app-confirm-title"></h3></div>
      <form method="dialog" class="modal-body">
        <p id="app-confirm-message"></p>
        <div class="utility-modal-footer utility-modal-actions">
          <button type="submit" class="btn-pill" value="cancel" autofocus>取消</button>
          <button type="submit" class="btn-pill ${destructive ? "btn-pill-danger" : "btn-pill-primary"}" value="confirm"></button>
        </div>
      </form>`;
    dialog.querySelector("h3").textContent = title;
    dialog.querySelector("p").textContent = message;
    dialog.querySelector('button[value="confirm"]').textContent = confirmLabel;
    dialog.addEventListener("close", () => {
      const confirmed = dialog.returnValue === "confirm";
      dialog.remove();
      if (previousFocus && previousFocus.isConnected) previousFocus.focus();
      resolve(confirmed);
    }, { once: true });
    document.body.appendChild(dialog);
    dialog.showModal();
  });
}

let batchDownloadPending = false;

async function batchDownload() {
  if (batchDownloadPending) return;
  batchDownloadPending = true;
  try {
    await runBatchDownload();
  } finally {
    batchDownloadPending = false;
  }
}

async function runBatchDownload() {
  const songs = getSelectedSongs().filter(song => !isLocalMusicSourceValue(song.source));
  if (!songs.length) return;
  if (!(await confirmBatchDownload(songs.length))) return;
  try {
    const result = await enqueueDownloadURLs(songs.map(song => song.url), songs.map(song => song.duration));
    showToast("已加入下载队列", `新增 ${result.added} 首，队列中已存在 ${result.existing} 首。可继续翻页追加，进度请查看右侧“下载管理”。`, "success", downloadNoticeDuration());
    await openDownloadRecordsModal();
  } catch (error) {
    showToast("加入队列失败", error.message, "error", downloadNoticeDuration());
  }
}

async function deleteLocalMusic(trackId) {
  const id = String(trackId || "").trim();
  if (!id) {
    throw new Error("缺少本地音乐 ID");
  }

  const response = await fetch(
    `${API_ROOT}/local_music?id=${encodeURIComponent(id)}`,
    {
      method: "DELETE",
    },
  );
  const payload = await response.json().catch(() => null);
  if (!response.ok || !payload || payload.error) {
    throw new Error((payload && payload.error) || "删除失败");
  }
  return payload;
}

function confirmLocalMusicDeletion(songs) {
  const items = Array.isArray(songs) ? songs : [];
  if (items.length === 0) return false;

  const names = items.slice(0, 5).map(formatBatchSongLabel).join("\n");
  const more = items.length > 5 ? `\n...等 ${items.length} 首` : "";
  const scope =
    items.length === 1
      ? `《${formatBatchSongLabel(items[0])}》`
      : `${items.length} 首本地音乐`;
  if (
    !confirm(
      `准备删除 ${scope}。\n删除后文件会从本地下载目录移除，且不可恢复。\n\n${names}${more}`,
    )
  ) {
    return false;
  }
  return confirm(`再次确认：确定永久删除 ${scope} 吗？`);
}

function stopDeletedLocalMusicPlayback(deletedIds) {
  if (!currentPlayingId || !deletedIds || !deletedIds.has(currentPlayingId))
    return;
  try {
    ap?.pause();
    ap?.list?.clear();
  } catch (_) {}
  currentPlayingId = null;
  highlightCard(null);
  syncAllPlayButtons();
  syncMediaSession();
}

async function deleteLocalMusicFromButton(btn) {
  const card = btn?.closest(".song-card");
  const song = songFromCard(card);
  if (!song || !isLocalMusicSourceValue(song.source)) return;
  if (!confirmLocalMusicDeletion([song])) return;

  const originalHTML = btn.innerHTML;
  btn.disabled = true;
  btn.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i>';

  try {
    await deleteLocalMusic(song.id);
    stopDeletedLocalMusicPlayback(new Set([song.id]));
    await refreshLocalMusicPageAfterMutation();
  } catch (error) {
    alert(error.message || "删除失败");
  } finally {
    if (btn.isConnected) {
      btn.innerHTML = originalHTML;
      btn.disabled = false;
    }
  }
}

async function batchDeleteLocalMusic() {
  const songs = getSelectedSongs().filter((song) =>
    isLocalMusicSourceValue(song.source),
  );
  if (songs.length === 0) return;

  if (!confirmLocalMusicDeletion(songs)) {
    return;
  }

  const batchDelete = document.getElementById("btn-batch-delete-local");
  const originalHTML = batchDelete ? batchDelete.innerHTML : "";
  if (batchDelete) {
    batchDelete.disabled = true;
    batchDelete.innerHTML =
      '<i class="fa-solid fa-spinner fa-spin"></i> 删除中';
  }

  let success = 0;
  const failures = [];
  const deletedIds = new Set();

  try {
    for (const song of songs) {
      try {
        await deleteLocalMusic(song.id);
        success++;
        deletedIds.add(song.id);
      } catch (error) {
        failures.push({
          song,
          reason: error && error.message ? error.message : "删除失败",
        });
      }
    }

    stopDeletedLocalMusicPlayback(deletedIds);

    let message = `批量删除完成，成功 ${success}/${songs.length}`;
    message += buildBatchFailureMessage(failures, "失败");
    alert(message);
    await refreshLocalMusicPageAfterMutation();
  } finally {
    if (batchDelete) {
      batchDelete.innerHTML = originalHTML;
    }
    updateBatchToolbar();
  }
}

async function batchSwitchSource(options = {}) {
  const optionCards = Array.isArray(options.cards)
    ? options.cards.filter((card) => card && card.isConnected)
    : null;
  const checkedBoxes = optionCards
    ? optionCards
        .map((card) => card.querySelector(".song-checkbox"))
        .filter(Boolean)
    : Array.from(document.querySelectorAll(".song-checkbox:checked"));
  if (checkedBoxes.length === 0) return false;

  const candidateCards =
    optionCards || checkedBoxes.map((cb) => cb.closest(".song-card"));
  const cards = candidateCards.filter(
    (card) => card && !isLocalMusicSourceValue(card.dataset.source),
  );
  const skippedLocalCount = candidateCards.length - cards.length;
  if (cards.length === 0) {
    if (!options.silent) {
      alert("选中的歌曲都是本地歌曲，无需批量换源。");
    }
    return false;
  }

  const skipText =
    skippedLocalCount > 0 ? `\n已跳过 ${skippedLocalCount} 首本地歌曲。` : "";
  if (
    !options.skipConfirm &&
    !confirm(
      `准备对 ${cards.length} 首歌曲进行自动换源。\n这可能需要一些时间，请耐心等待。${skipText}`,
    )
  ) {
    return false;
  }

  const batchSwitch = document.getElementById("btn-batch-switch");
  const originalHTML = batchSwitch ? batchSwitch.innerHTML : "";
  if (batchSwitch) {
    batchSwitch.disabled = true;
    batchSwitch.innerHTML =
      '<i class="fa-solid fa-spinner fa-spin"></i> 换源中';
  }

  const concurrency = Math.min(3, cards.length);
  let nextIndex = 0;
  const runWorker = async () => {
    while (nextIndex < cards.length) {
      const card = cards[nextIndex++];
      const switchBtn = card.querySelector(".btn-switch");
      if (switchBtn) {
        await switchSource(switchBtn, {
          silent: !!options.silent,
          auto: !!options.auto,
          deferToolbar: true,
        });
      }
    }
  };
  try {
    await Promise.all(Array.from({ length: concurrency }, runWorker));
    return true;
  } finally {
    if (batchSwitch) {
      batchSwitch.innerHTML = originalHTML;
    }
    updateBatchToolbar();
  }
}

async function batchRemoveFromCollection(colId) {
  const id = String(colId || "").trim();
  const songs = getSelectedSongs();
  if (!id || songs.length === 0) return;

  if (!confirm(`确定从当前自建歌单中取消收藏 ${songs.length} 首歌曲吗？`)) {
    return;
  }

  const btn = document.getElementById("btn-batch-remove-collection");
  const originalHTML = btn ? btn.innerHTML : "";
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i> 移出中';
  }

  try {
    const response = await fetch(
      `${API_ROOT}/collections/${encodeURIComponent(id)}/songs`,
      {
        method: "DELETE",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          songs: songs.map((song) => ({ id: song.id, source: song.source })),
        }),
      },
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "批量取消收藏失败");
    }
    alert(`已从当前歌单取消收藏 ${songs.length} 首歌曲。`);
    await refreshCurrentPageContent({ scroll: false });
  } catch (error) {
    alert(error.message || "批量取消收藏失败");
  } finally {
    if (btn && btn.isConnected) {
      btn.innerHTML = originalHTML;
    }
    updateBatchToolbar();
  }
}

// ==========================================
// 自制歌单（本地收藏夹）前端交互
// ==========================================

let pendingFavSong = null;
let activeLocalMusicCollectionId = "";
let localMusicModalState = {
  offset: 0,
  limit: 80,
  total: 0,
  hasMore: false,
  loading: false,
};

function localMusicElements() {
  return {
    modal: document.getElementById("localMusicModal"),
    list: document.getElementById("localMusicList"),
    hint: document.getElementById("localMusicHint"),
    dir: document.getElementById("localMusicDir"),
  };
}

function setLocalMusicHint(message, isError = false) {
  const { hint } = localMusicElements();
  if (!hint) return;
  hint.textContent = message || "";
  hint.classList.toggle("error", !!isError);
  hint.style.display = message ? "block" : "none";
}

async function openLocalMusicModal(collectionId = "") {
  activeLocalMusicCollectionId = String(collectionId || "").trim();
  const { modal, list, dir } = localMusicElements();
  if (!modal) return;

  closeDownloadRecordsModal();
  if (list) list.innerHTML = "";
  if (dir) dir.textContent = `下载目录：${webSettings.downloadDir || "-"}`;
  setLocalMusicHint("正在加载本地音乐...");
  modal.style.display = "flex";
  refreshLocalMusicList();
}

function closeLocalMusicModal() {
  const { modal } = localMusicElements();
  if (modal) modal.style.display = "none";
}

async function refreshLocalMusicList(options = {}) {
  const { list, dir } = localMusicElements();
  if (!list) return;
  if (localMusicModalState.loading) return;

  const append = !!options.append;
  if (!append) {
    localMusicModalState.offset = 0;
    localMusicModalState.total = 0;
    localMusicModalState.hasMore = false;
  }

  const params = new URLSearchParams({
    offset: String(localMusicModalState.offset),
    limit: String(localMusicModalState.limit),
  });
  if (activeLocalMusicCollectionId) {
    params.set("collection_id", activeLocalMusicCollectionId);
  }
  try {
    localMusicModalState.loading = true;
    const response = await fetch(
      `${API_ROOT}/local_music?${params.toString()}`,
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "加载失败");
    }
    if (dir) {
      dir.textContent = `下载目录：${payload.download_dir || webSettings.downloadDir || "-"}`;
    }
    renderLocalMusicList(payload, append);
  } catch (error) {
    if (!append) {
      list.innerHTML = "";
    }
    setLocalMusicHint(error.message || "加载本地音乐失败", true);
  } finally {
    localMusicModalState.loading = false;
  }
}

function localMusicMissingText(track) {
  const labels = { title: "标题", artist: "歌手", album: "专辑" };
  const missing = Array.isArray(track?.missing) ? track.missing : [];
  if (missing.length === 0) return "";
  return `缺少${missing.map((key) => labels[key] || key).join("、")}`;
}

function renderLocalMusicList(payload, append = false) {
  const { list } = localMusicElements();
  if (!list) return;

  const tracks = Array.isArray(payload.tracks) ? payload.tracks : [];
  localMusicModalState.total = parsePositiveInt(payload.total, 0);
  localMusicModalState.offset =
    parsePositiveInt(payload.offset, 0) + tracks.length;
  localMusicModalState.hasMore = !!payload.has_more;

  if (!append) {
    list.innerHTML = "";
  } else {
    list.querySelector(".local-music-load-more")?.remove();
  }

  if (!payload.exists) {
    setLocalMusicHint("下载目录还不存在。上传音乐后会自动创建该目录。");
    return;
  }
  if (tracks.length === 0) {
    setLocalMusicHint(
      "下载目录里还没有支持的音频文件，可上传 mp3、flac、m4a、ogg、wav、wma、aac。",
    );
    return;
  }

  setLocalMusicHint("");
  tracks.forEach((track) => {
    const item = document.createElement("div");
    item.className = "local-music-item";

    const title = track.name || track.filename || "未命名音乐";
    const artist = track.artist || "未知歌手";
    const album = track.album || "未知专辑";
    const sizeText = track.size_text || "-";
    const missingText = localMusicMissingText(track);

    const canAddToCollection = !!activeLocalMusicCollectionId;
    item.innerHTML = `
            <div class="local-music-cover"><i class="fa-solid fa-music"></i></div>
            <div class="local-music-main">
                <div class="local-music-title" title="${escapeHTML(title)}">${escapeHTML(title)}</div>
                <div class="local-music-meta">
                    <span>${escapeHTML(artist)}</span>
                    <span>·</span>
                    <span>${escapeHTML(album)}</span>
                    <span>·</span>
                    <span>${escapeHTML(sizeText)}</span>
                    ${missingText ? `<span class="local-music-missing">${escapeHTML(missingText)}</span>` : ""}
                </div>
                <div class="local-music-file" title="${escapeHTML(track.rel_path || track.filename || "")}">
                    ${escapeHTML(track.rel_path || track.filename || "")}
                </div>
            </div>
            ${canAddToCollection ? `<button type="button" class="btn-pill btn-pill-primary local-music-add ${track.already_added ? "is-added" : ""}" ${track.already_added ? "disabled" : ""}>
                <i class="fa-solid ${track.already_added ? "fa-check" : "fa-plus"}"></i> ${track.already_added ? "已添加" : "添加"}
            </button>` : ""}
        `;

    const btn = item.querySelector(".local-music-add");
    if (canAddToCollection && btn && !track.already_added) {
      btn.onclick = () => addLocalMusicToCollection(track.id, btn);
    }
    list.appendChild(item);
  });

  if (localMusicModalState.hasMore) {
    const more = document.createElement("button");
    more.type = "button";
    more.className = "btn-pill btn-pill-dl local-music-load-more";
    more.innerHTML = '<i class="fa-solid fa-chevron-down"></i> 加载更多';
    more.onclick = () => refreshLocalMusicList({ append: true });
    list.appendChild(more);
    setLocalMusicHint(
      `已显示 ${localMusicModalState.offset} / ${localMusicModalState.total} 首`,
    );
  } else {
    setLocalMusicHint("");
  }
}

function setLocalMusicUploadHint(message, isError = false) {
  if (isLocalMusicPageActive()) {
    setLocalMusicPageHint(message, isError);
    return;
  }
  setLocalMusicHint(message, isError);
}

async function uploadLocalMusicFile(input) {
  if (!input || !input.files || input.files.length === 0) return;

  const acceptedExtensions = new Set(["mp3", "flac", "m4a", "ogg", "wav", "wma", "aac"]);
  const files = Array.from(input.files).filter((file) => {
    const extension = file.name.split(".").pop().toLowerCase();
    return acceptedExtensions.has(extension);
  });
  const ignoredCount = input.files.length - files.length;
  if (files.length === 0) {
    input.value = "";
    setLocalMusicUploadHint("所选内容中没有可导入的音频文件。", true);
    return;
  }

  const failures = [];
  let imported = 0;
  try {
    for (const [index, file] of files.entries()) {
      setLocalMusicUploadHint(`正在导入 ${index + 1} / ${files.length}：${file.webkitRelativePath || file.name}`);
      const formData = new FormData();
      formData.append("file", file);

      try {
        const response = await fetch(`${API_ROOT}/local_music/upload`, {
          method: "POST",
          body: formData,
        });
        const payload = await response.json().catch(() => null);
        if (!response.ok || !payload || payload.error) {
          throw new Error((payload && payload.error) || "导入失败");
        }
        imported++;
      } catch (error) {
        failures.push(`${file.name}：${error.message || "导入失败"}`);
      }
    }

    if (isLocalMusicPageActive()) {
      await refreshLocalMusicPageAfterMutation();
    }
    const ignoredText = ignoredCount > 0 ? `，忽略 ${ignoredCount} 个非音频文件` : "";
    if (failures.length > 0) {
      setLocalMusicUploadHint(`已导入 ${imported} 首${ignoredText}，${failures.length} 首失败：${failures[0]}`, true);
    } else {
      setLocalMusicUploadHint(`已导入 ${imported} 首${ignoredText}。`);
    }
  } finally {
    input.value = "";
  }
}

async function addLocalMusicToCollection(trackId, btn) {
  if (!activeLocalMusicCollectionId || !trackId) return;

  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<i class="fa-solid fa-spinner fa-spin"></i> 添加中';
  }

  try {
    const response = await fetch(
      `${API_ROOT}/collections/${activeLocalMusicCollectionId}/local_music`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: trackId }),
      },
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "添加失败");
    }

    if (btn) {
      btn.classList.add("is-added");
      btn.innerHTML = '<i class="fa-solid fa-check"></i> 已添加';
    }
    await refreshCurrentPageContent({ scroll: false });
    await refreshLocalMusicList();
  } catch (error) {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = '<i class="fa-solid fa-plus"></i> 添加';
    }
    alert(error.message || "添加失败");
  }
}

function playAllSongs() {
  const firstPlayBtn = document.querySelector(".song-card .btn-play");
  if (firstPlayBtn) {
    playAllAndJumpTo(firstPlayBtn);
  } else {
    alert("列表为空，无法播放");
  }
}

let pendingBatchFavIds = [];
let pendingBatchFavSongs = [];

function batchAddToCollection() {
  const songs = getSelectedSongs();
  if (songs.length === 0) {
    alert("请先选择歌曲");
    return;
  }
  pendingBatchFavSongs = songs
    .map((song) => ({
      id: song.id,
      source: song.source,
      name: song.name,
      artist: song.artist,
      cover: song.cover,
      duration: song.duration,
      extra: song.extra,
    }))
    .filter((song) => song.id && song.source);
  pendingBatchFavIds = [];
  pendingFavSong = null;
  document.getElementById("addToCollectionModal").style.display = "flex";
  refreshAddToCollectionList();
}

async function submitBatchAddToCollection(colId) {
  const songs = pendingBatchFavSongs.slice();
  pendingBatchFavSongs = [];
  if (!colId || songs.length === 0) return;

  try {
    const response = await fetch(
      `${API_ROOT}/collections/${colId}/songs/batch`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ songs }),
      },
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "批量收藏失败");
    }
    document.getElementById("addToCollectionModal").style.display = "none";
    let message = `批量收藏完成：新增 ${payload.added || 0}`;
    if (payload.duplicate) message += `，已存在 ${payload.duplicate}`;
    if (payload.failed) message += `，失败 ${payload.failed}`;
    alert(message);
  } catch (error) {
    alert(error.message || "批量收藏失败");
  }
}

function batchAddLocalMusicToCollection() {
  const songs = getSelectedSongs().filter((song) =>
    isLocalMusicSourceValue(song.source),
  );
  if (songs.length === 0) {
    alert("请先选择本地音乐");
    return;
  }
  pendingBatchFavIds = songs.map((song) => song.id).filter(Boolean);
  pendingBatchFavSongs = [];
  pendingFavSong = null;
  document.getElementById("addToCollectionModal").style.display = "flex";
  refreshAddToCollectionList();
}

async function submitBatchAddLocalMusicToCollection(colId) {
  const ids = pendingBatchFavIds.slice();
  pendingBatchFavIds = [];
  if (!colId || ids.length === 0) return;

  try {
    const response = await fetch(
      `${API_ROOT}/collections/${colId}/local_music/batch`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ids }),
      },
    );
    const payload = await response.json().catch(() => null);
    if (!response.ok || !payload || payload.error) {
      throw new Error((payload && payload.error) || "批量收藏失败");
    }
    document.getElementById("addToCollectionModal").style.display = "none";
    let message = `批量收藏完成：新增 ${payload.added || 0}`;
    if (payload.duplicate) message += `，已存在 ${payload.duplicate}`;
    if (payload.failed) message += `，失败 ${payload.failed}`;
    alert(message);
    await refreshCurrentPageContent({ scroll: false });
  } catch (error) {
    alert(error.message || "批量收藏失败");
  }
}

function openCollectionManager() {
  navigateTo(API_ROOT + "/my_collections");
}

function openLocalMusicPage() {
  closeDownloadRecordsModal();
  navigateTo(API_ROOT + "/local_music_page");
}

function showEditCollectionModal(id = "", name = "", desc = "", cover = "") {
  document.getElementById("editColTitle").textContent = id
    ? "编辑歌单"
    : "新建歌单";
  document.getElementById("editColId").value = id;
  document.getElementById("editColName").value = name;
  document.getElementById("editColDesc").value = desc;

  if (cover && cover.includes("picsum.photos")) {
    document.getElementById("editColCover").value = "";
  } else {
    document.getElementById("editColCover").value = cover;
  }

  document.getElementById("editCollectionModal").style.display = "flex";
}

function showEditCollectionModalFromButton(btn) {
  if (!btn) return;
  showEditCollectionModal(
    btn.dataset.id || "",
    btn.dataset.name || "",
    btn.dataset.description || "",
    btn.dataset.cover || "",
  );
}

function saveCollection() {
  const id = document.getElementById("editColId").value;
  const name = document.getElementById("editColName").value.trim();
  const desc = document.getElementById("editColDesc").value.trim();
  const cover = document.getElementById("editColCover").value.trim();

  if (!name) return alert("名称不能为空");

  const payload = { name, description: desc, cover };
  const isAddingSongModalOpen =
    document.getElementById("addToCollectionModal").style.display === "flex";

  const url = id ? `${API_ROOT}/collections/${id}` : `${API_ROOT}/collections`;
  const method = id ? "PUT" : "POST";

  fetch(url, {
    method: method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  })
    .then((r) => r.json())
    .then((res) => {
      if (res.error) return alert(res.error);

      document.getElementById("editCollectionModal").style.display = "none";

      if (isAddingSongModalOpen) {
        refreshAddToCollectionList();
      } else {
        refreshCurrentPageContent();
      }
    });
}

function setImportCollectionButtonState(btn, imported) {
  if (!btn) return;

  btn.disabled = !!imported;
  if (imported) {
    btn.innerHTML = '<i class="fa-solid fa-check"></i> 已导入';
    btn.style.opacity = "0.85";
  } else {
    btn.innerHTML = '<i class="fa-solid fa-download"></i> 导入本地';
    btn.style.opacity = "";
  }
}

async function downloadWholeCollection(button) {
  if (!button || button.disabled) return;
  const originalHTML = button.innerHTML;
  button.disabled = true;
  button.textContent = "正在获取完整曲目…";
  try {
    window.musicDlCheckDownloadAccess?.(webSettings);
    const response = await fetch(`${API_ROOT}/api/downloads/queue/container`, {
      method: "POST",
      headers: {"Content-Type":"application/json", "X-Requested-With":"XMLHttpRequest"},
      body: JSON.stringify({request_id:createDownloadRequestID(),playlist_name:button.dataset.playlistName || "歌单",kind:button.dataset.containerKind,id:button.dataset.containerId,source:button.dataset.containerSource || "",link:button.dataset.containerLink || "",creator:button.dataset.creator || "",embed:!!webSettings.embedDownload}),
    });
    const data = await response.json().catch(() => null);
    if (handleLocalDownloadAuthResponse(response, data)) {
      throw new Error((data && data.error) || "请先登录后再下载到本地目录");
    }
    if (!response.ok || !data || data.error) throw new Error((data && data.error) || "加入队列失败");
    const skippedInvalid = Number(data.skipped_invalid) || 0;
    const skippedSongs = Array.isArray(data.skipped_songs) ? data.skipped_songs.filter(Boolean) : [];
    let skippedInvalidText = "";
    if (skippedInvalid > 0) {
      skippedInvalidText = `，跳过缺少歌曲 ID 或音源 ${skippedInvalid} 首`;
      if (skippedSongs.length > 0) {
        skippedInvalidText += `（${skippedSongs.join("、")}${skippedInvalid > skippedSongs.length ? "等" : ""}）`;
      }
    }
    const title = skippedInvalid > 0 ? "已加入下载队列（部分跳过）" : data.playlist ? "已排队，完成后生成 M3U8" : "完整曲目已加入队列";
    const type = skippedInvalid > 0 ? "warning" : "success";
    showToast(title, `共获取 ${data.total} 首，新增 ${data.added} 首，队列中已存在 ${data.existing} 首，跳过本地音乐 ${data.skipped_local} 首${skippedInvalidText}。`, type, downloadNoticeDuration());
    await openDownloadRecordsModal();
  } catch (error) {
    showToast("整单下载失败", error.message || "请稍后重试", "error", downloadNoticeDuration());
  } finally {
    button.disabled = false;
    button.innerHTML = originalHTML;
  }
}

function importCollectionFromButton(btn) {
  if (!btn) return;

  const payload = {
    name: btn.dataset.name || "",
    description: btn.dataset.description || "",
    cover: btn.dataset.cover || "",
    creator: btn.dataset.creator || "",
    track_count: parsePositiveInt(btn.dataset.trackCount, 0),
    source: btn.dataset.source || "",
    external_id: btn.dataset.externalId || "",
    link: btn.dataset.link || "",
    content_type: btn.dataset.contentType || "playlist",
  };

  if (!payload.source || !payload.external_id) {
    alert("缺少导入参数");
    return;
  }

  btn.disabled = true;
  btn.style.opacity = "0.6";

  fetch(`${API_ROOT}/collections/import`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  })
    .then((r) => r.json())
    .then((res) => {
      if (res.error) {
        btn.disabled = false;
        btn.style.opacity = "";
        alert(res.error);
        return;
      }

      setImportCollectionButtonState(btn, true);
      alert(
        res.duplicate
          ? "该歌单/专辑已在本地歌单中"
          : "导入成功，已加入本地歌单列表",
      );
    })
    .catch(() => {
      btn.disabled = false;
      btn.style.opacity = "";
      alert("导入失败，请稍后重试");
    });
}

let collectionDeletePending = false;

async function deleteCollection(id, fromModal = false) {
  if (collectionDeletePending) return;
  collectionDeletePending = true;
  try {
    if (!(await confirmAppAction({title:"删除本地歌单",message:"确定删除此歌单及其中的收藏记录？已下载的音频文件和已加入的下载队列会保留。",confirmLabel:"删除歌单"}))) return;
    const response = await fetch(`${API_ROOT}/collections/${encodeURIComponent(id)}`, {method:"DELETE",headers:{"X-Requested-With":"XMLHttpRequest"}});
    const data = await response.json();
    if (!response.ok || data.error) throw new Error(data.error || "删除失败");
    const current = new URL(window.location.href);
    if (current.pathname.endsWith("/collection") && current.searchParams.get("id") === String(id)) {
      await navigateTo(`${API_ROOT}/my_collections`, {scroll:false});
    } else {
      await refreshCurrentPageContent({scroll:false});
    }
    if (fromModal) refreshAddToCollectionList();
    showToast("歌单已删除", "已更新本地歌单列表。", "success", downloadNoticeDuration());
  } catch (error) {
    showToast("删除歌单失败", error.message || "请稍后重试", "error", downloadNoticeDuration());
  } finally {
    collectionDeletePending = false;
  }
}

function deleteCollectionFromModal(id) {
  return deleteCollection(id, true);
}

function refreshAddToCollectionList() {
  const container = document.getElementById("addColList");
  container.innerHTML =
    '<div style="text-align: center; color: #a0aec0; padding: 20px;">加载中...</div>';

  fetch(API_ROOT + "/collections")
    .then((r) => r.json())
    .then((data) => {
      if (!data || data.length === 0) {
        container.innerHTML =
          '<div style="text-align: center; color: #a0aec0; padding: 20px;">暂无歌单，请点击上方“新建”创建</div>';
        return;
      }
      container.innerHTML = "";
      data.forEach((col) => {
        const item = document.createElement("div");
        item.className = "collection-item";
        item.style.cursor = "default";

        let cvr = col.cover;
        if (!cvr) cvr = `https://picsum.photos/seed/col_${col.id}/400/400`;

        item.innerHTML = `
                    <div class="col-clickable-area" style="display:flex; align-items:center; flex:1; overflow:hidden; cursor:pointer;" title="收藏到此歌单">
                        <img src="${cvr}" style="width:40px;height:40px;border-radius:6px;object-fit:cover;margin-right:12px;">
                        <div class="collection-name" style="margin:0; font-size:14px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis;">${col.name}</div>
                    </div>
                    <div style="display:flex; gap:6px; margin-left: 10px;">
                        <button class="col-action-btn btn-edit" title="编辑歌单"><i class="fa-solid fa-pen"></i></button>
                        <button class="col-action-btn del btn-del" title="删除歌单"><i class="fa-solid fa-trash"></i></button>
                    </div>
                `;

        item.querySelector(".col-clickable-area").onclick = () => {
          if (pendingBatchFavIds && pendingBatchFavIds.length > 0) {
            submitBatchAddLocalMusicToCollection(col.id);
          } else if (pendingBatchFavSongs && pendingBatchFavSongs.length > 0) {
            submitBatchAddToCollection(col.id);
          } else {
            addSongToCollection(col.id);
          }
        };
        item.querySelector(".btn-edit").onclick = (e) => {
          e.stopPropagation();
          showEditCollectionModal(
            col.id,
            col.name,
            col.description || "",
            col.cover || "",
          );
        };
        item.querySelector(".btn-del").onclick = (e) => {
          e.stopPropagation();
          deleteCollectionFromModal(col.id);
        };

        container.appendChild(item);
      });
    })
    .catch(() => {
      container.innerHTML =
        '<div style="text-align: center; color: #e53e3e; padding: 20px;">加载失败</div>';
    });
}

function openAddToCollectionModal(btn) {
  const card = btn.closest(".song-card");
  if (!card) return;
  const song = songFromCard(card);
  if (song) openAddToCollectionForSong(song);
}

function openAddToCollectionForSong(song) {
  if (!song?.id || !song?.source) return;
  const extra = normalizeSongExtra(song.extra);
  extra.saved_from = "web_ui";

  pendingFavSong = {
    id: String(song.id),
    source: String(song.source),
    name: song.name || "",
    artist: song.artist || "",
    album: song.album || "",
    duration: parsePositiveInt(song.duration, 0),
    cover: song.cover || "",
    extra: extra,
  };
  pendingBatchFavIds = [];
  pendingBatchFavSongs = [];

  document.getElementById("addToCollectionModal").style.display = "flex";
  refreshAddToCollectionList();
}

function addSongToCollection(colId) {
  if (!pendingFavSong) return;

  fetch(`${API_ROOT}/collections/${colId}/songs`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(pendingFavSong),
  })
    .then((r) => r.json())
    .then((res) => {
      if (res.error) {
        alert(res.error);
      } else {
        alert("成功收藏至您的歌单！");
        document.getElementById("addToCollectionModal").style.display = "none";
      }
    });
}

function removeSongFromCollection(btn, colId, originalSongId, originalSource) {
  if (!confirm("确定将此歌曲移出当前歌单吗？")) return;
  fetch(
    `${API_ROOT}/collections/${colId}/songs?id=${encodeURIComponent(originalSongId)}&source=${encodeURIComponent(originalSource)}`,
    { method: "DELETE" },
  )
    .then((r) => r.json())
    .then((res) => {
      if (res.error) return alert(res.error);
      const card = btn.closest(".song-card");
      if (card) {
        card.style.transition = "all 0.3s";
        card.style.opacity = "0";
        card.style.transform = "translateX(30px)";
        setTimeout(() => {
          refreshCurrentPageContent();
        }, 300);
      } else {
        refreshCurrentPageContent();
      }
    });
}

// Playback sessions store song metadata, never expiring stream URLs or lyrics.
// IndexedDB accommodates large libraries without localStorage's small quota.
const PLAYBACK_SESSION_DB = "musicdl-playback";
const PLAYBACK_POSITION_KEY = "musicdl:playback-position";
let playbackSessionDBPromise = null;
let restoringPlaybackSession = false;
let playbackSessionRevision = 0;
let playbackSessionSavePending = false;
let playbackSessionStorageWarning = false;

function playbackSessionDB() {
  if (!playbackSessionDBPromise) {
    playbackSessionDBPromise = new Promise((resolve, reject) => {
      const request = indexedDB.open(PLAYBACK_SESSION_DB, 1);
      request.onupgradeneeded = () => request.result.createObjectStore("session");
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
      request.onblocked = () => reject(new Error("播放清单存储被其他窗口占用"));
    });
  }
  return playbackSessionDBPromise;
}

async function readPlaybackSession() {
  const db = await playbackSessionDB();
  return new Promise((resolve, reject) => {
    const transaction = db.transaction("session", "readonly");
    const request = transaction.objectStore("session").get("current");
    transaction.oncomplete = () => resolve(request.result);
    transaction.onerror = transaction.onabort = () => reject(transaction.error || new Error("读取播放清单失败"));
  });
}

async function writePlaybackSession(session) {
  const db = await playbackSessionDB();
  return new Promise((resolve, reject) => {
    const transaction = db.transaction("session", "readwrite");
    transaction.objectStore("session").put(session, "current");
    transaction.oncomplete = resolve;
    transaction.onerror = transaction.onabort = () => reject(transaction.error || new Error("保存播放清单失败"));
  });
}

function reportPlaybackSessionError(error) {
  console.warn("[music-dl] playback session storage:", error);
  if (playbackSessionStorageWarning) return;
  playbackSessionStorageWarning = true;
  showToast("播放清单保存不可用", "当前播放不受影响，但本次清单可能无法在重启后恢复。", "warning", 6000);
}

function playbackSessionSong(audio) {
  return {
    id:String(audio.custom_id || ""), source:String(audio.source || ""),
    name:audio.name || "", artist:audio.artist || "", album:audio.album || "",
    cover:String(audio.cover || "").startsWith("https://via.placeholder.com/") ? "" : audio.cover || "", duration:Number(audio.duration) || 0,
    extra:serializeSongExtra(audio.extra),
    original_id:audio.original_id || audio.custom_id,
    original_source:audio.original_source || audio.source,
  };
}

function savePlaybackPosition() {
  if (restoringPlaybackSession || !ap?.list) return;
  const audio = ap.list.audios[ap.list.index];
  try {
    if (!audio) { localStorage.removeItem(PLAYBACK_POSITION_KEY); return; }
    localStorage.setItem(PLAYBACK_POSITION_KEY, JSON.stringify({
      id:String(audio.custom_id), source:audio.source,
      position:Number(ap.audio?.currentTime) || 0,
    }));
  } catch (error) { reportPlaybackSessionError(error); }
}

function schedulePlaybackSessionSave() {
  if (restoringPlaybackSession) return;
  playbackSessionRevision++;
  if (playbackSessionSavePending) return;
  playbackSessionSavePending = true;
  // APlayer fires list events before completing its mutation. Snapshot afterward.
  queueMicrotask(() => {
    playbackSessionSavePending = false;
    syncPlayerTrackControls();
    const songs = (ap?.list?.audios || []).map(playbackSessionSong).filter(song => song.id && song.source);
    savePlaybackPosition();
    void writePlaybackSession({version:1, songs}).catch(reportPlaybackSessionError);
  });
}

async function restorePlaybackSession() {
  if (!ap?.list) return;
  const revision = playbackSessionRevision;
  try {
    const session = await readPlaybackSession();
    // Never replace a playlist selected while the asynchronous read was pending.
    if (revision !== playbackSessionRevision || ap.list.audios.length) return;
    if (session?.version !== 1 || !Array.isArray(session.songs)) return;
    const songs = session.songs.filter(song => song && typeof song.id === "string" && song.id && typeof song.source === "string" && song.source);
    if (!songs.length) return;
    let saved = {};
    try { saved = JSON.parse(localStorage.getItem(PLAYBACK_POSITION_KEY) || "{}"); } catch (_) {}
    if (!saved || typeof saved !== "object") saved = {};
    const playlist = songs.map(song => ({...playbackEntryFromSong(song), original_id:song.original_id || song.id, original_source:song.original_source || song.source}));
    const index = Math.max(0, playlist.findIndex(song => song.custom_id === saved.id && song.source === saved.source));
    const position = Number(saved.position);
    restoringPlaybackSession = true;
    try {
      ap.list.add(playlist);
      ap.list.switch(index);
      ap.pause();
    } finally { restoringPlaybackSession = false; }
    if (Number.isFinite(position) && position > 0) {
      const selected = ap.list.audios[index];
      const seek = () => {
        if (ap.list.audios[ap.list.index] !== selected) return;
        const duration = Number(ap.audio.duration);
        ap.seek(Number.isFinite(duration) && duration > 0 ? Math.min(position, duration) : position);
      };
      if (ap.audio.readyState >= 1) seek();
      else ap.audio.addEventListener("loadedmetadata", seek, {once:true});
    }
    syncPlayerTrackControls();
    showToast("已恢复播放清单", `共 ${playlist.length} 首，点击播放继续。`, "success", 3500);
  } catch (error) { reportPlaybackSessionError(error); }
}

if (ap?.on) {
  for (const event of ["listadd", "listremove", "listclear"]) ap.on(event, schedulePlaybackSessionSave);
  ap.on("listswitch", () => {
    if (!restoringPlaybackSession) queueMicrotask(savePlaybackPosition);
  });
  let lastPlaybackPositionSave = 0;
  ap.audio.addEventListener("timeupdate", () => {
    if (Date.now() - lastPlaybackPositionSave < 5000) return;
    lastPlaybackPositionSave = Date.now();
    savePlaybackPosition();
  });
  ap.audio.addEventListener("pause", savePlaybackPosition);
  ap.audio.addEventListener("seeked", savePlaybackPosition);
  window.addEventListener("pagehide", savePlaybackPosition);
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", restorePlaybackSession, {once:true});
  else void restorePlaybackSession();
}

function syncPlaybackQueueControls(player) {
  const list = player.querySelector(".aplayer-list");
  const ol = list?.querySelector("ol");
  if (!list || !ol) return;
  let toolbar = list.querySelector(".playback-queue-toolbar");
  if (!toolbar) {
    toolbar = document.createElement("div");
    toolbar.className = "playback-queue-toolbar";
    toolbar.innerHTML = '<span class="playback-queue-count"></span><button type="button" class="btn-pill btn-pill-danger playback-queue-clear"><i class="fa-solid fa-trash-can" aria-hidden="true"></i> 清空清单</button>';
    toolbar.addEventListener("click", event => event.stopPropagation());
    const save = document.createElement("button");
    save.type = "button";
    save.className = "btn-pill btn-pill-dl";
    save.textContent = "另存歌单";
    save.addEventListener("click", () => saveQueueAsCollection());
    toolbar.querySelector(".playback-queue-clear").before(save);
    toolbar.querySelector(".playback-queue-clear").addEventListener("click", () => { void clearPlaybackQueue(); });
    list.prepend(toolbar);
    // APlayer delegates every list click as a song switch. Intercept removals first.
    list.addEventListener("click", event => {
      const button = event.target.closest(".playback-remove-track");
      if (!button) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      const row = button.closest("li");
      const index = Array.from(ol.children).indexOf(row);
      if (index >= 0) void removePlaybackQueueTrack(index);
    }, true);
  }
  const count = ap?.list?.audios?.length || 0;
  const label = toolbar.querySelector(".playback-queue-count");
  if (label.textContent !== `播放清单 · ${count} 首`) label.textContent = `播放清单 · ${count} 首`;
  toolbar.querySelectorAll("button").forEach(button => { button.disabled = !count; });
  if (list.dataset.queueControlsCount === String(count) && (!count || ol.lastElementChild?.querySelector(".playback-remove-track"))) return;
  list.dataset.queueControlsCount = String(count);
  for (const row of ol.children) {
    const titleElement = row.querySelector(".aplayer-list-title");
    const authorElement = row.querySelector(".aplayer-list-author");
    if (titleElement && titleElement.title !== titleElement.textContent) {
      titleElement.title = titleElement.textContent || "";
    }
    if (authorElement && authorElement.title !== authorElement.textContent) {
      authorElement.title = authorElement.textContent || "";
    }
    if (row.querySelector(".playback-remove-track")) continue;
    const button = document.createElement("button");
    button.type = "button";
    button.className = "playback-remove-track";
    const name = row.querySelector(".aplayer-list-title")?.textContent || "此歌曲";
    button.title = "从播放清单移除";
    button.setAttribute("aria-label", `从播放清单移除：${name}`);
    button.innerHTML = '<i class="fa-solid fa-xmark" aria-hidden="true"></i>';
    row.appendChild(button);
  }
}

function resetEmptyPlaybackQueue() {
  if (ap?.list?.audios?.length) return;
  currentPlayingId = null;
  window.currentPlayingId = null;
  highlightCard(null);
  syncAllPlayButtons();
  KaraokeLyrics.hide();
  clearMediaSession();
  document.title = defaultDocumentTitle || "music-dl";
}

async function savePlaybackQueueNow() {
  savePlaybackPosition();
  const songs = (ap?.list?.audios || []).map(playbackSessionSong).filter(song => song.id && song.source);
  await writePlaybackSession({version:1, songs});
}

async function clearPlaybackQueue() {
  if (!ap?.list?.audios?.length) return;
  if (!(await confirmAppAction({title:"清空播放清单", message:"确定停止播放并清空整个播放清单及已保存的进度？重启后不会恢复此清单。歌曲文件、播放历史和下载队列会保留。", confirmLabel:"清空清单", destructive:true}))) return;
  ap.list.clear();
  resetEmptyPlaybackQueue();
  syncPlayerTrackControls();
  try {
    await savePlaybackQueueNow();
    showToast("播放清单已清空", "重启后不会再恢复此清单。", "success", 3000);
  } catch (error) { reportPlaybackSessionError(error); }
}

async function removePlaybackQueueTrack(index) {
  if (!Number.isInteger(index) || index < 0 || index >= (ap?.list?.audios?.length || 0)) return;
  ap.list.remove(index);
  resetEmptyPlaybackQueue();
  syncPlayerTrackControls();
  try { await savePlaybackQueueNow(); }
  catch (error) { reportPlaybackSessionError(error); }
}
