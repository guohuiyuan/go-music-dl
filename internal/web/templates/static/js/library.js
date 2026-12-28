// Library edits and playback queue actions share the existing page and player.
async function libraryPost(path, body) {
  const form = body instanceof FormData;
  const headers = {"X-Requested-With": "XMLHttpRequest"};
  if (!form) headers["Content-Type"] = "application/json";
  const response = await fetch(API_ROOT + path, {
    method: "POST", headers, body: form ? body : JSON.stringify(body),
  });
  const result = await response.json().catch(() => ({}));
  if (handleLocalDownloadAuthResponse(response, result)) throw new Error("请先登录");
  if (!response.ok || result.error) {
    const error = new Error(result.error || "操作失败，请重试");
    error.status = response.status;
    throw error;
  }
  return result;
}

function appendPlaybackSongs(songs) {
  if (!ap?.list || !songs.length) {
    showToast("未加入播放清单", "请选择要追加的歌曲", "info");
    return;
  }
  const identity = a => JSON.stringify([a.original_source || a.source, String(a.original_id || a.custom_id)]);
  const seen = new Set(ap.list.audios.map(identity));
  const additions = [];
  for (const song of songs) {
    const entry = playbackEntryFromSong({...song, extra:serializeSongExtra(song.extra)});
    const key = identity(entry);
    if (seen.has(key)) continue;
    seen.add(key);
    additions.push(entry);
  }
  if (additions.length) ap.list.add(additions);
  showToast("播放清单", "追加 " + additions.length + " 首，跳过重复 " + (songs.length - additions.length) + " 首", "success");
}

function appendSelectedSongs() {
  appendPlaybackSongs(Array.from(document.querySelectorAll(".song-checkbox:checked"),
    cb => songFromCard(cb.closest(".song-card"))).filter(Boolean));
}

async function appendContainer(button) {
  const container = button.parentElement.querySelector("[data-container-kind]");
  if (!container || button.disabled) return;
  const d = container.dataset;
  button.disabled = true;
  try {
    const data = await libraryPost("/api/playback/container", {
      kind:d.containerKind, id:d.containerId, source:d.containerSource, link:d.containerLink, creator:d.creator,
    });
    appendPlaybackSongs(data.songs);
  } catch (error) {
    showToast("无法追加歌单", error.message, "error");
  } finally {
    button.disabled = false;
  }
}

function libraryDialog(title, markup) {
  const dialog = document.createElement("dialog");
  dialog.className = "library-dialog";
  dialog.setAttribute("aria-label", title);
  dialog.innerHTML = '<header><strong></strong><button type="button" class="modal-close" aria-label="关闭">×</button></header>' + markup;
  dialog.querySelector("strong").textContent = title;
  dialog.querySelector(".modal-close").onclick = () => dialog.close();
  dialog.addEventListener("close", () => dialog.remove(), {once:true});
  document.body.appendChild(dialog);
  dialog.showModal();
  return dialog;
}

function saveQueueAsCollection() {
  const songs = ap.list.audios.map(playbackSessionSong);
  if (!songs.length) return;
  const dialog = libraryDialog("播放清单另存为歌单", `
    <form><input required maxlength="100" placeholder="新歌单名称" aria-label="新歌单名称" autofocus>
    <p>保留当前顺序，同一来源的重复曲目只收藏一次。</p>
    <p role="status"></p><button type="submit" class="btn-pill btn-pill-primary">保存歌单</button></form>`);
  dialog.querySelector("form").onsubmit = async event => {
    event.preventDefault();
    const submit = dialog.querySelector("[type=submit]");
    if (submit.disabled) return;
    submit.disabled = true;
    try {
      const result = await libraryPost("/collections/from-queue", {name:dialog.querySelector("input").value.trim(), songs});
      dialog.close();
      showToast("歌单已保存", "共 " + result.added + " 首，可在本地歌单中查看。", "success");
    } catch (error) {
      dialog.querySelector('[role="status"]').textContent = error.message;
      submit.disabled = false;
    }
  };
}

function trackEdited(result) {
  const song = localMusicSongFromTrack(result.track);
  for (const audio of ap?.list?.audios || []) {
    if (audio.custom_id !== song.id || !isLocalMusicSourceValue(audio.source)) continue;
    const urls = lyricURLsForPlayback(song);
    Object.assign(audio, {name:song.name, artist:song.artist, album:song.album, cover:song.cover,
      extra:serializeSongExtra(song.extra), lrc:urls.line, raw_lrc:urls.auto ? urls.auto + "&revision=" + Date.now() : ""});
    if (audio === getCurrentAPlayerAudio()) {
      KaraokeLyrics.load(audio);
      syncMediaSession();
    }
  }
  showToast("本地曲库已更新", result.warning || result.track.filename, result.warning ? "warning" : "success");
  if (isLocalMusicPageActive()) void loadLocalMusicPage(getCurrentLocalMusicPage(), {replace:true});
  else {
    for (const card of document.querySelectorAll(".song-card")) {
      if (card.dataset.id === result.track.id && isLocalMusicSourceValue(card.dataset.source)) {
        updateCardWithSong(card, song, {inspect:false, preservePlayback:true});
      }
    }
  }
}

