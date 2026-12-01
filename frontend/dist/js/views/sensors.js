// Sensors: temperature + power detectors. Each reading starts an ADC
// conversion (register writes), so it needs "Writes armed". Live charts keep
// the last N readings; temperature (°C) and detectors (dBm) get separate charts (one axis each).
// BIAS_OFF rejections show an inline warning card; TX_OFF power-detector reads (contract
// clarification 9) are neutral info: one muted line above the tiles, tiles stay "—".
// Other valid:false readings are shown as
// "invalid" with the backend's note and are not plotted (NaN gap keeps time alignment).
import { api, errMsg } from "../api.js";
import { h, icon, clear, store, applyGating, lockBanner, seg, toast, confirmDialog, fmt } from "../ui.js";
import { t } from "../i18n.js";
import { lineChart } from "../plots.js";

const N = 120;
const COLORS = ["--s1", "--s2", "--s3", "--s4"];
const S = {
  temp: [], tempTs: [], tempLast: null,
  pd: { V: [[], [], [], []], H: [[], [], [], []] }, pdTs: { V: [], H: [] }, pdLast: { V: null, H: null },
  chartPol: "V", autoMs: 0, timer: 0, busy: false,
  biasOff: null, cal: null, pdUnit: "dBm",
  txOff: { V: false, H: false },
};
let root = null, tempChart = null, pdChart = null, tilesBox = null, biasBox = null, calBox = null, txOffBox = null, offs = [];
const isBias = (m) => typeof m === "string" && m.startsWith("BIAS_OFF:");
const isTxOff = (r) => !!r && !r.valid && typeof r.note === "string" && r.note.startsWith("TX_OFF:");
const push = (a, v) => { a.push(v); if (a.length > N) a.shift(); };

async function readTemp(auto) {
  const r = await api.readTemperature(auto);
  S.tempLast = r; push(S.temp, r.valid ? r.value : NaN); push(S.tempTs, Date.now());
}
async function readPd(pol, auto) {
  const rs = await api.readPowerDetectors(pol, auto);
  S.pdLast[pol] = rs;
  S.txOff[pol] = rs.length > 0 && rs.every(isTxOff);
  rs.forEach((r, i) => i < 4 && push(S.pd[pol][i], r.valid ? r.value : NaN));
  if (rs[0] && rs[0].unit) S.pdUnit = rs[0].unit;
  push(S.pdTs[pol], Date.now());
}
async function run(fn) {
  if (S.busy) return;
  S.busy = true;
  try { await fn(); S.biasOff = null; }
  catch (e) {
    stopAuto();
    const m = errMsg(e);
    if (isBias(m)) S.biasOff = m; // inline card, not a toast
    else if (m !== "cancelled by user") toast(t("sn.fail") + ": " + m, "error");
  }
  S.busy = false;
  renderBias();
  paint();
}
function stopAuto() { if (S.timer) { clearInterval(S.timer); S.timer = 0; S.autoMs = 0; if (root) renderToolbar(); } }
async function startAuto(ms) {
  stopAuto();
  if (!ms) return renderToolbar();
  if (store.status.confirmEveryWrite) {
    const ok = await confirmDialog({ tone: "accent", icon: "info", title: t("dlg.cfmTitle"), body: [t("sn.autoConfirm", { s: ms / 1000 })], ok: t("dlg.cfmOk") });
    if (!ok) return renderToolbar();
  }
  S.autoMs = ms;
  const tick = () => run(async () => { await readTemp(true); await readPd("V", true); await readPd("H", true); });
  S.timer = setInterval(tick, ms);
  tick();
  renderToolbar();
}

