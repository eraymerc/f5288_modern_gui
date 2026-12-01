#!/usr/bin/env python3
"""Generate f5288_regs_table.c from the hardware-verified Python reference.

Usage (run with -B so nothing is written into eval_board/):
    python3 -B tools/gen_regs.py <path/to/eval_board> <out.c>

The register map itself comes from F5288 Datasheet Rev 2.00 section 8
(transcribed in eval_board/f5288/registers.py).  This script only converts
it to const C tables so the C library and the Python reference cannot drift
(`make regen-check` regenerates and diffs).
"""

from __future__ import annotations

import hashlib
import pathlib
import sys

sys.dont_write_bytecode = True


def cstr(s: str) -> str:
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"') + '"'


ACC = {"RW": "F5288_ACC_RW", "RO": "F5288_ACC_RO", "WO": "F5288_ACC_WO"}


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__)
        return 2
    ref = pathlib.Path(sys.argv[1]).resolve()
    out = pathlib.Path(sys.argv[2])
    sys.path.insert(0, str(ref))
    from f5288 import registers as R  # noqa: E402

    src = (ref / "f5288" / "registers.py").read_bytes()
    digest = hashlib.sha256(src).hexdigest()[:16]

    lines = [
        "/* GENERATED FILE - do not edit.",
        " * Source : eval_board/f5288/registers.py (sha256 prefix %s)" % digest,
        " * Tool   : f5288_lib/tools/gen_regs.py",
        " * Content: F5288 Datasheet Rev 2.00 section 8 register map (8.1-8.59).",
        " */",
        '#include "f5288_regs.h"',
        "",
    ]
    for r in R.REGISTERS:
        lines.append("static const f5288_field_t F_%s[] = {" % r.name)
        for f in r.fields:
            lines.append("    {%s, %d, %d, %s, F5288_D(%s)}," % (
                cstr(f.name), f.msb, f.lsb, ACC[f.access], cstr(f.desc)))
        lines.append("};")
    lines.append("")
    lines.append("const f5288_reg_t f5288_regs[F5288_REG_COUNT] = {")
    for r in R.REGISTERS:
        lines.append("    {%s, 0x%02X, 0x%04X, %s, F5288_D(%s), F5288_D(%s), F_%s, %d}," % (
            cstr(r.name), r.offset, r.default, cstr(r.section), cstr(r.title), cstr(r.note),
            r.name, len(r.fields)))
    lines.append("};")
    lines.append("")
    idx = [-1] * 128
    for i, r in enumerate(R.REGISTERS):
        idx[r.offset] = i
    lines.append("/* offset -> index into f5288_regs, -1 = undefined offset */")
    lines.append("const int8_t f5288_reg_index[128] = {")
    for k in range(0, 128, 16):
        lines.append("    " + ", ".join("%d" % v for v in idx[k:k + 16]) + ",")
    lines.append("};")
    lines.append("")
    text = "\n".join(lines)
    count = len(R.REGISTERS)
    hdr_check = "#if F5288_REG_COUNT != %d\n#error register count mismatch with generator\n#endif\n" % count
    text = text.replace('#include "f5288_regs.h"\n', '#include "f5288_regs.h"\n' + hdr_check, 1)
    out.write_text(text)
    print(f"wrote {out} ({count} registers)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
