// Channels: V-pol and H-pol rows of 4 channel cards. Sliders update the
// display on `input` and apply on release (`change`), debounced per card;
// only the latest value is sent, and the card reverts to the backend's state on error.
import { api, errMsg } from "../api.js";
import { h, icon, clear, store, applyGating, lockBanner, switchBtn, seg, debounce, hex, toast } from "../ui.js";
import { t } from "../i18n.js";
import { PHASE_LSB, gainRange, gainCodeForDb, gainDbForCode, phaseCode } from "../f5288.js";

const POLS = ["V", "H"];
const S = {
  ch: new Map(), // "V1" -> { srv, loc, status, err, busy, again }
  pol: { V: { enabled: false, mode: "rx" }, H: { enabled: false, mode: "rx" } },
  loaded: false,
};
for (const p of POLS) for (let c = 1; c <= 4; c++) {
  const srv = { pol: p, ch: c, mode: "rx", enabled: true, phaseCode: 0, phaseDeg: 0, gainCode: 255, gainDb: 0 };
  S.ch.set(p + c, { srv, loc: { ...srv }, status: "idle", err: "" });
}
let cards = new Map(), polHeads = {}, root = null;

function setFromServer(cs) {
  const k = cs.pol + cs.ch, e = S.ch.get(k);
  if (!e) return;
  e.srv = { ...cs };
  e.loc = { ...cs };
  S.pol[cs.pol].mode = cs.mode;
  if (typeof cs.polEnabled === "boolean") S.pol[cs.pol].enabled = cs.polEnabled; // CTRL_CFG V_EN/H_EN
}
async function load() {
  if (!store.status.connected) return;
  try {
    const [chs, ctrl] = await Promise.all([api.getChannels(), api.readRegister(0x00)]);
    chs.forEach(setFromServer);
    if (ctrl && ctrl.ok) { S.pol.V.enabled = !!(ctrl.value & 1); S.pol.H.enabled = !!(ctrl.value & 2); }
    S.loaded = true;
    for (const e of S.ch.values()) if (e.status !== "error") e.status = "idle";
    render();
  } catch (e) { toast(errMsg(e), "error"); }
}

// ---------------------------------------------------------------- apply
const debouncers = new Map();
function scheduleApply(k) {
  if (!debouncers.has(k)) debouncers.set(k, debounce(() => apply(k), 160));
  debouncers.get(k)();
}
async function apply(k) {
  const e = S.ch.get(k);
  if (e.busy) { e.again = true; return; }
  e.busy = true; e.status = "pending"; e.err = ""; paint(k);
  const l = e.loc;
  try {
    const cs = await api.setChannel(l.pol, l.ch, S.pol[l.pol].mode, l.enabled, l.phaseDeg, l.gainDb);
    e.srv = { ...cs };
    if (!e.again) e.loc = { ...cs };
    e.status = "applied";
  } catch (err) {
    e.err = errMsg(err);
    e.status = e.err === "cancelled by user" ? "idle" : "error";
    e.loc = { ...e.srv }; e.again = false;
  }
  e.busy = false;
  if (e.again) { e.again = false; return apply(k); }
  paint(k);
}

// ---------------------------------------------------------------- card
function dial(deg) {
  const ns = "http://www.w3.org/2000/svg";
  const s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", "-30 -30 60 60"); s.setAttribute("class", "dial"); s.setAttribute("aria-hidden", "true");
  const mk = (tag, a) => { const e = document.createElementNS(ns, tag); for (const [k, v] of Object.entries(a)) e.setAttribute(k, v); s.appendChild(e); return e; };
  mk("circle", { class: "ring", r: 27 });
  for (let a = 0; a < 360; a += 45) { const r = (a * Math.PI) / 180; mk("line", { class: "tick", x1: 23 * Math.sin(r), y1: -23 * Math.cos(r), x2: 27 * Math.sin(r), y2: -27 * Math.cos(r) }); }
  const needle = mk("line", { class: "needle", x1: 0, y1: 0, x2: 0, y2: -21 });
  mk("circle", { class: "hub", r: 3 });
  s.set = (d) => needle.setAttribute("transform", `rotate(${d})`);
  s.set(deg);
  return s;
}
function statusBadge(e) {
  const map = { pending: ["pending", t("ch.pending")], applied: ["applied", t("ch.applied")], error: ["error", t("ch.error")], idle: ["", S.loaded ? t("ch.synced") : t("ch.unknown")] };
  const [cls, txt] = map[e.status] || map.idle;
  return h("span.badge" + (cls ? "." + cls : ""), { title: e.err || "" }, h("span.dot"), txt);
}

