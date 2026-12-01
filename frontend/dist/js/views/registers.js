// Registers (expert): searchable table, read / read all / export, expandable
// rows with a 16-bit field grid editor. Every edit is classified with
// ClassifyWrite before it can be written (forbidden = blocked, tx = needs TX allowed).
import { api, errMsg } from "../api.js";
import { h, icon, clear, store, applyGating, lockBanner, seg, setLocalOff, toast, confirmDialog, hex, debounce } from "../ui.js";
import { t } from "../i18n.js";

const FCOL = ["--f1", "--f2", "--f3", "--f4", "--f5", "--f6"];
const S = { q: "", filter: "all", open: new Set(), drafts: new Map(), cls: new Map(), autoRead: false };
const params = new URLSearchParams(location.search);
if (params.get("expand")) S.open.add(parseInt(params.get("expand"), 16));
let root = null, tbody = null, summary = null, offs = [];
const clsSeq = new Map();

const isRsv = (f) => f.name === "RSV" || f.name === "SPARE";
const fmask = (f) => (((1 << (f.msb - f.lsb + 1)) - 1) << f.lsb) >>> 0;
const fget = (v, f) => (v >>> f.lsb) & ((1 << (f.msb - f.lsb + 1)) - 1);
const fset = (v, f, x) => ((v & ~fmask(f)) | ((x << f.lsb) & fmask(f))) & 0xffff;
const val = (a) => store.regValues.get(a);
const readableReg = (r) => r.fields.some((f) => f.access === "RW" || f.access === "RO");

async function readOne(addr) {
  try {
    const r = await api.readRegister(addr);
    if (r.ok) store.regValues.set(addr, r.value); else toast(`${hex(addr, 2)}: ${r.error}`, "error");
  } catch (e) { toast(errMsg(e), "error"); }
  renderRows();
}
let reading = false;
async function readAll() {
  if (reading) return;
  reading = true;
  try {
    const rs = await api.readAll();
    for (const r of rs) if (r.ok) store.regValues.set(r.addr, r.value);
    toast(t("rg.readAllOk", { n: rs.filter((r) => r.ok).length }), "ok", 2000);
  } catch (e) { toast(errMsg(e), "error"); }
  reading = false;
  renderRows();
}

// ---------------------------------------------------------------- table
function matches(r) {
  const q = S.q.trim().toLowerCase();
  if (q) {
    const hay = `${r.name} ${r.title} ${hex(r.addr, 2)} ${r.addr.toString(16)} ${r.fields.map((f) => f.name).join(" ")}`.toLowerCase();
    if (!q.split(/\s+/).every((w) => hay.includes(w.replace(/^0x/, "")))) return false;
  }
  const v = val(r.addr);
  if (S.filter === "diff") return v !== undefined && v !== r.default;
  if (S.filter === "rw") return r.access === "RW";
  if (S.filter === "ro") return r.access === "RO";
  return true;
}
function renderRows() {
  if (!tbody) return;
  const focusId = document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.fid : null;
  clear(tbody);
  const list = store.regmap.filter(matches);
  let nRead = 0, nDiff = 0;
  for (const r of store.regmap) { const v = val(r.addr); if (v !== undefined) { nRead++; if (v !== r.default) nDiff++; } }
  summary.textContent = t("rg.summary", { n: store.regmap.length, shown: list.length, read: nRead, diff: nDiff });
  if (!list.length) tbody.appendChild(h("tr", h("td.empty", { colSpan: 8 }, t("rg.none"))));
  for (const r of list) {
    const v = val(r.addr), open = S.open.has(r.addr), diff = v !== undefined && v !== r.default;
    const exp = h("button.exp-btn", { type: "button", "aria-expanded": String(open), "aria-label": t("rg.expand", { name: r.name }), "data-fid": "x" + r.addr }, icon("chev"));
    exp.addEventListener("click", () => { open ? S.open.delete(r.addr) : S.open.add(r.addr); renderRows(); });
    const rd = h("button.btn.ghost.sm", { type: "button", "data-need": "conn", "aria-label": t("rg.readOne", { name: r.name }), "data-fid": "r" + r.addr }, icon("read"), t("rg.read"));
    if (!readableReg(r)) setLocalOff(rd, true, t("rg.wo"));
    rd.addEventListener("click", () => readOne(r.addr));
    const tr = h("tr.r" + (open ? ".open" : ""),
      h("td", exp),
      h("td.mono", hex(r.addr, 2)),
      h("td.mono", { style: { fontWeight: 600 } }, r.name),
      h("td.title", r.title),
      h("td", h("span.acc", r.access)),
      h("td.mono.val" + (diff ? ".diff" : ""), { title: diff ? t("rg.neTip") : "" }, v === undefined ? "—" : hex(v), diff ? h("span.ne", "≠") : null),
      h("td.mono.faint", hex(r.default)),
      h("td", h("span.gate", rd)));
    tr.addEventListener("dblclick", () => { open ? S.open.delete(r.addr) : S.open.add(r.addr); renderRows(); });
    tbody.appendChild(tr);
    if (open) tbody.appendChild(h("tr.reg-detail", { "data-addr": r.addr }, h("td", { colSpan: 8 }, detail(r))));
  }
  applyGating(tbody);
  if (focusId) { const el = tbody.querySelector(`[data-fid="${focusId}"]`); if (el) el.focus(); }
}

