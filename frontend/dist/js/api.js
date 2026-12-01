// The one API object the UI talks to. Under Wails it forwards to
// window.go.app.App / window.runtime.EventsOn; in a plain browser it uses the
// in-JS mock (js/mock.js). It also normalises results once so pages don't
// have to: errors become plain strings, Go nil slices become [], ints are ints.

import { createMock } from "./mock.js";
import { t } from "./i18n.js";

const wails = () => (typeof window !== "undefined" && window.go && window.go.app && window.go.app.App) || null;
const hasWailsHints = () => typeof window !== "undefined" && !!(window.runtime || window.WailsInvoke || window.wails || window.chrome?.webview);

let mock = null;
let mode = "pending"; // "wails" | "mock"
const MCP0 = { level: "off", clients: 0, txExpiresAt: null, lastCall: null };
let lastStatus = { connected: false, device: null, chip: null, writesArmed: false, txAllowed: false, confirmEveryWrite: false, mcp: { ...MCP0 } };
let confirmHook = null; // async (description) => bool ; set by the UI

const safeStore = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
};

/** Resolve the backend. Waits briefly for Wails to inject bindings. */
async function init() {
  if (wails()) { mode = "wails"; return mode; }
  if (hasWailsHints()) {
    for (let i = 0; i < 40 && !wails(); i++) await new Promise((r) => setTimeout(r, 50));
    if (wails()) { mode = "wails"; return mode; }
  }
  mock = createMock({ storage: safeStore });
  mode = "mock";
  return mode;
}

export const errMsg = (e) => (typeof e === "string" ? e : e && e.message ? e.message : String(e ?? "unknown error"));
const int = (x) => Math.round(Number(x) || 0);
const arr = (x) => (Array.isArray(x) ? x : []);

async function raw(name, ...args) {
  const be = mode === "wails" ? wails() : mock && mock.api;
  if (!be || typeof be[name] !== "function") throw `backend method ${name} unavailable`;
  try { return await be[name](...args); } catch (e) { throw errMsg(e); }
}

// ---- normalisers ----------------------------------------------------------
const nClass = (c) => ({ class: (c && c.class) || "write", reasons: arr(c && c.reasons) });
const nWrite = (r) => ({ ok: !!(r && r.ok), class: nClass(r && r.class), error: (r && r.error) || "" });
const nStatus = (s) => {
  const m = s?.mcp || {};
  lastStatus = { connected: !!s?.connected, device: s?.device || null, chip: s?.chip || null, writesArmed: !!s?.writesArmed, txAllowed: !!s?.txAllowed, confirmEveryWrite: !!s?.confirmEveryWrite,
    mcp: { level: m.level || "off", clients: int(m.clients), txExpiresAt: m.txExpiresAt == null ? null : Number(m.txExpiresAt), lastCall: m.lastCall || null } };
  return { ...lastStatus };
};
const nReg = (r) => ({ ...r, fields: arr(r.fields) });
const nSensor = (r) => ({ name: r?.name || "", raw: int(r?.raw), value: Number(r?.value), unit: r?.unit || "", valid: r?.valid !== false, note: r?.note || "" });
const nCal = (c) => ({ t0: Number(c?.t0 ?? -263), calibrated: !!c?.calibrated, knownC: Number(c?.knownC || 0), code: int(c?.code) });

/** File dialogs: the backend rejects a cancelled dialog with "cancelled"
 *  (contract clarification 5). Map it to `fallback` so views show nothing. */
async function dialog(name, fallback) {
  try { return await raw(name); } catch (e) { if (e === "cancelled") return fallback; throw e; }
}

/** Single choke point for "confirm every write" (UI-side prompt). */
async function confirmWrite(what) {
  if (!lastStatus.confirmEveryWrite || !confirmHook) return;
  const ok = await confirmHook(what);
  if (!ok) throw "cancelled by user";
}

