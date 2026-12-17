import { Call, Events } from "/wails/runtime.js";

// Go methods of the App service.
const go = new Proxy({}, { get: (_, name) => (...args) => Call.ByName(`main.App.${name}`, ...args) });

const $ = (id) => document.getElementById(id);

// Device names and file names come from the network: build the DOM with
// textContent only, never innerHTML.
function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") e.className = v;
    else if (k === "text") e.textContent = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat()) if (c != null) e.append(c);
  return e;
}

function human(n) {
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? n : n.toFixed(n < 10 ? 1 : 0)) + " " + u[i];
}

// Shows a received file relative to the download folder.
function relPath(f, dir) {
  if (dir && f.startsWith(dir) && /[\\/]/.test(f[dir.length])) return f.slice(dir.length + 1);
  return f;
}

function plural(n, one, many) { return `${n} ${n === 1 ? one : many}`; }

let toastTimer;
function toast(msg, isErr = false) {
  const t = $("toast");
  t.textContent = msg;
  t.className = "toast" + (isErr ? " err" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.add("hidden"), isErr ? 6000 : 3000);
}

async function attempt(fn) {
  try { return await fn(); } catch (e) { toast(String(e?.message ?? e), true); }
}

// ---------- info / header ----------

let info = null;

async function loadInfo() {
  info = await go.Info();
  $("my-name").textContent = info.name;
  const where = info.addresses.length ? info.addresses.join(", ") : "nessuna rete";
  $("my-status").textContent = `Pronto a ricevere · ${where}` + (info.port !== 40818 ? ` · porta ${info.port}` : "");
  const w = $("warnings");
  w.replaceChildren(...(info.warnings || []).map((m) => el("div", { class: "banner warn", text: "⚠ " + m })));
}

// ---------- devices ----------

const OS_ICONS = {
  osx: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M1.5 19.5h21"/></svg>',
  windows: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M3 5.5 10.5 4.4v7.1H3zM11.5 4.3 21 3v8.5h-9.5zM3 12.5h7.5v7.1L3 18.5zM11.5 12.5H21V21l-9.5-1.3z"/></svg>',
  linux: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="13" rx="1.5"/><path d="m7 9 2.5 2L7 13M12 13h4M8 20h8"/></svg>',
  android: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="6" y="2.5" width="12" height="19" rx="2"/><path d="M10.5 18.5h3"/></svg>',
  "": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.5 2.6 2.5 14.4 0 17M12 3.5c-2.5 2.6-2.5 14.4 0 17"/></svg>',
};
const OS_LABEL = { osx: "Mac", windows: "Windows", linux: "Linux", android: "Android" };

let peers = [];
let pendingFiles = null; // files dropped outside a device, waiting for a target

function osIcon(os) {
  const span = el("span", { class: "os-icon" });
  // Static markup from OS_ICONS only; os comes from the network and is only used as a key.
  span.innerHTML = OS_ICONS[Object.hasOwn(OS_ICONS, os) ? os : ""];
  return span;
}

function renderPeers() {
  const box = $("peers");
  if (!peers.length) {
    box.replaceChildren(el("div", { class: "empty" },
      el("b", { text: "Nessun dispositivo trovato" }),
      "Apri NitroShare o NitroGo sull'altro computer. Se non compare entro qualche secondo, " +
      "il firewall o il router potrebbe bloccare la ricerca: aggiungilo con il suo indirizzo IP qui sopra."));
    return;
  }
  box.replaceChildren(...peers.map((p) => {
    const sub = [OS_LABEL[p.os], p.addr].filter(Boolean).join(" · ");
    const card = el("div", {
      class: "peer" + (p.online ? "" : " offline") + (pendingFiles ? " pending" : ""),
      "data-file-drop-target": true,
      "data-peer": p.key,
      onclick: () => { if (pendingFiles) sendTo(p, pendingFiles); },
    },
      el("div", { class: "peer-top" },
        osIcon(p.os),
        el("div", { style: "min-width:0" },
          el("div", { class: "peer-name", text: p.name, title: p.name }),
          el("div", { class: "peer-addr", text: sub }))),
      el("div", { class: "peer-actions" },
        el("button", { class: "btn small", text: "File…", onclick: (e) => { e.stopPropagation(); choose(p, false); } }),
        el("button", { class: "btn small ghost", text: "Cartella…", onclick: (e) => { e.stopPropagation(); choose(p, true); } }),
        el("span", { class: "spacer" }),
        p.tls ? el("span", { class: "badge", text: "TLS", title: "TLS attivo: non supportato" }) : null,
        !p.online ? el("span", { class: "badge", text: "manuale", title: "Aggiunto a mano: non risponde alla ricerca automatica" }) : null,
        p.manual ? el("button", {
          class: "icon-btn", text: "✕", title: "Rimuovi",
          onclick: async (e) => { e.stopPropagation(); await attempt(() => go.RemoveManualPeer(p.manual)); refreshPeers(); },
        }) : null));
    return card;
  }));
}

