const $ = (id) => document.getElementById(id);
const thread = $("thread");
const statusEl = $("status");
const statusText = $("status-text");
const composer = $("composer");
const questionEl = $("q");

let busy = false;
let unloading = false;
let abortCtl = null;
let elapsedTimer = 0;
let elapsedStart = 0;
let statusBase = "";
let chatHistory = [];
let promptHistory = [];
let promptIndex = -1;
let promptDraft = "";
let chatEpoch = 0;
const THREAD_KEY = "cairn-thread";
const PROMPT_KEY = "cairn-prompts";
const CHAT_KEY = "cairn-chat";
let chatCatalog = { provider: "", model: "", providers: [] };
const EMPTY_HTML = `<section class="empty" id="empty">
            <div class="empty-mark" aria-hidden="true">
              <svg viewBox="0 0 24 24" fill="none"><path d="M12 3 4.5 7.5v9L12 21l7.5-4.5v-9L12 3Z" stroke="currentColor" stroke-width="1.6"/></svg>
            </div>
            <h1>Ask Cairn</h1>
            <p>Press Enter to ask. Follow-up questions keep this chat’s context. New chat starts over. Stop or Escape cancels a request.</p>
            <div class="hints">
              <button type="button" class="hint" data-q="How do I fail over the payments database?">How do I fail over the payments database?</button>
              <button type="button" class="hint" data-q="What can you do?">What can you do?</button>
            </div>
          </section>`;

const headers = () => {
  const h = { "Content-Type": "application/json" };
  const t = $("token").value.trim();
  if (t) h.Authorization = "Bearer " + t;
  return h;
};

const isAbort = (err) => err && (err.name === "AbortError" || /abort/i.test(String(err.message || err)));

const escapeHtml = (s) => String(s)
  .replace(/&/g, "&amp;")
  .replace(/</g, "&lt;")
  .replace(/>/g, "&gt;")
  .replace(/"/g, "&quot;");

const renderInline = (text) => {
  let s = escapeHtml(text);
  s = s.replace(/`([^`]+)`/g, "<code>$1</code>");
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  s = s.replace(/(^|[^*])\*([^*]+)\*/g, "$1<em>$2</em>");
  s = s.replace(/\[(\d+)\]/g, '<a class="cite-chip" href="#cite-$1">$1</a>');
  return s;
};

const renderMarkdown = (src) => {
  const lines = String(src || "").replace(/\r\n/g, "\n").split("\n");
  const out = [];
  let i = 0;
  let list = null;
  const closeList = () => {
    if (list) {
      out.push(list === "ol" ? "</ol>" : "</ul>");
      list = null;
    }
  };
  while (i < lines.length) {
    const line = lines[i];
    if (line.startsWith("```")) {
      closeList();
      const buf = [];
      i += 1;
      while (i < lines.length && !lines[i].startsWith("```")) {
        buf.push(lines[i]);
        i += 1;
      }
      out.push("<pre><code>" + escapeHtml(buf.join("\n")) + "</code></pre>");
      i += 1;
      continue;
    }
    const heading = /^(#{1,3})\s+(.+)$/.exec(line);
    if (heading) {
      closeList();
      const n = heading[1].length;
      out.push("<h" + n + ">" + renderInline(heading[2]) + "</h" + n + ">");
      i += 1;
      continue;
    }
    const ul = /^\s*[-*]\s+(.+)$/.exec(line);
    const ol = /^\s*\d+\.\s+(.+)$/.exec(line);
    if (ul || ol) {
      const kind = ol ? "ol" : "ul";
      if (list !== kind) {
        closeList();
        out.push(kind === "ol" ? "<ol>" : "<ul>");
        list = kind;
      }
      out.push("<li>" + renderInline((ul || ol)[1]) + "</li>");
      i += 1;
      continue;
    }
    if (!line.trim()) {
      closeList();
      i += 1;
      continue;
    }
    closeList();
    const para = [line];
    i += 1;
    while (i < lines.length && lines[i].trim() && !/^(#{1,3}\s+|```|\s*[-*]\s+|\s*\d+\.\s+)/.test(lines[i])) {
      para.push(lines[i]);
      i += 1;
    }
    out.push("<p>" + renderInline(para.join(" ")) + "</p>");
  }
  closeList();
  return out.join("") || "<p></p>";
};

