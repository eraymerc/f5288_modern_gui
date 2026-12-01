#!/usr/bin/env python3
"""Export golden test vectors from the hardware-verified Python reference.

    eval_board/.venv/bin/python -B tools/export_vectors.py ../eval_board

Writes
    testdata/test_vectors.json          (Go tests)
    f5288_lib/tests/test_vectors.h      (C tests)

Only imports eval_board/f5288 (read-only; -B keeps __pycache__ out of it).
pyftdi is needed only for the MPSSE stream vectors (FakeFtdi below replaces
the real USB device - no hardware is touched).
"""

from __future__ import annotations

import json
import pathlib
import random
import sys

sys.dont_write_bytecode = True

HERE = pathlib.Path(__file__).resolve().parent.parent


def main() -> int:
    ref = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else HERE.parent / "eval_board").resolve()
    sys.path.insert(0, str(ref))
    from f5288 import protocol as P
    from f5288 import registers as R
    from f5288 import safety as S
    from f5288 import transport as T

    rnd = random.Random(5288)
    out: dict = {"source": "eval_board/f5288 (Python reference)"}

    # ------------------------------------------------------------ frames
    frames = []

    def add(fn, *args, **kw):
        try:
            b = getattr(P, fn)(*args, **kw)
            frames.append({"fn": fn, "args": list(args), "kw": kw, "hex": b.hex()})
        except ValueError:
            frames.append({"fn": fn, "args": list(args), "kw": kw, "error": True})

    pols = ["V", "H"]
    for _ in range(40):
        add("lcl_reg_rd", rnd.randrange(128), rnd.randrange(128))
        add("lcl_reg_wr", rnd.randrange(128), rnd.randrange(128), rnd.randrange(65536),
            latch=rnd.random() < 0.5)
        add("gbl_reg_wr", rnd.randrange(128), rnd.randrange(65536), latch=rnd.random() < 0.5,
            subarray_en=rnd.random() < 0.5, subarray=rnd.randrange(8))
        add("lcl_lut_rd", rnd.randrange(128), rnd.randrange(1, 5), rnd.choice(pols),
            rnd.randrange(1024))
        add("lcl_lut_wr", rnd.randrange(128), rnd.randrange(1, 5), rnd.choice(pols),
            rnd.randrange(1024), rnd.randrange(65536))
        add("gbl_lut_wr", rnd.randrange(1, 5), rnd.choice(pols), rnd.randrange(1024),
            rnd.randrange(65536))
        add("lcl_fst_bm_str", rnd.randrange(128), rnd.choice(pols), rnd.randrange(1024),
            rnd.random() < 0.5, latch=rnd.random() < 0.5)
        add("gbl_fst_bm_str", rnd.choice(pols), rnd.randrange(1024), rnd.random() < 0.5,
            latch=rnd.random() < 0.5, toggle_en=rnd.random() < 0.5,
            subarray_en=rnd.random() < 0.5, subarray=rnd.randrange(8))
    # datasheet / pytest examples + range errors
    add("lcl_reg_rd", 0, 8)
    add("lcl_reg_wr", 5, 0x21, 0xABCD, latch=True)
    add("gbl_reg_wr", 0x40, 0x1234, latch=True, subarray_en=True, subarray=5)
    add("lcl_lut_rd", 3, 4, "H", 0x2A5)
    add("gbl_fst_bm_str", "H", 0x155, False, latch=True, toggle_en=True, subarray_en=True,
        subarray=2)
    add("lcl_reg_rd", 0x80, 0)
    add("lcl_reg_rd", 0, 0x80)
    add("lcl_lut_rd", 0, 0, "V", 0)
    add("lcl_lut_rd", 0, 5, "V", 0)
    add("gbl_lut_wr", 1, "V", 0x400, 0)
    add("gbl_reg_wr", 0, 0, subarray=8)
    add("lcl_fst_bm_str", 0, "V", 0x400, False)
    out["frames"] = frames

    # ------------------------------------------------------------ decode + safety
    dec, ass = [], []
    seen = set()
    extra = [P.lcl_reg_wr(0, 0, v) for v in (0x8000, 0x2000, 0x0400, 0x1000, 0x000C, 0x0004,
                                             0x0003, 0x0070, 0xA404)]
    extra += [P.gbl_reg_wr(0, 0x8000), P.gbl_reg_wr(0x0F, 0x0020), P.lcl_reg_wr(0, 0x0F, 0x0020),
              P.lcl_reg_wr(0, 0x0F, 0x001F), P.lcl_reg_wr(0, 0x20, 0x1F0F),
              P.lcl_reg_wr(0, 0x20, 0x000F), P.lcl_reg_wr(0, 0x30, 0x0100),
              P.lcl_reg_wr(0, 0x01, 0x400F), P.lcl_reg_wr(0, 0x02, 0x000F),
              P.gbl_reg_wr(0x02, 0x4000, subarray_en=True, subarray=1),
              P.lcl_fst_bm_str(0, "V", 3, True), P.lcl_fst_bm_str(0, "V", 3, False),
              P.gbl_fst_bm_str("H", 3, True), P.lcl_reg_wr(0, 0x06, 0x1100)]
    allf = [bytes.fromhex(f["hex"]) for f in frames if "hex" in f] + extra
    for b in allf:
        if b in seen:
            continue
        seen.add(b)
        d = P.decode(b)
        f = {k: (v if not isinstance(v, bool) else int(v)) for k, v in d.fields.items()}
        if "pol" in f:
            f["pol"] = 0 if f["pol"] == "V" else 1
        dec.append({"hex": b.hex(), "mode": int(d.mode), "fields": f, "str": str(d)})
        a = S.assess(b)
        forb = sorted({x.split()[-1] for x in a.forbidden})
        notes = []
        if any("RESET" in n for n in a.notes):
            notes.append("RESET")
        if any("broadcast" in n for n in a.notes):
            notes.append("BROADCAST")
        cls = ("forbidden" if a.forbidden else "tx" if a.tx else
               "read" if P.is_read_frame(b) else "write")
        ass.append({"hex": b.hex(), "tx": len(a.tx), "forbidden": forb, "notes": notes,
                    "cls": cls})
    out["decode"] = dec
    out["assess"] = ass
    out["strobe"] = [{"prog": p, "tx": len(S.assess_strobe(p).tx)}
                     for p in (None, 0, 1, 2, 3, 4, 5, 6, 7)]

    # ------------------------------------------------------------ phase helpers
    degs = [0, 2.8125, 8.4375, 14.0625, 5.625, 90, 180, 354.375, 357.1875, 359.9, 360, 361,
            -5.625, -2.8125, -90, 720.5, 45, 22.5, 11.25, 1e-9, 17.0, 123.456]
    degs += [round(rnd.uniform(-720, 720), 4) for _ in range(40)]
    out["phase"] = [{"deg": d, "code": R.phase_code(d), "tx_byte": R.tx_phase_byte(d),
                     "rx_byte": R.rx_phase_byte(d), "tx_byte_c3": R.tx_phase_byte(d, 3),
                     "rx_byte_c2": R.rx_phase_byte(d, 2)} for d in degs]

    # ------------------------------------------------------------ registers
    regs = []
    for r in R.REGISTERS:
        regs.append({
            "offset": r.offset, "name": r.name, "default": r.default, "section": r.section,
            "readable": int(r.readable),
            "writable_mask": sum(f.mask for f in r.fields if f.access in ("RW", "WO")),
            "fields": [{"name": f.name, "msb": f.msb, "lsb": f.lsb, "access": f.access}
                       for f in r.fields],
        })
    out["registers"] = regs

    # ------------------------------------------------------------ MPSSE stream
    out["mpsse"] = mpsse_vectors(T, P)

    # ------------------------------------------------------------ mock chip
    out["mock"] = mock_vectors(T, P, R)

    tv = HERE / "testdata" / "test_vectors.json"
    tv.write_text(json.dumps(out, indent=1))
    write_c_header(out, HERE / "f5288_lib" / "tests" / "test_vectors.h")
    print(f"wrote {tv} ({len(frames)} frames, {len(dec)} decodes, {len(out['phase'])} phases, "
          f"{len(regs)} registers, {len(out['mpsse'])} mpsse, {len(out['mock'])} mock steps)")
    return 0


