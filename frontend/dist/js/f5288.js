// Pure F5288 helpers: phase/gain codes, SPI frames, safety classification,
// beam-steering math. Ported from f5288_lib (datasheet Rev 2.00). No DOM, no I/O.
// Used by the in-browser mock and by the UI for instant local previews only;
// the backend stays the authority for everything sent to hardware.

export const PHASE_LSB = 360 / 64; // 5.625 deg (datasheet 6.4)
export const C0 = 299792458;

// Python round() is half-to-even; mirror it so codes match the backend.
function roundHalfEven(x) {
  const r = Math.round(x);
  return Math.abs(x % 1) === 0.5 && r % 2 !== 0 ? r - 1 : r;
}
export function phaseCode(deg) {
  const d = ((deg % 360) + 360) % 360;
  return roundHalfEven(d / PHASE_LSB) % 64;
}
export const codeToDeg = (c) => (c & 63) * PHASE_LSB;

// Datasheet Table 5 (TX, 29.2 dB) / Table 7 (RX high-gain, 15.5 dB): [code, centi-dB attenuation]
const TX_GAIN = [[255,0],[251,50],[247,100],[243,140],[239,190],[232,260],[228,310],[224,360],[220,400],[216,450],[213,500],[208,570],[207,590],[201,640],[196,710],[193,750],[189,800],[184,860],[178,910],[177,940],[173,1000],[169,1050],[164,1110],[160,1160],[155,1200],[152,1250],[148,1310],[145,1360],[140,1400],[135,1450],[133,1500],[129,1550],[123,1600],[120,1640],[114,1710],[112,1750],[106,1800],[105,1830],[101,1890],[97,1940],[94,1970],[90,2020],[85,2090],[80,2130],[76,2180],[72,2220],[68,2280],[64,2330],[60,2360],[56,2400],[52,2470],[51,2500],[45,2550],[40,2590],[34,2660],[32,2710],[28,2760],[24,2800],[22,2820],[17,2890],[12,2920]];
const RX_GAIN = [[255,0],[251,20],[247,50],[243,80],[238,100],[236,120],[231,150],[227,170],[223,200],[219,220],[215,250],[212,270],[207,300],[203,320],[199,350],[194,370],[191,390],[188,410],[183,440],[179,470],[176,490],[171,520],[168,540],[162,570],[159,590],[156,610],[151,640],[147,660],[142,690],[138,710],[135,740],[131,770],[126,790],[124,810],[117,840],[115,850],[111,880],[106,910],[103,930],[98,960],[94,980],[90,1000],[88,1030],[83,1050],[81,1080],[74,1100],[71,1120],[65,1150],[62,1170],[59,1190],[58,1220],[49,1250],[46,1270],[45,1300],[41,1320],[36,1350],[32,1370],[29,1390],[21,1420],[20,1440],[16,1470],[10,1500],[7,1510],[3,1550]];

export const gainRange = (mode) => (mode === "tx" ? { min: -29.2, max: 0 } : { min: -15.5, max: 0 });

/** Relative gain in dB (0 = max, negative = attenuation) for a VGA code. */
export function gainDbForCode(mode, code) {
  const t = mode === "tx" ? TX_GAIN : RX_GAIN;
  if (code >= t[0][0]) return 0;
  for (let i = 1; i < t.length; i++) {
    if (code >= t[i][0]) {
      const [c0, a0] = t[i], [c1, a1] = t[i - 1];
      const num = (a0 - a1) * (c1 - code), den = c1 - c0;
      return -(a1 + Math.trunc((num + Math.trunc(den / 2)) / den)) / 100;
    }
  }
  return -t[t.length - 1][1] / 100;
}
/** Closest datasheet table code for a relative gain in dB (<= 0). */
export function gainCodeForDb(mode, db) {
  const t = mode === "tx" ? TX_GAIN : RX_GAIN;
  const want = Math.round(Math.max(0, -db) * 100);
  let best = t[0], bd = Infinity;
  for (const p of t) { const d = Math.abs(p[1] - want); if (d < bd) { bd = d; best = p; } }
  return best[0];
}