const tickStatus = () => {
  const sec = Math.max(0, Math.round((Date.now() - elapsedStart) / 1000));
  statusText.textContent = statusBase + " · " + sec + "s";
};

const persistThread = (interrupted) => {
  const msgs = [...thread.querySelectorAll("article.msg")].map((el) => ({
    role: el.classList.contains("user") ? "user" : "assistant",
    html: el.querySelector(".bubble").innerHTML,
    abstain: el.querySelector(".bubble").classList.contains("abstain"),
  }));
  sessionStorage.setItem(THREAD_KEY, JSON.stringify({ busy, pending: statusBase, interrupted: !!interrupted, msgs, history: chatHistory, prompts: promptHistory }));
};

const rememberPrompt = (text) => {
  const value = String(text || "").trim();
  if (!value) return;
  if (promptHistory[promptHistory.length - 1] !== value) promptHistory.push(value);
  if (promptHistory.length > 50) promptHistory = promptHistory.slice(-50);
  promptIndex = -1;
  promptDraft = "";
  sessionStorage.setItem(PROMPT_KEY, JSON.stringify(promptHistory));
};

const caretOnFirstLine = () => {
  const value = questionEl.value;
  const caret = questionEl.selectionStart || 0;
  return value.slice(0, caret).indexOf("\n") === -1;
};

const recallPrompt = (dir) => {
  if (!promptHistory.length) return false;
  if (promptIndex === -1) {
    if (dir > 0) return false;
    promptDraft = questionEl.value;
    promptIndex = promptHistory.length;
  }
  promptIndex += dir;
  if (promptIndex < 0) promptIndex = 0;
  if (promptIndex >= promptHistory.length) {
    promptIndex = -1;
    questionEl.value = promptDraft;
  } else {
    questionEl.value = promptHistory[promptIndex];
  }
  resizeComposer();
  const end = questionEl.value.length;
  questionEl.setSelectionRange(end, end);
  return true;
};

const rememberTurn = (question, answer) => {
  if (!question || !answer) return;
  chatHistory.push({ role: "user", content: question }, { role: "assistant", content: answer });
  if (chatHistory.length > 12) chatHistory = chatHistory.slice(-12);
};

const showEmpty = () => {
  thread.innerHTML = EMPTY_HTML;
};

const newChat = () => {
  chatEpoch += 1;
  if (abortCtl) abortCtl.abort();
  chatHistory = [];
  promptIndex = -1;
  promptDraft = "";
  sessionStorage.removeItem(THREAD_KEY);
  showEmpty();
  questionEl.value = "";
  resizeComposer();
  if (busy) setBusy(false);
  questionEl.focus();
};

const restoreThread = () => {
  let data;
  try { data = JSON.parse(sessionStorage.getItem(THREAD_KEY) || ""); } catch (_) { return; }
  if (!data || !Array.isArray(data.msgs) || !data.msgs.length) return;
  if (Array.isArray(data.history)) chatHistory = data.history.filter((t) => t && (t.role === "user" || t.role === "assistant") && t.content);
  if (Array.isArray(data.prompts) && data.prompts.length) {
    promptHistory = data.prompts.map((p) => String(p || "").trim()).filter(Boolean);
  } else {
    promptHistory = chatHistory.filter((t) => t.role === "user").map((t) => t.content);
  }
  data.msgs.forEach((m) => {
    const bubble = addMessage(m.role === "user" ? "user" : "assistant", m.html || "");
    if (m.abstain) bubble.classList.add("abstain");
  });
  if (data.busy || data.interrupted) {
    const last = data.msgs[data.msgs.length - 1];
    const already = last && /interrupted by a page refresh/.test(String(last.html || ""));
    if (!already) {
      addMessage("assistant", '<p class="error">This request was interrupted by a page refresh. The previous question is still shown above. Ask again if you still need that answer.</p>');
    }
  }
  persistThread(false);
};