# ---------------------------------------------------------------------- MPSSE
class FakeFtdi:
    """Same as eval_board/tests/test_transport.py: records every MPSSE byte."""
    instances: list = []

    def __init__(self):
        self.stream = bytearray()
        self.connected = False
        self.sdo = bytes((0, 0, 0, 0x14, 0x21))
        self._pending = bytearray()
        FakeFtdi.instances.append(self)

    @property
    def is_connected(self):
        return self.connected

    def open_mpsse_from_url(self, url, direction, initial, frequency):
        self.open_args = (direction, initial, frequency)
        self.connected = True
        return frequency

    def write_data(self, data):
        data = bytes(data)
        self.stream += data
        i = 0
        while i < len(data):
            op = data[i]
            if op in (0x80, 0x82):
                i += 3
            elif op in (0x81, 0x83):
                self._pending += b"\xA5"
                i += 1
            elif op == 0x87:
                i += 1
            elif op == 0x31:
                n = data[i + 1] + (data[i + 2] << 8) + 1
                self._pending += self.sdo[:n].ljust(n, b"\0")
                i += 3 + n
            else:
                raise AssertionError(hex(op))
        return len(data)

    def read_data_bytes(self, n, attempt=1):
        out, self._pending = bytes(self._pending[:n]), self._pending[n:]
        return out

    def close(self, freeze=False):
        self.freeze = freeze
        self.connected = False


