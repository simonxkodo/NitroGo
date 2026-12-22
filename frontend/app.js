import { Call, Events, Android } from "/wails/runtime.js";
import { t, setLang, getLang, translatePage, LANGUAGES, LANGUAGE_NAMES } from "./i18n.js";
import { RateMeter, formatDuration } from "./rate.js";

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
  // Decimal separator of the interface language: "4,8 MB" in Italian.
  const digits = i === 0 ? 0 : n < 10 ? 1 : 0;
  const num = new Intl.NumberFormat(getLang(), { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(n);
  return num + " " + u[i];
}

// Shows a received file relative to the download folder.
function relPath(f, dir) {
  if (dir && f.startsWith(dir) && /[\\/]/.test(f[dir.length])) return f.slice(dir.length + 1);
  return f;
}

const items = (n) => t("items", { n });

let toastTimer;
function toast(msg, isErr = false) {
  const box = $("toast");
  box.textContent = msg;
  box.className = "toast" + (isErr ? " err" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => box.classList.add("hidden"), isErr ? 6000 : 3000);
}

async function attempt(fn) {
  try { return await fn(); } catch (e) { toast(String(e?.message ?? e), true); }
}

// ---------- info / header ----------

let info = null;
let lang = null;

async function loadInfo() {
  info = await go.Info();
  document.body.classList.toggle("mobile", info.mobile);
  document.body.classList.toggle("ios", info.platform === "ios");
  if (info.lang !== lang) {
    lang = info.lang;
    setLang(lang);
    translatePage();
    renderAll();
  }
  $("my-name").textContent = info.name;
  const addrs = info.addresses || [];
  const parts = [addrs.length ? addrs.join(", ") : t("status.noNetwork")];
  if (info.port !== 40818) parts.push(t("status.port", { port: info.port }));
  $("my-status").textContent = t("status.ready", { where: parts.join(" · ") });
  showUpdate();
  $("warnings").replaceChildren(...(info.warnings || []).map((m) => el("div", { class: "banner warn", text: "⚠ " + m })));
}

// A newer version on GitHub: a small label at the top, which opens the
// release page when clicked. Nothing else: no dialog, no notification.
function showUpdate() {
  const b = $("update-btn");
  b.classList.toggle("hidden", !info.update);
  if (!info.update) return;
  b.textContent = t("update.available");
  b.title = t("update.title", { version: info.update, current: info.version });
}
$("update-btn").onclick = () => attempt(() => go.OpenUpdate());

function renderAll() {
  renderPeers();
  renderSweep();
  renderTransfers();
  if (pendingFiles) setPending(pendingFiles);
  if (offerShown && transfers.has(offerShown)) showOffer(transfers.get(offerShown));
}

// ---------- devices ----------

const OS_ICONS = {
  osx: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="12" rx="1.5"/><path d="M1.5 19.5h21"/></svg>',
  windows: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M3 5.5 10.5 4.4v7.1H3zM11.5 4.3 21 3v8.5h-9.5zM3 12.5h7.5v7.1L3 18.5zM11.5 12.5H21V21l-9.5-1.3z"/></svg>',
  linux: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="13" rx="1.5"/><path d="m7 9 2.5 2L7 13M12 13h4M8 20h8"/></svg>',
  android: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="6" y="2.5" width="12" height="19" rx="2"/><path d="M10.5 18.5h3"/></svg>',
  ios: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="6" y="2.5" width="12" height="19" rx="2.5"/><path d="M10 5h4"/></svg>',
  "": '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.5 2.6 2.5 14.4 0 17M12 3.5c-2.5 2.6-2.5 14.4 0 17"/></svg>',
};
const OS_LABEL = { osx: "Mac", windows: "Windows", linux: "Linux", android: "Android", ios: "iPhone" };

let peers = [];
let pendingFiles = null; // files dropped outside a device, waiting for a target

function osIcon(os) {
  const span = el("span", { class: "os-icon" });
  // Static markup from OS_ICONS only; os comes from the network and is only used as a key.
  span.innerHTML = OS_ICONS[Object.hasOwn(OS_ICONS, os) ? os : ""];
  return span;
}

const openedAt = Date.now();
const SEARCH_MS = 60000; // a newly opened app may take this long to find everyone
const searching = () => Date.now() - openedAt < SEARCH_MS;

// The cards are redrawn only when something on them changes: redrawing them
// every 2 seconds could swallow a click on "Files…" (see renderTransfers).
let peersKey = "";
const peersKeyNow = () => JSON.stringify([peers, getLang(), !!pendingFiles, searching(), filterText()]);

// The "add" field also filters the list while typing: every word must be in
// the name or the address, ignoring case and accents. The port is left out:
// it is the same for nearly all devices, so its digits would match them all.
const plain = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const filterText = () => plain($("add-input").value.trim());
function shownPeers() {
  const f = filterText();
  if (!f) return peers;
  const words = f.split(/\s+/);
  const found = peers.filter((p) => {
    const text = plain(`${p.name} ${p.addr.replace(/:\d+$/, "")}`);
    return words.every((w) => text.includes(w));
  });
  // Names that begin with the text come first.
  const first = (p) => (plain(p.name).startsWith(f) ? 0 : 1);
  return found.sort((a, b) => first(a) - first(b));
}

function renderPeers() {
  peersKey = peersKeyNow();
  // Some devices already found: more may come in the first minute (above
  // all over Tailscale). With none, the empty box says it at length.
  $("searching-note").classList.toggle("hidden", !(peers.length && searching()));
  const box = $("peers");
  if (!peers.length) {
    // In the first minute discovery may still be under way (Tailscale
    // devices are pinged up to once a minute): say so rather than "none".
    box.replaceChildren(searching()
      ? el("div", { class: "empty searching" },
          el("b", {}, el("span", { class: "spinner" }), t("devices.searchingTitle")), t("devices.searchingText"))
      : el("div", { class: "empty" },
          el("b", { text: t("devices.emptyTitle") }), t("devices.emptyText")));
    return;
  }
  const shown = shownPeers();
  if (!shown.length) {
    box.replaceChildren(el("div", { class: "empty" },
      el("b", { text: t("devices.noMatch", { text: $("add-input").value.trim() }) }), t("devices.noMatchText")));
    return;
  }
  box.replaceChildren(...shown.map((p) => {
    const sub = [OS_LABEL[p.os], p.addr].filter(Boolean).join(" · ");
    return el("div", {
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
        // iOS: the file picker does not reach the photo library, so photos
        // get their own button, first because they are what phones send most.
        info.platform === "ios" ? el("button", { class: "btn small", text: t("device.photos"), onclick: (e) => { e.stopPropagation(); choosePhotos(p); } }) : null,
        el("button", { class: "btn small" + (info.platform === "ios" ? " ghost" : ""), text: t("device.files"), onclick: (e) => { e.stopPropagation(); choose(p, false); } }),
        // Phones cannot pick a whole folder.
        info.mobile ? null : el("button", { class: "btn small ghost", text: t("device.folder"), onclick: (e) => { e.stopPropagation(); choose(p, true); } }),
        el("button", { class: "btn small ghost", text: t("device.text"), onclick: (e) => { e.stopPropagation(); openText(p); } }),
        el("span", { class: "spacer" }),
        p.tailscale ? el("span", { class: "badge", text: "Tailscale", title: t("device.tailscale") }) : null,
        p.tls ? el("span", { class: "badge", text: "TLS", title: t("device.tls") }) : null,
        !p.online ? el("span", { class: "badge", text: t("device.manual"), title: t("device.manualTitle") }) : null,
        p.manual ? el("button", {
          class: "icon-btn", text: "✕", title: t("device.remove"),
          onclick: async (e) => { e.stopPropagation(); await attempt(() => go.RemoveManualPeer(p.manual)); refreshPeers(); },
        }) : null));
  }));
}


// "Search the network" shows up when, after ten seconds, no device of the
// local network was found (those on Tailscale and those added by hand do not
// count). It asks every address, so it is only done on request.
const SWEEP_AFTER_MS = 10000;
let sweeping = false;
let sweepNote = "";
let sweepKey = "";
function renderSweep() {
  const local = peers.some((p) => p.online && !p.tailscale);
  if (local) sweepNote = "";
  const show = sweeping || (!local && !filterText() && Date.now() - openedAt > SWEEP_AFTER_MS);
  const key = JSON.stringify([show, sweeping, sweepNote, getLang()]);
  if (key === sweepKey) return; // do not swallow a click
  sweepKey = key;
  $("sweep").classList.toggle("hidden", !show);
  const b = $("sweep-btn");
  b.disabled = sweeping;
  b.title = t("sweep.title");
  b.replaceChildren(...(sweeping ? [el("span", { class: "spinner" }), t("sweep.running")] : [t("sweep.button")]));
  $("sweep-note").textContent = sweepNote ? t(sweepNote) : "";
}
$("sweep-btn").onclick = async () => {
  if (sweeping) return;
  sweeping = true;
  sweepNote = "";
  renderSweep();
  // Android tells its networks only to the Java side (NitroGoNetwork).
  const ok = await attempt(async () => { await go.SearchNetwork(window.nitrogoNetwork?.wifi() || ""); return true; });
  sweeping = false;
  if (ok) sweepNote = "sweep.none"; // cleared if a device is there
  await refreshPeers();
};

async function refreshPeers() {
  peers = (await go.Peers()) || [];
  renderSweep();
  if (peersKeyNow() !== peersKey) renderPeers();
}

async function choose(p, folders) {
  await attempt(() => go.ChooseAndSend(p.key, folders));
}

async function choosePhotos(p) {
  await attempt(() => go.ChoosePhotosAndSend(p.key));
}

async function sendTo(p, files) {
  setPending(null);
  await attempt(() => go.SendPaths(p.key, files));
}

// ---------- texts ----------

const MAX_TEXT = 1 << 20; // as nitro.MaxText
let textPeer = null;

function openText(p, text = "") {
  textPeer = p;
  $("text-title").textContent = t("text.title", { peer: p.name });
  $("text-input").value = text;
  textSize();
  $("text-modal").classList.remove("hidden");
  $("text-input").focus();
}
function closeText() {
  textPeer = null;
  $("text-modal").classList.add("hidden");
}
const utf8 = new TextEncoder();
function textSize() {
  const n = utf8.encode($("text-input").value).length;
  const box = $("text-size");
  box.textContent = n ? (n > MAX_TEXT ? t("text.tooLong") : human(n)) : "";
  box.classList.toggle("err", n > MAX_TEXT);
  $("text-send").disabled = !$("text-input").value.trim() || n > MAX_TEXT;
}
async function sendText() {
  if (!textPeer || $("text-send").disabled) return;
  const ok = await attempt(() => go.SendText(textPeer.key, $("text-input").value));
  if (ok) closeText();
}
$("text-input").addEventListener("input", textSize);
$("text-input").addEventListener("keydown", (e) => {
  if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); sendText(); }
});
$("text-send").onclick = sendText;
$("text-cancel").onclick = closeText;
$("text-paste").onclick = async () => {
  const text = await attempt(() => go.ClipboardText());
  if (!text) { toast(t("text.clipboardEmpty"), true); return; }
  const box = $("text-input");
  // Paste where the cursor is, as Ctrl+V would.
  box.setRangeText(text, box.selectionStart, box.selectionEnd, "end");
  box.focus();
  textSize();
};

