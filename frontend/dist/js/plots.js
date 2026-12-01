// Hand-written <canvas> plots: array-factor pattern (polar + cartesian) and a
// live line chart. Theme colours come from CSS tokens; every plot redraws on
// resize (ResizeObserver), DPR changes and theme changes (store "theme").
import { h, store } from "./ui.js";
import { t } from "./i18n.js";

const css = (name) => getComputedStyle(document.documentElement).getPropertyValue(name).trim();
const FLOOR = -40;
const clampDb = (v) => (Number.isFinite(v) ? Math.max(FLOOR, Math.min(0, v)) : FLOOR);

/** Base: canvas in a wrapper, sized by width * aspect (or fixed height). */
function surface(container, { aspect, height, label }, draw, hover) {
  const wrap = h("div", { style: { position: "relative" } });
  const cv = h("canvas", { role: "img", "aria-label": label });
  const tip = h("div.chart-tip", { style: { display: "none" } });
  wrap.append(cv, tip);
  container.appendChild(wrap);
  let W = 0, H = 0, mouse = null;
  const paint = () => {
    W = wrap.clientWidth; if (!W) return;
    H = height || Math.round(W * aspect);
    const dpr = window.devicePixelRatio || 1;
    cv.style.height = H + "px";
    cv.width = Math.round(W * dpr); cv.height = Math.round(H * dpr);
    const g = cv.getContext("2d");
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, W, H);
    g.font = `11px ${css("--font")}`;
    draw(g, W, H);
    if (hover && mouse) {
      const r = hover(g, W, H, mouse.x, mouse.y);
      if (r) {
        tip.style.display = "block";
        tip.innerHTML = r.html;
        const tw = tip.offsetWidth;
        tip.style.left = Math.min(Math.max(0, r.x + 12), W - tw) + "px";
        tip.style.top = Math.max(0, r.y - 40) + "px";
      } else tip.style.display = "none";
    } else tip.style.display = "none";
  };
  const ro = new ResizeObserver(() => paint());
  ro.observe(wrap);
  const offTheme = store.on("theme", () => requestAnimationFrame(paint));
  if (hover) {
    cv.addEventListener("mousemove", (e) => { const b = cv.getBoundingClientRect(); mouse = { x: e.clientX - b.left, y: e.clientY - b.top }; paint(); });
    cv.addEventListener("mouseleave", () => { mouse = null; paint(); });
  }
  return { el: wrap, redraw: paint, destroy() { ro.disconnect(); offTheme(); } };
}

function line(g, x1, y1, x2, y2) { g.beginPath(); g.moveTo(x1, y1); g.lineTo(x2, y2); g.stroke(); }