def mpsse_vectors(T, P):
    import pyftdi.ftdi
    orig = pyftdi.ftdi.Ftdi
    pyftdi.ftdi.Ftdi = FakeFtdi
    vec = []
    try:
        for cs, ops in (("D3", [("reg", 0, 0x08), ("reg", 3, 0x05), ("lut", 0, 2, "H", 0x123)]),
                        ("ACBUS5", [("reg", 0, 0x08)])):
            FakeFtdi.instances.clear()
            t = T.FtdiTransport("ftdi://x/1", T.PinMap(cs=cs))
            values = []
            for op in ops:
                if op[0] == "reg":
                    fr = P.lcl_reg_rd(op[1], op[2])
                else:
                    fr = P.lcl_lut_rd(op[1], op[2], op[3], op[4])
                values.append(P.parse_read_response(t.transfer(fr)))
            t.close()
            f = FakeFtdi.instances[0]
            vec.append({"cs": cs, "ops": [list(o) for o in ops], "sdo": f.sdo.hex(),
                        "values": values, "stream": bytes(f.stream).hex(),
                        "freeze": f.freeze, "open_dir": f.open_args[0]})
    finally:
        pyftdi.ftdi.Ftdi = orig
    return vec


# ---------------------------------------------------------------------- mock
def mock_vectors(T, P, R):
    """Script of frames (and strobes) applied to MockTransport(chips=(0,1))
    with the rx bytes after each step - the Go mock must reproduce them."""
    m = T.MockTransport(chips=(0, 1))
    steps = []

    def fr(b):
        rx = m.transfer(b)
        steps.append({"op": "xfer", "tx": b.hex(), "rx": rx.hex()})

    def rd(chip, reg):
        fr(P.lcl_reg_rd(chip, reg))

    rd(0, 0x08)
    fr(P.lcl_reg_wr(0, 0x06, 0x1100, latch=False))
    rd(0, 0x06)
    fr(P.lcl_reg_wr(0, 0x07, 0x0632, latch=True))
    rd(0, 0x06)
    rd(0, 0x07)
    fr(P.lcl_reg_wr(0, 0x08, 0xFFFF))
    rd(0, 0x08)
    rd(5, 0x08)
    fr(P.lcl_reg_wr(0, 0x00, 2 << 7))
    fr(P.gbl_reg_wr(0x05, 0x1234, subarray_en=True, subarray=2))
    rd(0, 0x05)
    rd(1, 0x05)
    fr(P.gbl_reg_wr(0x05, 0x4321))
    rd(0, 0x05)
    rd(1, 0x05)
    for ch in range(1, 5):
        fr(P.lcl_lut_wr(0, ch, "H", 0x123, 0x4000 | ch))
    fr(P.lcl_lut_rd(0, 3, "H", 0x123))
    fr(P.lcl_fst_bm_str(0, "H", 0x123, False))
    for i in range(4):
        rd(0, 0x50 + 4 * i)
    rd(0, 0x02)
    fr(P.gbl_lut_wr(2, "V", 7, 0xBEEF))
    fr(P.lcl_lut_rd(1, 2, "V", 7))
    fr(P.gbl_fst_bm_str("V", 7, True))
    rd(0, 0x00)
    rd(0, 0x01)
    rd(1, 0x41 + 4)
    fr(P.lcl_reg_wr(0, 0x01, 0x000F))     # TRn mirror clears CTRL_CFG[2]
    rd(0, 0x00)
    fr(P.lcl_reg_wr(0, 0x00, 0x0010 | (2 << 7)))  # STROBE_PROG = V TRX toggle
    m.strobe_pulse()
    steps.append({"op": "strobe"})
    rd(0, 0x00)
    rd(0, 0x01)
    m.strobe_pulse()
    steps.append({"op": "strobe"})
    rd(0, 0x00)
    fr(P.lcl_reg_wr(0, 0x00, 0x1000))     # RESET bit self-clears
    rd(0, 0x00)
    fr(P.lcl_reg_wr(1, 0x20, 0x1234, latch=False))
    m.strobe_pulse()                       # chip 1 buffer != reg -> latch
    steps.append({"op": "strobe"})
    rd(1, 0x20)
    return steps


