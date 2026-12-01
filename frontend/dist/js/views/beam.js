// Beam: steering inputs with a live PreviewSteer (pure math), polar + cartesian
// array-factor plots, Apply to hardware (Steer), array geometry, LUT builder
// with fast-beam-step stepping.
import { api, errMsg } from "../api.js";
import { h, icon, clear, store, applyGating, lockBanner, seg, setLocalOff, toast, confirmDialog, fmt, hex, switchBtn } from "../ui.js";
import { t } from "../i18n.js";
import { polarPattern, cartesianPattern } from "../plots.js";
import { defaultArray } from "../f5288.js";

const S = {
  theta: 20, phi: 0, pol: "V", mode: "rx", preview: null, view: "both",
  arr: null, arrDraft: null,
  angles: [-30, -15, 0, 15, 30].map((th) => ({ thetaDeg: th, phiDeg: 0 })),
  sweep: { start: -45, stop: 45, step: 15, phi: 0 },
  lut: [], lutWritten: null, idx: 0, autoMs: 500, timer: 0,
};
let root = null, plots = [], seq = 0, offs = [], banner = null, stepping = false;

// ---------------------------------------------------------------- live beam (read back from hardware)
// Read-only (GetLiveBeam = LCL_REG_RD only). Auto-refresh only after WRITE frames
// (UI or MCP), debounced 300 ms - reads never trigger a refresh, so no read loops.
const LIVE = { on: false, pol: "V", data: null, err: "", busy: false };
const WRITE_MODES = new Set(["LCL_REG_WR", "GBL_REG_WR", "LCL_LUT_WR", "GBL_LUT_WR", "LCL_FST_BM_STR", "GBL_FST_BM_STR"]);
let liveBox = null, liveTimer = 0, thetaCtl = null, showSeg = null, legendBox = null;