// The first web link in a text, without the punctuation that usually ends
// a sentence after it.
function firstLink(text) {
  const m = /\bhttps?:\/\/[^\s<>"'`]+/i.exec(text || "");
  if (!m) return null;
  let link = m[0].replace(/[.,;:!?'"]+$/, "");
  // A closing bracket belongs to the link only if it opened one.
  for (const [open, close] of [["(", ")"], ["[", "]"]]) {
    while (link.endsWith(close) && link.split(open).length < link.split(close).length) link = link.slice(0, -1);
  }
  return link;
}

function setPending(files) {
  pendingFiles = files;
  const b = $("pending-banner");
  if (files) {
    $("pending-text").textContent = t("pending", { n: files.length });
    b.classList.remove("hidden");
  } else {
    b.classList.add("hidden");
  }
  renderPeers();
}

$("pending-cancel").onclick = () => setPending(null);

// Pages on the publisher's site. The App Store wants the privacy policy to
// be reachable from inside the app.
$("privacy-btn").onclick = () => attempt(() => go.OpenLink("https://www.kodobeat.com/nitrogo/privacy/"));
$("support-btn").onclick = () => attempt(() => go.OpenLink("https://www.kodobeat.com/nitrogo/support/"));

$("add-form").onsubmit = async (e) => {
  e.preventDefault();
  const v = $("add-input").value.trim();
  if (!v) return;
  const ok = await attempt(async () => { await go.AddManualPeer(v); return true; });
  if (ok) { $("add-input").value = ""; refreshPeers(); }
};
$("add-input").addEventListener("input", () => { renderPeers(); renderSweep(); });
$("add-input").addEventListener("keydown", (e) => {
  // Enter while the text matches devices only ends the search (and hides
  // the keyboard of a phone): it must not add "mac" as a new device. A
  // whole IP address is added (192.168.1.2 also matches 192.168.1.20), and
  // the Add button always adds.
  const isIP = /^\d+(\.\d+){3}(:\d+)?$/.test(filterText());
  if (e.key === "Enter" && filterText() && !isIP && shownPeers().length) {
    e.preventDefault();
    e.target.blur();
  } else if (e.key === "Escape" && e.target.value) {
    e.stopPropagation(); // clear the filter, leave the rest as it is
    e.target.value = "";
    renderPeers();
    renderSweep();
  }
});

// ---------- transfers ----------

const transfers = new Map(); // id -> view
let offerShown = null;

// Speed and time left of running transfers.
const meters = new Map(); // id -> RateMeter

function measure(tr) {
  const now = Date.now();
  if (tr.state === "running") {
    if (!meters.has(tr.id)) meters.set(tr.id, new RateMeter());
    meters.get(tr.id).add(tr.done, now);
    return;
  }
  const m = meters.get(tr.id);
  if (!m) return;
  meters.delete(tr.id);
  rateShown.delete(tr.id);
}

// rateText is " · 12,4 MB/s · still 3 min" for a running transfer, or "".
// It changes at most every 2 seconds: a figure that moves constantly is hard
// to read and no more useful.
const RATE_EVERY_MS = 2000;
const rateShown = new Map(); // id -> {text, at}

function rateText(tr) {
  const now = Date.now();
  const last = rateShown.get(tr.id);
  if (last && now - last.at < RATE_EVERY_MS) return last.text;
  const text = computeRateText(tr, now);
  // Nothing to show yet: ask again at the next update, not in 2 seconds.
  if (text) rateShown.set(tr.id, { text, at: now });
  else rateShown.delete(tr.id);
  return text;
}

function computeRateText(tr, now) {
  const m = meters.get(tr.id);
  if (!m) return "";
  if (m.stalled(now)) return " · " + t("transfer.stalled");
  const speed = m.speed(now);
  if (speed <= 0) return "";
  const eta = m.eta(tr.size, now);
  return " · " + (eta === null
    ? t("transfer.speed", { speed: human(speed) })
    : t("transfer.rate", { speed: human(speed), eta: formatDuration(eta) }));
}

// whenText writes a moment as "today at 14:32", "yesterday at 9:15" or
// "on 15 Dec at 18:40" (with the year when it is not this one), in the
// interface language.
function whenText(ms) {
  if (!ms) return "";
  const d = new Date(ms);
  const lang = getLang();
  const time = new Intl.DateTimeFormat(lang, { hour: "numeric", minute: "2-digit" }).format(d);
  const day = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const today = day(new Date());
  const days = Math.round((today - day(d)) / 86400000);
  if (days === 0) return t("when.today", { time });
  if (days === 1) return t("when.yesterday", { time });
  const opts = { day: "numeric", month: "short" };
  if (d.getFullYear() !== new Date().getFullYear()) opts.year = "numeric";
  return t("when.date", { date: new Intl.DateTimeFormat(lang, opts).format(d), time });
}

function transferLine(tr) {
  const what = tr.isText ? t("transfer.textWhat", { size: human(tr.size) }) : `${items(tr.items)}, ${human(tr.size)}`;
  switch (tr.state) {
    case "running": {
      const pct = tr.size ? Math.floor((tr.done / tr.size) * 100) : 0;
      return { text: t("transfer.progress", { pct, done: human(tr.done), size: human(tr.size) }) + rateText(tr), cls: "" };
    }
    case "done": {
      const when = whenText(tr.ended);
      // Duration and average speed from the Go side's clock: right even if
      // the window was closed during the transfer.
      const seconds = tr.began && tr.ended ? (tr.ended - tr.began) / 1000 : 0;
      // Under 2 seconds (the warm-up of the live estimate) an average says
      // little: then only the date.
      return seconds >= 2
        ? { text: t("transfer.doneRate", { when, what, time: formatDuration(seconds, false), speed: human(tr.size / seconds) }), cls: "ok" }
        : { text: t("transfer.done", { when, what }), cls: "ok" };
    }
    case "error": return { text: t("transfer.error", { when: whenText(tr.ended), error: tr.error }), cls: "err" };
    case "waiting": return { text: `${t("transfer.waiting")} · ${what}`, cls: "" };
    case "refused":
    case "canceled": {
      const when = whenText(tr.ended);
      // A reason from the other device ("The recipient refused the files")
      // comes with the time in brackets.
      const text = tr.error ? `${tr.error} (${when})` : t(`transfer.${tr.state}`, { when });
      return { text: `${text} · ${what}`, cls: "err" };
    }
  }
  return { text: `${tr.state} · ${what}`, cls: "" };
}

// The rows of the transfer list are created once and then updated in place.
// Rebuilding them at every progress update (up to 10 a second) replaced the
// buttons between the press and the release of a click, which then got lost:
// "Cancel" needed several clicks.
const rows = new Map(); // id -> row (see createRow)
const canceling = new Set(); // ids whose Cancel was clicked, until they stop

function renderTransfers() {
  const list = [...transfers.values()].sort((a, b) => b.started - a.started);
  const box = $("transfers");
  $("clear-btn").classList.toggle("hidden", !list.some((tr) => !["running", "waiting"].includes(tr.state)));
  if (!list.length) {
    rows.clear();
    box.replaceChildren(el("div", { class: "empty", text: t("transfers.empty") }));
    return;
  }
  box.querySelector(":scope > .empty")?.remove();
  const ids = new Set(list.map((tr) => tr.id));
  for (const [id, r] of rows) {
    if (!ids.has(id)) { r.root.remove(); rows.delete(id); }
  }
  let prev = null;
  for (const tr of list) {
    let r = rows.get(tr.id);
    if (!r) { r = createRow(); rows.set(tr.id, r); }
    updateRow(r, tr);
    // Move a row only when it is out of place.
    const at = prev ? prev.nextSibling : box.firstChild;
    if (at !== r.root) box.insertBefore(r.root, at);
    prev = r.root;
  }
}

function createRow() {
  const r = {
    dir: el("span", { class: "t-dir" }),
    title: el("div", { class: "t-title" }),
    sub: el("div", { class: "t-sub" }),
    actions: el("span", { class: "t-actions" }),
    fill: el("div"),
    files: el("ul", { class: "files" }),
    previewText: el("div"),
    actionsKey: null,
    filesKey: null,
  };
  r.preview = el("div", { class: "text-preview" }, r.previewText);
  r.preview.hidden = true;
  r.bar = el("div", { class: "bar" }, r.fill);
  r.root = el("div", { class: "transfer" },
    el("div", { class: "t-row" }, r.dir, el("div", { class: "t-main" }, r.title, r.sub), r.actions),
    r.bar, r.files, r.preview);
  return r;
}

function setText(node, text) {
  if (node.textContent !== text) node.textContent = text;
}

function updateRow(r, tr) {
  const line = transferLine(tr);
  setText(r.dir, tr.incoming ? "↓" : "↑");
  setText(r.title, t(tr.incoming ? "transfer.from" : "transfer.to", { peer: tr.peer }));
  r.title.title = tr.addr;
  setText(r.sub, line.text);
  r.sub.className = "t-sub " + line.cls;

  const running = tr.state === "running";
  r.bar.hidden = !running;
  if (running) r.fill.style.width = `${tr.size ? (100 * tr.done) / tr.size : 0}%`;
  if (!running) canceling.delete(tr.id);

  // Buttons: rebuilt only when what they offer changes.
  const files = tr.files || [];
  const link = firstLink(tr.text);
  const actionsKey = [tr.state, tr.incoming, files.length > 0, canceling.has(tr.id), !!tr.text, link, getLang()].join("|");
  if (actionsKey !== r.actionsKey) {
    r.actionsKey = actionsKey;
    const actions = [];
    if (running && !tr.incoming) {
      const busy = canceling.has(tr.id);
      actions.push(el("button", {
        class: "btn small ghost danger", disabled: busy,
        text: t(busy ? "transfer.canceling" : "transfer.cancel"),
        onclick: () => {
          canceling.add(tr.id);
          renderTransfers();
          attempt(() => go.Cancel(tr.id));
        },
      }));
    }
    if (tr.state === "waiting") {
      actions.push(el("button", { class: "btn small ghost", text: t("transfer.decline"), onclick: () => go.Respond(tr.id, false) }));
      actions.push(el("button", { class: "btn small", text: t("transfer.accept"), onclick: () => go.Respond(tr.id, true) }));
    }
    if (tr.text && (tr.state === "done" || !tr.incoming)) {
      if (link) actions.push(el("button", { class: "btn small ghost", text: t("transfer.openLink"), title: link, onclick: () => attempt(() => go.OpenLink(link)) }));
      actions.push(el("button", {
        class: "btn small" + (tr.incoming ? "" : " ghost"), text: t("transfer.copy"),
        onclick: async () => { if (await attempt(() => go.CopyText(tr.id))) toast(t("toast.copied")); },
      }));
    }
    if (tr.state === "done" && tr.incoming && files.length) {
      actions.push(el("button", { class: "btn small ghost", text: t("transfer.show"), onclick: () => showReceived(tr.id) }));
    }
    r.actions.replaceChildren(...actions);
  }

  // A text is shown in the row: the beginning of it, at most four lines.
  const preview = (tr.text || "").slice(0, 1000);
  setText(r.previewText, preview);
  r.preview.hidden = !preview;
  r.preview.title = preview.length < 1000 ? "" : t("transfer.textCut");

  const filesKey = files.length ? [tr.dir, getLang(), ...files.slice(0, 3), files.length].join("\n") : "";
  if (filesKey !== r.filesKey) {
    r.filesKey = filesKey;
    const shown = files.slice(0, 3);
    r.files.hidden = !shown.length;
    r.files.replaceChildren(
      ...shown.map((f) => el("li", { text: relPath(f, tr.dir), title: f })),
      files.length > 3 ? el("li", { text: t("transfer.more", { n: files.length - 3 }) }) : "");
  }
}

function onTransfer(tr) {
  measure(tr);
  transfers.set(tr.id, tr);
  renderTransfers();
  if (tr.state === "waiting") showOffer(tr);
  else if (offerShown === tr.id) hideOffer();
  // Texts have their own message (see the "text" event): it says whether
  // the text was copied.
  if (tr.state === "done" && tr.incoming && !tr.isText) toast(t("toast.received", { n: tr.items, peer: tr.peer }));
}

function showOffer(tr) {
  offerShown = tr.id;
  $("offer-text").textContent = t(tr.isText ? "offer.textText" : "offer.text", {
    peer: tr.peer, ip: tr.addr.replace(/:\d+$/, ""), items: items(tr.items), size: human(tr.size),
  });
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
  for (const [id, tr] of transfers) if (!["running", "waiting"].includes(tr.state)) transfers.delete(id);
  renderTransfers();
};

// ---------- settings ----------

function fillLanguages() {
  const sel = $("set-lang");
  sel.replaceChildren(
    el("option", { value: "", text: t("settings.languageAuto", { lang: LANGUAGE_NAMES[info.system] || info.system }) }),
    ...LANGUAGES.map((l) => el("option", { value: l, text: LANGUAGE_NAMES[l] })));
  sel.value = info.language || "";
}

$("settings-btn").onclick = async () => {
  await loadInfo();
  $("set-name").value = info.name;
  $("set-dir").textContent = info.downloadDir;
  $("set-auto").checked = info.autoAccept;
  $("set-autostart").checked = info.autostart;
  $("set-convert").checked = info.convertPhotos;
  $("set-autocopy").checked = info.autoCopyText;
  $("set-update").checked = info.updateCheck;
  $("set-notify").checked = info.notifications;
  fillLanguages();
  $("about").textContent = t("settings.about", { version: info.version, id: info.uuid });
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
    if ($("set-autostart").checked !== info.autostart) await go.SetAutostart($("set-autostart").checked);
    if ($("set-convert").checked !== info.convertPhotos) await go.SetConvertPhotos($("set-convert").checked);
    if ($("set-notify").checked !== info.notifications) await go.SetNotifications($("set-notify").checked);
    if ($("set-update").checked !== info.updateCheck) await go.SetUpdateCheck($("set-update").checked);
    if ($("set-autocopy").checked !== info.autoCopyText) await go.SetAutoCopyText($("set-autocopy").checked);
    if ($("set-lang").value !== (info.language || "")) await go.SetLanguage($("set-lang").value);
    return true;
  });
  if (ok) {
    $("settings-modal").classList.add("hidden");
    loadInfo();
  }
};
$("rename-btn").onclick = () => $("settings-btn").click();
$("open-dir-btn").onclick = () => showReceived();

// Shows what a transfer received (id), or the folder of received files.
// iOS previews the files themselves; Android has no file manager to open,
// so there the message says where the files are.
function showReceived(id) {
  if (info.mobile && !(id && info.platform === "ios")) toast(t("mobile.savedIn", { where: info.savedIn }));
  return attempt(() => (id ? go.ShowTransfer(id) : go.OpenDownloadDir()));
}

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    $("settings-modal").classList.add("hidden");
    closeText();
    if (pendingFiles) setPending(null);
  }
});

