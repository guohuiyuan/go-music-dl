// One queue per open player page. Files and decoded media stay in this document.
function createVideoQueue(render, changed) {
  const tasks = [];
  const waiting = [];
  let limit = 1, nextId = 1;

  function runNext() {
    let slots = limit - tasks.filter(t => t.state === "running" || t.state === "pausing").length;
    while (slots-- > 0 && waiting.length) {
      const task = waiting.shift();
      task.state = "running";
      if (task.wake) {
        task.wake();
        task.wake = null;
      } else {
        void execute(task);
      }
    }
    changed();
  }

  async function execute(task) {
    task.controller = new AbortController();
    try {
      const url = await render(task);
      if (task.deleted) {
        await release(url);
        return;
      }
      task.url = url;
      task.percent = 100;
      task.state = "done";
      task.detail = "视频已生成，等待导出";
    } catch (error) {
      if (!task.deleted) {
        task.error = [task.stage, error.message || String(error)].filter(Boolean).join(" · ");
        task.state = "failed";
        task.detail = "";
      }
    } finally {
      if (task.session) cancelSession(task);
      task.controller = null;
      runNext();
    }
  }

  function post(path, data) {
    return fetch(window.API_ROOT + "/videogen/" + path, {
      method: "POST", keepalive: true, headers: {"Content-Type": "application/json"},
      body: JSON.stringify(data),
    }).then(response => {
      if (!response.ok) throw new Error("视频缓存操作失败，HTTP " + response.status);
    });
  }

  function cancelSession(task) {
    const session = task.session;
    task.session = "";
    if (session) post("cancel", {session_id: session}).catch(console.warn);
  }

  function release(url) {
    return post("release", {name: url.split("/").pop()});
  }

  function add(data) {
    const task = {
      id: nextId++, data, state: "waiting", percent: 0, detail: "", error: "",
      async checkpoint() {
        if (task.state === "pausing") {
          task.state = "paused";
          await new Promise(resolve => {
            task.wake = resolve;
            runNext();
          });
        }
        if (task.deleted) throw new Error("任务已删除");
      },
      update(title, detail, percent) {
        task.stage = title;
        task.detail = detail || title;
        task.percent = Math.round(percent);
        changed();
      },
    };
    tasks.push(task);
    waiting.push(task);
    runNext();
    return task;
  }

  async function saveResult(task, error, native) {
    if (task.deleted || task.state !== "exporting") return;
    clearInterval(task.poll);
    if (error) {
      task.state = "done";
      task.error = error;
    } else {

      task.detail = "已导出，缓存已清理";
      if (native) {
        try { await release(task.url); }
        catch (err) { task.state = "exported"; task.error = err.message; task.detail = "已导出"; changed(); return; }
      }
      task.state = "exported";
      task.url = "";
    }
    changed();
  }

  function download(task) {
    task.state = "exporting";
    task.error = "";
    changed();
    const native = !!(window.musicDlExternal || window.__musicDlHandleBack);
    const link = document.createElement("a");
    link.href = task.data.apiRoot + task.url + (native ? "?native=1" : "");
    if (!native) link.download = task.data.name + ".mp4";
    document.body.append(link);
    link.click();
    link.remove();
    // Browsers don't expose a download completion event. The server removes
    // the file only after the entire response has been written.
    if (!native) {
      let attempts = 0;
      task.poll = setInterval(async () => {
        try {
          const res = await fetch(link.href, {method: "HEAD", cache: "no-store"});
          if (res.status === 404) return saveResult(task, "", false);
        } catch (_) {}
        if (++attempts >= 30) saveResult(task, "未收到导出确认，请检查浏览器下载记录", false);
      }, 1000);
    }
  }

  async function action(task, name) {
    if (task.deleted) return;
    const index = waiting.indexOf(task);
    if (name === "delete") {
      task.deleted = true;
      tasks.splice(tasks.indexOf(task), 1);
      if (index >= 0) waiting.splice(index, 1);
      task.controller?.abort();
      task.wake?.();
      clearInterval(task.poll);
      cancelSession(task);
      if (task.url) release(task.url).catch(console.warn);
    } else if (name === "first" && index >= 0) {
      waiting.splice(index, 1);
      waiting.unshift(task);
    } else if (name === "stop" && task.state === "running" && !task.finishing) {
      task.state = "pausing";
    } else if (name === "resume" && task.state === "paused") {
      task.state = "waiting";
      waiting.push(task);
    } else if (name === "retry" && ["failed", "done", "exported"].includes(task.state)) {
      if (task.url) release(task.url).catch(console.warn);
      Object.assign(task, {state:"waiting", percent:0, error:"", detail:"", stage:"", url:"", finishing:false});
      waiting.push(task);
    } else if (name === "export" && task.state === "done") {
      download(task);
      return;
    }
    runNext();
  }

  return {
    add, action, tasks, waiting,
    get limit() { return limit; },
    setLimit(value) { limit = Math.max(1, Math.min(8, Math.trunc(value) || 1)); runNext(); },
    refresh: changed,
    saved(name, error) {
      const task = tasks.find(t => t.url === "/videos/" + name);
      if (task) void saveResult(task, error, true);
    },
    keep() {
      const sessions = tasks.filter(t => t.session).map(t => t.session);
      const names = tasks.filter(t => t.url).map(t => t.url.split("/").pop());
      if (sessions.length || names.length) post("keep", {sessions, names}).catch(console.warn);
    },
    dispose() {
      waiting.length = 0;
      for (const task of [...tasks]) void action(task, "delete");
    },
  };
}