// ---------------------------------------------------------------- detail / bit grid
function detail(r) {
  const cur = val(r.addr);
  const draft = S.drafts.has(r.addr) ? S.drafts.get(r.addr) : cur !== undefined ? cur : r.default;
  const ro = r.access === "RO";
  const setDraft = (v) => { S.drafts.set(r.addr, v & 0xffff); redraw(r); classify(r); };
  const colorOf = new Map();
  let ci = 0;
  for (const f of r.fields) colorOf.set(f, isRsv(f) ? null : FCOL[ci++ % FCOL.length]);
  const fieldOf = (b) => r.fields.find((f) => b <= f.msb && b >= f.lsb);

  const grid = h("div.bitgrid", { role: "group", "aria-label": t("rg.bits", { name: r.name }) });
  for (let b = 15; b >= 0; b--) grid.appendChild(h("div.bn", b));
  for (let b = 15; b >= 0; b--) {
    const f = fieldOf(b);
    const bit = (draft >> b) & 1;
    const editable = f && f.access !== "RO" && !ro;
    const chg = cur !== undefined && bit !== ((cur >> b) & 1);
    const btn = h("button.bit" + (chg ? ".chg" : ""), { type: "button", disabled: !editable, "data-fid": `b${r.addr}_${b}`, "aria-label": `${t("rg.bit")} ${b}${f ? " " + f.name : ""} = ${bit}`, title: f ? `${f.name} [${f.msb}:${f.lsb}] ${f.access}` : "", style: { background: f && colorOf.get(f) ? `var(${colorOf.get(f)})` : "" } }, bit);
    btn.addEventListener("click", () => setDraft(draft ^ (1 << b)));
    grid.appendChild(btn);
  }
  for (const f of r.fields) {
    const c = colorOf.get(f);
    grid.appendChild(h("div.fld" + (c ? "" : ".rsv"), { style: { gridColumn: `${16 - f.msb} / span ${f.msb - f.lsb + 1}`, gridRow: 3, background: c ? `var(${c})` : "" }, title: `${f.name} [${f.msb === f.lsb ? f.msb : f.msb + ":" + f.lsb}] ${f.desc}` }, f.name));
  }
  const fields = h("div.fields");
  for (const f of r.fields) {
    if (isRsv(f)) continue;
    const w = f.msb - f.lsb + 1, max = (1 << w) - 1;
    const inp = h("input", { type: "number", min: 0, max, step: 1, value: fget(draft, f), disabled: f.access === "RO" || ro, "aria-label": f.name, "data-fid": `f${r.addr}_${f.name}` });
    inp.addEventListener("change", () => { const x = Math.max(0, Math.min(max, Math.round(+inp.value || 0))); setDraft(fset(draft, f, x)); });
    fields.appendChild(h("div.fedit",
      h("span.fc", { style: { background: `var(${colorOf.get(f)})` } }),
      h("span.fname", { title: f.name }, f.name, h("span.faint.mono", ` [${f.msb === f.lsb ? f.msb : f.msb + ":" + f.lsb}]`), f.access !== "RW" ? h("span.acc", { style: { marginLeft: "6px" } }, f.access) : null),
      h("span.row", { style: { gap: "6px", flexWrap: "nowrap" } }, h("span.faint.mono.small", hex(fget(draft, f), w > 8 ? 4 : 2)), inp),
      h("span.fdesc", f.desc)));
  }
  const box = h("div", { "data-detail": r.addr },
    h("div.row", { style: { marginBottom: "10px" } }, h("strong", r.name), h("span.muted", r.title)),
    grid, fields);
  if (ro) { box.appendChild(h("div.wbar", h("span.hint", icon("info"), t("rg.roNote")))); return box; }
  box.appendChild(writeBar(r, cur, draft));
  return box;
}
function writeBar(r, cur, draft) {
  const c = S.cls.get(r.addr);
  const fresh = c && c.value === draft;
  const cls = fresh ? c.class : null;
  const need = cls === "tx" ? "tx" : "write";
  const wr = h("button.btn.primary", { type: "button", "data-need": need }, icon("upload"), t("rg.write"));
  if (!fresh) { setLocalOff(wr, true, t("rg.classifying")); classify(r); }
  else if (cls === "forbidden") setLocalOff(wr, true, t("rg.forbidden"));
  wr.addEventListener("click", async () => {
    try {
      const res = await api.writeRegister(r.addr, draft, `${r.name} @${hex(r.addr, 2)} ← ${hex(draft)} (${cls})`);
      if (res.ok) { toast(t("rg.wrote", { name: r.name, v: hex(draft) }), "ok", 2500); S.drafts.delete(r.addr); await readOne(r.addr); }
      else toast(`${r.name}: ${res.error}`, "error");
    } catch (e) { if (errMsg(e) !== "cancelled by user") toast(`${r.name}: ${errMsg(e)}`, "error"); }
  });
  const rv = h("button.btn", { type: "button" }, t("rg.revert"));
  rv.addEventListener("click", () => { S.drafts.delete(r.addr); redraw(r); classify(r); });
  const changed = cur === undefined ? true : draft !== cur;
  return h("div.wbar", { "data-wbar": r.addr },
    h("span.mono", `${t("rg.current")} ${cur === undefined ? "—" : hex(cur)}`), h("span.faint", "→"),
    h("span.mono", { style: { fontWeight: 600 } }, `${t("rg.new")} ${hex(draft)}`),
    !changed ? h("span.faint.small", t("rg.same")) : null,
    fresh ? h("span.badge." + cls, cls === "forbidden" ? icon("lock") : cls === "tx" ? icon("alert") : null, t("cls." + cls)) : h("span.badge", t("rg.classifying")),
    h("span.grow"), rv, h("span.gate", wr),
    fresh ? h("ul.reasons." + cls, { style: { flexBasis: "100%" } }, c.reasons.map((x) => h("li", x)),
      cls === "tx" && !store.status.txAllowed ? h("li", t("rg.needTx")) : null,
      cls === "forbidden" ? h("li", t("rg.forbiddenWhy")) : null) : null);
}
function redraw(r) {
  const row = tbody && tbody.querySelector(`tr.reg-detail[data-addr="${r.addr}"] > td`);
  if (!row) return;
  const focusId = document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.fid : null;
  clear(row).appendChild(detail(r));
  applyGating(row);
  if (focusId) { const el = row.querySelector(`[data-fid="${focusId}"]`); if (el) el.focus(); }
}
const classifyDeb = new Map();
function classify(r) {
  if (!classifyDeb.has(r.addr)) classifyDeb.set(r.addr, debounce(async () => {
    const draft = S.drafts.has(r.addr) ? S.drafts.get(r.addr) : val(r.addr) ?? r.default;
    const my = (clsSeq.get(r.addr) || 0) + 1; clsSeq.set(r.addr, my);
    try {
      const c = await api.classifyWrite(r.addr, draft);
      if (clsSeq.get(r.addr) !== my) return; // stale
      S.cls.set(r.addr, { ...c, value: draft });
      redraw(r);
    } catch (e) { toast(errMsg(e), "error"); }
  }, 120));
  classifyDeb.get(r.addr)();
}

