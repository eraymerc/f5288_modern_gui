// App shell: boot, hash router, top bar (device + safety), theme / language.
import { api, errMsg } from "./api.js";
import { h, icon, clear, store, applyGating, confirmDialog, toast } from "./ui.js";
import { t, getLang, setLang } from "./i18n.js";
import { mountLog, pushFrame, logOpen } from "./spilog.js";
import * as channels from "./views/channels.js";
import * as beam from "./views/beam.js";
import * as sensors from "./views/sensors.js";
import * as registers from "./views/registers.js";
import * as profiles from "./views/profiles.js";

const ROUTES = [
  { id: "channels", icon: "channels", view: channels },
  { id: "beam", icon: "beam", view: beam },
  { id: "sensors", icon: "sensors", view: sensors },
  { id: "registers", icon: "registers", view: registers, tag: "expert" },
  { id: "profiles", icon: "profiles", view: profiles },
];
const params = new URLSearchParams(location.search);
const ls = { get: (k) => { try { return localStorage.getItem(k); } catch { return null; } }, set: (k, v) => { try { localStorage.setItem(k, v); } catch { /* ignore */ } } };

// ---------------------------------------------------------------- theme
const mq = window.matchMedia("(prefers-color-scheme: dark)");
const effectiveTheme = () => document.documentElement.dataset.theme || (mq.matches ? "dark" : "light");
function applyTheme(th) {
  if (th === "light" || th === "dark") document.documentElement.dataset.theme = th;
  else delete document.documentElement.dataset.theme;
  store.emit("theme");
}
applyTheme(params.get("theme") || ls.get("f5288.theme"));
mq.addEventListener("change", () => store.emit("theme"));

// ---------------------------------------------------------------- shell
const app = document.getElementById("app");
let devices = [];
let selectedDev = ls.get("f5288.device") || "";
let cleanup = null;
let busy = false;
const els = {};