// ---------------------------------------------------------------- tiles & charts
function tile(label, r, decimals, unit, sub, color, big) {
  if (isTxOff(r)) r = null; // TX off is information: plain "—", no per-tile error
  const invalid = r && !r.valid;
  return h("div.card.tile" + (big ? ".big" : "") + (invalid ? ".invalid" : ""), { style: big ? { gridRow: "span 2" } : null, title: invalid ? r.note : "" },
    h("div.t-label", color ? h("span.swatch", { style: { background: `var(${color})` } }) : null, label),
    invalid ? h("div.t-val", "—", h("small", t("sn.invalid"))) : h("div.t-val", r ? fmt(r.value, decimals) : "—", h("small", r ? r.unit : unit)),
    invalid ? h("div.t-note", icon("alert"), h("span", r.note || t("sn.invalid"))) : null,
    h("div.t-sub", sub));
}
function paint() {
  if (!root) return;
  clear(txOffBox);
  const off = ["V", "H"].filter((p) => S.txOff[p]);
  if (off.length) txOffBox.appendChild(h("div.hint", { role: "status", style: { marginBottom: "12px" } },
    icon("info"), h("span", t("sn.txOff") + " (" + off.map((p) => p + "-pol").join(", ") + ")")));
  clear(tilesBox);
  const tl = S.tempLast;
  const tv = S.temp.filter(Number.isFinite);
  tilesBox.appendChild(tile(t("sn.temp"), tl, 1, "°C",
    tl ? (tv.length ? t("sn.tempSub", { raw: tl.raw, min: fmt(Math.min(...tv), 1), max: fmt(Math.max(...tv), 1) }) : `raw ${tl.raw}`) : t("sn.noRead"), null, true));
  for (const pol of ["V", "H"]) for (let i = 0; i < 4; i++) {
    const r = S.pdLast[pol] && S.pdLast[pol][i];
    tilesBox.appendChild(tile(`PD ${pol}${i + 1}`, r, 1, S.pdUnit, r ? `${r.name} · raw ${r.raw}` : t("sn.noRead"), pol === S.chartPol ? COLORS[i] : null));
  }
  tempChart && tempChart.set([{ name: t("sn.temp"), color: "--accent", values: S.temp }], S.tempTs);
  const p = S.chartPol;
  pdChart && pdChart.set([0, 1, 2, 3].map((i) => ({ name: `${p}${i + 1}`, color: COLORS[i], values: S.pd[p][i] })), S.pdTs[p]);
}
// ---------------------------------------------------------------- bias warning
async function checkBias() {
  if (!store.status.connected) return;
  try {
    const r = await api.readRegister(0x05);
    if (r.ok && !(r.value & 1)) S.biasOff = S.biasOff || "BIAS_OFF: MBIAS_EN (0x05 bit 0) reads 0";
    else if (r.ok && S.biasOff) S.biasOff = null;
    renderBias();
  } catch { /* reads are best-effort here */ }
}
function renderBias() {
  if (!biasBox) return;
  clear(biasBox);
  if (!S.biasOff) return;
  const go = h("button.btn", { type: "button" }, icon("registers"), t("sn.biasBtn"));
  go.addEventListener("click", () => { store.pendingFocus = { addr: 0x05, defaults: true }; location.hash = "#/registers"; });
  biasBox.appendChild(h("section.card.warn-card", { role: "alert" },
    h("div.mi", icon("alert")),
    h("div.grow",
      h("strong", t("sn.biasTitle")), " ", h("span", t("sn.biasBody")),
      h("div.small.faint.mono", { style: { marginTop: "4px" } }, S.biasOff.replace(/^BIAS_OFF:\s*/, ""))),
    go));
}

// ---------------------------------------------------------------- calibration
async function loadCal() { try { S.cal = await api.getTempCalibration(); } catch { S.cal = null; } renderCal(); }
function renderCal() {
  if (!calBox) return;
  clear(calBox);
  const c = S.cal;
  const calBtn = h("button.btn", { type: "button", "data-need": "write" }, icon("sensors"), t("cal.calibrate"));
  calBtn.addEventListener("click", calDialog);
  const reset = h("button.btn.ghost", { type: "button", disabled: !c || !c.calibrated }, t("cal.reset"));
  reset.addEventListener("click", async () => {
    try { S.cal = await api.resetTempCalibration(); toast(t("cal.resetOk"), "ok", 2500); } catch (e) { toast(errMsg(e), "error"); }
    renderCal();
  });
  calBox.appendChild(h("section.card.cal-card", { "aria-labelledby": "cal-h" },
    h("h2#cal-h", t("cal.title")),
    h("span.mono", `T0 = ${c ? c.t0.toFixed(2) : "—"} °C`),
    c ? (c.calibrated ? h("span.badge.applied", icon("check"), t("cal.done", { c: fmt(c.knownC, 1), d: c.code }))
                      : h("span.badge", t("cal.typical"))) : null,
    h("span.small.faint.cal-formula", t("cal.formula")),
    h("span.grow"),
    h("span.gate", calBtn), reset));
  applyGating(calBox);
}
function calDialog() {
  const d = h("dialog.modal", { "aria-labelledby": "cal-dlg-h" });
  const inp = h("input", { type: "number", step: 0.1, min: -40, max: 125, value: 25, style: { width: "110px" }, "aria-label": t("cal.known") });
  const err = h("div.dlg-err", { role: "alert" });
  const ok = h("button.btn.primary", { type: "button" }, t("cal.ok"));
  const cancel = h("button.btn", { type: "button" }, t("dlg.cancel"));
  d.append(
    h("div.modal-head", h("div.mi", icon("sensors")), h("h2#cal-dlg-h", t("cal.dlgTitle"))),
    h("div.modal-body",
      h("label.field", t("cal.known"), h("span.row", inp, "°C")),
      h("ul", h("li", t("cal.hint1")), h("li", t("cal.hint2"))),
      h("p.small.faint.mono", t("cal.formula")),
      err),
    h("div.modal-foot", cancel, ok));
  const close = () => { d.close(); d.remove(); };
  cancel.addEventListener("click", close);
  d.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
  ok.addEventListener("click", async () => {
    const v = +inp.value;
    if (!Number.isFinite(v)) { err.textContent = t("cal.badNum"); return; }
    ok.disabled = true; err.textContent = "";
    try {
      S.cal = await api.calibrateTemperature(v);
      close(); toast(t("cal.okToast", { t0: S.cal.t0.toFixed(2) }), "ok"); renderCal();
    } catch (e) {
      const m = errMsg(e);
      if (m === "cancelled by user") { ok.disabled = false; return; }
      clear(err).append(icon("alert"), h("span", m.startsWith("NOT_STANDBY:") ? t("cal.notStandby") + " " + m.replace(/^NOT_STANDBY:\s*/, "") : m));
      if (isBias(m)) { S.biasOff = m; renderBias(); }
      ok.disabled = false;
    }
  });
  document.body.appendChild(d);
  d.showModal();
  inp.focus(); inp.select();
}