export const api = {
  init,
  get isMock() { return mode === "mock"; },
  get mode() { return mode; },
  get status() { return { ...lastStatus }; },
  setConfirmHook(fn) { confirmHook = fn; },

  on(name, cb) {
    if (mode === "wails" && window.runtime && window.runtime.EventsOn) {
      const off = window.runtime.EventsOn(name, cb);
      return typeof off === "function" ? off : () => window.runtime.EventsOff && window.runtime.EventsOff(name);
    }
    return mock ? mock.on(name, cb) : () => {};
  },
  /** Track status events so the confirm choke point stays current. */
  _noteStatus(s) { return nStatus(s); },

  // connection
  listDevices: async () => arr(await raw("ListDevices")),
  connect: (id) => raw("Connect", String(id)),
  disconnect: () => raw("Disconnect"),
  getStatus: async () => nStatus(await raw("GetStatus")),

  // safety
  setWritesArmed: async (on) => nStatus(await raw("SetWritesArmed", !!on)),
  setTxAllowed: async (on) => nStatus(await raw("SetTxAllowed", !!on)),
  setConfirmEveryWrite: async (on) => nStatus(await raw("SetConfirmEveryWrite", !!on)),
  // MCP (AI access) - level changes only ever come from this UI
  setMcpLevel: async (level) => nStatus(await raw("SetMcpLevel", String(level))),
  stopAI: async () => nStatus(await raw("StopAI")),
  mcpConfirm: (id, ok) => raw("McpConfirm", String(id), !!ok),
  classifyWrite: async (addr, value) => nClass(await raw("ClassifyWrite", int(addr), int(value) & 0xffff)),

  // registers
  registerMap: async () => arr(await raw("RegisterMap")).map(nReg),
  readRegister: (addr) => raw("ReadRegister", int(addr)),
  readAll: async () => arr(await raw("ReadAll")),
  async writeRegister(addr, value, what) {
    await confirmWrite(what || t("cfm.reg", { v: "0x" + int(value).toString(16).toUpperCase().padStart(4, "0"), a: "0x" + int(addr).toString(16).toUpperCase().padStart(2, "0") }));
    return nWrite(await raw("WriteRegister", int(addr), int(value) & 0xffff));
  },
  async programDefaults() {
    await confirmWrite(t("cfm.defaults"));
    return arr(await raw("ProgramDefaults")).map(nWrite);
  },
  exportCSV: () => dialog("ExportCSV", ""),

  // channels
  getChannels: async () => arr(await raw("GetChannels")),
  async setChannel(pol, ch, mode, enabled, phaseDeg, gainDb) {
    await confirmWrite(t("cfm.channel", { ch: pol + ch, mode: mode.toUpperCase(), on: enabled ? t("cfm.on") : t("cfm.off"), ph: (+phaseDeg).toFixed(3), g: (+gainDb).toFixed(1) }));
    return raw("SetChannel", pol, int(ch), mode, !!enabled, +phaseDeg, +gainDb);
  },
  async setPolarization(pol, enabled, mode) {
    await confirmWrite(t("cfm.pol", { pol, on: enabled ? t("cfm.on") : t("cfm.off"), mode: mode.toUpperCase() }));
    return arr(await raw("SetPolarization", pol, !!enabled, mode));
  },

  // beam
  getArray: () => raw("GetArray"),
  setArray: (cfg) => raw("SetArray", cfg),
  previewSteer: (th, ph) => raw("PreviewSteer", +th, +ph),
  async steer(pol, mode, th, ph, skipConfirm) {
    if (!skipConfirm) await confirmWrite(t("cfm.steer", { pol, mode: mode.toUpperCase(), th, ph }));
    return arr(await raw("Steer", pol, mode, +th, +ph));
  },
  /** Read-only read-back of the current beam (LCL_REG_RD only). */
  getLiveBeam: async (pol) => {
    const r = await raw("GetLiveBeam", pol);
    const a4 = (x) => { const v = arr(x); return [0, 1, 2, 3].map((i) => v[i]); };
    return { pol: r?.pol || pol, mode: r?.mode || "rx", polEnabled: !!r?.polEnabled, enabled: a4(r?.enabled).map(Boolean),
      phaseCodes: a4(r?.phaseCodes).map(int), gainCodes: a4(r?.gainCodes).map(int), gainDb: a4(r?.gainDb).map(Number),
      pattern: arr(r?.pattern), peakThetaDeg: Number(r?.peakThetaDeg), peakDb: Number(r?.peakDb), estimatedThetaDeg: Number(r?.estimatedThetaDeg), ts: Number(r?.ts) || Date.now() };
  },
  buildLut: async (angles) => arr(await raw("BuildLut", angles.map((a) => ({ thetaDeg: +a.thetaDeg, phiDeg: +a.phiDeg })))),
  async writeLut(pol, mode, entries) {
    await confirmWrite(t("cfm.lut", { n: entries.length, pol, mode: mode.toUpperCase() }));
    return nWrite(await raw("WriteLut", pol, mode, entries));
  },
  readLut: (pol, ch, index) => raw("ReadLut", pol, int(ch), int(index)),
  async fastBeamStep(pol, mode, index, skipConfirm) {
    if (!skipConfirm) await confirmWrite(t("cfm.fbs", { pol, mode: mode.toUpperCase(), i: index }));
    return nWrite(await raw("FastBeamStep", pol, mode, int(index)));
  },

  // sensors (start ADC = register writes)
  async readTemperature(skipConfirm) {
    if (!skipConfirm) await confirmWrite(t("cfm.temp"));
    return nSensor(await raw("ReadTemperature"));
  },
  async readPowerDetectors(pol, skipConfirm) {
    if (!skipConfirm) await confirmWrite(t("cfm.pd", { pol }));
    return arr(await raw("ReadPowerDetectors", pol)).map(nSensor);
  },
  getTempCalibration: async () => nCal(await raw("GetTempCalibration")),
  async calibrateTemperature(knownC) {
    await confirmWrite(t("cfm.cal", { c: knownC }));
    return nCal(await raw("CalibrateTemperature", +knownC));
  },
  resetTempCalibration: async () => nCal(await raw("ResetTempCalibration")),

  // profiles
  saveProfile: () => dialog("SaveProfile", ""),
  async loadProfile() {
    await confirmWrite(t("cfm.profile"));
    const s = await dialog("LoadProfile", null);
    if (s === null) throw "cancelled by user"; // views already ignore this one
    return nStatus(s);
  },
  /** null = dialog cancelled */
  diffProfile: async () => { const d = await dialog("DiffProfile", null); return d === null ? null : arr(d); },

  // clipboard (Wails runtime first; navigator.clipboard is unreliable in webviews)
  async copyText(text) {
    if (mode === "wails" && window.runtime && window.runtime.ClipboardSetText) return window.runtime.ClipboardSetText(text);
    try { await navigator.clipboard.writeText(text); return true; } catch { /* fallback */ }
    const ta = document.createElement("textarea");
    ta.value = text; ta.style.position = "fixed"; ta.style.opacity = "0";
    document.body.appendChild(ta); ta.select();
    const ok = document.execCommand && document.execCommand("copy");
    ta.remove();
    return ok;
  },
};