// "Show: Computed | Live | Both" - Live/Both need the live toggle; default when
// live is switched on = the user's last explicit choice, else "live".
const SHOW_KEY = "f5288.beamShow";
const prefShow = () => { try { const v = localStorage.getItem(SHOW_KEY); return v === "live" || v === "both" || v === "computed" ? v : null; } catch { return null; } };
const saveShow = (v) => { try { localStorage.setItem(SHOW_KEY, v); } catch { /* private mode */ } };
let showMode = "computed";
const effShow = () => (LIVE.on ? showMode : "computed");
function applyShow() {
  const v = effShow();
  plots.forEach((p) => p.setShow && p.setShow({ computed: v !== "live", live: v !== "computed" }));
  if (showSeg) {
    showSeg.set(v);
    [...showSeg.children].forEach((b, i) => {
      const off = i > 0 && !LIVE.on;
      b.disabled = off;
      b.title = off ? t("bm.showNeedLive") : "";
    });
  }
  if (legendBox) {
    clear(legendBox);
    if (v !== "live") legendBox.append(
      h("span", h("span.swatch", { style: { background: "var(--accent)" } }), t("bm.lgPattern")),
      h("span", h("span.swatch", { style: { background: "var(--text-2)", height: "2px" } }), t("bm.lgCmd")),
      h("span", h("span.swatch", { style: { background: "var(--accent)", width: "8px", height: "8px", borderRadius: "50%" } }), t("bm.lgPeak")));
    if (v !== "computed") legendBox.append(h("span", h("span.swatch", { style: { background: "var(--live)" } }), t("bm.lgLive")));
  }
}
function setLiveOn(v) {
  LIVE.on = v;
  showMode = v ? prefShow() || "live" : "computed";
  applyShow();
  if (v) readLive(); else { clearTimeout(liveTimer); paintLive(); }
}
async function readLive() {
  if (!LIVE.on || LIVE.busy || !store.status.connected) return;
  LIVE.busy = true; renderLive();
  try { LIVE.data = await api.getLiveBeam(LIVE.pol); LIVE.err = ""; } catch (e) { LIVE.data = null; LIVE.err = errMsg(e); }
  LIVE.busy = false;
  paintLive();
}
function paintLive() { plots.forEach((p) => p.setLive && p.setLive(LIVE.on ? LIVE.data : null)); renderLive(); }
function onLiveFrame(f) {
  if (!LIVE.on || !f || f.dir !== "tx" || f.blocked || !WRITE_MODES.has(f.mode)) return;
  clearTimeout(liveTimer); liveTimer = setTimeout(readLive, 300);
}
function renderLive() {
  if (!liveBox) return;
  clear(liveBox);
  const tog = switchBtn({ checked: LIVE.on, label: t("bm.live"), need: "conn", onChange: setLiveOn });
  const polSeg = seg([{ value: "V", label: "V" }, { value: "H", label: "H" }], LIVE.pol, (v) => { LIVE.pol = v; polSeg.set(v); readLive(); }, { label: t("bm.pol"), size: "sm" });
  const rd = h("button.btn.sm", { type: "button", "data-need": "conn", disabled: !LIVE.on || LIVE.busy }, icon("read"), t("bm.liveRead"));
  rd.addEventListener("click", readLive);
  const head = h("div.row.live-head", tog, polSeg, rd, h("span.small.faint", t("bm.liveSub")));
  liveBox.append(head);
  if (LIVE.on) {
    const d = LIVE.data;
    if (LIVE.err) liveBox.append(h("div.small", { style: { color: "var(--red)" } }, LIVE.err));
    else if (d) {
      if (!d.polEnabled) liveBox.append(h("div.hint", icon("info"), h("span", t("bm.livePolOff", { pol: d.pol }))));
      const rows = d.phaseCodes.map((c, i) => h("tr" + (d.enabled[i] ? "" : ".off"),
        h("td", `${d.pol}${i + 1}`), h("td", d.enabled[i] ? t("bm.liveOn") : t("bm.liveOff")),
        h("td.num.mono", c), h("td.num.mono", fmt(c * 5.625, 3) + "°"), h("td.num.mono", fmt(d.gainDb[i], 1) + " dB")));
      const copy = h("button.btn.sm", { type: "button", disabled: !d.polEnabled }, icon("copy"), t("bm.liveCopy"));
      copy.addEventListener("click", () => { S.theta = d.estimatedThetaDeg; if (thetaCtl) thetaCtl.update(S.theta); preview(); });
      liveBox.append(h("div.live-grid",
        h("table.tbl", h("thead", h("tr", h("th", t("bm.ch")), h("th", ""), h("th.num", t("bm.code")), h("th.num", t("bm.phase")), h("th.num", t("bm.liveGain")))), h("tbody", rows)),
        h("div.stack",
          h("dl.kv",
            h("dt", t("bm.mode")), h("dd", d.mode.toUpperCase()),
            h("dt", t("bm.livePeak")), h("dd", d.polEnabled ? `θ ${fmt(d.peakThetaDeg, 1)}° · ${fmt(d.peakDb, 1)} dB` : "—"),
            h("dt", t("bm.liveEst")), h("dd", `θ ${fmt(d.estimatedThetaDeg, 1)}°`),
            h("dt", t("bm.liveAt")), h("dd", new Date(d.ts).toTimeString().slice(0, 8))),
          h("div.row", copy, h("span.small.faint", t("bm.liveAuto"))))));
    } else liveBox.append(h("div.small.faint", LIVE.busy ? "…" : t("bm.liveNone")));
  }
  applyGating(liveBox);
}
function refreshBanner() {
  if (!banner) return;
  const nb = lockBanner(S.mode === "tx" ? "tx" : "write");
  banner.replaceWith(nb); banner = nb;
}