let toolbar = null;
const append = (el, ...kids) => el.append(...kids.filter((k) => k != null && k !== false));
function renderToolbar() {
  if (!toolbar) return;
  clear(toolbar);
  const b = (ic, lbl, fn) => { const x = h("button.btn", { type: "button", "data-need": "write" }, icon(ic), lbl); x.addEventListener("click", () => run(fn)); return h("span.gate", x); };
  const auto = h("select", { "aria-label": t("sn.auto"), "data-need": "write" },
    [0, 1000, 2000, 5000, 10000].map((ms) => h("option", { value: ms, selected: ms === S.autoMs }, ms ? `${ms / 1000} s` : t("sn.off"))));
  auto.addEventListener("change", () => startAuto(+auto.value));
  append(toolbar, 
    b("sensors", t("sn.readTemp"), () => readTemp()),
    b("bolt", t("sn.readPd", { pol: "V" }), () => readPd("V")),
    b("bolt", t("sn.readPd", { pol: "H" }), () => readPd("H")),
    h("span.grow"),
    h("label.check", { style: { gap: "8px" } }, t("sn.auto"), h("span.gate", auto)),
    S.timer ? h("span.badge.pending", h("span.dot"), t("sn.running")) : null);
  applyGating(toolbar);
}

export function mount(page) {
  root = page;
  toolbar = h("div.row", { style: { marginBottom: "12px" } });
  tilesBox = h("div.tiles");
  txOffBox = h("div");
  biasBox = h("div");
  calBox = h("div", { style: { marginTop: "12px" } });
  const tc = h("div", { "data-empty": t("sn.noData") });
  const pc = h("div", { "data-empty": t("sn.noData") });
  const polSeg = seg([{ value: "V", label: "V-pol" }, { value: "H", label: "H-pol" }], S.chartPol, (v) => { S.chartPol = v; polSeg.set(v); legend.replaceWith(legend = mkLegend()); paint(); }, { label: t("sn.chartPol"), size: "sm" });
  const mkLegend = () => h("div.legend", [0, 1, 2, 3].map((i) => h("span", h("span.swatch", { style: { background: `var(${COLORS[i]})` } }), `${S.chartPol}${i + 1}`)));
  let legend = mkLegend();
  root.append(
    h("div.page-head", h("div.grow", h("h1", t("nav.sensors")), h("p", t("sn.desc"))), lockBanner("write")),
    h("div.hint", { style: { marginBottom: "12px" } }, icon("info"), h("span", t("sn.why"))),
    biasBox, toolbar, txOffBox, tilesBox, calBox,
    h("div.charts",
      h("section.card", { "aria-labelledby": "tc-h" }, h("div.card-head", h("h2#tc-h", t("sn.tempChart")), h("span.sub", t("sn.lastN", { n: N }))), h("div.card-body", tc)),
      h("section.card", { "aria-labelledby": "pc-h" }, h("div.card-head", h("h2#pc-h", t("sn.pdChart")), h("span.sub", t("sn.lastN", { n: N })), h("span.grow"), polSeg), h("div.card-body", legend, pc))));
  // legend lives inside the card body before the chart
  tempChart = lineChart(tc, { label: t("sn.tempChart"), unit: "°C", decimals: 1, height: 220, capacity: N });
  pdChart = lineChart(pc, { label: t("sn.pdChart"), unit: S.pdUnit, decimals: 1, height: 196, capacity: N });
  renderToolbar();
  renderBias();
  paint();
  loadCal();
  checkBias();
  offs = [store.on("status", (s) => { if (!s.connected || !s.writesArmed) stopAuto(); applyGating(root); }),
    store.on("connected", checkBias), store.on("disconnected", () => { S.biasOff = null; renderBias(); })];
  return () => { stopAuto(); offs.forEach((f) => f()); tempChart.destroy(); pdChart.destroy(); tempChart = pdChart = biasBox = calBox = txOffBox = null; root = toolbar = null; };
}
