// Profiles: save the current register set, load one (normal gated write path),
// diff a saved profile against the current readback.
import { api, errMsg } from "../api.js";
import { h, icon, clear, store, applyGating, lockBanner, toast, confirmDialog, hex } from "../ui.js";
import { t } from "../i18n.js";

const S = { saved: "", diff: null, diffAt: null };
let root = null, diffBox = null, offs = [];

function renderDiff() {
  if (!diffBox) return;
  clear(diffBox);
  if (!S.diff) return;
  if (!S.diff.length) { diffBox.appendChild(h("div.card", h("div.empty", icon("check"), " ", t("pf.same")))); return; }
  const rows = S.diff.map((d) => {
    const x = (d.current ^ d.other) & 0xffff;
    const bits = [];
    for (let b = 15; b >= 0; b--) if ((x >> b) & 1) bits.push(b);
    const r = store.regByAddr.get(d.addr);
    const fields = r ? r.fields.filter((f) => bits.some((b) => b <= f.msb && b >= f.lsb)).map((f) => f.name).join(", ") : "";
    return h("tr", h("td.mono", hex(d.addr, 2)), h("td.mono", { style: { fontWeight: 600 } }, d.name),
      h("td.mono.num", hex(d.current)), h("td.mono.num", hex(d.other)), h("td.mono.num.xor", hex(x)),
      h("td.small", fields), h("td.mono.small.faint", bits.join(" ")));
  });
  diffBox.appendChild(h("section.card", { "aria-labelledby": "diff-h" },
    h("div.card-head", h("h2#diff-h", t("pf.diffTitle")), h("span.sub", t("pf.diffSub", { n: S.diff.length, at: S.diffAt }))),
    h("div.tbl-wrap", { style: { border: 0, maxHeight: "calc(100vh - 420px)", minHeight: "160px" } },
      h("table.tbl", h("thead", h("tr", h("th", t("rg.addr")), h("th", t("rg.name")), h("th.num", t("pf.current")), h("th.num", t("pf.other")), h("th.num", "XOR"), h("th", t("pf.fields")), h("th", t("pf.bits")))),
        h("tbody", rows)))));
}

export function mount(page) {
  root = page;
  const savePath = h("div.path", S.saved || "");
  const save = h("button.btn.primary", { type: "button", "data-need": "conn" }, icon("save"), t("pf.save"));
  save.addEventListener("click", async () => {
    try { const p = await api.saveProfile(); if (p) { S.saved = p; savePath.textContent = t("pf.savedTo", { p }); toast(t("pf.savedTo", { p }), "ok"); } }
    catch (e) { toast(errMsg(e), "error"); }
  });
  const load = h("button.btn", { type: "button", "data-need": "write" }, icon("upload"), t("pf.load"));
  load.addEventListener("click", async () => {
    const ok = await confirmDialog({ tone: "amber", title: t("pf.loadTitle"), body: [t("pf.loadBody"), store.status.txAllowed ? h("p", h("strong", t("pf.loadTx"))) : t("pf.loadNoTx")], ok: t("pf.loadOk") });
    if (!ok) return;
    try { await api.loadProfile(); toast(t("pf.loaded"), "ok"); store.regValues.clear(); }
    catch (e) { if (errMsg(e) !== "cancelled by user") toast(t("pf.loadFail") + ": " + errMsg(e), "error"); }
  });
  const diff = h("button.btn", { type: "button", "data-need": "conn" }, icon("diff"), t("pf.diff"));
  diff.addEventListener("click", async () => {
    try { const d = await api.diffProfile(); if (d === null) return; S.diff = d; S.diffAt = new Date().toTimeString().slice(0, 8); renderDiff(); }
    catch (e) { toast(errMsg(e), "error"); }
  });
  diffBox = h("div", { style: { marginTop: "14px" } });
  const card = (id, ic, title, body, btn, extra) => h("section.card", { "aria-labelledby": id },
    h("div.card-head", icon(ic), h("h2", { id }, title)),
    h("div.card-body", h("p.muted", { style: { margin: 0 } }, body), extra, h("span.gate", { style: { marginTop: "auto" } }, btn)));
  root.append(
    h("div.page-head", h("div.grow", h("h1", t("nav.profiles")), h("p", t("pf.desc"))), lockBanner("write")),
    h("div.prof-grid",
      card("pf-s", "save", t("pf.saveTitle"), t("pf.saveBody"), save, savePath),
      card("pf-l", "upload", t("pf.loadCardTitle"), t("pf.loadCard"), load, h("div.hint", icon("lock"), t("pf.loadHint"))),
      card("pf-d", "diff", t("pf.diffCard"), t("pf.diffBody"), diff, null)),
    diffBox);
  renderDiff();
  applyGating(root);
  offs = [store.on("status", () => applyGating(root))];
  return () => { offs.forEach((f) => f()); root = diffBox = null; };
}