// ---------------------------------------------------------------- preview
async function preview() {
  const my = ++seq;
  try {
    const p = await api.previewSteer(S.theta, S.phi);
    if (my !== seq) return; // stale reply
    S.preview = p;
    paintPreview();
  } catch (e) { toast(errMsg(e), "error"); }
}
let previewTable = null, previewKv = null;
function paintPreview() {
  const p = S.preview;
  plots.forEach((pl) => pl.set(p));
  if (!p || !previewTable) return;
  clear(previewTable);
  p.phaseCodes.forEach((c, i) => previewTable.appendChild(h("tr",
    h("td", `${S.pol}${i + 1}`), h("td.num.mono", c), h("td.num.mono", hex(c, 2)), h("td.num.mono", fmt(p.phaseDeg[i], 3) + "°"))));
  clear(previewKv).append(
    h("dt", t("bm.commanded")), h("dd", `θ ${fmt(p.thetaDeg, 1)}° · φ ${fmt(p.phiDeg, 1)}°`),
    h("dt", t("bm.achieved")), h("dd", `θ ${fmt(p.achievedThetaDeg, 1)}°`),
    h("dt", t("bm.error")), h("dd", `${fmt(p.achievedThetaDeg - p.thetaDeg, 1)}°`));
}

// ---------------------------------------------------------------- steering card
function numSlider(sym, label, min, max, step, get, set) {
  const r = h("input", { type: "range", min, max, step, value: get(), "aria-label": label });
  const n = h("input", { type: "number", min, max, step: 0.1, value: get(), "aria-label": label + " (°)" });
  r.addEventListener("input", () => { set(+r.value); n.value = r.value; preview(); });
  n.addEventListener("input", () => { const v = +n.value; if (Number.isFinite(v) && v >= min && v <= max) { set(v); r.value = v; preview(); } });
  n.addEventListener("change", () => { let v = Math.min(max, Math.max(min, +n.value || 0)); set(v); n.value = v; r.value = v; preview(); });
  const row = h("div.inp-row", h("span.sym", { "aria-hidden": "true" }, sym), r, n);
  row.update = (v) => { r.value = v; n.value = v; };
  return row;
}
function steerCard() {
  previewTable = h("tbody");
  previewKv = h("dl.kv");
  const need = () => (S.mode === "tx" ? "tx" : "write");
  const apply = h("button.btn.primary", { type: "button", "data-need": need() }, icon("bolt"), t("bm.apply"));
  apply.addEventListener("click", async () => {
    apply.dataset.localOff = "1"; applyGating(apply.parentElement);
    try {
      const chs = await api.steer(S.pol, S.mode, S.theta, S.phi);
      toast(t("bm.applied", { pol: S.pol, th: fmt(S.theta, 1), codes: chs.map((c) => c.phaseCode).join(", ") }), "ok");
    } catch (e) { if (errMsg(e) !== "cancelled by user") toast(t("bm.applyFail") + ": " + errMsg(e), "error"); }
    delete apply.dataset.localOff; applyGating(apply.parentElement);
  });
  const polSeg = seg([{ value: "V", label: "V-pol" }, { value: "H", label: "H-pol" }], S.pol, (v) => { S.pol = v; polSeg.set(v); paintPreview(); renderLut(); }, { label: t("bm.pol"), size: "sm" });
  const modeSeg = seg([{ value: "rx", label: "RX" }, { value: "tx", label: "TX", cls: "tx-opt" }], S.mode, (v) => {
    S.mode = v; modeSeg.set(v); apply.dataset.need = need(); applyGating(apply.parentElement); renderLut(); refreshBanner();
  }, { label: t("bm.mode"), size: "sm" });
  return h("section.card", { "aria-labelledby": "steer-h" },
    h("div.card-head", h("h2#steer-h", t("bm.steering")), h("span.sub", t("bm.steeringSub"))),
    h("div.card-body.stack",
      (thetaCtl = numSlider("θ", t("bm.theta"), -90, 90, 1, () => S.theta, (v) => (S.theta = v))),
      numSlider("φ", t("bm.phi"), -180, 180, 1, () => S.phi, (v) => (S.phi = v)),
      h("div.row", h("span.small.muted", { style: { width: "86px" } }, t("bm.pol")), polSeg),
      h("div.row", h("span.small.muted", { style: { width: "86px" } }, t("bm.mode")), modeSeg),
      h("table.tbl", h("thead", h("tr", h("th", t("bm.ch")), h("th.num", t("bm.code")), h("th.num", "hex"), h("th.num", t("bm.phase")))), previewTable),
      previewKv,
      h("div.row", h("span.gate", apply), h("span.small.faint", t("bm.applyHint")))));
}