const beginWork = () => {
  if (abortCtl) abortCtl.abort();
  abortCtl = new AbortController();
  return abortCtl.signal;
};

const stopWork = () => {
  if (abortCtl) abortCtl.abort();
};

const setBusy = (on, message) => {
  busy = on;
  ["ask", "search", "ingest", "sources", "eval"].forEach((id) => { $(id).disabled = on; });
  questionEl.disabled = on;
  $("stop").hidden = !on;
  $("stop-status").hidden = !on;
  statusEl.hidden = !on;
  if (elapsedTimer) {
    clearInterval(elapsedTimer);
    elapsedTimer = 0;
  }
  if (on) {
    if (message) statusBase = message;
    if (!elapsedStart) elapsedStart = Date.now();
    tickStatus();
    elapsedTimer = setInterval(tickStatus, 1000);
  } else {
    elapsedStart = 0;
    statusBase = "";
    abortCtl = null;
  }
  persistThread(false);
};

const hideEmpty = () => { const el = $("empty"); if (el) el.remove(); };

const scrollThread = () => { thread.scrollTop = thread.scrollHeight; };

const addMessage = (role, html) => {
  hideEmpty();
  const wrap = document.createElement("article");
  wrap.className = "msg " + role;
  if (role === "assistant") {
    wrap.innerHTML = '<div class="avatar" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none"><path d="M12 3 4.5 7.5v9L12 21l7.5-4.5v-9L12 3Z" stroke="currentColor" stroke-width="1.7"/></svg></div>';
  }
  const bubble = document.createElement("div");
  bubble.className = "bubble";
  bubble.innerHTML = html;
  wrap.appendChild(bubble);
  thread.appendChild(wrap);
  scrollThread();
  return bubble;
};

const citationBlock = (citations) => {
  if (!citations || !citations.length) return "";
  return '<div class="meta">' + citations.map((c) => {
    const heading = (c.heading || []).join(" / ");
    const lines = (c.lines || []).join("-");
    return '<div class="cite" id="cite-' + escapeHtml(c.n) + '"><strong>[' + escapeHtml(c.n) + "] " + escapeHtml(c.path || "") +
      '</strong><span>' + escapeHtml(heading) + (heading ? " · " : "") + "lines " + escapeHtml(lines) + "</span></div>";
  }).join("") + "</div>";
};

const hitsBlock = (hits) => {
  if (!hits || !hits.length) return "";
  return '<details class="meta"><summary>Retrieved passages (' + hits.length + ")</summary>" + hits.map((h, i) => {
    const heading = (h.heading || []).join(" / ");
    return '<div class="hit"><strong>' + (i + 1) + ". " + escapeHtml(h.path || "") +
      '</strong><span>lines ' + escapeHtml((h.lines || []).join("-")) + (heading ? " · " + escapeHtml(heading) : "") +
      "</span><pre>" + escapeHtml(h.text || "") + "</pre></div>";
  }).join("") + "</details>";
};

const showProblem = async (res) => {
  let detail = res.statusText;
  try {
    const data = await res.json();
    detail = data.detail || data.title || detail;
  } catch (_) {}
  addMessage("assistant", '<p class="error">' + escapeHtml(detail) + "</p>");
};

const streamErrorMessage = (err, signal) => {
  if ((signal && signal.aborted) || isAbort(err)) return "Stopped.";
  const msg = String((err && err.message) || err || "");
  if (/input stream|network error|failed to fetch|load failed/i.test(msg)) {
    return "The answer stream was interrupted. Ask again.";
  }
  return msg || "Ask failed";
};

const askErrorText = (text) => {
  if (!text || text === "canceled") return "Stopped.";
  return text;
};

const parseSSE = async (res, onEvent) => {
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buf = "";
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    const parts = buf.split("\n\n");
    buf = parts.pop();
    for (const part of parts) {
      let event = "message";
      const data = [];
      part.split("\n").forEach((line) => {
        if (line.startsWith(":")) return;
        if (line.startsWith("event:")) event = line.slice(6).trim();
        if (line.startsWith("data:")) data.push(line.slice(5).trim());
      });
      if (data.length) onEvent(event, data.join("\n"));
    }
  }
};