// ---------- events from Go ----------

Events.On("transfer", (ev) => onTransfer(ev.data));
Events.On("dropped", (ev) => {
  const files = ev.data || [];
  if (!files.length) return;
  if (peers.length === 1) sendTo(peers[0], files);
  else if (!peers.length) toast(t("toast.noDevices"), true);
  else setPending(files);
});
Events.On("error", (ev) => toast(String(ev.data), true));
Events.On("update", (ev) => { info.update = ev.data; showUpdate(); });
Events.On("text", (ev) => toast(t(ev.data?.copied ? "toast.textCopied" : "toast.textReceived", { peer: ev.data?.peer ?? "" })));
// "Send with NitroGo" from the system (right-click menu, Send To, Open With,
// Services): always ask which device, even if there is only one.
Events.On("send-request", (ev) => { if (ev.data?.length) setPending(ev.data); });

// ---------- start ----------

// Phones: the window around the page takes the page's background colour,
// light or dark, and changes with the system theme.
function syncWindowColour() {
  const m = getComputedStyle(document.body).backgroundColor.match(/\d+/g);
  if (m) go.SetWindowColour(+m[0], +m[1], +m[2]).catch(() => {});
}

// On phones the Go side cannot ask the system for its language: pass ours.
await attempt(() => go.SetSystemLanguage(navigator.language || ""));
for (const tr of (await go.Transfers()) || []) transfers.set(tr.id, tr);
await loadInfo();
if (info.mobile) {
  document.addEventListener("visibilitychange", () => go.SetVisible(!document.hidden).catch(() => {}));
  syncWindowColour();
  matchMedia("(prefers-color-scheme: dark)").addEventListener("change", syncWindowColour);
}
// Android gives apps no device name ("Android" is our fallback): on first
// run use the model instead, e.g. "Pixel 8". The user can rename it later.
if (info.platform === "android" && info.name === "Android") {
  try {
    const d = await Android.Device.Info();
    const model = String(d?.model || "").trim();
    if (model) { await go.SetName(model); await loadInfo(); }
  } catch { /* keep the fallback name */ }
}
for (const tr of transfers.values()) if (tr.state === "waiting") { showOffer(tr); break; }
await refreshPeers();
const queued = await go.PendingSend();
if (queued?.length) setPending(queued);
setInterval(refreshPeers, 2000);
// Keep speed and time left current when updates pause (a stalled transfer).
setInterval(() => { if (meters.size) renderTransfers(); }, 1000);
// "today" becomes "yesterday" at midnight.
setInterval(renderTransfers, 60000);
setInterval(loadInfo, 15000);