// ---------------------------------------------------------------- polar
/** Upper-half polar plot: theta -90..90 (0 = broadside, up), radius = dB above -40. */
export function polarPattern(container, label) {
  let data = null, live = null; // live: LiveBeam read back from the chip (solid --live line)
  let show = { computed: true, live: true };
  const geo = (W, H) => {
    const R = Math.min(W / 2 - 34, H - 40);
    return { cx: W / 2, cy: H - 20, R };
  };
  const pt = (cx, cy, R, th, db) => {
    const r = ((clampDb(db) - FLOOR) / -FLOOR) * R, a = (th * Math.PI) / 180;
    return [cx + r * Math.sin(a), cy - r * Math.cos(a)];
  };
  const s = surface(container, { aspect: 0.62, label }, (g, W, H) => {
    const { cx, cy, R } = geo(W, H);
    g.strokeStyle = css("--grid"); g.lineWidth = 1; g.fillStyle = css("--text-3");
    for (let db = 0; db >= FLOOR; db -= 10) {
      const r = ((db - FLOOR) / -FLOOR) * R;
      g.beginPath(); g.arc(cx, cy, Math.max(r, 0.1), Math.PI, 2 * Math.PI); g.stroke();
      if (db > FLOOR) { g.textAlign = "center"; g.fillText(`${db}`, cx + r, cy + 13); g.fillText(`${db}`, cx - r, cy + 13); }
    }
    g.textAlign = "center";
    for (let th = -90; th <= 90; th += 30) {
      const [x, y] = pt(cx, cy, R, th, 0);
      line(g, cx, cy, x, y);
      if (Math.abs(th) === 90) continue;
      const [lx, ly] = pt(cx, cy, R + 14, th, 0);
      g.fillText(`${th}°`, lx, ly + 4);
    }
    g.textAlign = "right"; g.fillText("−90°", cx - R - 6, cy + 4);
    g.textAlign = "left"; g.fillText("90°", cx + R + 6, cy + 4);
    g.textAlign = "center"; g.fillText("dB", cx, cy + 13);
    const LP = show.live && live && live.pattern && live.pattern.length ? live.pattern : null;
    if (LP) { // live beam from hardware: solid, own colour
      g.beginPath();
      LP.forEach((p, i) => { const [x, y] = pt(cx, cy, R, p.thetaDeg, p.dB); i ? g.lineTo(x, y) : g.moveTo(x, y); });
      g.strokeStyle = css("--live"); g.lineWidth = 2.2; g.stroke();
      const [lx, ly] = pt(cx, cy, R, live.peakThetaDeg, live.peakDb);
      g.beginPath(); g.arc(lx, ly, 4.5, 0, 2 * Math.PI); g.fillStyle = css("--live"); g.fill();
      g.lineWidth = 2; g.strokeStyle = css("--surface"); g.stroke();
    }
    if (!data || !show.computed) return;
    const P = data.pattern || [];
    // pattern fill + line (dashed while the live overlay is shown)
    g.beginPath();
    P.forEach((p, i) => { const [x, y] = pt(cx, cy, R, p.thetaDeg, p.dB); i ? g.lineTo(x, y) : g.moveTo(x, y); });
    g.lineTo(cx, cy); g.closePath();
    g.globalAlpha = LP ? 0.05 : 0.12; g.fillStyle = css("--accent"); g.fill(); g.globalAlpha = 1;
    g.beginPath();
    P.forEach((p, i) => { const [x, y] = pt(cx, cy, R, p.thetaDeg, p.dB); i ? g.lineTo(x, y) : g.moveTo(x, y); });
    if (LP) g.setLineDash([6, 4]);
    g.strokeStyle = css("--accent"); g.lineWidth = 2; g.stroke(); g.setLineDash([]);
    // commanded steering angle (dashed) and achieved peak (dot)
    const [sx, sy] = pt(cx, cy, R, data.thetaDeg, 0);
    g.setLineDash([4, 4]); g.strokeStyle = css("--text-2"); g.lineWidth = 1.2; line(g, cx, cy, sx, sy); g.setLineDash([]);
    const pk = P.reduce((a, b) => (b.dB > a.dB ? b : a), { dB: -99, thetaDeg: 0 });
    const [px, py] = pt(cx, cy, R, data.achievedThetaDeg, pk.dB);
    g.beginPath(); g.arc(px, py, 4.5, 0, 2 * Math.PI); g.fillStyle = css("--accent"); g.fill();
    g.lineWidth = 2; g.strokeStyle = css("--surface"); g.stroke();
  }, (g, W, H, mx, my) => {
    if (!data) return null;
    const { cx, cy, R } = geo(W, H);
    if (my > cy || Math.hypot(mx - cx, my - cy) > R + 10) return null;
    const th = Math.round((Math.atan2(mx - cx, cy - my) * 180) / Math.PI);
    const cp = show.computed ? (data.pattern || []).find((q) => Math.round(q.thetaDeg) === th) : null;
    const lp = show.live && live ? (live.pattern || []).find((q) => Math.round(q.thetaDeg) === th) : null;
    const p = cp || lp;
    if (!p) return null;
    const [x, y] = pt(cx, cy, R, th, p.dB);
    g.strokeStyle = css("--text-3"); g.lineWidth = 1; line(g, cx, cy, ...pt(cx, cy, R, th, 0));
    g.beginPath(); g.arc(x, y, 4, 0, 2 * Math.PI); g.fillStyle = css("--text"); g.fill();
    return { x, y, html: `θ <span class="mono">${th}°</span>` + (cp ? ` · <span class="mono">${cp.dB.toFixed(1)} dB</span>` : "") + (lp ? ` · live <span class="mono">${lp.dB.toFixed(1)} dB</span>` : "") };
  });
  return { ...s, set(d) { data = d; s.redraw(); }, setLive(l) { live = l; s.redraw(); }, setShow(v) { show = v; s.redraw(); } };
}