const ask = async () => {
  const question = questionEl.value.trim();
  if (!question || busy) return;
  rememberPrompt(question);
  addMessage("user", "<p>" + escapeHtml(question) + "</p>");
  questionEl.value = "";
  resizeComposer();
  persistThread(false);
  const epoch = chatEpoch;
  const history = chatHistory.slice();
  const signal = beginWork();
  setBusy(true, "Sending your question…");
  const bubble = addMessage("assistant", '<p class="muted">Working…</p>');
  let answer = "";
  let citations = [];
  let hits = [];
  let abstained = false;
  let failed = false;
  try {
    const res = await fetch("/v1/ask", {
      method: "POST",
      headers: headers(),
      body: JSON.stringify({ question, stream: true, debug: true, history, provider: $("provider").value, model: $("model").value }),
      signal,
    });
    if (!res.ok) {
      bubble.parentElement.remove();
      await showProblem(res);
      failed = true;
      return;
    }
    await parseSSE(res, (event, data) => {
      if (event === "status") {
        const st = JSON.parse(data);
        setBusy(true, st.message || "Working…");
      } else if (event === "retrieval") {
        hits = JSON.parse(data).hits || [];
        bubble.innerHTML = '<p class="muted">Found ' + hits.length + " passages. Waiting for the chat model…</p>" + hitsBlock(hits);
        persistThread(false);
      } else if (event === "token") {
        answer += JSON.parse(data).text || "";
        bubble.innerHTML = renderMarkdown(answer);
        scrollThread();
        persistThread(false);
      } else if (event === "error") {
        const err = JSON.parse(data);
        failed = true;
        bubble.innerHTML = '<p class="error">' + escapeHtml(askErrorText(err.text)) + "</p>";
      } else if (event === "done") {
        const done = JSON.parse(data);
        answer = done.answer || answer;
        citations = done.citations || [];
        hits = done.hits || hits;
        abstained = !!done.abstained;
      }
    });
    if (!failed) {
      bubble.innerHTML = renderMarkdown(answer) + citationBlock(citations) + hitsBlock(hits);
      if (abstained) bubble.classList.add("abstain");
      if (epoch === chatEpoch) rememberTurn(question, answer);
    }
  } catch (err) {
    failed = true;
    const msg = unloading ? "This request was interrupted by a page refresh. Ask again if you still need that answer." : streamErrorMessage(err, signal);
    if (answer) {
      bubble.innerHTML = renderMarkdown(answer) + '<p class="error">' + escapeHtml(msg) + "</p>";
    } else {
      bubble.innerHTML = '<p class="error">' + escapeHtml(msg) + "</p>";
    }
  } finally {
    if (epoch !== chatEpoch) return;
    persistThread(unloading);
    if (!unloading) {
      setBusy(false);
      questionEl.focus();
      scrollThread();
    }
  }
};

const search = async () => {
  const query = questionEl.value.trim();
  if (!query || busy) return;
  rememberPrompt(query);
  addMessage("user", "<p>Search: " + escapeHtml(query) + "</p>");
  questionEl.value = "";
  resizeComposer();
  persistThread(false);
  const signal = beginWork();
  setBusy(true, "Embedding the query and searching the index…");
  try {
    const res = await fetch("/v1/search", { method: "POST", headers: headers(), body: JSON.stringify({ query }), signal });
    if (!res.ok) { await showProblem(res); return; }
    const data = await res.json();
    const hits = data.hits || [];
    addMessage("assistant", "<p>Found " + hits.length + " passages.</p>" + hitsBlock(hits));
  } catch (err) {
    addMessage("assistant", '<p class="error">' + escapeHtml(unloading ? "This request was interrupted by a page refresh. Ask again if you still need that answer." : ((signal.aborted || isAbort(err)) ? "Stopped." : (err.message || "Search failed"))) + "</p>");
  } finally {
    persistThread(unloading);
    if (!unloading) {
      setBusy(false);
      questionEl.focus();
    }
  }
};