// ---------------------------------------------------------------- pattern card
function patternCard() {
  const box = h("div.plots");
  const view = seg([{ value: "both", label: t("bm.both") }, { value: "polar", label: t("bm.polar") }, { value: "cart", label: t("bm.cart") }], S.view,
    (v) => { S.view = v; view.set(v); layoutPlots(); }, { label: t("bm.view"), size: "sm" });
  const pp = h("div.plot", h("h3", t("bm.polarTitle")));
  const cp = h("div.plot", h("h3", t("bm.cartTitle")));
  box.append(pp, cp);
  plots = [polarPattern(pp, t("bm.polarTitle")), cartesianPattern(cp, t("bm.cartTitle"))];
  function layoutPlots() { pp.style.display = S.view === "cart" ? "none" : ""; cp.style.display = S.view === "polar" ? "none" : ""; plots.forEach((p) => p.redraw()); }
  layoutPlots();
  showSeg = seg([{ value: "computed", label: t("bm.showComputed") }, { value: "live", label: t("bm.showLive") }, { value: "both", label: t("bm.both") }], effShow(),
    (v) => { if (!LIVE.on) return; showMode = v; saveShow(v); applyShow(); }, { label: t("bm.show"), size: "sm" });
  legendBox = h("div.legend", { style: { marginTop: "8px" } });
  const card = h("section.card", { "aria-labelledby": "af-h" },
    h("div.card-head", h("h2#af-h", t("bm.af")), h("span.sub", t("bm.afSub")), h("span.grow"),
      h("span.small.muted.show-lbl", t("bm.show") + ":"), showSeg, view),
    h("div.card-body", box, legendBox,
      (liveBox = h("div.live-box"))));
  applyShow();
  return card;
}

// ---------------------------------------------------------------- geometry card
const lam2 = () => defaultArray(28);
function geometryCard() {
  if (!S.arrDraft) S.arrDraft = JSON.parse(JSON.stringify(S.arr || lam2()));
  const d = S.arrDraft;
  const body = h("tbody");
  const freq = h("input", { type: "number", min: 1, max: 100, step: 0.1, value: d.freqGHz, "aria-label": t("bm.freq"), style: { width: "96px" } });
  freq.addEventListener("change", () => (d.freqGHz = +freq.value));
  d.elements.forEach((e, i) => {
    const x = h("input", { type: "number", step: 0.001, value: e.xMm, "aria-label": t("bm.elx", { n: i + 1 }) });
    const y = h("input", { type: "number", step: 0.001, value: e.yMm, "aria-label": t("bm.ely", { n: i + 1 }) });
    x.addEventListener("change", () => (e.xMm = +x.value));
    y.addEventListener("change", () => (e.yMm = +y.value));
    body.appendChild(h("tr", h("td", `${t("bm.ch")} ${i + 1}`), h("td", x), h("td", y)));
  });
  const preset = h("button.btn", { type: "button" }, t("bm.preset"));
  preset.addEventListener("click", () => { S.arrDraft = lam2(); rerenderGeo(); });
  const applyBtn = h("button.btn.primary", { type: "button" }, icon("check"), t("bm.geoApply"));
  applyBtn.addEventListener("click", async () => {
    try { S.arr = await api.setArray(d); S.arrDraft = JSON.parse(JSON.stringify(S.arr)); toast(t("bm.geoOk"), "ok", 2000); rerenderGeo(); preview(); }
    catch (e) { toast(errMsg(e), "error"); }
  });
  const lam = 299792458 / (d.freqGHz * 1e9) * 1e3;
  return h("section.card#geo-card", { "aria-labelledby": "geo-h" },
    h("div.card-head", h("h2#geo-h", t("bm.geo")), h("span.sub", t("bm.geoSub"))),
    h("div.card-body.stack",
      h("div.row", h("label.field", t("bm.freq"), h("span.row", freq, "GHz")), h("span.small.faint", `λ = ${lam.toFixed(3)} mm · λ/2 = ${(lam / 2).toFixed(3)} mm`)),
      h("table.tbl.geo-tbl", h("thead", h("tr", h("th", ""), h("th", "x (mm)"), h("th", "y (mm)"))), body),
      h("div.row", preset, applyBtn)));
}
function rerenderGeo() { const old = root && root.querySelector("#geo-card"); if (old) old.replaceWith(geometryCard()); }