function card(pol, ch) {
  const k = pol + ch;
  const e = () => S.ch.get(k);
  const need = () => (S.pol[pol].mode === "tx" ? "tx" : "write");
  const el = h("article.card.ch-card", { "aria-label": `${pol}${ch}` });
  const badgeBox = h("span");
  const en = switchBtn({ checked: e().loc.enabled, label: t("ch.enable", { ch: pol + ch }), hideLabel: true, need: need(), onChange: (v) => { e().loc.enabled = v; edited(); scheduleApply(k); } });
  const dl = dial(e().loc.phaseDeg);
  const phNum = h("input.num-sm", { type: "number", min: 0, max: 360 - PHASE_LSB, step: PHASE_LSB, "aria-label": t("ch.phaseDeg", { ch: pol + ch }), "data-need": need() });
  const phRange = h("input", { type: "range", min: 0, max: 63, step: 1, "aria-label": t("ch.phase", { ch: pol + ch }), "data-need": need() });
  const phCode = h("div.code");
  const gNum = h("input.num-sm", { type: "number", step: 0.1, "aria-label": t("ch.gainDb", { ch: pol + ch }), "data-need": need() });
  const gRange = h("input", { type: "range", step: 0.1, "aria-label": t("ch.gain", { ch: pol + ch }), "data-need": need() });
  const gCode = h("div.code");
  const errEl = h("div.ch-err", { role: "alert" });

  function edited() { const x = e(); if (x.status !== "pending") { x.status = "pending"; x.err = ""; } update(); }
  phRange.addEventListener("input", () => { e().loc.phaseDeg = +phRange.value * PHASE_LSB; edited(); });
  phRange.addEventListener("change", () => scheduleApply(k));
  phNum.addEventListener("change", () => { const v = +phNum.value; if (!Number.isFinite(v)) return update(); e().loc.phaseDeg = phaseCode(v) * PHASE_LSB; edited(); scheduleApply(k); });
  gRange.addEventListener("input", () => { e().loc.gainDb = +gRange.value; edited(); });
  gRange.addEventListener("change", () => scheduleApply(k));
  gNum.addEventListener("change", () => { const r = gainRange(S.pol[pol].mode); let v = +gNum.value; if (!Number.isFinite(v)) return update(); v = Math.min(r.max, Math.max(r.min, v)); e().loc.gainDb = v; edited(); scheduleApply(k); });

  function update() {
    const x = e(), l = x.loc, mode = S.pol[pol].mode, r = gainRange(mode);
    el.classList.toggle("off", !l.enabled);
    el.classList.toggle("poloff", l.enabled && !S.pol[pol].enabled);
    en.set(l.enabled);
    const pc = phaseCode(l.phaseDeg);
    dl.set(l.phaseDeg);
    if (document.activeElement !== phNum) phNum.value = (+l.phaseDeg).toFixed(3);
    phRange.value = pc;
    const appliedPhase = x.status !== "pending" && x.srv.phaseCode === pc;
    phCode.textContent = `${appliedPhase ? "" : "≈ "}${t("ch.code")} ${pc} · ${hex(pc, 2)} · ${mode.toUpperCase()}`;
    gRange.min = r.min; gRange.max = r.max;
    gRange.value = l.gainDb;
    gNum.min = r.min; gNum.max = r.max;
    if (document.activeElement !== gNum) gNum.value = (+l.gainDb).toFixed(1);
    const appliedGain = x.status !== "pending";
    const gc = appliedGain ? x.srv.gainCode : gainCodeForDb(mode, l.gainDb);
    gCode.textContent = `${appliedGain ? "" : "≈ "}${t("ch.code")} ${gc} · ${hex(gc, 2)} · ${gainDbForCode(mode, gc).toFixed(1)} dB`;
    clear(badgeBox).appendChild(statusBadge(x));
    errEl.textContent = x.status === "error" ? x.err : "";
    for (const c of [en, phNum, phRange, gNum, gRange]) c.dataset.need = need();
  }
  el.append(
    h("div.ch-top", h("span.chname", pol + ch), badgeBox, h("span.gate", en)),
    h("div.ch-body",
      h("div.ch-phase", dl, h("div.ch-ctl",
        h("span.lbl", t("ch.phaseLbl")), h("span.numwrap.gate", phNum, "°"),
        h("span.gate", { style: { gridColumn: "1 / -1" } }, phRange), phCode)),
      h("div.ch-ctl",
        h("span.lbl", t("ch.gainLbl")), h("span.numwrap.gate", gNum, "dB"),
        h("span.gate", { style: { gridColumn: "1 / -1" } }, gRange), gCode)),
    errEl);
  el.update = update;
  update();
  return el;
}
function paint(k) { const c = cards.get(k); if (c) { c.update(); applyGating(c); } }