// ---- SPI frames (datasheet 7.1, Table 12) --------------------------------
export const MODES = ["LCL_REG_RD", "LCL_REG_WR", "GBL_LUT_WR", "GBL_REG_WR",
  "GBL_FST_BM_STR", "LCL_FST_BM_STR", "LCL_LUT_WR", "LCL_LUT_RD"];
export const hexBytes = (b) => b.map((x) => x.toString(16).toUpperCase().padStart(2, "0")).join(" ");

export const frames = {
  regRd: (chip, reg) => [0x00, chip, reg, 0, 0],
  regWr: (chip, reg, data, latch = 0) => [(1 << 5) | (latch ? 8 : 0), chip, reg, (data >> 8) & 255, data & 255],
  lutRd: (chip, ch, pol, a) => [(7 << 5) | ((ch - 1) << 3) | (pol << 2) | ((a >> 8) & 3), chip, a & 255, 0, 0],
  lutWr: (chip, ch, pol, a, data) => [(6 << 5) | ((ch - 1) << 3) | (pol << 2) | ((a >> 8) & 3), chip, a & 255, (data >> 8) & 255, data & 255],
  fbs: (chip, pol, a, tx, latch = 0) => [(5 << 5) | (pol << 4) | (((a >> 7) & 7) << 1) | (latch ? 1 : 0), ((tx ? 1 : 0) << 7) | chip, (a & 0x7f) << 1],
};

// ---- Safety (mirror of f5288_safety.c) ------------------------------------
const TX_MASK = { 0x00: 0x000c, 0x01: 0x4000, 0x02: 0x4000, 0x20: 0x1f00, 0x30: 0x1f00 };
export const txMask = (reg) => TX_MASK[reg] || 0;

/** WriteClass for writing `value` to register `addr` (pure). */
export function classifyRegWrite(addr, value, regByAddr) {
  const reasons = [];
  let forbidden = false;
  const r = regByAddr ? regByAddr(addr) : null;
  if (addr === 0x00) {
    if (value & (1 << 15)) { forbidden = true; reasons.push("CTRL_CFG.IO_TEST (bit 15) is forbidden: IO test mode is cleared only by power-on reset (datasheet 8.1)."); }
    if (value & (1 << 13)) { forbidden = true; reasons.push("CTRL_CFG.SCAN_MODE (bit 13) is forbidden (datasheet 8.1)."); }
    if (value & (1 << 10)) { forbidden = true; reasons.push("CTRL_CFG.SHIFTREG_ADDR_PROG (bit 10) is forbidden: it reprograms the chip address (datasheet 8.1)."); }
    if (value & (1 << 12)) reasons.push("Note: CTRL_CFG.RESET (bit 12) returns all registers to power-on values.");
  }
  if (addr === 0x0f && value & (1 << 5)) { forbidden = true; reasons.push("OTP_CTRL.OTP_PROG (bit 5) is forbidden: it burns OTP fuses, which is irreversible (datasheet 8.14)."); }
  if (forbidden) return { class: "forbidden", reasons };
  const m = txMask(addr);
  if (m && value & m) {
    const what = addr === 0x00 ? "V_TRn/H_TRn (bits 3:2) switch a polarization to TX"
      : addr <= 0x02 ? "TRn (bit 14) switches the LUT pointer to TX"
      : "TX block enables (bits 12:8) power the PA/DA/VGA";
    reasons.push(`${r ? r.name : "0x" + addr.toString(16)}: ${what} (bits 0x${(value & m).toString(16).toUpperCase().padStart(4, "0")}). Requires "TX / PA allowed".`);
    return { class: "tx", reasons };
  }
  if (r && r.access === "RO") reasons.push(`${r.name} is read-only; the write has no effect.`);
  if (!reasons.length) reasons.push("Ordinary register write.");
  return { class: "write", reasons };
}