const loadSources = async (quiet) => {
  const box = $("sourcelist");
  if (!quiet) setBusy(true, "Loading sources…");
  try {
    const res = await fetch("/v1/sources", { headers: headers() });
    if (!res.ok) {
      box.innerHTML = '<p class="error">Could not load sources.</p>';
      return;
    }
    const data = await res.json();
    const sources = data.sources || [];
    if (!sources.length) {
      box.innerHTML = '<p class="muted">No sources ingested yet.</p>';
      return;
    }
    box.innerHTML = sources.map((s) =>
      '<div class="source-card"><strong>' + escapeHtml(s.kind || "source") + "</strong><span>" + escapeHtml(s.uri || "") + "</span></div>"
    ).join("");
  } finally {
    if (!quiet) setBusy(false);
  }
};

const loadEval = async () => {
  const box = $("evalout");
  setBusy(true, "Loading the last eval run…");
  try {
    const res = await fetch("/ui/last-eval", { headers: headers() });
    const text = await res.text();
    if (!res.ok) {
      box.className = "eval-box";
      box.innerHTML = '<p class="error">No eval run found. Run cairn eval first.</p>';
      return;
    }
    let data;
    try { data = JSON.parse(text); } catch (_) { data = null; }
    box.className = "eval-box";
    if (!data) {
      box.innerHTML = "<pre>" + escapeHtml(text) + "</pre>";
      return;
    }
    const rows = [];
    ["dataset", "gate", "status", "passed"].forEach((k) => {
      if (data[k] != null) rows.push("<div><strong>" + escapeHtml(k) + "</strong> " + escapeHtml(String(data[k])) + "</div>");
    });
    box.innerHTML = (rows.join("") || "<p>Eval loaded.</p>") + "<details><summary>Raw report</summary><pre>" + escapeHtml(JSON.stringify(data, null, 2)) + "</pre></details>";
  } finally {
    setBusy(false);
  }
};

const ingest = async () => {
  const uri = $("uri").value.trim();
  const out = $("ingest-status");
  out.hidden = false;
  if (!uri) {
    out.textContent = "Enter a directory or Git URL.";
    return;
  }
  persistThread(false);
  const signal = beginWork();
  setBusy(true, "Creating the source…");
  out.textContent = "Creating the source…";
  try {
    const kind = uri.startsWith("http://") || uri.startsWith("https://") ? "git" : "dir";
    const created = await fetch("/v1/sources", { method: "POST", headers: headers(), body: JSON.stringify({ kind, uri }), signal });
    const src = await created.json();
    if (!created.ok) {
      out.textContent = src.detail || src.title || "Could not create source";
      return;
    }
    setBusy(true, "Indexing files…");
    out.textContent = "Indexing files…";
    const started = await fetch("/v1/sources/" + src.id + "/ingest", { method: "POST", headers: headers(), signal });
    const run = await started.json();
    if (!started.ok) {
      out.textContent = run.detail || run.title || "Could not start ingest";
      return;
    }
    for (let i = 0; i < 1800; i++) {
      if (signal.aborted) break;
      await new Promise((r) => setTimeout(r, 1000));
      if (signal.aborted) break;
      const st = await fetch("/v1/ingest/runs/" + run.run_id, { headers: headers(), signal });
      const body = await st.json();
      const label = body.status === "running" ? "Indexing files… still working" : "Ingest " + (body.status || "finished");
      setBusy(true, label);
      out.textContent = body.error ? body.status + ": " + body.error : label;
      if (body.status && body.status !== "running") break;
    }
    if (signal.aborted) {
      out.textContent = "Stopped watching ingest. Indexing may still be running on the server.";
    }
    await loadSources(true);
  } catch (err) {
    out.textContent = isAbort(err) ? "Stopped watching ingest. Indexing may still be running on the server." : (err.message || "Ingest failed");
  } finally {
    setBusy(false);
  }
};

const resizeComposer = () => {
  questionEl.style.height = "auto";
  questionEl.style.height = Math.min(questionEl.scrollHeight, 160) + "px";
};