// ---------------------------------------------------------------- cartesian
export function cartesianPattern(container, label) {
  let data = null, live = null;
  let show = { computed: true, live: true };
  const M = { l: 38, r: 12, t: 10, b: 26 };
  const X = (W, th) => M.l + ((th + 90) / 180) * (W - M.l - M.r);
  const Y = (H, db) => M.t + (-clampDb(db) / -FLOOR) * (H - M.t - M.b);
  const s = surface(container, { aspect: 0.62, label }, (g, W, H) => {
    g.strokeStyle = css("--grid"); g.lineWidth = 1; g.fillStyle = css("--text-3");
    g.textAlign = "right";
    for (let db = 0; db >= FLOOR; db -= 10) { const y = Y(H, db); line(g, M.l, y, W - M.r, y); g.fillText(`${db}`, M.l - 6, y + 4); }
    g.textAlign = "center";
    for (let th = -90; th <= 90; th += 30) { const x = X(W, th); line(g, x, M.t, x, H - M.b); g.fillText(`${th}°`, x, H - 8); }
    g.save(); g.translate(10, M.t + (H - M.t - M.b) / 2); g.rotate(-Math.PI / 2); g.fillText("dB", 0, 0); g.restore();
    const LP = show.live && live && live.pattern && live.pattern.length ? live.pattern : null;
    if (LP) {
      g.beginPath();
      LP.forEach((p, i) => { const x = X(W, p.thetaDeg), y = Y(H, p.dB); i ? g.lineTo(x, y) : g.moveTo(x, y); });
      g.strokeStyle = css("--live"); g.lineWidth = 2.2; g.stroke();
      const lx = X(W, live.peakThetaDeg), ly = Y(H, live.peakDb);
      g.beginPath(); g.arc(lx, ly, 4.5, 0, 2 * Math.PI); g.fillStyle = css("--live"); g.fill(); g.lineWidth = 2; g.strokeStyle = css("--surface"); g.stroke();
    }
    if (!data || !show.computed) return;
    const sx = X(W, data.thetaDeg);
    g.setLineDash([4, 4]); g.strokeStyle = css("--text-2"); g.lineWidth = 1.2; line(g, sx, M.t, sx, H - M.b); g.setLineDash([]);
    g.beginPath();
    (data.pattern || []).forEach((p, i) => { const x = X(W, p.thetaDeg), y = Y(H, p.dB); i ? g.lineTo(x, y) : g.moveTo(x, y); });
    if (LP) g.setLineDash([6, 4]);
    g.strokeStyle = css("--accent"); g.lineWidth = 2; g.stroke(); g.setLineDash([]);
    const pk = (data.pattern || []).reduce((a, b) => (b.dB > a.dB ? b : a), { dB: -99 });
    const px = X(W, data.achievedThetaDeg), py = Y(H, pk.dB);
    g.beginPath(); g.arc(px, py, 4.5, 0, 2 * Math.PI); g.fillStyle = css("--accent"); g.fill(); g.lineWidth = 2; g.strokeStyle = css("--surface"); g.stroke();
  }, (g, W, H, mx) => {
    if (!data || mx < M.l || mx > W - M.r) return null;
    const th = Math.round(((mx - M.l) / (W - M.l - M.r)) * 180 - 90);
    const cp = show.computed ? (data.pattern || []).find((q) => Math.round(q.thetaDeg) === th) : null;
    const lp = show.live && live ? (live.pattern || []).find((q) => Math.round(q.thetaDeg) === th) : null;
    const p = cp || lp;
    if (!p) return null;
    const x = X(W, th), y = Y(H, p.dB);
    g.strokeStyle = css("--text-3"); g.lineWidth = 1; line(g, x, M.t, x, H - M.b);
    g.beginPath(); g.arc(x, y, 4, 0, 2 * Math.PI); g.fillStyle = css("--text"); g.fill();
    return { x, y, html: `θ <span class="mono">${th}°</span>` + (cp ? ` · <span class="mono">${cp.dB.toFixed(1)} dB</span>` : "") + (lp ? ` · live <span class="mono">${lp.dB.toFixed(1)} dB</span>` : "") };
  });
  return { ...s, set(d) { data = d; s.redraw(); }, setLive(l) { live = l; s.redraw(); }, setShow(v) { show = v; s.redraw(); } };
}