// ---- Beam steering (mirror of f5288_beam.c) -------------------------------
const D2R = Math.PI / 180;
export function defaultArray(freqGHz = 28) {
  const lam = (C0 / (freqGHz * 1e9)) * 1e3;
  return { freqGHz, elements: [0, 1, 2, 3].map((i) => ({ xMm: +(i * lam / 2).toFixed(3), yMm: 0 })) };
}
export function steerPhases(arr, theta, phi) {
  const k = (2 * Math.PI * arr.freqGHz * 1e9) / C0 / 1e3;
  const st = Math.sin(theta * D2R), u = st * Math.cos(phi * D2R), v = st * Math.sin(phi * D2R);
  return arr.elements.map((e) => {
    let p = (-k * (e.xMm * u + e.yMm * v)) / D2R;
    p %= 360; if (p < 0) p += 360; if (p >= 360) p = 0;
    return p;
  });
}
export function arrayFactor(arr, phasesDeg, theta, phi, amps) {
  const k = (2 * Math.PI * arr.freqGHz * 1e9) / C0 / 1e3;
  const st = Math.sin(theta * D2R), u = st * Math.cos(phi * D2R), v = st * Math.sin(phi * D2R);
  let re = 0, im = 0, norm = 0;
  arr.elements.forEach((e, i) => {
    const w = amps ? amps[i] : 1;
    const ph = phasesDeg[i] * D2R + k * (e.xMm * u + e.yMm * v);
    re += w * Math.cos(ph); im += w * Math.sin(ph); norm += w;
  });
  return norm > 0 ? Math.hypot(re, im) / norm : 0;
}
/** |Σ w e^(jψ)| / n: relative to the ideal uniform full-gain array (1 = 0 dB), like f5288_array_gain_rel. */
export function arrayGainRel(arr, phasesDeg, theta, phi, amps) {
  const k = (2 * Math.PI * arr.freqGHz * 1e9) / C0 / 1e3;
  const st = Math.sin(theta * D2R), u = st * Math.cos(phi * D2R), v = st * Math.sin(phi * D2R);
  let re = 0, im = 0;
  arr.elements.forEach((e, i) => {
    const w = amps[i] ?? 0;
    const ph = phasesDeg[i] * D2R + k * (e.xMm * u + e.yMm * v);
    re += w * Math.cos(ph); im += w * Math.sin(ph);
  });
  return Math.hypot(re, im) / arr.elements.length;
}
/** LiveBeam pattern/peak from read-back codes, amplitudes (0 = disabled) - same rules as the Go backend. */
export function liveBeamPattern(arr, codes, amps, phi) {
  const q = codes.map(codeToDeg);
  const db = (v) => (v <= 1e-4 ? -40 : Math.max(-40, 20 * Math.log10(v)));
  const pattern = [];
  for (let t = -90; t <= 90; t += 1) pattern.push({ thetaDeg: t, dB: Math.round(db(arrayGainRel(arr, q, t, phi, amps)) * 100) / 100 });
  let best = -1, bestT = 0;
  for (let i = 0; i <= 1800; i++) { const t = -90 + i / 10; const v = arrayGainRel(arr, q, t, phi, amps); if (v > best + 1e-9) { best = v; bestT = t; } }
  let eb = -1, est = 0; // estimated angle: uniform amplitudes, prefer broadside on ties
  for (let i = 0; i <= 1800; i++) { const t = -90 + i / 10; const v = arrayFactor(arr, q, t, phi); if (v > eb + 1e-6 || (v > eb - 1e-6 && Math.abs(t) < Math.abs(est))) { eb = v; est = t; } }
  return { pattern, peakThetaDeg: Math.round(bestT * 10) / 10, peakDb: Math.round(db(best) * 100) / 100, estimatedThetaDeg: Math.round(est * 10) / 10 };
}
/** Full SteerPreview: pattern is the cut in the phi plane, theta -90..90 step 1 deg, dB floor -40. */
export function previewSteer(arr, theta, phi) {
  const ideal = steerPhases(arr, theta, phi);
  const codes = ideal.map(phaseCode);
  const q = codes.map(codeToDeg);
  const pattern = [];
  let best = -1, bestT = 0;
  for (let t = -90; t <= 90; t += 1) {
    const af = arrayFactor(arr, q, t, phi);
    pattern.push({ thetaDeg: t, dB: Math.max(-40, 20 * Math.log10(Math.max(af, 1e-6))) });
  }
  for (let t = -90; t <= 90.0001; t += 0.5) {
    const af = arrayFactor(arr, q, t, phi);
    if (af > best + 1e-6 || (af > best - 1e-6 && Math.abs(t) < Math.abs(bestT))) { best = af; bestT = t; }
  }
  return { thetaDeg: theta, phiDeg: phi, phaseCodes: codes, phaseDeg: q, pattern, achievedThetaDeg: bestT };
}