const applyTheme = (theme) => {
  document.documentElement.dataset.theme = theme;
  localStorage.setItem("cairn-theme", theme);
};

const savedChat = () => {
  try {
    return JSON.parse(localStorage.getItem(CHAT_KEY) || "{}");
  } catch (_) {
    return {};
  }
};

const persistChat = () => {
  localStorage.setItem(CHAT_KEY, JSON.stringify({ provider: $("provider").value, model: $("model").value }));
};

const fillModels = (providerID, wanted) => {
  const info = (chatCatalog.providers || []).find((p) => p.id === providerID) || { models: [], default_model: "" };
  const models = Array.isArray(info.models) ? info.models.slice() : [];
  const pick = wanted || info.default_model || models[0] || "";
  if (pick && !models.includes(pick)) models.unshift(pick);
  $("model").innerHTML = models.map((m) => '<option value="' + escapeHtml(m) + '">' + escapeHtml(m) + "</option>").join("");
  if (pick) $("model").value = pick;
};

const fillProviders = () => {
  const saved = savedChat();
  const providers = chatCatalog.providers || [];
  $("provider").innerHTML = providers.map((p) => {
    const label = p.ready ? p.id : p.id + " (not ready)";
    return '<option value="' + escapeHtml(p.id) + '">' + escapeHtml(label) + "</option>";
  }).join("");
  const ready = (id) => providers.some((p) => p.id === id && p.ready);
  let provider = "";
  if (ready(saved.provider)) provider = saved.provider;
  else if (ready(chatCatalog.provider)) provider = chatCatalog.provider;
  else {
    const firstReady = providers.find((p) => p.ready);
    provider = (firstReady && firstReady.id) || chatCatalog.provider || (providers[0] && providers[0].id) || "";
  }
  if (provider) $("provider").value = provider;
  fillModels($("provider").value, saved.provider === $("provider").value ? saved.model : "");
  persistChat();
};

const loadChatCatalog = async () => {
  try {
    const res = await fetch("/v1/chat", { headers: headers() });
    if (!res.ok) return;
    chatCatalog = await res.json();
    fillProviders();
  } catch (_) {}
};

$("provider").onchange = () => {
  fillModels($("provider").value, "");
  persistChat();
};
$("model").onchange = persistChat;
$("theme").onclick = () => {
  applyTheme(document.documentElement.dataset.theme === "dark" ? "light" : "dark");
};
$("new-chat").onclick = newChat;
$("toggle-side").onclick = () => {
  if (window.matchMedia("(max-width: 900px)").matches) document.body.classList.toggle("side-open");
  else document.body.classList.toggle("side-collapsed");
};
composer.addEventListener("submit", (e) => { e.preventDefault(); ask(); });
$("search").onclick = search;
$("stop").onclick = stopWork;
$("stop-status").onclick = stopWork;
$("sources").onclick = () => loadSources();
$("eval").onclick = loadEval;
$("ingest").onclick = ingest;
questionEl.addEventListener("input", resizeComposer);
questionEl.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.shiftKey) {
    e.preventDefault();
    ask();
    return;
  }
  if (e.key === "ArrowUp" && caretOnFirstLine() && recallPrompt(-1)) {
    e.preventDefault();
    return;
  }
  if (e.key === "ArrowDown" && promptIndex !== -1 && caretOnFirstLine() && recallPrompt(1)) {
    e.preventDefault();
  }
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && busy) {
    e.preventDefault();
    stopWork();
  }
});
window.addEventListener("pagehide", () => {
  unloading = true;
  persistThread(busy);
  if (abortCtl) abortCtl.abort();
});
try {
  const savedPrompts = JSON.parse(sessionStorage.getItem(PROMPT_KEY) || "[]");
  if (Array.isArray(savedPrompts)) promptHistory = savedPrompts.map((p) => String(p || "").trim()).filter(Boolean);
} catch (_) {}
restoreThread();
loadChatCatalog();
thread.addEventListener("click", (e) => {
  const btn = e.target.closest(".hint");
  if (!btn) return;
  questionEl.value = btn.dataset.q;
  resizeComposer();
  ask();
});
questionEl.focus();