// ---------------------------------------------------------------- LUT card
function stopAuto() { if (S.timer) { clearInterval(S.timer); S.timer = 0; renderStepper(); } }
async function step(idx, auto) {
  const n = S.lut.length;
  if (!n || stepping) return; // drop a tick while the previous step is still in flight
  stepping = true;
  idx = ((idx % n) + n) % n;
  try {
    const r = await api.fastBeamStep(S.pol, S.mode, idx, auto);
    if (!r.ok) { stopAuto(); toast(t("bm.stepFail") + ": " + r.error, "error"); return; }
    S.idx = idx;
  } catch (e) { stopAuto(); if (errMsg(e) !== "cancelled by user") toast(t("bm.stepFail") + ": " + errMsg(e), "error"); }
  finally { stepping = false; }
  renderStepper(); markRow();
}
let lutBox = null, stepBox = null, lutTable = null;
function renderLut() {
  if (!lutBox) return;
  clear(lutBox);
  // angle list
  const list = h("tbody");
  S.angles.forEach((a, i) => {
    const th = h("input", { type: "number", min: -90, max: 90, step: 0.5, value: a.thetaDeg, "aria-label": t("bm.angTheta", { n: i }) });
    const ph = h("input", { type: "number", min: -180, max: 180, step: 1, value: a.phiDeg, "aria-label": t("bm.angPhi", { n: i }) });
    th.addEventListener("change", () => (a.thetaDeg = +th.value));
    ph.addEventListener("change", () => (a.phiDeg = +ph.value));
    const mv = (d) => { const j = i + d; if (j < 0 || j >= S.angles.length) return; [S.angles[i], S.angles[j]] = [S.angles[j], S.angles[i]]; renderLut(); };
    const up = h("button.btn.ghost.icon.sm", { type: "button", "aria-label": t("bm.up", { n: i }), disabled: i === 0 }, icon("up"));
    const dn = h("button.btn.ghost.icon.sm", { type: "button", "aria-label": t("bm.down", { n: i }), disabled: i === S.angles.length - 1 }, icon("down"));
    const rm = h("button.btn.ghost.icon.sm", { type: "button", "aria-label": t("bm.remove", { n: i }) }, icon("x"));
    up.addEventListener("click", () => mv(-1)); dn.addEventListener("click", () => mv(1));
    rm.addEventListener("click", () => { S.angles.splice(i, 1); renderLut(); });
    list.appendChild(h("tr", h("td.mono", i), h("td", th), h("td", ph), h("td", { style: { whiteSpace: "nowrap" } }, up, dn, rm)));
  });
  const add = h("button.btn.sm", { type: "button" }, icon("plus"), t("bm.add"));
  add.addEventListener("click", () => { const last = S.angles[S.angles.length - 1]; S.angles.push({ thetaDeg: last ? Math.min(90, last.thetaDeg + 5) : 0, phiDeg: last ? last.phiDeg : 0 }); renderLut(); });
  const sw = S.sweep;
  const sIn = (k, lbl) => { const e = h("input", { type: "number", step: 0.5, value: sw[k], "aria-label": lbl, style: { width: "70px" } }); e.addEventListener("change", () => (sw[k] = +e.value)); return h("label.field", lbl, e); };
  const gen = h("button.btn.sm", { type: "button" }, t("bm.generate"));
  gen.addEventListener("click", () => {
    if (!(sw.step > 0)) return toast(t("bm.badStep"), "error");
    const out = [];
    const dir = sw.stop >= sw.start ? 1 : -1;
    for (let v = sw.start; dir > 0 ? v <= sw.stop + 1e-9 : v >= sw.stop - 1e-9; v += dir * sw.step) { out.push({ thetaDeg: +v.toFixed(3), phiDeg: sw.phi }); if (out.length >= 1024) break; }
    S.angles = out; renderLut();
  });
  const build = h("button.btn", { type: "button" }, icon("refresh"), t("bm.build"));
  build.addEventListener("click", async () => {
    try { S.lut = await api.buildLut(S.angles); S.lutWritten = null; S.idx = 0; stopAuto(); renderLut(); } catch (e) { toast(errMsg(e), "error"); }
  });
  const write = h("button.btn.primary", { type: "button", "data-need": "write" }, icon("upload"), t("bm.write"));
  if (!S.lut.length) setLocalOff(write, true, t("bm.buildFirst"));
  write.addEventListener("click", async () => {
    try {
      const r = await api.writeLut(S.pol, S.mode, S.lut);
      if (r.ok) { S.lutWritten = `${S.pol}/${S.mode}`; toast(t("bm.lutOk", { n: S.lut.length }), "ok"); } else toast(t("bm.lutFail") + ": " + r.error, "error");
    } catch (e) { if (errMsg(e) !== "cancelled by user") toast(t("bm.lutFail") + ": " + errMsg(e), "error"); }
    renderStepper();
  });
  lutTable = h("tbody");
  S.lut.forEach((e) => lutTable.appendChild(h("tr", { "data-idx": e.index },
    h("td.mono", e.index), h("td.num.mono", fmt(e.thetaDeg, 1)), h("td.num.mono", fmt(e.phiDeg, 1)),
    ...e.phaseCodes.map((c) => h("td.num.mono", c)))));
  stepBox = h("div");
  lutBox.append(h("div.lut-grid",
    h("div.stack",
      h("div.row", h("h3.small", t("bm.angles")), h("span.faint.small", `(${S.angles.length})`), h("span.grow"), add),
      h("div.tbl-wrap", { style: { maxHeight: "220px" } }, h("table.tbl", h("thead", h("tr", h("th", "#"), h("th", "θ (°)"), h("th", "φ (°)"), h("th", ""))), list)),
      h("div.row", { style: { alignItems: "flex-end" } }, sIn("start", t("bm.start")), sIn("stop", t("bm.stop")), sIn("step", t("bm.step")), sIn("phi", "φ"), gen)),
    h("div.stack",
      h("div.row", build, h("span.gate", write), h("span.small.faint", t("bm.target", { pol: S.pol, mode: S.mode.toUpperCase() }))),
      S.lut.length
        ? h("div.tbl-wrap", { style: { maxHeight: "220px" } }, h("table.tbl", h("thead", h("tr", h("th", t("bm.idx")), h("th.num", "θ"), h("th.num", "φ"), ...[1, 2, 3, 4].map((c) => h("th.num", `${S.pol}${c}`)))), lutTable))
        : h("div.empty.small", t("bm.noLut")),
      stepBox)));
  renderStepper(); markRow();
  applyGating(lutBox);
}
function markRow() {
  if (!lutTable) return;
  for (const tr of lutTable.children) tr.classList.toggle("sel", +tr.dataset.idx === S.idx && !!S.lutWritten);
}
function renderStepper() {
  if (!stepBox) return;
  clear(stepBox);
  const need = S.mode === "tx" ? "tx" : "write";
  const ready = S.lut.length && S.lutWritten === `${S.pol}/${S.mode}`;
  const why = !S.lut.length ? t("bm.buildFirst") : t("bm.writeFirst");
  const mk = (ic, lbl, fn) => { const b = h("button.btn.icon", { type: "button", "aria-label": lbl, title: lbl, "data-need": need }, icon(ic)); b.addEventListener("click", fn); if (!ready) setLocalOff(b, true, why); return h("span.gate", b); };
  const e = S.lut[S.idx];
  const autoBtn = h("button.btn", { type: "button", "data-need": need, "aria-pressed": String(!!S.timer) }, icon(S.timer ? "pause" : "play"), S.timer ? t("bm.autoStop") : t("bm.autoStart"));
  if (!ready) setLocalOff(autoBtn, true, why);
  autoBtn.addEventListener("click", async () => {
    if (S.timer) return stopAuto();
    if (store.status.confirmEveryWrite) {
      const ok = await confirmDialog({ tone: "accent", icon: "info", title: t("dlg.cfmTitle"), body: [t("bm.autoConfirm", { ms: S.autoMs })], ok: t("dlg.cfmOk") });
      if (!ok) return;
    }
    S.timer = setInterval(() => step(S.idx + 1, true), S.autoMs);
    renderStepper();
  });
  const iv = h("select", { "aria-label": t("bm.interval") }, [100, 250, 500, 1000, 2000].map((ms) => h("option", { value: ms, selected: ms === S.autoMs }, ms < 1000 ? `${ms} ms` : `${ms / 1000} s`)));
  iv.addEventListener("change", () => { S.autoMs = +iv.value; if (S.timer) { clearInterval(S.timer); S.timer = setInterval(() => step(S.idx + 1, true), S.autoMs); } });
  stepBox.append(h("div.stepper", { role: "group", "aria-label": t("bm.stepper") },
    h("strong.small", t("bm.stepper")),
    mk("prev", t("bm.prev"), () => step(S.idx - 1)),
    h("span.idx", { "aria-live": "polite" }, e ? `#${S.idx} · θ ${fmt(e.thetaDeg, 1)}°` : "—"),
    mk("next", t("bm.next"), () => step(S.idx + 1)),
    h("span.gate", autoBtn), iv,
    S.mode === "tx" ? h("span.badge.tx", t("bm.fbsTx")) : null));
  applyGating(stepBox);
}
function lutCard() {
  lutBox = h("div");
  const card = h("section.card", { "aria-labelledby": "lut-h" },
    h("div.card-head", h("h2#lut-h", t("bm.lut")), h("span.sub", t("bm.lutSub"))),
    h("div.card-body", lutBox));
  renderLut();
  return card;
}