function importTrackLyrics(button) {
  const id = button.closest(".song-card").dataset.id;
  const input = document.createElement("input");
  input.type = "file";
  input.accept = ".lrc,.elrc";
  input.onchange = async () => {
    if (!input.files.length) return;
    const body = new FormData();
    body.append("file", input.files[0]);
    const url = "/local_music/lyrics?id=" + encodeURIComponent(id);
    try {
      const data = await libraryPost(url, body).catch(async error => {
        if (error.status !== 409) throw error;
        if (await confirmAppAction({title:"导入歌词", message:error.message, confirmLabel:"替换歌词", destructive:true})) return libraryPost(url + "&replace=1", body);
        return null;
      });
      if (data) trackEdited(data);
    } catch (error) {
      showToast("导入歌词失败", error.message, "error");
    }
  };
  input.click();
}

function openTrackScraper(button) {
  const song = songFromCard(button.closest(".song-card"));
  const dialog = libraryDialog("刮削歌曲信息", `
    <p class="library-track"></p>
    <form><select aria-label="搜索音源"></select>
    <input type="search" required maxlength="250" placeholder="歌名或歌手" aria-label="搜索关键词">
    <button class="btn-pill btn-pill-dl" type="submit">搜索</button></form>
    <p role="status">选择在线版本，核对歌手、专辑和时长。</p>
    <div class="library-results"></div>
    <fieldset hidden><legend>仅补齐缺失项</legend>
      <label><input type="checkbox" name="tags">歌曲信息</label>
      <label><input type="checkbox" name="cover">封面</label>
      <label><input type="checkbox" name="lyrics">歌词</label>
      <p>保存到音频旁的 .musicdl、图片和 .lrc 文件。原始音频和已有文件会保留。</p>
      <button type="button" class="btn-pill btn-pill-primary" disabled>应用所选版本</button>
    </fieldset>`);
  const find = selector => dialog.querySelector(selector);
  const keyword = find("input[type=search]");
  const select = find("select");
  const results = find(".library-results");
  const fields = find("fieldset");
  const status = find("[role=status]");
  const apply = find("fieldset button");
  let request;
  find(".library-track").textContent = [song.name,song.artist,song.album].filter(Boolean).join(" · ");
  keyword.value = [song.name,song.artist === "未知歌手" ? "" : song.artist].join(" ").trim();
  const sources = new Map([["netease","网易云"],["qq","QQ 音乐"],["kugou","酷狗"],["kuwo","酷我"],["migu","咪咕"]]);
  document.querySelectorAll(".source-checkbox").forEach(cb => {
    if (!isLocalMusicSourceValue(cb.value) && !sources.has(cb.value)) sources.set(cb.value,cb.value);
  });
  for (const [id,label] of sources) select.add(new Option(label,id));
  const url = "/local_music/metadata?id=" + encodeURIComponent(song.id);
  function updateApply() {
    apply.disabled = !find(".library-results input:checked") || !find("fieldset input:checked");
  }
  dialog.onchange = updateApply;
  const form = find("form");
  form.oninput = () => { fields.hidden = true; results.replaceChildren(); };
  form.onsubmit = async event => {
    event.preventDefault();
    if (form.querySelector("button").disabled) return;
    request = {keyword:keyword.value.trim(),source:select.value};
    status.textContent = "正在搜索…";
    fields.hidden = true;
    results.replaceChildren();
    Array.from(form.elements).forEach(el => el.disabled = true);
    try {
      const {track,matches} = await libraryPost(url,request);
      const missing = {tags:!!track.missing?.length,cover:!track.cover,lyrics:track.extra?.lyric !== "true"};
      for (const item of fields.querySelectorAll("input")) {
        item.checked = missing[item.name];
        item.disabled = !item.checked;
      }
      if (!Object.values(missing).some(Boolean)) { status.textContent = "该曲目的信息、封面和歌词已齐全。"; return; }
      status.textContent = matches.length ? "请选择匹配的版本" : "没有匹配结果，请调整关键词或音源。";
      for (const match of matches) {
        const label = document.createElement("label");
        const radio = document.createElement("input");
        radio.type = "radio";
        radio.name = "candidate";
        radio.value = match.id;
        label.append(radio,document.createTextNode([match.name,match.artist,match.album,match.duration ? match.duration+" 秒" : ""].filter(Boolean).join(" · ")));
        results.appendChild(label);
      }
      fields.hidden = !matches.length;
      updateApply();
    } catch (error) {
      status.textContent = error.message;
    } finally {
      Array.from(form.elements).forEach(el => el.disabled = false);
    }
  };
  apply.onclick = async () => {
    const selected = find(".library-results input:checked");
    if (!selected || apply.disabled) return;
    const flags = Object.fromEntries(Array.from(fields.querySelectorAll("input"), c => [c.name,c.checked]));
    dialog.inert = true;
    status.textContent = "正在补齐…";
    try {
      const data = await libraryPost(url,{...request,...flags,songID:selected.value});
      dialog.close();
      trackEdited(data);
    } catch (error) {
      status.textContent = error.message;
    } finally {
      dialog.inert = false;
    }
  };
}