async function refreshPeers() {
  peers = (await go.Peers()) || [];
  renderPeers();
}

async function choose(p, folders) {
  await attempt(() => go.ChooseAndSend(p.key, folders));
}

async function sendTo(p, files) {
  setPending(null);
  await attempt(() => go.SendPaths(p.key, files));
}

function setPending(files) {
  pendingFiles = files;
  const b = $("pending-banner");
  if (files) {
    $("pending-text").textContent = `${plural(files.length, "elemento pronto", "elementi pronti")}: fai clic sul dispositivo a cui inviarli.`;
    b.classList.remove("hidden");
  } else {
    b.classList.add("hidden");
  }
  renderPeers();
}

$("pending-cancel").onclick = () => setPending(null);

$("add-form").onsubmit = async (e) => {
  e.preventDefault();
  const v = $("add-input").value.trim();
  if (!v) return;
  const ok = await attempt(async () => { await go.AddManualPeer(v); return true; });
  if (ok) { $("add-input").value = ""; refreshPeers(); }
};

// ---------- transfers ----------

const transfers = new Map(); // id -> view, newest first by insertion
let offerShown = null;

const STATE_TEXT = {
  waiting: "In attesa della tua conferma",
  refused: "Rifiutato",
  canceled: "Annullato",
};

function transferLine(t) {
  const what = `${plural(t.items, "elemento", "elementi")}, ${human(t.size)}`;
  if (t.state === "running") {
    const pct = t.size ? Math.floor((t.done / t.size) * 100) : 0;
    return { text: `${pct}% · ${human(t.done)} di ${human(t.size)}`, cls: "" };
  }
  if (t.state === "done") return { text: `Completato · ${what}`, cls: "ok" };
  if (t.state === "error") return { text: `Errore: ${t.error}`, cls: "err" };
  return { text: (t.error || STATE_TEXT[t.state] || t.state) + ` · ${what}`, cls: t.state === "waiting" ? "" : "err" };
}

function renderTransfers() {
  const list = [...transfers.values()].sort((a, b) => b.started - a.started);
  const box = $("transfers");
  $("clear-btn").classList.toggle("hidden", !list.some((t) => !["running", "waiting"].includes(t.state)));
  if (!list.length) {
    box.replaceChildren(el("div", { class: "empty", text: "Nessun trasferimento." }));
    return;
  }
  box.replaceChildren(...list.map((t) => {
    const line = transferLine(t);
    const title = t.incoming ? `Da ${t.peer}` : `A ${t.peer}`;
    const actions = [];
    if (t.state === "running" && !t.incoming) {
      actions.push(el("button", { class: "btn small ghost danger", text: "Annulla", onclick: () => go.Cancel(t.id) }));
    }
    if (t.state === "waiting") {
      actions.push(el("button", { class: "btn small ghost", text: "Rifiuta", onclick: () => go.Respond(t.id, false) }));
      actions.push(el("button", { class: "btn small", text: "Accetta", onclick: () => go.Respond(t.id, true) }));
    }
    if (t.state === "done" && t.incoming && t.files?.length) {
      actions.push(el("button", { class: "btn small ghost", text: "Mostra", onclick: () => attempt(() => go.ShowFile(t.files[0])) }));
    }
    const shown = (t.files || []).slice(0, 3);
    return el("div", { class: "transfer" },
      el("div", { class: "t-row" },
        el("span", { class: "t-dir", text: t.incoming ? "↓" : "↑" }),
        el("div", { class: "t-main" },
          el("div", { class: "t-title", text: title, title: t.addr }),
          el("div", { class: "t-sub " + line.cls, text: line.text })),
        ...actions),
      t.state === "running" ? el("div", { class: "bar" },
        el("div", { style: `width:${t.size ? (100 * t.done) / t.size : 0}%` })) : null,
      shown.length ? el("ul", { class: "files" },
        ...shown.map((f) => el("li", { text: relPath(f, t.dir), title: f })),
        t.files.length > 3 ? el("li", { text: `… e altri ${t.files.length - 3}` }) : null) : null);
  }));
}