// ---------------------------------------------------------------- page
export function mount(page) {
  root = page;
  plots.forEach((p) => p.destroy());
  root.append(
    h("div.page-head", h("div.grow", h("h1", t("nav.beam")), h("p", t("bm.desc"))), (banner = lockBanner(S.mode === "tx" ? "tx" : "write"))),
    h("div.beam-grid", steerCard(), patternCard()),
    h("div.beam-grid", geometryCard(), lutCard()));
  (async () => {
    try { if (!S.arr) { S.arr = await api.getArray(); S.arrDraft = null; rerenderGeo(); } } catch (e) { toast(errMsg(e), "error"); }
    preview();
  })();
  if (api.isMock && !LIVE.demo && new URLSearchParams(location.search).get("live")) { LIVE.demo = true; LIVE.on = true; showMode = prefShow() || "live"; applyShow(); } // demo hook (mock only)
  paintPreview();
  renderLive();
  if (LIVE.on) readLive();
  applyGating(root);
  offs = [store.on("status", (s) => { if (!s.connected || !s.writesArmed || (S.mode === "tx" && !s.txAllowed)) stopAuto(); applyGating(root); }),
    api.on("spi:frame", onLiveFrame),
    store.on("disconnected", () => { LIVE.data = null; paintLive(); }),
    store.on("connected", () => { if (LIVE.on) readLive(); })];
  return () => { stopAuto(); clearTimeout(liveTimer); offs.forEach((f) => f()); plots.forEach((p) => p.destroy()); plots = []; root = null; lutBox = stepBox = lutTable = previewTable = banner = liveBox = thetaCtl = showSeg = legendBox = null; };
}