// ---------------------------------------------------------------- page
export function mount(page) {
  root = page;
  const search = h("input", { type: "search", placeholder: t("rg.search"), value: S.q, "aria-label": t("rg.search") });
  search.addEventListener("input", debounce(() => { S.q = search.value; renderRows(); }, 120));
  const filt = seg([{ value: "all", label: t("rg.all") }, { value: "diff", label: "≠ " + t("rg.default") }, { value: "rw", label: "RW" }, { value: "ro", label: "RO" }], S.filter,
    (v) => { S.filter = v; filt.set(v); renderRows(); }, { label: t("rg.filter") });
  const readAllBtn = h("button.btn", { type: "button", "data-need": "conn" }, icon("read"), t("rg.readAll"));
  readAllBtn.addEventListener("click", readAll);
  const csv = h("button.btn", { type: "button" }, icon("download"), t("rg.csv"));
  csv.addEventListener("click", async () => { try { const p = await api.exportCSV(); if (p) toast(t("rg.saved", { p }), "ok"); } catch (e) { toast(errMsg(e), "error"); } });
  const defs = h("button.btn", { type: "button", "data-need": "write" }, icon("upload"), t("rg.defaults"));
  defs.addEventListener("click", async () => {
    const ok = await confirmDialog({ tone: "amber", title: t("rg.defTitle"), body: [t("rg.defBody"), store.status.txAllowed ? h("p", h("strong", t("rg.defTx"))) : t("rg.defMasked")], ok: t("rg.defOk") });
    if (!ok) return;
    try {
      const rs = await api.programDefaults();
      const bad = rs.filter((x) => !x.ok);
      toast(t("rg.defDone", { ok: rs.length - bad.length, bad: bad.length }), bad.length ? "error" : "ok");
      await readAll();
    } catch (e) { if (errMsg(e) !== "cancelled by user") toast(errMsg(e), "error"); }
  });
  summary = h("span.small.faint");
  tbody = h("tbody");
  root.append(
    h("div.page-head", h("div.grow", h("h1", t("nav.registers")), h("p", t("rg.desc"))), lockBanner("write")),
    h("div.reg-tools", search, filt, h("span.grow"), h("span.gate", readAllBtn), csv, h("span.gate", defs)),
    h("div.tbl-wrap.reg-wrap", h("table.tbl.reg-tbl",
      h("thead", h("tr", h("th", h("span.sr-only", t("rg.expandCol"))), h("th", t("rg.addr")), h("th", t("rg.name")), h("th", t("rg.title")), h("th", t("rg.access")), h("th", t("rg.value")), h("th", t("rg.defaultCol")), h("th", h("span.sr-only", t("rg.actions"))))),
      tbody)),
    h("div", { style: { marginTop: "8px" } }, summary));
  if (store.pendingFocus) {
    const pf = store.pendingFocus; store.pendingFocus = null;
    S.q = ""; S.filter = "all"; search.value = ""; filt.set("all");
    if (pf.addr != null) S.open.add(pf.addr);
    setTimeout(() => {
      const row = tbody && tbody.querySelector(`tr.reg-detail[data-addr="${pf.addr}"]`);
      if (row) row.scrollIntoView({ block: "center" });
      if (pf.defaults && !defs.disabled) defs.focus(); else { const x = tbody && tbody.querySelector(`[data-fid="x${pf.addr}"]`); if (x) x.focus(); }
    }, 60);
  }
  renderRows();
  for (const a of S.open) { const r = store.regByAddr.get(a); if (r) classify(r); }
  const auto = () => { if (store.status.connected && !store.regValues.size) readAll(); };
  auto();
  offs = [store.on("connected", auto), store.on("status", () => applyGating(root)), store.on("disconnected", renderRows)];
  return () => { offs.forEach((f) => f()); root = tbody = summary = null; };
}