function onTransfer(t) {
  transfers.set(t.id, t);
  renderTransfers();
  if (t.state === "waiting") showOffer(t);
  else if (offerShown === t.id) hideOffer();
  if (t.state === "done" && t.incoming) toast(`Ricevuti ${plural(t.items, "elemento", "elementi")} da ${t.peer}`);
}

function showOffer(t) {
  offerShown = t.id;
  $("offer-text").textContent =
    `${t.peer} (${t.addr.replace(/:\d+$/, "")}) vuole inviarti ${plural(t.items, "elemento", "elementi")}, ${human(t.size)}.`;
  $("offer-modal").classList.remove("hidden");
}
function hideOffer() {
  offerShown = null;
  $("offer-modal").classList.add("hidden");
}
$("offer-accept").onclick = () => { if (offerShown) go.Respond(offerShown, true); hideOffer(); };
$("offer-refuse").onclick = () => { if (offerShown) go.Respond(offerShown, false); hideOffer(); };

$("clear-btn").onclick = async () => {
  await go.ClearFinished();
  for (const [id, t] of transfers) if (!["running", "waiting"].includes(t.state)) transfers.delete(id);
  renderTransfers();
};

// ---------- settings ----------

$("settings-btn").onclick = async () => {
  await loadInfo();
  $("set-name").value = info.name;
  $("set-dir").textContent = info.downloadDir;
  $("set-auto").checked = info.autoAccept;
  $("about").textContent = `NitroGo ${info.version} · compatibile con NitroShare 0.3 · id ${info.uuid}`;
  $("settings-modal").classList.remove("hidden");
  $("set-name").focus();
};
$("set-dir-btn").onclick = async () => {
  const dir = await attempt(() => go.ChooseDownloadDir());
  if (dir) $("set-dir").textContent = dir;
};
$("set-cancel").onclick = () => $("settings-modal").classList.add("hidden");
$("set-save").onclick = async () => {
  const ok = await attempt(async () => {
    await go.SetName($("set-name").value);
    await go.SetAutoAccept($("set-auto").checked);
    return true;
  });
  if (ok) {
    $("settings-modal").classList.add("hidden");
    loadInfo();
  }
};
$("rename-btn").onclick = () => $("settings-btn").click();
$("open-dir-btn").onclick = () => attempt(() => go.OpenDownloadDir());

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    $("settings-modal").classList.add("hidden");
    if (pendingFiles) setPending(null);
  }
});

// ---------- events from Go ----------

Events.On("transfer", (ev) => onTransfer(ev.data));
Events.On("dropped", (ev) => {
  const files = ev.data || [];
  if (!files.length) return;
  if (peers.length === 1) sendTo(peers[0], files);
  else if (!peers.length) toast("Nessun dispositivo a cui inviare i file", true);
  else setPending(files);
});
Events.On("error", (ev) => toast(String(ev.data), true));

// ---------- start ----------

await loadInfo();
for (const t of (await go.Transfers()) || []) transfers.set(t.id, t);
renderTransfers();
for (const t of transfers.values()) if (t.state === "waiting") { showOffer(t); break; }
await refreshPeers();
setInterval(refreshPeers, 2000);
setInterval(loadInfo, 15000);
