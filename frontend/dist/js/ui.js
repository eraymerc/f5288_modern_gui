// Small DOM helpers, icons, dialogs, toasts, gating and a tiny store.
import { t } from "./i18n.js";

/** h("div.card#x", {attrs|on*}, ...children) */
export function h(sel, attrs, ...kids) {
  const m = sel.match(/^([a-z0-9]+)?((?:[.#][\w-]+)*)$/i);
  const el = document.createElement((m && m[1]) || "div");
  if (m && m[2]) for (const p of m[2].match(/[.#][\w-]+/g)) p[0] === "." ? el.classList.add(p.slice(1)) : (el.id = p.slice(1));
  if (attrs != null && (typeof attrs !== "object" || attrs instanceof Node || Array.isArray(attrs))) { kids.unshift(attrs); attrs = null; }
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className += (el.className ? " " : "") + v;
    else if (k === "style" && typeof v === "object") Object.assign(el.style, v);
    else if (k === "html") el.innerHTML = v;
    else if (k in el && !k.startsWith("aria") && !k.startsWith("data") && k !== "list" && k !== "for") el[k] = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  append(el, kids);
  return el;
}
function append(el, kids) {
  for (const k of kids.flat(Infinity)) {
    if (k == null || k === false) continue;
    el.appendChild(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}
export const clear = (el) => { while (el.firstChild) el.removeChild(el.firstChild); return el; };

// ---- icons (hand-drawn 24px stroke paths) ----------------------------------
const P = {
  channels: "M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4",
  beam: "M12 20V11M12 11l-7-6M12 11l7-6M12 11V3M5 20h14",
  sensors: "M10 14.5V5a2 2 0 1 1 4 0v9.5a4 4 0 1 1-4 0zM12 9v7",
  registers: "M4 5h16v14H4zM4 10h16M4 15h16M9 5v14",
  profiles: "M4 7a2 2 0 0 1 2-2h4l2 2h6a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z",
  plug: "M9 3v5M15 3v5M7 8h10v3a5 5 0 0 1-10 0zM12 16v5",
  unplug: "M9 3v5M15 3v5M7 8h10v3a5 5 0 0 1-10 0zM12 16v5M4 4l16 16",
  refresh: "M20 11a8 8 0 1 0-2.3 5.7M20 5v6h-6",
  sun: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
  moon: "M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z",
  chev: "M9 6l6 6-6 6",
  chevUp: "M6 15l6-6 6 6",
  chevDown: "M6 9l6 6 6-6",
  copy: "M8 8h11v11H8zM5 16V5h11",
  trash: "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
  pause: "M8 5v14M16 5v14",
  play: "M7 5l12 7-12 7z",
  read: "M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6z",
  download: "M12 4v11M7 10l5 5 5-5M5 20h14",
  upload: "M12 20V9M7 14l5-5 5 5M5 4h14",
  lock: "M6 11h12v9H6zM9 11V8a3 3 0 0 1 6 0v3",
  unlock: "M6 11h12v9H6zM9 11V8a3 3 0 0 1 5.8-1",
  alert: "M12 4l9 16H3zM12 10v4M12 17v.5",
  info: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v6M12 7.5V8",
  check: "M5 12l5 5 9-10",
  x: "M6 6l12 12M18 6L6 18",
  plus: "M12 5v14M5 12h14",
  up: "M12 19V5M6 11l6-6 6 6",
  down: "M12 5v14M6 13l6 6 6-6",
  prev: "M15 6l-6 6 6 6",
  next: "M9 6l6 6-6 6",
  diff: "M6 4v16M18 4v16M6 8h6M12 16h6M9 5v6M15 13v6",
  save: "M5 4h11l3 3v13H5zM8 4v5h7V4M8 20v-6h8v6",
  radio: "M4 12a8 8 0 0 1 16 0M8 12a4 4 0 0 1 8 0M12 12v8",
  lang: "M4 5h9M8.5 3v2M6 5c0 4 3 7 6 8M11 5c0 4-3 8-7 9M13 20l4-9 4 9M14.5 17h5",
  bolt: "M13 3L5 14h6l-1 7 8-11h-6z",
};
export function icon(name, cls = "") {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 24 24");
  s.setAttribute("class", "i " + cls);
  s.setAttribute("aria-hidden", "true");
  const p = document.createElementNS("http://www.w3.org/2000/svg", "path");
  p.setAttribute("d", P[name] || P.info);
  s.appendChild(p);
  return s;
}

// ---- formatting --------------------------------------------------------------
export const hex = (v, n = 4) => (v == null || Number.isNaN(v) ? "—" : "0x" + (v >>> 0).toString(16).toUpperCase().padStart(n, "0"));
export const fmt = (v, d = 1) => (v == null || !Number.isFinite(+v) ? "—" : (+v).toFixed(d));
export function fmtTime(ts) {
  const ms = ts < 1e11 ? ts * 1000 : ts; // accept seconds or ms
  const d = new Date(ms);
  return d.toTimeString().slice(0, 8) + "." + String(d.getMilliseconds()).padStart(3, "0");
}
export function debounce(fn, ms) {
  let id = 0;
  const d = (...a) => { clearTimeout(id); id = setTimeout(() => fn(...a), ms); };
  d.cancel = () => clearTimeout(id);
  return d;
}

// ---- tiny store ------------------------------------------------------------
const subs = {};
export const store = {
  status: { connected: false, device: null, chip: null, writesArmed: false, txAllowed: false, confirmEveryWrite: false },
  regmap: [],
  regByAddr: new Map(),
  regValues: new Map(), // addr -> value (only after a read)
  on(ev, fn) { (subs[ev] ||= new Set()).add(fn); return () => subs[ev].delete(fn); },
  emit(ev, data) { for (const fn of [...(subs[ev] || [])]) { try { fn(data); } catch (e) { console.error(e); } } },
};

// ---- gating ----------------------------------------------------------------
/** Why a control needing `need` ("conn"|"write"|"tx") is locked, or "". */
export function lockReason(need, s = store.status) {
  if (!need) return "";
  if (!s.connected) return t("lock.conn");
  if (need === "conn") return "";
  if (!s.writesArmed) return t("lock.write");
  if (need === "tx" && !s.txAllowed) return t("lock.tx");
  return "";
}
/** Apply disabled + tooltip to every [data-need] under root. */
export function applyGating(root = document) {
  for (const el of root.querySelectorAll("[data-need]")) {
    const why = lockReason(el.dataset.need);
    const local = el.dataset.localOff ? el.dataset.localWhy || "" : "";
    const off = !!why || !!el.dataset.localOff;
    el.disabled = off;
    if (off) el.setAttribute("aria-disabled", "true"); else el.removeAttribute("aria-disabled");
    const tip = why || local;
    if (tip) el.title = tip; else if (el.dataset.tip) el.title = el.dataset.tip; else el.removeAttribute("title");
    const wrap = el.closest(".gate");
    if (wrap) { if (tip) wrap.title = tip; else wrap.removeAttribute("title"); }
  }
}
export function setLocalOff(el, off, why = "") {
  if (off) { el.dataset.localOff = "1"; el.dataset.localWhy = why; } else { delete el.dataset.localOff; delete el.dataset.localWhy; }
  applyGating(el.parentElement || document);
}
/** Visible lock banner for a page/section (keyboard users don't see tooltips). */
export function lockBanner(need, extra) {
  const el = h("div.lock", { role: "status" });
  const upd = () => {
    if (el._born && !el.isConnected) { off(); return; } // detached by a re-render
    clear(el);
    const why = lockReason(need);
    el.className = "lock";
    if (why) {
      el.append(icon("lock"), h("span", why));
    } else if (need === "tx" || (need === "write" && store.status.txAllowed)) {
      el.classList.add(store.status.txAllowed ? "tx" : "ok");
      el.append(icon(store.status.txAllowed ? "alert" : "unlock"), h("span", store.status.txAllowed ? t("lock.txOn") : t("lock.armed")));
    } else {
      el.classList.add("ok");
      el.append(icon("unlock"), h("span", extra || t("lock.armed")));
    }
  };
  const off = store.on("status", upd);
  upd();
  setTimeout(() => (el._born = true), 0);
  return el;
}

// ---- controls ----------------------------------------------------------------
export function switchBtn({ checked, label, need, onChange, hideLabel }) {
  const b = h("button.switch", { type: "button", role: "switch", "aria-checked": String(!!checked), "aria-label": label, "data-need": need },
    h("span.track"), hideLabel ? null : h("span", label));
  b.addEventListener("click", () => onChange(b.getAttribute("aria-checked") !== "true"));
  b.set = (v) => b.setAttribute("aria-checked", String(!!v));
  return b;
}
export function seg(options, value, onChange, { label, size } = {}) {
  const el = h("div.seg" + (size ? "." + size : ""), { role: "group", "aria-label": label });
  for (const o of options) {
    const b = h("button", { type: "button", "aria-pressed": String(o.value === value), "data-need": o.need, class: o.cls, "data-tip": o.tip }, o.label);
    b.addEventListener("click", () => { if (b.getAttribute("aria-pressed") !== "true") onChange(o.value); });
    el.appendChild(b);
  }
  el.set = (v) => [...el.children].forEach((b, i) => b.setAttribute("aria-pressed", String(options[i].value === v)));
  return el;
}

// ---- dialog ------------------------------------------------------------------
/** Promise<boolean>. opts: {title, body (node|string|[]), tone: "accent"|"amber"|"red", ok, cancel, ack (checkbox text required to confirm), danger} */
export function confirmDialog(opts) {
  return new Promise((resolve) => {
    const d = h("dialog.modal", { "aria-labelledby": "dlg-title" });
    const okBtn = h("button.btn" + (opts.danger ? ".danger" : ".primary"), { type: "button" }, opts.ok || t("dlg.ok"));
    const cancel = h("button.btn", { type: "button", style: opts.noCancel ? { display: "none" } : null }, opts.cancel || t("dlg.cancel"));
    let ack = null;
    if (opts.ack) {
      ack = h("input", { type: "checkbox" });
      okBtn.disabled = true;
      ack.addEventListener("change", () => (okBtn.disabled = !ack.checked));
    }
    d.append(
      h("div.modal-head", h("div.mi" + (opts.tone && opts.tone !== "accent" ? "." + opts.tone : ""), icon(opts.icon || (opts.tone === "accent" ? "info" : "alert"))), h("h2#dlg-title", opts.title)),
      h("div.modal-body", [].concat(opts.body).map((b) => (typeof b === "string" ? h("p", b) : b)), ack ? h("label.check", ack, h("span", opts.ack)) : null),
      h("div.modal-foot", cancel, okBtn),
    );
    const done = (v) => { d.close(); d.remove(); resolve(v); };
    okBtn.addEventListener("click", () => done(true));
    cancel.addEventListener("click", () => done(false));
    d.addEventListener("cancel", (e) => { e.preventDefault(); done(false); });
    document.body.appendChild(d);
    d.showModal();
    (ack || (opts.noCancel ? okBtn : cancel)).focus();
  });
}

// ---- toasts --------------------------------------------------------------------
export function toast(msg, kind = "info", ms = 4500) {
  let box = document.querySelector(".toasts");
  if (!box) { box = h("div.toasts", { role: "status", "aria-live": "polite" }); document.body.appendChild(box); }
  const x = h("button.btn.ghost.icon.sm", { type: "button", "aria-label": t("dlg.close") }, icon("x"));
  const el = h("div.toast." + kind, icon(kind === "error" ? "alert" : kind === "ok" ? "check" : "info"), h("span", msg), x);
  x.addEventListener("click", () => el.remove());
  box.appendChild(el);
  while (box.children.length > 4) box.firstChild.remove();
  setTimeout(() => el.remove(), kind === "error" ? ms * 1.6 : ms);
}