function installVideoQueue(render) {
  const list = document.getElementById("video-queue-list");
  const summary = document.getElementById("video-queue-summary");
  const count = document.getElementById("video-task-count");
  const labels = {waiting:"等待中", running:"渲染中", pausing:"正在停止", paused:"已停止",
    failed:"渲染失败", done:"已完成", exporting:"导出中", exported:"已导出"};
  const actions = {first:"置顶", stop:"停止", resume:"继续", retry:"重试", export:"导出", delete:"删除"};
  const queue = createVideoQueue(render, refresh);
  function refresh() {
    if (!list) return;
    const {tasks, waiting, limit} = queue;
    const running = tasks.filter(t => t.state === "running" || t.state === "pausing");
    const others = tasks.filter(t => !running.includes(t) && !waiting.includes(t));
    count.textContent = tasks.length ? " " + tasks.length : "";
    summary.textContent = "渲染中 " + running.length + " / " + limit + "　等待 " + waiting.length + "　共 " + tasks.length + " 项";
    const rows = [];
    for (const task of [...running, ...waiting, ...others]) {
      const key = task.state + ":" + !!task.finishing;
      const reuse = task.rowKey === key;
      const row = reuse ? task.row : document.createElement("article");
      task.row = row;
      task.rowKey = key;
      row.className = "queue-task";
      if (!reuse) row.innerHTML = '<div class="queue-task-main"><strong></strong><span></span><progress max="100"></progress><small></small><small class="video-error"></small></div>' +
        '<div class="queue-task-action"><span class="queue-status"></span><div class="queue-task-buttons"></div></div>';
      row.querySelector("strong").textContent = task.data.name || "未命名视频";
      row.querySelector("span").textContent = [task.data.artist, task.data.source].filter(Boolean).join(" · ");
      const bar = row.querySelector("progress");
      bar.value = task.percent;
      bar.hidden = !["running","pausing","paused"].includes(task.state);
      bar.setAttribute("aria-label", "视频渲染进度");
      row.querySelector("small").textContent = task.state === "waiting"
        ? "排队第 " + (waiting.indexOf(task) + 1) + " 位" : task.detail;
      row.querySelector(".video-error").textContent = task.error;
      const status = row.querySelector(".queue-status");
      status.textContent = labels[task.state];
      status.classList.add("queue-status-" + ({done:"success",exported:"success",running:"downloading"}[task.state] || task.state));
      rows.push(row);
      if (reuse) continue;
      const buttons = row.querySelector(".queue-task-buttons");
      function button(name) {
        const el = document.createElement("button");
        el.type = "button";
        el.className = "btn-pill " + (name === "delete" ? "btn-pill-danger" : name === "export" || name === "resume" ? "btn-pill-dl" : "queue-secondary-action");
        el.textContent = actions[name];
        el.onclick = () => queue.action(task, name);
        buttons.append(el);
      }
      if (task.state === "waiting") button("first");
      if (task.state === "running" && !task.finishing) button("stop");
      if (task.state === "paused") button("resume");
      if (task.state === "done") button("export");
      if (["failed","done","exported"].includes(task.state)) button("retry");
      button("delete");
    }
    if (rows.length) {
      if (list.firstChild?.nodeType === 3) list.textContent = "";
      rows.forEach((row, i) => {
        if (list.children[i] !== row) list.insertBefore(row, list.children[i] || null);
      });
      while (list.children.length > rows.length) list.lastChild.remove();
    }
    else list.textContent = "暂无视频导出任务。在播放器中点击「导出视频」即可加入队列。";
  }
  window.VideoQueue = queue;
  queue.setLimit(typeof webSettings === "undefined" ? 1 : webSettings.vgConcurrency);
  setInterval(() => queue.keep(), 5 * 60 * 1000);
  window.addEventListener("pagehide", e => { if (!e.persisted) queue.dispose(); });
}
