// In-browser mock of the Go backend (docs/api_contract.md). DOM-free at import.
// One register file + LUT SRAM is the only device state; channels, sensors and
// profiles are all derived from it, so every page sees the same chip.
// Errors reject with plain strings, like Wails does with Go errors.

import { REGMAP } from "./regmap.js";
import * as F from "./f5288.js";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const clone = (o) => JSON.parse(JSON.stringify(o));
const hex4 = (v) => "0x" + (v & 0xffff).toString(16).toUpperCase().padStart(4, "0");
const hex2 = (v) => "0x" + (v & 0xff).toString(16).toUpperCase().padStart(2, "0");
const POLN = { V: 0, H: 1 };
const LUT_REG = { V: 0x01, H: 0x02 };
const SET_BASE = { V: 0x40, H: 0x50 };
const EN_REG = { V: 0x20, H: 0x30 };
const CHIP_ID = 0x1421; // class 0, 28 GHz, base rev 4, metal 2, variant 1

export function createMock(opts = {}) {
  const store = opts.storage || null; // { get(k), set(k,v) } or null
  const byAddr = new Map(REGMAP.map((r) => [r.addr, r]));
  const regDef = (a) => byAddr.get(a) || null;
  const listeners = {};
  const emit = (name, data) => (listeners[name] || []).slice().forEach((cb) => { try { cb(data); } catch (e) { console.error(e); } });

  // ---- device state ---------------------------------------------------------
  const devices = [
    { id: "mock", kind: "mock", serial: "SIM-0001", description: "Simulated F5288 (no hardware)" },
  ];
  const st = { connected: false, device: null, chip: null, writesArmed: false, txAllowed: false, confirmEveryWrite: false,
    mcp: { level: "read", clients: 0, txExpiresAt: null, lastCall: null } }; // MCP: no real server in the browser mock
  const MCP_LV = ["off", "read", "write", "write_tx"];
  // same downgrade rules as the Go backend (api_contract.md, MCP rule 3)
  function mcpDown(to) {
    if (MCP_LV.indexOf(st.mcp.level) > MCP_LV.indexOf(to)) { st.mcp.level = to; if (to !== "write_tx") st.mcp.txExpiresAt = null; }
  }
  setInterval(() => { if (st.mcp.level === "write_tx" && st.mcp.txExpiresAt && Date.now() >= st.mcp.txExpiresAt) { mcpDown("write"); pushStatus(); } }, 1000);
  const regs = new Map();
  function powerOn() {
    for (const r of REGMAP) regs.set(r.addr, r.default);
    // Power-on values that differ from the recommended defaults (datasheet 8 intro).
    regs.set(0x08, CHIP_ID);
    regs.set(0x20, 0x0000); regs.set(0x30, 0x0000);
    regs.set(0x05, 0x8090); regs.set(0x0e, 0x0000); // MBIAS_EN = 0 at power-on -> BIAS_OFF

    regs.set(0x0a, 0x5d3c);
    [0x2f, 0xa1, 0x00, 0x7e, 0x13, 0x00, 0x44, 0x9b].forEach((b, i) => regs.set(0x18 + i, (b << 8) | ((b * 7) & 0xff)));
    for (let a = 0x60; a < 0x80; a++) regs.set(a, 0x0400 | 0x3ff); // bias off -> ADC saturated
  }
  powerOn();
  const lut = { V: { rx: new Map(), tx: new Map() }, H: { rx: new Map(), tx: new Map() } }; // idx -> [4 words]
  let arr = F.defaultArray();
  let lastPhi = 0; // phi plane of the last PreviewSteer / Steer (live beam cut)
  let temp = 41.3;
  const status = () => clone({ ...st });
  const pushStatus = () => emit("status", status());

  // ---- SPI frame plumbing ---------------------------------------------------
  const chipAddr = () => (st.chip ? st.chip.address : 0);
  function frame(dir, bytes, mode, decoded, cls, blocked = false) {
    emit("spi:frame", { ts: Date.now(), dir, hex: F.hexBytes(bytes), mode, decoded, class: cls, blocked, origin: "ui" });
  }
  const needConn = () => { if (!st.connected) throw "not connected"; };
  const regLabel = (a) => `${regDef(a) ? regDef(a).name : "REG"} @${hex2(a)}`;

  function rawRead(a) {
    const v = regs.get(a) ?? 0;
    frame("tx", F.frames.regRd(chipAddr(), a), "LCL_REG_RD", `read ${regLabel(a)}`, "read");
    frame("rx", [0, 0, 0, v >> 8, v & 255], "LCL_REG_RD", `${regLabel(a)} → ${hex4(v)}`, "read");
    return v;
  }
  /** Gate + send one register write. Returns WriteResult. */
  function rawWrite(a, value) {
    value &= 0xffff;
    const cls = F.classifyRegWrite(a, value, regDef);
    let err = "";
    if (cls.class === "forbidden") err = "forbidden: " + cls.reasons[0];
    else if (!st.writesArmed) err = "writes not armed (read-only)";
    else if (cls.class === "tx" && !st.txAllowed) err = "TX/PA not allowed by user";
    frame("tx", F.frames.regWr(chipAddr(), a, value), "LCL_REG_WR", `${regLabel(a)} ← ${hex4(value)}${err ? " — " + err : ""}`, cls.class, !!err);
    if (!err) applyWrite(a, value);
    return { ok: !err, class: cls, error: err };
  }
  function applyWrite(a, value) {
    const r = regDef(a);
    if (!r) return;
    let keep = 0; // bits that a write cannot change (RO) or that do not stick (WO)
    for (const f of r.fields) if (f.access !== "RW") keep |= ((1 << (f.msb - f.lsb + 1)) - 1) << f.lsb;
    let nv = (value & ~keep) | ((regs.get(a) ?? 0) & keep & ~woMask(r));
    if (a === 0x00) {
      if (value & (1 << 12)) { powerOn(); return; } // RESET, self-clearing
      // VLUT/HLUT TRn mirror CTRL_CFG V_TRn / H_TRn
      regs.set(0x01, (regs.get(0x01) & ~0x4000) | ((nv >> 2) & 1) << 14);
      regs.set(0x02, (regs.get(0x02) & ~0x4000) | ((nv >> 3) & 1) << 14);
    }
    if (a === 0x01) regs.set(0x00, (regs.get(0x00) & ~0x4) | (((nv >> 14) & 1) << 2));
    if (a === 0x02) regs.set(0x00, (regs.get(0x00) & ~0x8) | (((nv >> 14) & 1) << 3));
    regs.set(a, nv);
  }
  function woMask(r) {
    let m = 0;
    for (const f of r.fields) if (f.access === "WO") m |= ((1 << (f.msb - f.lsb + 1)) - 1) << f.lsb;
    return m;
  }
  const mustWrite = (a, v) => { const res = rawWrite(a, v); if (!res.ok) throw res.error; return res; };
  const readable = (r) => r.fields.some((f) => f.access === "RW" || f.access === "RO");

  // ---- derived channel state ------------------------------------------------
  const setAddr = (pol, ch, mode) => SET_BASE[pol] + 4 * (ch - 1) + (mode === "tx" ? 1 : 0);
  const polMode = (pol) => ((regs.get(LUT_REG[pol]) >> 14) & 1 ? "tx" : "rx");
  function channel(pol, ch) {
    const mode = polMode(pol);
    const w = regs.get(setAddr(pol, ch, mode));
    const pb = w >> 8;
    const phaseCode = mode === "tx" ? (pb >> 2) & 63 : pb & 63;
    const gainCode = w & 255;
    return { pol, ch, mode, enabled: !!((regs.get(LUT_REG[pol]) >> (ch - 1)) & 1), polEnabled: !!((regs.get(0x00) >> (pol === "V" ? 0 : 1)) & 1), phaseCode, phaseDeg: F.codeToDeg(phaseCode), gainCode, gainDb: F.gainDbForCode(mode, gainCode) };
  }
  const allChannels = () => ["V", "H"].flatMap((p) => [1, 2, 3, 4].map((c) => channel(p, c)));
  function setWord(pol, ch, mode, code, gainCode) {
    const old = regs.get(setAddr(pol, ch, mode));
    const pb = mode === "tx" ? (code << 2) | ((old >> 8) & 3) : (((old >> 14) & 3) << 6) | code;
    return ((pb & 255) << 8) | (gainCode & 255);
  }
  function checkPol(pol, ch) {
    if (pol !== "V" && pol !== "H") throw `bad polarization ${pol}`;
    if (ch !== undefined && !(ch >= 1 && ch <= 4)) throw `bad channel ${ch}`;
  }

  // ---- sensors -------------------------------------------------------------
  const biasOn = () => !!(regs.get(0x05) & 1); // MBIAS.MBIAS_EN (8.4)
  const BIAS_MSG = "BIAS_OFF: master bias is off (MBIAS 0x05 bit 0 = 0); program defaults or write MBIAS = 0x8093 first";
  // Temperature model (datasheet 5.1): T = 0.7715·D + T0. TempCal holds the app's T0.
  const T_SLOPE = 0.7715, T0_TYP = -263, T0_CHIP = -259.4; // this simulated chip reads ~3.6 °C low uncalibrated
  const calKey = "f5288.mock.tempcal";
  let cal = { t0: T0_TYP, calibrated: false, knownC: 0, code: 0 };
  try { const c = store && store.get(calKey); if (c) cal = { ...cal, ...JSON.parse(c) }; } catch { /* ignore */ }
  const saveCal = () => store && store.set(calKey, JSON.stringify(cal));
  const tempCode = () => Math.max(0, Math.min(1023, Math.round((temp - T0_CHIP) / T_SLOPE)));
  function readTempCode() {
    mustWrite(0x06, 0x1100); // TSENS_EN, core sensor
    return adcConvert(0x0b, 0x0001, [0x70], tempCode)[0];
  }
  function adcConvert(selReg, selVal, resultAddrs, rawFor) {
    mustWrite(selReg, selVal);
    mustWrite(0x0d, 0x0081); // OSC_EN | ADC_START
    for (const a of resultAddrs) regs.set(a, 0x0400 | ((biasOn() ? rawFor(a) : 1023) & 0x3ff)); // no bias -> saturated
    return resultAddrs.map((a) => rawRead(a) & 0x3ff);
  }
  // same rule as f5288_pol_transmitting: pol EN, TRn = TX, any ENV/ENH TX block (12:8)
  const pdTransmitting = (pol) => polMode(pol) === "tx" && !!((regs.get(0x00) >> POLN[pol]) & 1) && !!(regs.get(EN_REG[pol]) & 0x1f00);
  const TX_OFF_NOTE = "TX_OFF: TX is off — power detectors measure TX output power; nothing to measure";
  const txActive = (pol) => polMode(pol) === "tx" && (regs.get(0x00) >> POLN[pol]) & 1 && regs.get(EN_REG[pol]) & 0x1000;

  // ---- profiles ------------------------------------------------------------
  const profKey = "f5288.mock.profile";
  function snapshot() {
    const o = {};
    for (const r of REGMAP) if (r.access === "RW" && r.addr !== 0x00) o[r.addr] = regs.get(r.addr);
    return o;
  }
  function savedProfile() {
    const s = store && store.get(profKey);
    if (s) try { return JSON.parse(s); } catch { /* fall through */ }
    // Built-in example profile: recommended defaults with a steered V-pol.
    const o = {};
    for (const r of REGMAP) if (r.access === "RW" && r.addr !== 0x00) o[r.addr] = r.default;
    [0, 16, 32, 48].forEach((c, i) => (o[0x40 + 4 * i] = 0x4000 | (c << 8) | 0xe0));
    o[0x01] = 0x000f;
    return { name: "example-profile.json", regs: o };
  }
  function download(name, text, type) {
    if (typeof document === "undefined" || opts.noDownloads) return;
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([text], { type }));
    a.download = name; a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
  }
  const stamp = () => new Date().toISOString().replace(/[-:]/g, "").replace("T", "-").slice(0, 15);

  // ---- API (contract method names) -------------------------------------------
  const api = {
    async ListDevices() { await sleep(60); return clone(devices); },
    async Connect(id) {
      await sleep(250);
      const d = devices.find((x) => x.id === id);
      if (!d) throw `unknown device ${id}`;
      st.connected = true; st.device = clone(d);
      st.chip = { chipId: 0, chipIdHex: "", idClass: 0, freqGHz: 0, baseRev: 0, metalRev: 0, variant: 0, address: 0, spiHz: 1e6, backend: d.kind === "mock" ? "mock" : "usbfs" };
      const id16 = rawRead(0x08);
      Object.assign(st.chip, { chipId: id16, chipIdHex: hex4(id16), idClass: id16 >> 14, freqGHz: [26, 28, 39, 0][(id16 >> 12) & 3], baseRev: (id16 >> 8) & 15, metalRev: (id16 >> 4) & 15, variant: id16 & 15 });
      pushStatus();
      return clone(st.chip);
    },
    async Disconnect() {
      await sleep(40);
      Object.assign(st, { connected: false, device: null, chip: null, writesArmed: false, txAllowed: false });
      mcpDown("read");
      pushStatus();
    },
    async GetStatus() { return status(); },

    async SetWritesArmed(on) { needConn(); st.writesArmed = !!on; if (!on) { st.txAllowed = false; mcpDown("read"); } pushStatus(); return status(); },
    async SetTxAllowed(on) { needConn(); st.txAllowed = !!on; if (!on) mcpDown("write"); pushStatus(); return status(); },
    async SetMcpLevel(level) {
      if (!MCP_LV.includes(level)) throw `unknown MCP level "${level}"`;
      const i = MCP_LV.indexOf(level);
      if (i >= 2 && (!st.connected || !st.writesArmed)) throw 'MCP write access needs a connected device and "Writes armed" on';
      if (level === "write_tx" && !st.txAllowed) throw 'MCP TX access needs "TX / PA allowed" on';
      st.mcp.level = level;
      st.mcp.txExpiresAt = level === "write_tx" ? Date.now() + 10 * 60 * 1000 : null;
      if (level === "off") st.mcp.clients = 0;
      pushStatus(); return status();
    },
    async StopAI() { mcpDown("read"); pushStatus(); return status(); },
    async McpConfirm() { /* no MCP clients in the browser mock */ },
    async SetConfirmEveryWrite(on) { st.confirmEveryWrite = !!on; pushStatus(); return status(); },
    async ClassifyWrite(addr, value) { return F.classifyRegWrite(addr | 0, value & 0xffff, regDef); },

    async RegisterMap() { return clone(REGMAP); },
    async ReadRegister(addr) {
      needConn(); await sleep(15);
      const r = regDef(addr);
      if (!r) return { addr, value: 0, ok: false, error: "unknown register" };
      if (!readable(r)) return { addr, value: 0, ok: false, error: "write-only register" };
      return { addr, value: rawRead(addr), ok: true, error: "" };
    },
    async ReadAll() {
      needConn(); await sleep(120);
      return REGMAP.filter(readable).map((r) => ({ addr: r.addr, value: rawRead(r.addr), ok: true, error: "" }));
    },
    async WriteRegister(addr, value) { needConn(); await sleep(20); return rawWrite(addr | 0, value | 0); },
    async ProgramDefaults() {
      needConn(); await sleep(80);
      const out = [];
      for (const r of REGMAP) {
        if (r.access !== "RW" || r.addr === 0x00) continue;
        let v = r.default;
        if (!st.txAllowed) v &= ~F.txMask(r.addr);
        out.push(rawWrite(r.addr, v));
      }
      return out;
    },
    async ExportCSV() {
      const lines = ["addr,name,access,value,default"];
      for (const r of REGMAP) lines.push(`${hex2(r.addr)},${r.name},${r.access},${hex4(regs.get(r.addr))},${hex4(r.default)}`);
      const name = `f5288_registers_${stamp()}.csv`;
      download(name, lines.join("\n") + "\n", "text/csv");
      return "~/Downloads/" + name;
    },

    async GetChannels() { return allChannels(); },
    async SetChannel(pol, ch, mode, enabled, phaseDeg, gainDb) {
      needConn(); checkPol(pol, ch); await sleep(30);
      const code = F.phaseCode(+phaseDeg), gc = F.gainCodeForDb(mode, +gainDb);
      // same order as the Go backend: the VLUT/HLUT write (datasheet 8.2) reloads the
      // SET buffers from the LUT, so the channel's own enable bit goes first
      const old = regs.get(LUT_REG[pol]);
      const nv = (old & ~(1 << (ch - 1))) | ((enabled ? 1 : 0) << (ch - 1));
      if (nv !== old) mustWrite(LUT_REG[pol], nv);
      mustWrite(setAddr(pol, ch, mode), setWord(pol, ch, mode, code, gc));
      return channel(pol, ch);
    },
    async SetPolarization(pol, enabled, mode) {
      needConn(); checkPol(pol); await sleep(30);
      const b = POLN[pol];
      let v = regs.get(0x00) & 0x03ff; // RW bits 9:0 only
      v = (v & ~(1 << b)) | ((enabled ? 1 : 0) << b);
      v = (v & ~(1 << (2 + b))) | ((mode === "tx" ? 1 : 0) << (2 + b));
      mustWrite(0x00, v);
      return allChannels().filter((c) => c.pol === pol);
    },

    async GetArray() { return clone(arr); },
    async SetArray(cfg) {
      if (!cfg || !Array.isArray(cfg.elements) || cfg.elements.length !== 4) throw "array must have 4 elements";
      if (!(cfg.freqGHz > 0)) throw "frequency must be > 0";
      arr = { freqGHz: +cfg.freqGHz, elements: cfg.elements.map((e) => ({ xMm: +e.xMm || 0, yMm: +e.yMm || 0 })) };
      return clone(arr);
    },
    async PreviewSteer(theta, phi) { lastPhi = +phi || 0; return F.previewSteer(arr, +theta, +phi); },
    async GetLiveBeam(pol) { // read-only: CTRL_CFG, VLUT/HLUT, the 4 SET registers of the current mode
      needConn(); checkPol(pol); await sleep(25);
      const ctrl = rawRead(0x00), lutv = rawRead(LUT_REG[pol]);
      const mode = (ctrl >> (2 + POLN[pol])) & 1 ? "tx" : "rx";
      const polEnabled = !!((ctrl >> POLN[pol]) & 1);
      const enabled = [0, 1, 2, 3].map((i) => !!((lutv >> i) & 1));
      const words = [1, 2, 3, 4].map((ch) => rawRead(setAddr(pol, ch, mode)));
      const phaseCodes = words.map((w) => (mode === "tx" ? (w >> 10) & 63 : (w >> 8) & 63));
      const gainCodes = words.map((w) => w & 255);
      const gainDb = gainCodes.map((g) => F.gainDbForCode(mode, g));
      const amps = gainDb.map((g, i) => (polEnabled && enabled[i] ? Math.pow(10, g / 20) : 0));
      const lb = { pol, mode, polEnabled, enabled, phaseCodes, gainCodes, gainDb, pattern: [], peakThetaDeg: 0, peakDb: -40, estimatedThetaDeg: 0, ts: Date.now() };
      const r = F.liveBeamPattern(arr, phaseCodes, amps, lastPhi);
      lb.estimatedThetaDeg = r.estimatedThetaDeg;
      if (polEnabled) Object.assign(lb, { pattern: r.pattern, peakThetaDeg: r.peakThetaDeg, peakDb: r.peakDb });
      return lb;
    },
    async Steer(pol, mode, theta, phi) {
      needConn(); checkPol(pol); await sleep(30);
      lastPhi = +phi || 0;
      const p = F.previewSteer(arr, +theta, +phi);
      [1, 2, 3, 4].forEach((ch, i) => {
        const gc = regs.get(setAddr(pol, ch, mode)) & 255;
        mustWrite(setAddr(pol, ch, mode), setWord(pol, ch, mode, p.phaseCodes[i], gc));
      });
      return allChannels().filter((c) => c.pol === pol);
    },
    async BuildLut(angles) {
      return (angles || []).map((a, i) => ({ index: i, thetaDeg: +a.thetaDeg, phiDeg: +a.phiDeg, phaseCodes: F.previewSteer(arr, +a.thetaDeg, +a.phiDeg).phaseCodes, gainCodes: [255, 255, 255, 255] }));
    },
    async WriteLut(pol, mode, entries) {
      needConn(); checkPol(pol); await sleep(40);
      const cls = { class: "write", reasons: [`${entries.length} LUT entries × 4 channels → ${pol}-pol ${mode.toUpperCase()} LUT`] };
      for (const e of entries) {
        const words = e.phaseCodes.map((c, i) => {
          const pb = mode === "tx" ? c << 2 : (1 << 6) | c;
          return (pb << 8) | (e.gainCodes[i] ?? 255);
        });
        for (let i = 0; i < 4; i++) {
          const err = !st.writesArmed ? "writes not armed (read-only)" : "";
          frame("tx", F.frames.lutWr(chipAddr(), i + 1, POLN[pol], e.index, words[i]), "LCL_LUT_WR", `${pol}${i + 1} LUT[${e.index}] ← ${hex4(words[i])}${err ? " — " + err : ""}`, "write", !!err);
          if (err) return { ok: false, class: cls, error: err };
        }
        lut[pol][mode].set(e.index, words);
      }
      return { ok: true, class: cls, error: "" };
    },
    async ReadLut(pol, ch, index) {
      needConn(); checkPol(pol, ch); await sleep(15);
      const w = (lut[pol][polMode(pol)].get(index) || [0, 0, 0, 0])[ch - 1];
      frame("tx", F.frames.lutRd(chipAddr(), ch, POLN[pol], index), "LCL_LUT_RD", `read ${pol}${ch} LUT[${index}]`, "read");
      frame("rx", [0, 0, 0, w >> 8, w & 255], "LCL_LUT_RD", `${pol}${ch} LUT[${index}] → ${hex4(w)}`, "read");
      return { addr: index, value: w, ok: true, error: "" };
    },
    async FastBeamStep(pol, mode, index) {
      needConn(); checkPol(pol); await sleep(10);
      const tx = mode === "tx";
      const cls = tx ? { class: "tx", reasons: ["Fast beam step with TRn = 1 enables the TX channels."] } : { class: "write", reasons: ["Fast beam step (LUT → SET)."] };
      let err = !st.writesArmed ? "writes not armed (read-only)" : tx && !st.txAllowed ? "TX/PA not allowed by user" : "";
      const words = lut[pol][mode].get(index);
      if (!err && !words) err = `LUT index ${index} not written`;
      frame("tx", F.frames.fbs(chipAddr(), POLN[pol], index, tx), "LCL_FST_BM_STR", `${pol}-pol ${mode.toUpperCase()} → LUT[${index}]${err ? " — " + err : ""}`, cls.class, !!err);
      if (err) return { ok: false, class: cls, error: err };
      words.forEach((w, i) => regs.set(setAddr(pol, i + 1, mode), w));
      const lr = LUT_REG[pol];
      regs.set(lr, (regs.get(lr) & ~0x3ff0 & ~0x4000) | ((index & 0x3ff) << 4) | (tx ? 0x4000 : 0));
      return { ok: true, class: cls, error: "" };
    },

    async ReadTemperature() {
      needConn(); await sleep(60);
      if (!biasOn()) throw BIAS_MSG; // checked before the ADC is started
      temp += (Math.random() - 0.5) * 0.35 + (txActive("V") || txActive("H") ? 0.08 : (41.3 - temp) * 0.05);
      const raw = readTempCode();
      const value = Math.round((T_SLOPE * raw + cal.t0) * 10) / 10;
      let valid = true, note = "";
      if (raw >= 1000) { valid = false; note = `ADC saturated (code ${raw} ≥ 1000)`; }
      else if (value < -40 || value > 125) { valid = false; note = `${value} °C is outside −40…125 °C`; }
      return { name: "TSENSE_CORE", raw, value, unit: "°C", valid, note };
    },
    async ReadPowerDetectors(pol) {
      needConn(); checkPol(pol); await sleep(60);
      // clarification 9: not transmitting -> no ADC, no writes, 4 neutral TX_OFF reads
      if (!pdTransmitting(pol)) return [1, 2, 3, 4].map((ch) => ({ name: `PD_${pol}${ch}`, raw: 0, value: 0, unit: "dBm", valid: false, note: TX_OFF_NOTE }));
      if (!biasOn()) throw BIAS_MSG;
      const b = POLN[pol];
      mustWrite(0x06, b ? 0x00f0 : 0x000f); // HTX/VTX PDET enables
      const base = b ? 0x64 : 0x60;
      const raws = adcConvert(0x0c, 0x000f << (4 * b), [base, base + 1, base + 2, base + 3], (a) => {
        const ch = a - base + 1;
        const c = channel(pol, ch);
        const on = txActive(pol) && c.enabled;
        return Math.round((on ? 420 + 10 * c.gainDb * 1.0 + ch * 6 : 38) + (Math.random() - 0.5) * 8);
      });
      // Illustrative detector curve (not a calibration): dBm = (code − 600) / 12
      return raws.map((raw, i) => {
        const valid = raw > 0 && raw < 1023;
        return { name: `PD_${pol}${i + 1}`, raw, value: Math.round(((raw - 600) / 12) * 10) / 10, unit: "dBm", valid, note: valid ? "" : raw === 0 ? "ADC code 0 (no signal path)" : "ADC saturated (code 1023)" };
      });
    },

    async GetTempCalibration() { return clone(cal); },
    async CalibrateTemperature(knownC) {
      needConn(); await sleep(80);
      knownC = +knownC;
      if (!Number.isFinite(knownC) || knownC < -40 || knownC > 125) throw "known temperature must be within −40…125 °C";
      if (!st.writesArmed) throw "writes not armed (read-only)";
      if (!biasOn()) throw BIAS_MSG;
      const ctrl = regs.get(0x00);
      if (ctrl & 0x3) throw `NOT_STANDBY: RF channels are enabled (CTRL_CFG V_EN=${ctrl & 1}, H_EN=${(ctrl >> 1) & 1}); disable both polarizations so the die is at ambient`;
      const D = readTempCode();
      if (D >= 1000) throw `ADC saturated (code ${D}); cannot calibrate`;
      cal = { t0: Math.round((knownC - T_SLOPE * D) * 100) / 100, calibrated: true, knownC, code: D };
      saveCal();
      return clone(cal);
    },
    async ResetTempCalibration() { cal = { t0: T0_TYP, calibrated: false, knownC: 0, code: 0 }; saveCal(); return clone(cal); },

    async SaveProfile() {
      needConn(); await sleep(50);
      for (const r of REGMAP) if (r.access === "RW" && r.addr !== 0x00) rawRead(r.addr);
      const name = `f5288_profile_${stamp()}.json`;
      const prof = { name, regs: snapshot(), tempCal: clone(cal) };
      if (store) store.set(profKey, JSON.stringify(prof));
      download(name, JSON.stringify(prof, null, 2), "application/json");
      return "~/Downloads/" + name;
    },
    async LoadProfile() {
      needConn(); await sleep(50);
      const p = savedProfile();
      for (const [a, v] of Object.entries(p.regs)) mustWrite(+a, v);
      if (p.tempCal) { cal = { ...cal, ...p.tempCal }; saveCal(); }
      return status();
    },
    async DiffProfile() {
      needConn(); await sleep(50);
      const p = savedProfile();
      const out = [];
      for (const [a, v] of Object.entries(p.regs)) {
        const cur = rawRead(+a);
        if (cur !== v) out.push({ addr: +a, name: regDef(+a).name, current: cur, other: v });
      }
      return out;
    },
  };

  return {
    api,
    on(name, cb) { (listeners[name] ||= []).push(cb); return () => { listeners[name] = listeners[name].filter((x) => x !== cb); }; },
    _regs: regs, // for tests
  };
}