// ---------------------------------------------------------------- polarization header
function polHead(pol) {
  const st = S.pol[pol];
  const needEn = st.mode === "tx" ? "tx" : "write";
  const busy = { v: false };
  async function setPol(enabled, mode) {
    if (busy.v) return;
    busy.v = true;
    try {
      const chs = await api.setPolarization(pol, enabled, mode);
      chs.forEach(setFromServer);
      st.enabled = enabled; st.mode = mode;
    } catch (e) { if (errMsg(e) !== "cancelled by user") toast(`${pol}-pol: ${errMsg(e)}`, "error"); }
    busy.v = false;
    render();
  }
  const en = switchBtn({ checked: st.enabled, label: t("ch.polEnable"), need: needEn, onChange: (v) => setPol(v, st.mode) });
  const md = seg([
    { value: "rx", label: "RX", need: "write" },
    { value: "tx", label: "TX", need: "tx", cls: "tx-opt" },
  ], st.mode, (m) => setPol(st.enabled, m), { label: t("ch.modeFor", { pol }) });
  return h("div.pol-head",
    h("div.polname", h("h2", t("ch.pol", { pol })), h("span.faint.small", t(pol === "V" ? "ch.vert" : "ch.horiz"))),
    h("span.gate", en), h("span.gate", md),
    st.mode === "tx" ? h("span.badge.tx", icon("alert"), t("ch.txActive")) : null,
    h("span.faint.small", { style: { marginLeft: "auto" } }, t("ch.polHint", { pol })));
}

// ---------------------------------------------------------------- page
function render() {
  if (!root) return;
  clear(root);
  cards = new Map();
  const refresh = h("button.btn", { type: "button", "data-need": "conn" }, icon("refresh"), t("ch.refresh"));
  refresh.addEventListener("click", load);
  root.append(h("div.page-head",
    h("div.grow", h("h1", t("nav.channels")), h("p", t("ch.desc"))),
    h("div.row", lockBanner(S.pol.V.mode === "tx" || S.pol.H.mode === "tx" ? "tx" : "write"), refresh)));
  if (!store.status.connected) root.appendChild(h("div.hint", { style: { marginBottom: "12px" } }, icon("info"), t("ch.notConnected")));
  for (const p of POLS) {
    const grid = h("div.ch-grid");
    for (let c = 1; c <= 4; c++) { const cd = card(p, c); cards.set(p + c, cd); grid.appendChild(cd); }
    root.appendChild(h("section.pol", { "aria-label": t("ch.pol", { pol: p }) }, polHead(p), grid));
  }
  root.appendChild(h("p.small.faint", t("ch.foot")));
  applyGating(root);
}

export function mount(page) {
  root = page;
  render();
  if (store.status.connected) load();
  const offs = [store.on("connected", load), store.on("disconnected", () => { S.loaded = false; render(); }),
    store.on("status", () => applyGating(root))];
  return () => { offs.forEach((f) => f()); root = null; };
}