// ---------------------------------------------------------------- line chart
function niceTicks(lo, hi, n = 4) {
  const span = hi - lo || 1, step0 = span / n, mag = 10 ** Math.floor(Math.log10(step0));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= step0) || 10 * mag;
  const out = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + step * 1e-6; v += step) out.push(+v.toFixed(10));
  return { ticks: out, step };
}
/** series: [{name, color (css var), values: number[] }], one y-axis, x = sample index (oldest left). */
export function lineChart(container, { label, unit, decimals = 1, height = 220, capacity = 120 }) {
  let series = [], stamps = [];
  const M = { l: 44, r: 14, t: 12, b: 22 };
  let yr = { lo: 0, hi: 1 };
  const X = (W, i) => M.l + (capacity <= 1 ? 0 : (i / (capacity - 1)) * (W - M.l - M.r));
  const Y = (H, v) => M.t + (1 - (v - yr.lo) / (yr.hi - yr.lo || 1)) * (H - M.t - M.b);
  const s = surface(container, { height, label }, (g, W, H) => {
    const all = series.flatMap((s) => s.values).filter(Number.isFinite);
    let lo = all.length ? Math.min(...all) : 0, hi = all.length ? Math.max(...all) : 1;
    const pad = Math.max((hi - lo) * 0.15, Math.abs(hi) * 0.01, 10 ** -decimals);
    lo -= pad; hi += pad;
    const { ticks, step } = niceTicks(lo, hi);
    yr = { lo: Math.floor(lo / step) * step, hi: Math.ceil(hi / step) * step };
    g.strokeStyle = css("--grid"); g.lineWidth = 1; g.fillStyle = css("--text-3"); g.textAlign = "right";
    for (const v of ticks) { const y = Y(H, v); if (y < M.t - 1 || y > H - M.b + 1) continue; line(g, M.l, y, W - M.r, y); g.fillText(v.toFixed(step < 1 ? Math.min(3, Math.ceil(-Math.log10(step))) : 0), M.l - 6, y + 4); }
    g.strokeStyle = css("--axis"); line(g, M.l, H - M.b, W - M.r, H - M.b);
    g.textAlign = "left"; g.fillText(unit, 4, M.t + 2);
    g.textAlign = "right"; g.fillText(t("plot.now"), W - M.r, H - 6);
    g.textAlign = "left"; g.fillText(`−${capacity}`, M.l, H - 6);
    if (!all.length) { g.textAlign = "center"; g.fillStyle = css("--text-3"); g.font = `12px ${css("--font")}`; g.fillText(container.dataset.empty || t("sn.noData"), (M.l + W - M.r) / 2, (M.t + H - M.b) / 2); return; }
    for (const sr of series) {
      const off = capacity - sr.values.length;
      g.beginPath(); let pen = false;
      sr.values.forEach((v, i) => { if (!Number.isFinite(v)) { pen = false; return; } const x = X(W, off + i), y = Y(H, v); pen ? g.lineTo(x, y) : g.moveTo(x, y); pen = true; });
      g.strokeStyle = css(sr.color); g.lineWidth = 2; g.lineJoin = "round"; g.stroke();
      const last = sr.values.length - 1;
      if (last >= 0 && Number.isFinite(sr.values[last])) { g.beginPath(); g.arc(X(W, off + last), Y(H, sr.values[last]), 3.5, 0, 2 * Math.PI); g.fillStyle = css(sr.color); g.fill(); }
    }
  }, (g, W, H, mx) => {
    const n = Math.max(0, ...series.map((s) => s.values.length));
    if (!n || mx < M.l || mx > W - M.r) return null;
    const i = Math.round(((mx - M.l) / (W - M.l - M.r)) * (capacity - 1)) - (capacity - n);
    if (i < 0 || i >= n) return null;
    const x = X(W, capacity - n + i);
    g.strokeStyle = css("--text-3"); g.lineWidth = 1; line(g, x, M.t, x, H - M.b);
    const rows = series.map((sr) => {
      const v = sr.values[i - (n - sr.values.length)];
      if (Number.isFinite(v)) { g.beginPath(); g.arc(x, Y(H, v), 4, 0, 2 * Math.PI); g.fillStyle = css(sr.color); g.fill(); g.lineWidth = 2; g.strokeStyle = css("--surface"); g.stroke(); }
      return `<div><span class="swatch" style="background:var(${sr.color})"></span> ${sr.name} <span class="mono">${Number.isFinite(v) ? v.toFixed(decimals) : "—"} ${unit}</span></div>`;
    });
    const ts = stamps[i] ? `<div class="faint mono">${new Date(stamps[i]).toTimeString().slice(0, 8)}</div>` : "";
    return { x, y: M.t + 40, html: ts + rows.join("") };
  });
  return { ...s, set(sr, st) { series = sr; stamps = st || []; s.redraw(); } };
}
