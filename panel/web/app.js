/* Xray-protect panel frontend (vanilla JS, no external deps) */
"use strict";

/* ============ helpers ============ */
const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

function esc(v) {
  return String(v ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

async function api(path, method = "GET", body) {
  const opts = { method, credentials: "same-origin", headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  if (res.status === 401) {
    showAuth(false);
    throw new Error("требуется вход");
  }
  let data = null;
  try { data = await res.json(); } catch (_) { /* non-json */ }
  if (!res.ok) {
    const msg = (data && data.error) || `ошибка HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

function toast(msg, type = "ok") {
  const el = document.createElement("div");
  el.className = `toast ${type}`;
  el.textContent = msg;
  $("#toasts").appendChild(el);
  setTimeout(() => el.remove(), 4200);
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast("Скопировано");
  } catch (_) {
    const ta = document.createElement("textarea");
    ta.value = text;
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
    toast("Скопировано");
  }
}

function fmtBytes(n) {
  if (!n) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0, v = Number(n);
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return `${v >= 100 || i === 0 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

function fmtUptime(sec) {
  sec = Math.max(0, Math.floor(sec || 0));
  const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60), s = sec % 60;
  if (d) return `${d}д ${h}ч`;
  if (h) return `${h}ч ${m}м`;
  if (m) return `${m}м ${s}с`;
  return `${s}с`;
}

/* ============ auth ============ */
function showAuth(setup) {
  $("#app").classList.add("hidden");
  $("#auth-screen").classList.remove("hidden");
  $("#setup-form").classList.toggle("hidden", !setup);
  $("#login-form").classList.toggle("hidden", !!setup);
  $("#auth-sub").textContent = setup ? "Первичная настройка" : "Панель управления";
}

function showApp() {
  $("#auth-screen").classList.add("hidden");
  $("#app").classList.remove("hidden");
}

async function boot() {
  let s;
  try { s = await api("/api/session"); } catch (_) { s = { setup: false, authed: false }; }
  if (s.setup) return showAuth(true);
  if (!s.authed) return showAuth(false);
  showApp();
  route();
}

$("#setup-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const p1 = $("#setup-pass").value, p2 = $("#setup-pass2").value;
  if (p1 !== p2) return toast("Пароли не совпадают", "err");
  try {
    await api("/api/setup", "POST", { password: p1 });
    toast("Администратор создан");
    showApp();
    route();
  } catch (err) { toast(err.message, "err"); }
});

$("#login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    await api("/api/login", "POST", { password: $("#login-pass").value });
    $("#login-pass").value = "";
    showApp();
    route();
  } catch (err) { toast(err.message, "err"); }
});

$("#btn-logout").addEventListener("click", async () => {
  try { await api("/api/logout", "POST", {}); } catch (_) {}
  showAuth(false);
});

/* ============ import (external config library) ============ */
let impState = { url: "", items: [] };
let impProto = "";

const IMP_EMOJI = { vless: "🛡️", vmess: "⚡", ss: "🔒", trojan: "🐍", hysteria2: "🌀" };

function impFlag(name) {
  const m = (name || "").match(/[\u{1F1E6}-\u{1F1FF}]{2}/u);
  return m ? m[0] : null;
}

async function loadImport() {
  try {
    impState = await api("/api/import");
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  if (!$("#imp-url").value) $("#imp-url").value = impState.url || "";
  renderImport();
}

function impFiltered() {
  const q = ($("#imp-search").value || "").toLowerCase().trim();
  return (impState.items || []).filter(
    (it) =>
      (!impProto || it.proto === impProto) &&
      (!q || (it.name || "").toLowerCase().includes(q) || (it.host || "").toLowerCase().includes(q))
  );
}

function renderImport() {
  const meta = $("#imp-meta");
  if (impState.url && impState.fetched_at) {
    const d = new Date(impState.fetched_at);
    meta.textContent = `Источник: ${impState.url} · обновлено ${d.toLocaleString()}`;
  } else {
    meta.textContent = "Ссылка ещё не загружалась.";
  }
  const all = impState.items || [];
  const list = impFiltered();
  $("#imp-count").textContent = `${list.length} / ${all.length}`;
  const grid = $("#imp-grid");
  if (!all.length) {
    grid.innerHTML =
      '<div class="muted imp-empty">Пока пусто — вставьте ссылку на список конфигов и нажмите «Загрузить»</div>';
    return;
  }
  if (!list.length) {
    grid.innerHTML = '<div class="muted imp-empty">Ничего не найдено</div>';
    return;
  }
  grid.innerHTML = list
    .slice(0, 600)
    .map((it) => {
      const idx = all.indexOf(it);
      const flag = impFlag(it.name);
      const tags = [it.security, it.transport].filter(Boolean);
      return `<div class="imp-card" data-imp-idx="${idx}" title="Нажмите, чтобы скопировать ссылку">
        <div class="imp-card-top">
          <span class="imp-ico">${flag || IMP_EMOJI[it.proto] || "🔗"}</span>
          <span class="proto-badge p-${esc(it.proto || "x")}">${esc((it.proto || "?").toUpperCase())}</span>
          <button class="btn small ghost imp-copy" data-imp-idx="${idx}" title="Скопировать">⧉</button>
        </div>
        <div class="imp-name">${esc(it.name || it.host || "без имени")}</div>
        <div class="imp-host">${esc(it.host || "")}${it.port ? ":" + esc(it.port) : ""}</div>
        <div class="imp-tags">${tags.map((t) => `<span>${esc(t)}</span>`).join("")}</div>
      </div>`;
    })
    .join("");
}

$("#btn-imp-load").addEventListener("click", async () => {
  const url = $("#imp-url").value.trim();
  if (!url) return toast("Вставьте ссылку на список конфигов", "err");
  const btn = $("#btn-imp-load");
  btn.disabled = true;
  btn.textContent = "⏳ Загрузка…";
  try {
    const st = await api("/api/import", "POST", { url });
    impState = st;
    renderImport();
    toast(`Импортировано конфигов: ${st.items.length}`, "ok");
  } catch (e) {
    toast(e.message, "err");
  } finally {
    btn.disabled = false;
    btn.textContent = "Загрузить";
  }
});

$("#btn-imp-copyall").addEventListener("click", () => {
  const list = impFiltered();
  if (!list.length) return toast("Нечего копировать", "err");
  copyText(list.map((i) => i.raw).join("\n"));
  toast(`Скопировано ссылок: ${list.length}`, "ok");
});

$("#btn-imp-clear").addEventListener("click", async () => {
  if (!confirm("Очистить список импортированных конфигов?")) return;
  try {
    impState = await api("/api/import", "DELETE");
    $("#imp-url").value = "";
    $("#imp-search").value = "";
    renderImport();
    toast("Список очищен", "ok");
  } catch (e) {
    toast(e.message, "err");
  }
});

$("#imp-search").addEventListener("input", renderImport);

$("#imp-chips").addEventListener("click", (e) => {
  const b = e.target.closest(".chip");
  if (!b) return;
  impProto = b.dataset.proto || "";
  $$("#imp-chips .chip").forEach((c) => c.classList.toggle("active", c === b));
  renderImport();
});

$("#imp-grid").addEventListener("click", (e) => {
  const el = e.target.closest("[data-imp-idx]");
  if (!el) return;
  const it = impState.items[+el.dataset.impIdx];
  if (it) {
    copyText(it.raw);
    toast("Ссылка скопирована", "ok");
  }
});

/* ============ router ============ */
const routes = ["dashboard", "inbounds", "import", "logs", "config", "settings"];
let timers = [];

function clearTimers() { timers.forEach(clearInterval); timers = []; }

function route() {
  const name = (location.hash.replace(/^#\//, "") || "dashboard").split("?")[0];
  const route = routes.includes(name) ? name : "dashboard";
  clearTimers();
  $$(".view").forEach((v) => v.classList.add("hidden"));
  $(`#view-${route}`).classList.remove("hidden");
  $$("#nav a").forEach((a) => a.classList.toggle("active", a.dataset.route === route));
  if (route === "dashboard") { loadDashboard(); timers.push(setInterval(loadDashboard, 8000)); }
  if (route === "inbounds") loadInbounds();
  if (route === "import") loadImport();
  if (route === "logs") { loadLogs(); timers.push(setInterval(() => { if ($("#logs-follow").checked) loadLogs(); }, 3000)); }
  if (route === "config") loadConfig();
  if (route === "settings") loadSettings();
}

window.addEventListener("hashchange", route);

/* ============ core control ============ */
async function coreAction(action) {
  try {
    const r = await api(`/api/core/${action}`, "POST", {});
    toast(`Ядро: ${r.core.running ? "запущено" : "остановлено"}`);
    updateCorePill(r.core);
    if (location.hash.includes("dashboard")) loadDashboard();
  } catch (err) { toast(err.message, "err"); }
}
$("#btn-core-start").addEventListener("click", () => coreAction("start"));
$("#btn-core-stop").addEventListener("click", () => coreAction("stop"));
$("#btn-core-restart").addEventListener("click", () => coreAction("restart"));

function updateCorePill(core) {
  const dot = $("#core-dot"), text = $("#core-text");
  if (!core) { dot.className = "dot"; text.textContent = "…"; return; }
  if (core.running) {
    dot.className = "dot on";
    text.textContent = `ядро ${core.version} · ${fmtUptime(core.uptime)}`;
  } else if (core.last_error) {
    dot.className = "dot err";
    text.textContent = "ошибка запуска";
    text.title = core.last_error;
  } else {
    dot.className = "dot";
    text.textContent = "ядро остановлено";
  }
}

/* ============ dashboard ============ */
async function loadDashboard() {
  let d;
  try { d = await api("/api/dashboard"); } catch (_) { return; }
  updateCorePill(d.core);
  $("#c-core").textContent = d.core.running ? "Онлайн" : (d.core.last_error ? "Ошибка" : "Офлайн");
  $("#c-core-sub").textContent = d.core.running
    ? `версия ${d.core.version} · аптайм ${fmtUptime(d.core.uptime)}`
    : (d.core.last_error || "запустите ядро кнопкой выше");
  $("#c-inbounds").textContent = d.counts.inbounds;
  $("#c-clients").textContent = d.counts.clients;
  $("#c-traffic").textContent = fmtBytes(d.total_up + d.total_down);
  $("#c-up").textContent = "↑ " + fmtBytes(d.total_up);
  $("#c-down").textContent = "↓ " + fmtBytes(d.total_down);
  $("#panel-version").textContent = `panel v${d.panel_version} · core ${d.core.version}`;
  $("#sub-url").value = location.origin + d.sub_url;

  const tbody = $("#traffic-table tbody");
  if (!d.traffic || d.traffic.length === 0) {
    tbody.innerHTML = `<tr><td colspan="3" class="muted">нет данных — трафик появится после подключений</td></tr>`;
  } else {
    tbody.innerHTML = d.traffic.map((t) => `<tr>
      <td><span class="tag-chip">${esc(t.tag)}</span></td>
      <td>${fmtBytes(t.uplink)}</td>
      <td>${fmtBytes(t.downlink)}</td>
    </tr>`).join("");
  }
}

/* ============ inbounds ============ */
async function loadInbounds() {
  let d;
  try { d = await api("/api/inbounds"); } catch (_) { return; }
  const tbody = $("#inbounds-table tbody");
  if (!d.inbounds.length) {
    tbody.innerHTML = `<tr><td colspan="5" class="muted">инбаундов нет — создайте первый</td></tr>`;
    return;
  }
  tbody.innerHTML = d.inbounds.map((ib) => {
    const clients = (ib.settings && ib.settings.clients) ? ib.settings.clients.length
      : (ib.settings && ib.settings.accounts) ? ib.settings.accounts.length
      : (ib.settings && ib.settings.password) ? 1 : 0;
    const tag = ib.tag || "";
    return `<tr>
      <td><span class="tag-chip">${esc(tag)}</span></td>
      <td><span class="proto-chip">${esc(ib.protocol)}</span></td>
      <td>${esc(String(ib.port))}${ib.listen ? ` <span class="muted">on ${esc(ib.listen)}</span>` : ""}</td>
      <td>${clients}</td>
      <td class="actions-cell">
        <button class="btn small" data-act="links" data-tag="${esc(tag)}">🔗 Ссылки</button>
        <button class="btn small" data-act="edit" data-tag="${esc(tag)}">✏️</button>
        <button class="btn small danger" data-act="del" data-tag="${esc(tag)}">🗑</button>
      </td>
    </tr>`;
  }).join("");
}

$("#inbounds-table").addEventListener("click", async (e) => {
  const btn = e.target.closest("button[data-act]");
  if (!btn) return;
  const tag = btn.dataset.tag;
  if (btn.dataset.act === "links") return openLinksModal(tag);
  if (btn.dataset.act === "del") {
    if (!confirm(`Удалить инбаунд «${tag}»?`)) return;
    try { await api(`/api/inbounds/${encodeURIComponent(tag)}`, "DELETE"); toast("Инбаунд удалён"); loadInbounds(); }
    catch (err) { toast(err.message, "err"); }
  }
  if (btn.dataset.act === "edit") {
    try {
      const d = await api("/api/inbounds");
      const ib = d.inbounds.find((x) => x.tag === tag);
      if (ib) openInboundModal(ib);
    } catch (err) { toast(err.message, "err"); }
  }
});

$("#btn-inbound-new").addEventListener("click", () => openInboundModal(null));

/* ---- links modal ---- */
async function openLinksModal(tag) {
  try {
    const row = await api(`/api/inbounds/${encodeURIComponent(tag)}/links`);
    let body;
    if (!row.links || row.links.length === 0) {
      body = `<p class="muted">${esc(row.note || "нет данных")}</p>`;
    } else {
      body = `<div class="links-list">${row.links.map((l) => `
        <div class="link-item">
          <span class="link-email">${esc(l.email || row.tag)}</span>
          <input readonly value="${esc(l.link)}">
          <button class="btn small" data-copy-text="${esc(l.link)}">⧉</button>
        </div>`).join("")}</div>
        <p class="muted small">Протокол: ${esc(row.protocol)} · порт ${esc(row.port)} · адрес из настроек панели</p>`;
    }
    openModal(`<h3>Ссылки — ${esc(tag)}</h3>${body}
      <div class="modal-foot"><button class="btn" data-close>Закрыть</button></div>`);
    $$("#modal-root [data-copy-text]").forEach((b) =>
      b.addEventListener("click", () => copyText(b.dataset.copyText)));
  } catch (err) { toast(err.message, "err"); }
}

/* ---- inbound create/edit modal ---- */
const PROTOCOLS = ["vless", "vmess", "trojan", "shadowsocks", "socks", "http"];

function openInboundModal(existing) {
  const f = {
    _origTag: existing ? (existing.tag || "") : "",
    protocol: existing ? existing.protocol : "vless",
    tag: existing ? existing.tag : "",
    port: existing ? existing.port : "",
    listen: existing ? (existing.listen || "") : "",
    clients: [],
    network: "tcp", security: "none",
    ws_path: "/", ws_host: "",
    tls_sni: "", tls_cert: "", tls_key: "",
    reality_priv: "", reality_pub: "", reality_sni: "", reality_shortid: "",
    reality_target: "www.microsoft.com:443",
    ss_method: "chacha20-ietf-poly1305", ss_password: "",
    socks_auth: "noauth", user: "", pass: "",
    flow: "xtls-rprx-vision",
  };
  if (existing) {
    const st = existing.settings || {};
    const ss = existing.streamSettings || {};
    f.network = ss.network || "tcp";
    f.security = ss.security || "none";
    if (ss.wsSettings) {
      f.ws_path = ss.wsSettings.path || "/";
      f.ws_host = (ss.wsSettings.headers && ss.wsSettings.headers.Host) || ss.wsSettings.host || "";
    }
    if (ss.tlsSettings) {
      f.tls_sni = ss.tlsSettings.serverName || "";
      const cert = (ss.tlsSettings.certificates || [])[0] || {};
      f.tls_cert = cert.certificateFile || "";
      f.tls_key = cert.keyFile || "";
    }
    if (ss.realitySettings) {
      f.reality_priv = ss.realitySettings.privateKey || "";
      f.reality_sni = (ss.realitySettings.serverNames || []).join(", ");
      f.reality_shortid = (ss.realitySettings.shortIds || [""])[0] || "";
      f.reality_target = ss.realitySettings.dest || f.reality_target;
    }
    if (existing.protocol === "vless") {
      f.clients = (st.clients || []).map((c) => ({
        email: c.email || "", id: c.id || "", flow: c.flow || "", password: "",
      }));
    } else if (existing.protocol === "vmess") {
      f.clients = (st.clients || []).map((c) => ({
        email: c.email || "", id: c.id || "", alterId: c.alterId ?? 0, password: "",
      }));
    } else if (existing.protocol === "trojan") {
      f.clients = (st.clients || []).map((c) => ({
        email: c.email || "", password: c.password || "", id: "",
      }));
    }
    if (existing.protocol === "shadowsocks") {
      f.ss_method = st.method || f.ss_method;
      f.ss_password = st.password || "";
    }
    if (existing.protocol === "socks") {
      f.socks_auth = st.auth || "noauth";
      const acc = (st.accounts || [])[0] || {};
      f.user = acc.user || ""; f.pass = acc.pass || "";
    }
    if (existing.protocol === "http") {
      const acc = (st.accounts || [])[0] || {};
      f.user = acc.user || ""; f.pass = acc.pass || "";
    }
  }
  renderInboundModal(f, existing != null);
}

function renderInboundModal(f, isEdit) {
  const needsClients = ["vless", "vmess", "trojan"].includes(f.protocol);
  const html = `
  <h3>${isEdit ? "Редактирование" : "Новый"} инбаунд</h3>
  <div class="form-grid">
    <label>Протокол
      <select id="f-protocol">${PROTOCOLS.map((p) =>
        `<option value="${p}" ${p === f.protocol ? "selected" : ""}>${p}</option>`).join("")}</select>
    </label>
    <label>Tag <input type="text" id="f-tag" value="${esc(f.tag)}" placeholder="например vless-443"></label>
    <label>Порт <input type="number" id="f-port" min="1" max="65535" value="${esc(f.port)}" placeholder="443"></label>
    <label>Listen (необяз.) <input type="text" id="f-listen" value="${esc(f.listen)}" placeholder="0.0.0.0"></label>
  </div>

  <div id="clients-block" class="${needsClients ? "" : "hidden"}">
    <fieldset class="fieldset"><legend>Клиенты</legend>
      <div id="clients-rows"></div>
      <button type="button" class="btn small" id="btn-add-client">＋ клиент</button>
    </fieldset>
  </div>

  <div id="ss-block" class="${f.protocol === "shadowsocks" ? "" : "hidden"}">
    <fieldset class="fieldset"><legend>Shadowsocks</legend>
      <div class="form-grid">
        <label>Метод шифрования
          <select id="f-ss-method">
            ${["chacha20-ietf-poly1305", "aes-256-gcm", "aes-128-gcm", "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm"]
              .map((m) => `<option ${m === f.ss_method ? "selected" : ""}>${m}</option>`).join("")}
          </select>
        </label>
        <label>Пароль
          <div class="row" style="margin-top:5px">
            <input type="text" id="f-ss-pass" value="${esc(f.ss_password)}" style="flex:1">
            <button type="button" class="btn small" id="gen-ss-pass">🎲</button>
          </div>
        </label>
      </div>
    </fieldset>
  </div>

  <div id="accounts-block" class="${["socks", "http"].includes(f.protocol) ? "" : "hidden"}">
    <fieldset class="fieldset"><legend>Доступ</legend>
      <div class="form-grid">
        ${f.protocol === "socks" ? `<label>Режим
          <select id="f-socks-auth">
            <option value="noauth" ${f.socks_auth === "noauth" ? "selected" : ""}>без авторизации</option>
            <option value="userpass" ${f.socks_auth === "userpass" ? "selected" : ""}>логин/пароль</option>
          </select></label>` : ""}
        <label>Логин <input type="text" id="f-user" value="${esc(f.user)}"></label>
        <label>Пароль <input type="text" id="f-pass" value="${esc(f.pass)}"></label>
      </div>
    </fieldset>
  </div>

  <div id="transport-block" class="${needsClients ? "" : "hidden"}">
    <fieldset class="fieldset"><legend>Транспорт</legend>
      <div class="form-grid">
        <label>Сетевой режим
          <select id="f-network">
            <option value="tcp" ${f.network === "tcp" ? "selected" : ""}>TCP</option>
            <option value="ws" ${f.network === "ws" ? "selected" : ""}>WebSocket</option>
          </select>
        </label>
        <label>Безопасность
          <select id="f-security">
            <option value="none" ${f.security === "none" ? "selected" : ""}>нет</option>
            <option value="tls" ${f.security === "tls" ? "selected" : ""}>TLS</option>
            ${f.protocol === "vless" ? `<option value="reality" ${f.security === "reality" ? "selected" : ""}>REALITY</option>` : ""}
          </select>
        </label>
      </div>

      <div id="ws-fields" class="${f.network === "ws" ? "" : "hidden"}">
        <div class="form-grid">
          <label>Path <input type="text" id="f-ws-path" value="${esc(f.ws_path)}"></label>
          <label>Host-заголовок <input type="text" id="f-ws-host" value="${esc(f.ws_host)}" placeholder="example.com"></label>
        </div>
      </div>

      <div id="tls-fields" class="${f.security === "tls" ? "" : "hidden"}">
        <div class="form-grid">
          <label>SNI (serverName) <input type="text" id="f-tls-sni" value="${esc(f.tls_sni)}" placeholder="example.com"></label>
          <label>Файл сертификата <input type="text" id="f-tls-cert" value="${esc(f.tls_cert)}" placeholder="/etc/xray/cert.pem"></label>
          <label>Файл ключа <input type="text" id="f-tls-key" value="${esc(f.tls_key)}" placeholder="/etc/xray/key.pem"></label>
        </div>
      </div>

      <div id="reality-fields" class="${f.security === "reality" ? "" : "hidden"}">
        <div class="form-grid">
          <label>privateKey
            <div class="row" style="margin-top:5px">
              <input type="text" id="f-reality-priv" value="${esc(f.reality_priv)}" style="flex:1" placeholder="base64 RawURL">
              <button type="button" class="btn small" id="gen-reality">🎲 Ключ</button>
            </div>
          </label>
          <label>publicKey (для ссылок)
            <input type="text" id="f-reality-pub" value="${esc(f.reality_pub)}" readonly placeholder="нажмите «Ключ»">
          </label>
          <label>serverNames (через запятую)
            <input type="text" id="f-reality-sni" value="${esc(f.reality_sni)}" placeholder="www.microsoft.com, www.apple.com">
          </label>
          <label>shortId
            <div class="row" style="margin-top:5px">
              <input type="text" id="f-reality-sid" value="${esc(f.reality_shortid)}" style="flex:1" placeholder="8 hex">
              <button type="button" class="btn small" id="gen-sid">🎲</button>
            </div>
          </label>
          <label>dest (fallback-цель)
            <input type="text" id="f-reality-dest" value="${esc(f.reality_target)}" placeholder="www.microsoft.com:443">
          </label>
        </div>
      </div>
    </fieldset>
  </div>

  <div class="modal-foot">
    <button class="btn" data-close>Отмена</button>
    <button class="btn primary" id="btn-save-inbound">${isEdit ? "💾 Сохранить" : "＋ Создать"}</button>
  </div>`;

  openModal(html);
  renderClientRows(f);

  const refresh = () => {
    f.protocol = $("#f-protocol").value;
    const nc = ["vless", "vmess", "trojan"].includes(f.protocol);
    $("#clients-block").classList.toggle("hidden", !nc);
    $("#transport-block").classList.toggle("hidden", !nc);
    $("#ss-block").classList.toggle("hidden", f.protocol !== "shadowsocks");
    $("#accounts-block").classList.toggle("hidden", !["socks", "http"].includes(f.protocol));
    if (nc) {
      const sec = $("#f-security");
      const hasReality = sec.querySelector('option[value="reality"]');
      if (f.protocol !== "vless" && hasReality) sec.querySelector('option[value="reality"]').remove();
      if (f.protocol === "vless" && !hasReality) {
        sec.insertAdjacentHTML("beforeend", '<option value="reality">REALITY</option>');
      }
    }
  };
  $("#f-protocol").addEventListener("change", () => { collectModal(f); refresh(); renderInboundModal(f, isEdit); });
  $("#f-network").addEventListener("change", () => {
    $("#ws-fields").classList.toggle("hidden", $("#f-network").value !== "ws");
  });
  $("#f-security").addEventListener("change", () => {
    const v = $("#f-security").value;
    $("#tls-fields").classList.toggle("hidden", v !== "tls");
    $("#reality-fields").classList.toggle("hidden", v !== "reality");
  });
  $("#btn-add-client").addEventListener("click", () => {
    collectModal(f);
    f.clients.push(newClient(f.protocol));
    renderClientRows(f);
  });
  const genBtn = (id, fn) => { const b = $(id); if (b) b.addEventListener("click", fn); };
  genBtn("#gen-ss-pass", async () => { $("#f-ss-pass").value = await gen("password"); });
  genBtn("#gen-sid", async () => { $("#f-reality-sid").value = await gen("shortid"); });
  genBtn("#gen-reality", async () => {
    try {
      const r = await api("/api/generate?kind=reality");
      $("#f-reality-priv").value = r.private;
      $("#f-reality-pub").value = r.public;
      toast("Пара ключей сгенерирована");
    } catch (err) { toast(err.message, "err"); }
  });
  $("#btn-save-inbound").addEventListener("click", () => saveInbound(f, isEdit));
  refresh();
}

function newClient(protocol) {
  if (protocol === "trojan") return { email: "", password: "", id: "" };
  if (protocol === "vmess") return { email: "", id: "", alterId: 0, password: "" };
  return { email: "", id: "", flow: "xtls-rprx-vision", password: "" };
}

async function gen(kind) {
  const r = await api(`/api/generate?kind=${kind}`);
  return r.value;
}

function renderClientRows(f) {
  const box = $("#clients-rows");
  if (!box) return;
  if (f.clients.length === 0) {
    box.innerHTML = `<div class="muted small" style="margin-bottom:8px">клиентов нет — добавьте</div>`;
    return;
  }
  box.innerHTML = f.clients.map((c, i) => {
    const p = f.protocol;
    if (p === "trojan") {
      return `<div class="client-row" data-i="${i}">
        <label>Email <input type="text" data-k="email" value="${esc(c.email)}" placeholder="user1"></label>
        <label>Пароль
          <div class="row" style="margin-top:5px">
            <input type="text" data-k="password" value="${esc(c.password)}" style="flex:1">
            <button type="button" class="btn small" data-gen-pass>🎲</button>
          </div>
        </label>
        <button type="button" class="btn small danger" data-del>✕</button>
      </div>`;
    }
    if (p === "vmess") {
      return `<div class="client-row" data-i="${i}">
        <label>Email <input type="text" data-k="email" value="${esc(c.email)}" placeholder="user1"></label>
        <label>ID (UUID)
          <div class="row" style="margin-top:5px">
            <input type="text" data-k="id" value="${esc(c.id)}" style="flex:1">
            <button type="button" class="btn small" data-gen-uuid>🎲</button>
          </div>
        </label>
        <label>alterId <input type="number" data-k="alterId" value="${esc(c.alterId ?? 0)}" min="0"></label>
        <button type="button" class="btn small danger" data-del>✕</button>
      </div>`;
    }
    return `<div class="client-row" data-i="${i}">
      <label>Email <input type="text" data-k="email" value="${esc(c.email)}" placeholder="user1"></label>
      <label>ID (UUID)
        <div class="row" style="margin-top:5px">
          <input type="text" data-k="id" value="${esc(c.id)}" style="flex:1">
          <button type="button" class="btn small" data-gen-uuid>🎲</button>
        </div>
      </label>
      <label>Flow
        <select data-k="flow">
          <option value="" ${!c.flow ? "selected" : ""}>нет</option>
          <option value="xtls-rprx-vision" ${c.flow === "xtls-rprx-vision" ? "selected" : ""}>xtls-rprx-vision</option>
        </select>
      </label>
      <button type="button" class="btn small danger" data-del>✕</button>
    </div>`;
  }).join("");

  box.querySelectorAll(".client-row").forEach((row) => {
    const i = Number(row.dataset.i);
    row.querySelectorAll("[data-k]").forEach((inp) => {
      inp.addEventListener("change", () => {
        collectModalValues(box.closest(".modal"));
        const k = inp.dataset.k;
        f.clients[i][k] = k === "alterId" ? Number(inp.value) : inp.value;
      });
    });
    const del = row.querySelector("[data-del]");
    if (del) del.addEventListener("click", () => { collectModal(f); f.clients.splice(i, 1); renderClientRows(f); });
    const gu = row.querySelector("[data-gen-uuid]");
    if (gu) gu.addEventListener("click", async () => {
      const v = await gen("uuid");
      row.querySelector('[data-k="id"]').value = v;
      f.clients[i].id = v;
    });
    const gp = row.querySelector("[data-gen-pass]");
    if (gp) gp.addEventListener("click", async () => {
      const v = await gen("password");
      row.querySelector('[data-k="password"]').value = v;
      f.clients[i].password = v;
    });
  });
}

// re-read simple modal fields into f (before protocol switch / save)
function collectModal(f) {
  const g = (id) => { const el = $(id); return el ? el.value : ""; };
  f.protocol = g("#f-protocol") || f.protocol;
  f.tag = g("#f-tag");
  f.port = g("#f-port");
  f.listen = g("#f-listen");
  if ($("#f-network")) f.network = $("#f-network").value;
  if ($("#f-security")) f.security = $("#f-security").value;
  if ($("#f-ws-path")) { f.ws_path = g("#f-ws-path"); f.ws_host = g("#f-ws-host"); }
  if ($("#f-tls-sni")) { f.tls_sni = g("#f-tls-sni"); f.tls_cert = g("#f-tls-cert"); f.tls_key = g("#f-tls-key"); }
  if ($("#f-reality-priv")) {
    f.reality_priv = g("#f-reality-priv"); f.reality_pub = g("#f-reality-pub");
    f.reality_sni = g("#f-reality-sni"); f.reality_shortid = g("#f-reality-sid");
    f.reality_target = g("#f-reality-dest");
  }
  if ($("#f-ss-method")) { f.ss_method = g("#f-ss-method"); f.ss_password = g("#f-ss-pass"); }
  if ($("#f-socks-auth")) f.socks_auth = $("#f-socks-auth").value;
  if ($("#f-user")) { f.user = g("#f-user"); f.pass = g("#f-pass"); }
  // clients from DOM
  const box = $("#clients-rows");
  if (box) {
    box.querySelectorAll(".client-row").forEach((row) => {
      const i = Number(row.dataset.i);
      if (!f.clients[i]) return;
      row.querySelectorAll("[data-k]").forEach((inp) => {
        const k = inp.dataset.k;
        f.clients[i][k] = k === "alterId" ? Number(inp.value) : inp.value;
      });
    });
  }
}
function collectModalValues(modal) { /* inputs update f via listeners */ }

function buildInbound(f) {
  const inb = { protocol: f.protocol, port: Number(f.port), tag: f.tag.trim() };
  if (f.listen.trim()) inb.listen = f.listen.trim();
  switch (f.protocol) {
    case "vless":
      inb.settings = {
        decryption: "none",
        clients: f.clients.map((c) => {
          const cl = { id: c.id.trim(), email: (c.email || "").trim() || c.id.slice(0, 8) };
          if (c.flow) cl.flow = c.flow;
          return cl;
        }),
      };
      break;
    case "vmess":
      inb.settings = {
        clients: f.clients.map((c) => ({
          id: c.id.trim(), email: (c.email || "").trim() || c.id.slice(0, 8),
          alterId: Number(c.alterId || 0), security: "auto",
        })),
      };
      break;
    case "trojan":
      inb.settings = {
        clients: f.clients.map((c) => ({
          password: c.password, email: (c.email || "").trim() || "client",
        })),
      };
      break;
    case "shadowsocks":
      inb.settings = { method: f.ss_method, password: f.ss_password };
      break;
    case "socks":
      inb.settings = f.socks_auth === "userpass"
        ? { auth: "userpass", accounts: [{ user: f.user, pass: f.pass }], udp: true }
        : { auth: "noauth", udp: true };
      break;
    case "http":
      inb.settings = f.user ? { accounts: [{ user: f.user, pass: f.pass }] } : { accounts: [] };
      break;
  }
  if (["vless", "vmess", "trojan"].includes(f.protocol)) {
    const s = { network: f.network };
    if (f.network === "ws") {
      s.wsSettings = { path: f.ws_path || "/ws" };
      if (f.ws_host) s.wsSettings.headers = { Host: f.ws_host };
    }
    if (f.security === "tls") {
      s.security = "tls";
      s.tlsSettings = { certificates: [{ certificateFile: f.tls_cert, keyFile: f.tls_key }] };
      if (f.tls_sni) s.tlsSettings.serverName = f.tls_sni;
    } else if (f.security === "reality") {
      s.security = "reality";
      s.realitySettings = {
        privateKey: f.reality_priv,
        serverNames: f.reality_sni.split(",").map((x) => x.trim()).filter(Boolean),
        shortIds: [f.reality_shortid || ""],
        dest: f.reality_target || "www.microsoft.com:443",
        show: false,
      };
    }
    inb.streamSettings = s;
  }
  return inb;
}

async function saveInbound(f, isEdit) {
  collectModal(f);
  if (!f.tag.trim()) return toast("Укажите tag", "err");
  if (!f.port || Number(f.port) < 1) return toast("Укажите корректный порт", "err");
  const needsClients = ["vless", "vmess", "trojan"].includes(f.protocol);
  if (needsClients) {
    if (f.clients.length === 0) return toast("Добавьте хотя бы одного клиента", "err");
    for (const c of f.clients) {
      if (f.protocol !== "trojan" && !c.id.trim()) return toast("Каждому клиенту нужен UUID", "err");
      if (f.protocol === "trojan" && !c.password) return toast("Каждому клиенту нужен пароль", "err");
    }
    if (f.security === "tls" && (!f.tls_cert || !f.tls_key)) return toast("Укажите сертификат и ключ", "err");
    if (f.security === "reality") {
      if (!f.reality_priv) return toast("Сгенерируйте или введите privateKey", "err");
      if (!f.reality_sni.trim()) return toast("Укажите serverNames", "err");
    }
  }
  if (f.protocol === "shadowsocks" && !f.ss_password) return toast("Укажите пароль SS", "err");

  const inb = buildInbound(f);
  try {
    if (isEdit) {
      const origTag = f._origTag || f.tag;
      await api(`/api/inbounds/${encodeURIComponent(origTag)}`, "PUT", { inbound: inb });
      toast("Инбаунд обновлён");
    } else {
      await api("/api/inbounds", "POST", { inbound: inb });
      toast("Инбаунд создан");
    }
    closeModal();
    loadInbounds();
  } catch (err) { toast(err.message, "err"); }
}

/* ============ logs ============ */
async function loadLogs() {
  try {
    const d = await api("/api/logs?n=500");
    const pre = $("#logs-out");
    const follow = $("#logs-follow").checked;
    const atBottom = pre.scrollHeight - pre.scrollTop - pre.clientHeight < 30;
    pre.textContent = (d.lines || []).join("\n") || "(пусто)";
    if (follow && atBottom) pre.scrollTop = pre.scrollHeight;
  } catch (_) {}
}
$("#btn-logs-refresh").addEventListener("click", loadLogs);

/* ============ config ============ */
async function loadConfig() {
  try {
    const d = await api("/api/config");
    $("#cfg-editor").value = d.config;
    $("#cfg-status").textContent = "Загружено из data/config.json";
  } catch (err) { toast(err.message, "err"); }
}
$("#btn-cfg-check").addEventListener("click", async () => {
  try {
    await api("/api/config", "POST", { config: $("#cfg-editor").value, dry_run: true });
    $("#cfg-status").textContent = "✓ Конфигурация валидна";
    toast("Конфигурация валидна");
  } catch (err) {
    $("#cfg-status").textContent = "✗ " + err.message;
    toast(err.message, "err");
  }
});
$("#btn-cfg-apply").addEventListener("click", async () => {
  if (!confirm("Применить конфигурацию? Ядро будет перезапущено.")) return;
  try {
    await api("/api/config", "POST", { config: $("#cfg-editor").value });
    toast("Конфигурация применена");
    $("#cfg-status").textContent = "✓ Применено " + new Date().toLocaleTimeString();
  } catch (err) { toast(err.message, "err"); }
});
$("#btn-cfg-reload").addEventListener("click", loadConfig);

/* ============ settings ============ */
async function loadSettings() {
  try {
    const d = await api("/api/settings");
    $("#s-listen").value = d.listen;
    $("#s-addr").value = d.server_addr;
    $("#s-autostart").checked = d.autostart_core;
    $("#s-loglevel").value = d.loglevel;
    $("#s-suburl").value = location.origin + "/sub/" + d.sub_token;
    $("#s-panelver").textContent = d.panel_version;
    $("#s-datadir").textContent = d.data_dir;
    $("#settings-note").textContent = "";
  } catch (err) { toast(err.message, "err"); }
}
$("#btn-settings-save").addEventListener("click", async () => {
  try {
    const r = await api("/api/settings", "PUT", {
      listen: $("#s-listen").value.trim(),
      server_addr: $("#s-addr").value.trim(),
      autostart_core: $("#s-autostart").checked,
      loglevel: $("#s-loglevel").value,
    });
    $("#settings-note").textContent = r.note || "Сохранено ✓";
    toast("Настройки сохранены");
    if (r.sub_url) $("#s-suburl").value = location.origin + r.sub_url;
  } catch (err) { toast(err.message, "err"); }
});
$("#btn-sub-rotate").addEventListener("click", async () => {
  if (!confirm("Сгенерировать новый токен подписки? Старый перестанет работать.")) return;
  try {
    const r = await api("/api/settings", "PUT", { rotate_sub_token: true });
    $("#s-suburl").value = location.origin + r.sub_url;
    toast("Токен обновлён");
  } catch (err) { toast(err.message, "err"); }
});
$("#btn-pass-change").addEventListener("click", async () => {
  const cur = $("#s-curpass").value, nw = $("#s-newpass").value;
  if (!nw || nw.length < 8) return toast("Новый пароль — минимум 8 символов", "err");
  try {
    await api("/api/settings", "PUT", { current_password: cur, new_password: nw });
    $("#s-curpass").value = ""; $("#s-newpass").value = "";
    toast("Пароль изменён");
  } catch (err) { toast(err.message, "err"); }
});

/* ============ modal infra ============ */
function openModal(html) {
  const root = $("#modal-root");
  root.innerHTML = `<div class="modal-overlay"><div class="modal">${html}</div></div>`;
  root.dataset.origTag = "";
  root.querySelector(".modal-overlay").addEventListener("click", (e) => {
    if (e.target.classList.contains("modal-overlay")) closeModal();
  });
  root.querySelectorAll("[data-close]").forEach((b) => b.addEventListener("click", closeModal));
}
function closeModal() { $("#modal-root").innerHTML = ""; }

/* ============ global copy buttons ============ */
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-copy]");
  if (b) {
    const src = document.querySelector(b.dataset.copy);
    if (src) copyText(src.value || src.textContent);
  }
});

/* ============ init ============ */
if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js").catch(() => {});
}
boot();