# ---------------------------------------------------------------------- C header
def write_c_header(v, path):
    L = ["/* GENERATED by tools/export_vectors.py from eval_board/f5288 - do not edit. */",
         "#ifndef TEST_VECTORS_H", "#define TEST_VECTORS_H", "#include <stdint.h>", ""]

    def cbytes(h):
        b = bytes.fromhex(h)
        return "{" + ", ".join(f"0x{x:02X}" for x in b) + "}", len(b)

    # frames: fn id, args (up to 8 ints), expected bytes, len (0 = error)
    fns = ["lcl_reg_rd", "lcl_reg_wr", "gbl_reg_wr", "lcl_lut_rd", "lcl_lut_wr", "gbl_lut_wr",
           "lcl_fst_bm_str", "gbl_fst_bm_str"]
    order = {
        "lcl_reg_rd": ["chip", "reg"],
        "lcl_reg_wr": ["chip", "reg", "data", "latch"],
        "gbl_reg_wr": ["reg", "data", "latch", "subarray_en", "subarray"],
        "lcl_lut_rd": ["chip", "channel", "pol", "lut_addr"],
        "lcl_lut_wr": ["chip", "channel", "pol", "lut_addr", "data"],
        "gbl_lut_wr": ["channel", "pol", "lut_addr", "data"],
        "lcl_fst_bm_str": ["chip", "pol", "lut_addr", "tx", "latch"],
        "gbl_fst_bm_str": ["pol", "lut_addr", "tx", "latch", "toggle_en", "subarray_en",
                           "subarray"],
    }
    defaults = {"latch": True, "subarray_en": False, "subarray": 0, "toggle_en": False}
    L.append("typedef struct { int fn; int32_t a[7]; uint8_t exp[5]; int len; } tv_frame_t;")
    L.append("static const tv_frame_t TV_FRAMES[] = {")
    for f in v["frames"]:
        names = order[f["fn"]]
        vals = list(f["args"])
        for n in names[len(vals):]:
            vals.append(f["kw"].get(n, defaults.get(n, 0)))
        vals = [(0 if x == "V" else 1) if isinstance(x, str) else int(x) for x in vals]
        vals += [0] * (7 - len(vals))
        if f.get("error"):
            eb, n = "{0}", 0
        else:
            eb, n = cbytes(f["hex"])
        L.append(f"  {{{fns.index(f['fn'])}, {{{', '.join(map(str, vals))}}}, {eb}, {n}}},")
    L.append("};")
    L.append("")
    # decode
    keys = ["chip", "reg", "channel", "pol", "lut_addr", "data", "latch", "tx", "toggle_en",
            "subarray_en", "subarray"]
    L.append("typedef struct { uint8_t b[5]; int len; int mode; int32_t f[11]; } tv_decode_t;")
    L.append("static const tv_decode_t TV_DECODE[] = {")
    for d in v["decode"]:
        eb, n = cbytes(d["hex"])
        fv = [d["fields"].get(k, -1) for k in keys]
        L.append(f"  {{{eb}, {n}, {d['mode']}, {{{', '.join(map(str, fv))}}}}},")
    L.append("};")
    L.append("")
    # assess
    fl = {"IO_TEST": 1, "SCAN_MODE": 2, "SHIFTREG_ADDR_PROG": 4, "OTP_PROG": 8}
    nl = {"RESET": 1, "BROADCAST": 2}
    cl = {"read": 0, "write": 1, "tx": 2, "forbidden": 3}
    L.append("typedef struct { uint8_t b[5]; int len; int cls; int tx; int forb; int notes; } tv_assess_t;")
    L.append("static const tv_assess_t TV_ASSESS[] = {")
    for a in v["assess"]:
        eb, n = cbytes(a["hex"])
        L.append(f"  {{{eb}, {n}, {cl[a['cls']]}, {a['tx']}, "
                 f"{sum(fl[x] for x in a['forbidden'])}, {sum(nl[x] for x in a['notes'])}}},")
    L.append("};")
    L.append("typedef struct { int prog; int tx; } tv_strobe_t;")
    L.append("static const tv_strobe_t TV_STROBE[] = {")
    for s in v["strobe"]:
        L.append(f"  {{{-1 if s['prog'] is None else s['prog']}, {s['tx']}}},")
    L.append("};")
    L.append("")
    L.append("typedef struct { double deg; int code; int tx_byte; int rx_byte; int tx_byte_c3; int rx_byte_c2; } tv_phase_t;")
    L.append("static const tv_phase_t TV_PHASE[] = {")
    for p in v["phase"]:
        L.append(f"  {{{p['deg']!r}, {p['code']}, {p['tx_byte']}, {p['rx_byte']}, "
                 f"{p['tx_byte_c3']}, {p['rx_byte_c2']}}},")
    L.append("};")
    L.append("")
    L.append("typedef struct { int offset; const char *name; int def; int readable; int wmask; int nfields; } tv_reg_t;")
    L.append("static const tv_reg_t TV_REGS[] = {")
    for r in v["registers"]:
        L.append(f"  {{0x{r['offset']:02X}, \"{r['name']}\", 0x{r['default']:04X}, {r['readable']}, "
                 f"0x{r['writable_mask']:04X}, {len(r['fields'])}}},")
    L.append("};")
    L.append("#define TV_N(a) (sizeof(a) / sizeof((a)[0]))")
    L.append("#endif")
    path.write_text("\n".join(L) + "\n")


if __name__ == "__main__":
    sys.exit(main())