function route() { const id = (location.hash.match(/^#\/(\w+)/) || [])[1]; return ROUTES.find((r) => r.id === id) || ROUTES[0]; }

const SITE = "https://eraymercan.com";
/** Author link under the disclaimer. Wails: open in the system browser, not the app window. */
function siteLink() {
  const a = h("a.ext-link", { href: SITE, target: "_blank", rel: "noopener", title: SITE }, "eraymercan.com");
  a.addEventListener("click", (e) => {
    if (window.runtime && typeof window.runtime.BrowserOpenURL === "function") { e.preventDefault(); window.runtime.BrowserOpenURL(SITE); }
  });
  return a;
}

function renderShell() {
  clear(app);
  document.documentElement.lang = getLang();
  const nav = h("nav.nav", { "aria-label": t("nav.label") }, ROUTES.map((r) =>
    h("a", { href: "#/" + r.id, "data-route": r.id, title: t("nav." + r.id) }, icon(r.icon), h("span", t("nav." + r.id)), r.tag ? h("span.tag", t("nav.expert")) : null)));
  const themeBtn = h("button.btn.ghost.icon", { type: "button", "aria-label": t("top.theme"), title: t("top.theme") }, icon(effectiveTheme() === "dark" ? "sun" : "moon"));
  themeBtn.addEventListener("click", () => {
    const next = effectiveTheme() === "dark" ? "light" : "dark";
    ls.set("f5288.theme", next); applyTheme(next);
    clear(themeBtn).append(icon(next === "dark" ? "sun" : "moon"));
  });
  const aboutBtn = h("button.btn.ghost.icon.about-btn", { type: "button", "aria-label": t("about.title"), title: t("about.title") }, icon("info"));
  aboutBtn.addEventListener("click", () => confirmDialog({ tone: "accent", icon: "info", title: t("about.title"), noCancel: true, ok: t("dlg.close"),
    body: [h("p", h("strong", "F5288 Modern GUI")), h("p", api.isMock ? t("brand.mock") : t("brand.unofficial"), h("br"), siteLink())] }));
  const langBtn = h("button.btn.ghost.sm", { type: "button", "aria-label": t("top.lang"), title: t("top.lang") }, icon("lang"), getLang() === "tr" ? "EN" : "TR");
  langBtn.addEventListener("click", () => { setLang(getLang() === "tr" ? "en" : "tr"); renderShell(); });
  els.aiLast = h("div.ai-last", { "aria-live": "polite" }); // MCP activity line (last AI tool call)
  const side = h("aside.sidebar",
    h("div.brand", h("div.brand-mark", { "aria-hidden": "true", html: '<svg viewBox="0 0 24 24"><path d="M12 20V11M12 11l-7-6M12 11l7-6M12 11V3"/></svg>' }),
      h("div.brand-text", h("b", "F5288 Modern GUI"), h("span", t("brand.sub")))),
    nav,
    h("div.side-foot", h("div", { style: { display: "flex", flexDirection: "column", gap: "6px", width: "100%" } },
      els.aiLast,
      h("div.note", api.isMock ? t("brand.mock") : t("brand.unofficial"), h("br"), siteLink()),
      h("div", { style: { display: "flex", gap: "4px", justifyContent: "center", flexWrap: "wrap" } }, themeBtn, langBtn, aboutBtn))));

  // top bar
  els.devSel = h("select", { "aria-label": t("top.device") });
  els.refreshDev = h("button.btn.icon", { type: "button", "aria-label": t("top.refreshDev"), title: t("top.refreshDev") }, icon("refresh"));
  els.refreshDev.addEventListener("click", loadDevices);
  els.connBtn = h("button.btn.primary", { type: "button" });
  els.connBtn.addEventListener("click", toggleConnect);
  els.devSel.addEventListener("change", () => { selectedDev = els.devSel.value; ls.set("f5288.device", selectedDev); });
  els.pill = h("div.pill", { role: "status", "aria-live": "polite" });
  els.armBtn = h("button.safety.armed", { type: "button", role: "switch", "aria-checked": "false", "data-need": "conn" }, h("span.track"), h("span", t("top.armed")));
  els.armBtn.addEventListener("click", toggleArmed);
  els.txBtn = h("button.safety.txs", { type: "button", role: "switch", "aria-checked": "false", "data-need": "write" }, h("span.track"), h("span", t("top.tx")));
  els.txBtn.addEventListener("click", toggleTx);
  els.cfm = h("input", { type: "checkbox" });
  els.cfm.addEventListener("change", async () => {
    try { onStatus(await api.setConfirmEveryWrite(els.cfm.checked)); } catch (e) { toast(errMsg(e), "error"); els.cfm.checked = store.status.confirmEveryWrite; }
  });
  const cfmLbl = h("label.check", { title: t("top.confirmTip") }, els.cfm, h("span.confirm-lbl-long", t("top.confirm")), h("span.confirm-lbl-short", t("top.confirmShort")));
  // MCP / AI access: badge (opens the level popover), Stop AI, last-call line
  els.aiBtn = h("button.ai-badge", { type: "button", "aria-haspopup": "dialog", title: t("mcp.title") });
  els.aiBtn.addEventListener("click", mcpDialog);
  els.aiStop = h("button.btn.sm.ai-stop", { type: "button", title: t("mcp.stopTip") }, icon("alert"), t("mcp.stop"));
  els.aiStop.addEventListener("click", stopAI);
  const top = h("header.topbar",
    h("div.dev-group", els.devSel, els.refreshDev, els.connBtn),
    els.pill, h("div.spacer"),
    h("div.ai-group", { role: "group", "aria-label": t("mcp.title") }, els.aiBtn, els.aiStop),
    h("div.safety-group", { role: "group", "aria-label": t("top.safety") }, els.armBtn, els.txBtn, cfmLbl));
  els.main = h("main#main", { tabindex: "-1" });
  const log = h("section", { "aria-label": t("log.title") });
  app.append(h("div.app", side, top, els.main, log));
  mountLog(log);
  fillDevices();
  paintStatus();
  mountRoute();
}

function mountRoute() {
  if (cleanup) { try { cleanup(); } catch (e) { console.error(e); } cleanup = null; }
  const r = route();
  for (const a of document.querySelectorAll(".nav a")) {
    if (a.dataset.route === r.id) a.setAttribute("aria-current", "page"); else a.removeAttribute("aria-current");
  }
  clear(els.main);
  const page = h("div.page");
  els.main.appendChild(page);
  cleanup = r.view.mount(page) || null;
  document.title = `${t("nav." + r.id)} · F5288 Modern GUI`;
  applyGating(document);
  els.main.scrollTop = 0;
}
window.addEventListener("hashchange", mountRoute);

// ---------------------------------------------------------------- status
function onStatus(s) {
  const was = store.status.connected;
  store.status = api._noteStatus(s);
  paintStatus();
  applyGating(document);
  store.emit("status", store.status);
  if (!was && store.status.connected) store.emit("connected");
  if (was && !store.status.connected) store.emit("disconnected");
}
function paintStatus() {
  const s = store.status;
  if (!els.pill) return;
  document.body.classList.toggle("armed", s.connected && s.writesArmed);
  document.body.classList.toggle("tx", s.connected && s.txAllowed);
  clear(els.pill);
  els.pill.className = "pill" + (s.connected ? " on" : "");
  els.pill.appendChild(h("span.dot"));
  if (s.connected && s.chip) {
    const c = s.chip;
    const full = `F5288 · ${c.freqGHz} GHz · ID ${c.chipIdHex} · addr ${c.address} · ${c.backend}`;
    els.pill.title = full + (s.device ? ` — ${s.device.description} (${s.device.serial})` : "");
    els.pill.append(h("span.pt", "F5288"), h("span.sep.opt", "·"), h("span.pt.opt", `${c.freqGHz} GHz`), h("span.sep", "·"), h("span.pt.mono", `ID ${c.chipIdHex}`),
      h("span.sep.opt", "·"), h("span.pt.opt", `addr ${c.address}`), h("span.sep", "·"), h("span.pt", c.backend));
  } else {
    els.pill.title = t("top.disconnected");
    els.pill.append(h("span.pt", t("top.disconnected")));
  }
  clear(els.connBtn).append(icon(s.connected ? "unplug" : "plug"), h("span.conn-lbl", s.connected ? t("top.disconnect") : t("top.connect")));
  els.connBtn.setAttribute("aria-label", s.connected ? t("top.disconnect") : t("top.connect"));
  els.connBtn.title = s.connected ? t("top.disconnect") : t("top.connect");
  els.connBtn.className = "btn " + (s.connected ? "is-conn" : "primary");
  els.connBtn.disabled = busy || (!s.connected && !els.devSel.value);
  if (s.connected && s.device) {
    if (![...els.devSel.options].some((o) => o.value === s.device.id)) els.devSel.appendChild(h("option", { value: s.device.id }, `${s.device.description}${s.device.serial ? " · " + s.device.serial : ""}`));
    els.devSel.value = s.device.id;
  }
  els.devSel.disabled = s.connected || busy;
  els.refreshDev.disabled = s.connected || busy;
  els.armBtn.setAttribute("aria-checked", String(s.connected && s.writesArmed));
  els.txBtn.setAttribute("aria-checked", String(s.connected && s.txAllowed));
  els.armBtn.dataset.tip = t("top.armedTip");
  els.txBtn.dataset.tip = t("top.txTip");
  els.cfm.checked = s.confirmEveryWrite;
  paintMcp();
}

// ---------------------------------------------------------------- MCP / AI access
const MCP_LV = ["off", "read", "write", "write_tx"];
const mmss = (ms) => { const s = Math.max(0, Math.round(ms / 1000)); return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`; };
function paintMcp() {
  if (!els.aiBtn) return;
  const m = store.status.mcp || { level: "off" };
  const cls = m.level === "write_tx" ? "tx" : m.level === "write" ? "write" : "neutral";
  els.aiBtn.className = "ai-badge " + cls;
  let label = { off: t("mcp.badgeOff"), read: t("mcp.badgeRead"), write: t("mcp.badgeWrite"), write_tx: t("mcp.badgeTx") }[m.level] || m.level;
  if (m.level === "write_tx" && m.txExpiresAt) label += " · " + t("mcp.expires", { t: mmss(m.txExpiresAt - Date.now()) });
  clear(els.aiBtn).append(...[icon(m.level === "write_tx" ? "alert" : "info"), h("span", label), m.clients ? h("span.ai-cnt", String(m.clients)) : null].filter(Boolean));
  els.aiBtn.title = `${t("mcp.title")} — ${t("mcp.clients", { n: m.clients || 0 })}`;
  els.aiStop.hidden = !(m.level === "write" || m.level === "write_tx");
  const lc = m.lastCall;
  els.aiLast.textContent = lc && m.level !== "off" ? t("mcp.last", { tool: lc.tool, ok: lc.ok ? "✓" : "✗", time: new Date(lc.ts).toTimeString().slice(0, 8) }) : "";
  els.aiLast.classList.toggle("bad", !!(lc && !lc.ok));
}
setInterval(() => { if (store.status.mcp && store.status.mcp.level === "write_tx") paintMcp(); }, 1000);

async function stopAI() { try { onStatus(await api.stopAI()); } catch (e) { toast(errMsg(e), "error"); } }

async function setMcp(level) {
  const cur = MCP_LV.indexOf(store.status.mcp.level), next = MCP_LV.indexOf(level);
  if (next > cur && next >= 2) { // raising to write / write_tx needs a confirm; lowering never does
    const tx = level === "write_tx";
    const ok = await confirmDialog(tx
      ? { tone: "red", icon: "alert", danger: true, title: t("mcp.raiseTxTitle"), body: [t("mcp.raiseBody"), h("p", h("strong", t("mcp.raiseTxBody")))], ok: t("mcp.raiseOk"), ack: t("dlg.txAck") }
      : { tone: "amber", icon: "unlock", title: t("mcp.raiseTitle"), body: [t("mcp.raiseBody")], ok: t("mcp.raiseOk") });
    if (!ok) return false;
  }
  try { onStatus(await api.setMcpLevel(level)); return true; } catch (e) { toast(errMsg(e), "error"); return false; }
}

function mcpDialog() {
  const d = h("dialog.modal", { "aria-labelledby": "mcp-h" });
  const s = store.status, m = s.mcp || { level: "off" };
  const reason = (lv) => (lv === "write" || lv === "write_tx") && !(s.connected && s.writesArmed) ? t("mcp.needArmed")
    : lv === "write_tx" && !s.txAllowed ? t("mcp.needTx") : "";
  const opts = MCP_LV.map((lv) => {
    const why = reason(lv);
    const inp = h("input", { type: "radio", name: "mcp-lvl", value: lv, checked: m.level === lv, disabled: !!why });
    inp.addEventListener("change", async () => { const ok = await setMcp(lv); if (!ok) close(); else render(); });
    return h("label.check.mcp-opt" + (lv === "write_tx" ? ".tx" : ""), inp, h("span", t("mcp.lvl." + lv)), why ? h("span.small.faint", " (" + why + ")") : null);
  });
  const stop = h("button.btn", { type: "button", disabled: !(m.level === "write" || m.level === "write_tx") }, icon("alert"), t("mcp.stop"));
  stop.addEventListener("click", async () => { await stopAI(); close(); });
  const closeBtn = h("button.btn.primary", { type: "button" }, t("mcp.close"));
  const close = () => { d.close(); d.remove(); };
  const render = () => { close(); mcpDialog(); };
  closeBtn.addEventListener("click", close);
  d.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
  const lc = m.lastCall;
  d.append(
    h("div.modal-head", h("div.mi", icon("info")), h("h2#mcp-h", t("mcp.title"))),
    h("div.modal-body",
      h("div", { role: "radiogroup", "aria-label": t("mcp.title"), style: { display: "flex", flexDirection: "column", gap: "6px" } }, opts),
      h("p.small.faint", t("mcp.clients", { n: m.clients || 0 }), " · ",
        lc ? t("mcp.last", { tool: lc.tool, ok: lc.ok ? "✓" : "✗", time: new Date(lc.ts).toTimeString().slice(0, 8) }) : t("mcp.noCalls")),
      h("p.small.faint.mono", t("mcp.howto"))),
    h("div.modal-foot", stop, closeBtn));
  document.body.appendChild(d);
  d.showModal();
}

/** "Confirm every write" for MCP calls: the backend waits (60 s) for this answer. */
async function onMcpConfirm(ev) {
  const ok = await confirmDialog({ tone: "amber", icon: "info", title: t("mcp.cfmTitle"),
    body: [t("mcp.cfmBody", { tool: ev.tool }), h("pre.small.mono", { style: { whiteSpace: "pre-wrap", maxHeight: "200px", overflow: "auto" } }, JSON.stringify(ev.args ?? {}, null, 1))],
    ok: t("mcp.cfmOk") });
  try { await api.mcpConfirm(ev.id, ok); } catch { /* the request may have timed out */ }
}

async function loadDevices() {
  try { devices = await api.listDevices(); } catch (e) { toast(errMsg(e), "error"); devices = []; }
  fillDevices();
}
function fillDevices() {
  if (!els.devSel) return;
  clear(els.devSel);
  if (!devices.length) els.devSel.appendChild(h("option", { value: "" }, t("top.noDevices")));
  for (const d of devices) els.devSel.appendChild(h("option", { value: d.id }, `${d.description}${d.serial ? " · " + d.serial : ""}`));
  if (devices.some((d) => d.id === selectedDev)) els.devSel.value = selectedDev;
  else if (devices.length) { const pick = devices.find((d) => d.kind !== "mock") || devices[0]; els.devSel.value = pick.id; selectedDev = pick.id; }
  paintStatus();
}

async function toggleConnect() {
  busy = true; paintStatus();
  try {
    if (store.status.connected) await api.disconnect();
    else await api.connect(els.devSel.value);
    onStatus(await api.getStatus());
  } catch (e) { toast(t("top.connectFail") + ": " + errMsg(e), "error"); }
  busy = false; paintStatus();
}

async function toggleArmed() {
  const on = !store.status.writesArmed;
  if (on) {
    const ok = await confirmDialog({
      tone: "amber", icon: "unlock", title: t("dlg.armTitle"), ok: t("dlg.armOk"),
      body: [t("dlg.armBody1"), h("ul", h("li", t("dlg.armLi1")), h("li", t("dlg.armLi2")), h("li", t("dlg.armLi3")))],
    });
    if (!ok) return;
  }
  try { onStatus(await api.setWritesArmed(on)); } catch (e) { toast(errMsg(e), "error"); }
}
async function toggleTx() {
  const on = !store.status.txAllowed;
  if (on) {
    const ok = await confirmDialog({
      tone: "red", icon: "alert", danger: true, title: t("dlg.txTitle"), ok: t("dlg.txOk"),
      body: [h("p", h("strong", t("dlg.txBody1"))), t("dlg.txBody2"), t("dlg.txBody3")],
      ack: t("dlg.txAck"),
    });
    if (!ok) return;
  }
  try { onStatus(await api.setTxAllowed(on)); } catch (e) { toast(errMsg(e), "error"); }
}

// ---------------------------------------------------------------- boot
async function boot() {
  await api.init();
  api.setConfirmHook((what) => confirmDialog({ tone: "accent", icon: "info", title: t("dlg.cfmTitle"), body: [what, h("p.small.faint", t("dlg.cfmHint"))], ok: t("dlg.cfmOk") }));
  api.on("spi:frame", pushFrame);
  api.on("status", onStatus);
  api.on("mcp:confirm", onMcpConfirm);
  api.on("error", (e) => toast(errMsg(e && e.message ? e.message : e), "error"));
  try {
    store.regmap = await api.registerMap();
    store.regByAddr = new Map(store.regmap.map((r) => [r.addr, r]));
  } catch (e) { toast(errMsg(e), "error"); }
  try { store.status = api._noteStatus(await api.getStatus()); } catch (e) { toast(errMsg(e), "error"); }
  renderShell();
  await loadDevices();
  // Dev/screenshot hooks (mock only): ?demo=1 connects + arms, ?demo=tx also allows TX, &mcp=<level> sets the AI level,
// &live=<deg> steers V-pol to that angle and turns the Beam page's live overlay on, ?log=1 opens the drawer.
  if (api.isMock && params.get("demo")) {
    await api.connect(els.devSel.value || "mock");
    onStatus(await api.setWritesArmed(true));
    await api.setPolarization("V", true, "rx"); await api.setPolarization("H", true, "rx");
    store.emit("connected"); // let the open page re-read
    if (params.get("demo") === "tx") onStatus(await api.setTxAllowed(true));
    if (params.get("mcp")) onStatus(await api.setMcpLevel(params.get("mcp"))); // e.g. ?demo=tx&mcp=write_tx
    if (params.get("live")) { await api.steer("V", "rx", +params.get("live"), 0); store.emit("connected"); } // ?demo=1&live=35#/beam
  }
  if (params.get("log") === "1") logOpen(true);
  if (api.isMock) window.__f5288 = { api, store }; // dev console / test handle (mock only)
  document.body.dataset.ready = "1";
}
boot().catch((e) => { console.error(e); toast(errMsg(e), "error"); });
