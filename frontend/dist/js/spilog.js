// Bottom SPI log drawer: capped buffer, batched rendering (ReadAll bursts
// > 200 frames), pause / clear / copy, blocked frames struck through in red.
import { api } from "./api.js";
import { h, icon, clear, fmtTime, toast } from "./ui.js";
import { t } from "./i18n.js";

const CAP = 1500;
const S = { frames: [], paused: false, held: 0, open: false, hideReads: false };
try { S.open = localStorage.getItem("f5288.logOpen") === "1"; } catch { /* ignore */ }

let root, body, tbody, countEl, lastEl, pauseBtn, queued = [], raf = 0;

export function pushFrame(f) {
  S.frames.push(f);
  if (S.frames.length > CAP) S.frames.splice(0, S.frames.length - CAP);
  if (S.paused) { S.held++; updateHead(); return; }
  queued.push(f);
  if (!raf) raf = requestAnimationFrame(flush);
}

const visible = (f) => !(S.hideReads && f.class === "read");
function row(f) {
  const tr = h("tr" + (f.blocked ? ".blocked" : ""),
    h("td", fmtTime(f.ts)),
    h("td.dir-" + f.dir, f.dir === "tx" ? "TX →" : "RX ←"),
    h("td", f.hex),
    h("td", f.mode),
    h("td", f.class || ""),
    h("td.dec", f.origin === "mcp" ? h("span.badge.mcp", { title: "MCP / AI" }, "MCP") : null, f.origin === "mcp" ? " " : null, f.decoded),
    h("td.why", f.blocked ? t("log.blocked") : ""));
  return tr;
}
function flush() {
  raf = 0;
  if (!tbody) { queued = []; return; }
  const atBottom = body.scrollHeight - body.scrollTop - body.clientHeight < 30;
  const frag = document.createDocumentFragment();
  for (const f of queued) if (visible(f)) frag.appendChild(row(f));
  queued = [];
  const empty = tbody.querySelector(".log-empty-row");
  if (empty && frag.childNodes.length) empty.remove();
  tbody.appendChild(frag);
  while (tbody.children.length > CAP) tbody.firstChild.remove();
  if (atBottom || !S.open) body.scrollTop = body.scrollHeight;
  updateHead();
}
function rebuild() {
  if (!tbody) return;
  clear(tbody);
  const fr = S.frames.filter(visible);
  if (!fr.length) tbody.appendChild(h("tr.log-empty-row", h("td.log-empty", { colSpan: 7 }, t("log.empty"))));
  const frag = document.createDocumentFragment();
  fr.forEach((f) => frag.appendChild(row(f)));
  tbody.appendChild(frag);
  body.scrollTop = body.scrollHeight;
  updateHead();
}
function updateHead() {
  if (!countEl) return;
  countEl.textContent = `${S.frames.length}${S.held ? ` (+${S.held} ${t("log.held")})` : ""}`;
  const last = S.frames[S.frames.length - 1];
  lastEl.textContent = last ? `${fmtTime(last.ts)}  ${last.origin === "mcp" ? "[MCP] " : ""}${last.mode}  ${last.decoded}` : "";
  lastEl.className = "last" + (last && last.blocked ? " blocked" : "");
}
function setOpen(v) {
  S.open = v;
  try { localStorage.setItem("f5288.logOpen", v ? "1" : "0"); } catch { /* ignore */ }
  root.classList.toggle("collapsed", !v);
  toggleBtn.setAttribute("aria-expanded", String(v));
  clear(toggleBtn).append(icon(v ? "chevDown" : "chevUp"));
  if (v) body.scrollTop = body.scrollHeight;
}
let toggleBtn;

export function mountLog(el) {
  root = el;
  clear(root);
  root.className = "log" + (S.open ? "" : " collapsed");
  toggleBtn = h("button.btn.ghost.icon.sm", { type: "button", "aria-controls": "log-body", "aria-label": t("log.toggle") });
  toggleBtn.addEventListener("click", () => setOpen(!S.open));
  pauseBtn = h("button.btn.sm", { type: "button", "aria-pressed": String(S.paused) });
  const paintPause = () => { clear(pauseBtn).append(icon(S.paused ? "play" : "pause"), S.paused ? t("log.resume") : t("log.pause")); pauseBtn.setAttribute("aria-pressed", String(S.paused)); };
  paintPause();
  pauseBtn.addEventListener("click", () => { S.paused = !S.paused; if (!S.paused) { S.held = 0; rebuild(); } paintPause(); updateHead(); });
  const clearBtn = h("button.btn.sm", { type: "button" }, icon("trash"), t("log.clear"));
  clearBtn.addEventListener("click", () => { S.frames = []; S.held = 0; queued = []; rebuild(); });
  const copyBtn = h("button.btn.sm", { type: "button" }, icon("copy"), t("log.copy"));
  copyBtn.addEventListener("click", async () => {
    const txt = ["time\tdir\thex\tmode\tclass\tdecoded\tblocked\torigin"].concat(S.frames.filter(visible).map((f) => [fmtTime(f.ts), f.dir, f.hex, f.mode, f.class, f.decoded, f.blocked ? "BLOCKED" : "", f.origin || "ui"].join("\t"))).join("\n");
    try { await api.copyText(txt); toast(t("log.copied", { n: S.frames.length }), "ok", 2000); } catch (e) { toast(String(e), "error"); }
  });
  const hide = h("input", { type: "checkbox", checked: S.hideReads });
  hide.addEventListener("change", () => { S.hideReads = hide.checked; rebuild(); });
  countEl = h("span.cnt");
  lastEl = h("span.last", { "aria-live": "off" });
  const head = h("div.log-head", toggleBtn, h("span.ttl", t("log.title")), countEl, lastEl,
    h("label.check", hide, t("log.hideReads")), pauseBtn, clearBtn, copyBtn);
  head.addEventListener("dblclick", (e) => { if (e.target === head || e.target.classList.contains("ttl")) setOpen(!S.open); });
  tbody = h("tbody");
  body = h("div.log-body#log-body", { role: "log", "aria-label": t("log.title") },
    h("table.log-tbl", h("thead", h("tr", ...["log.time", "log.dir", "log.hex", "log.mode", "log.class", "log.decoded", ""].map((k) => h("th", k ? t(k) : "")))), tbody));
  root.append(head, body);
  setOpen(S.open);
  rebuild();
}
export const logOpen = (v) => root && setOpen(v);
