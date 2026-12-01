#!/usr/bin/env python3
"""F5288 on-chip ADC experiment, 2026-12-01 (controlled writes, TX never touched).

Run with:  /home/eray/Desktop/projeler/bitirme/eval_board/.venv/bin/python -B adc_test_2026-12-01.py

Question: why does the on-chip ADC return DONE=1, VALUE=0 for every channel?
Hypothesis: master-bias state (MBIAS_EN / VBG_SEL, datasheet 8.4) or the
oscillator setting (ADC_CTRL, 8.12) stops conversions.

Write allowlist (enforced in xfer() before any byte reaches the FTDI):
  0x05 MBIAS    {0x8090, 0x8091, 0x8093}
  0x0B ADC_SEL1 {0x0000, 0x0001, 0x0800, 0x1000, 0x4000}
  0x0D ADC_CTRL {0x0000, 0x0080, 0x0081, 0x0083, 0x0085, 0x0181, 0x0281}
  0x06 SENS_EN  {0x0000, 0x1100}
Only LCL_REG_RD and LCL_REG_WR (latch=1, chip 0) frames are ever sent.
No GBL/LUT/FBS frames, no STRB/RESETB/LNASW (those pins are not even mapped).
Uses eval_board/f5288 (protocol.py, transport.py) unmodified.
"""

from __future__ import annotations

import datetime as dt
import json
import os
import pathlib
import signal
import subprocess
import sys
import time

EVAL = pathlib.Path("/home/eray/Desktop/projeler/bitirme/eval_board")
sys.path.insert(0, str(EVAL))

from f5288 import protocol as P  # noqa: E402
from f5288 import safety  # noqa: E402
from f5288.transport import FtdiTransport, PinMap  # noqa: E402

HERE = pathlib.Path(__file__).resolve().parent
LOG_PATH = HERE / "adc_test_2026-12-01_log.txt"
CLI = pathlib.Path("/home/eray/Desktop/projeler/bitirme/f5288_modern_gui/build/bin/linux-amd64/f5288cli")

CHIP = 0
EXPECTED_CHIP_ID = 0x1421

ALLOW = {
    0x05: frozenset({0x8090, 0x8091, 0x8093}),
    0x0B: frozenset({0x0000, 0x0001, 0x0800, 0x1000, 0x4000}),
    0x0D: frozenset({0x0000, 0x0080, 0x0081, 0x0083, 0x0085, 0x0181, 0x0281}),
    0x06: frozenset({0x0000, 0x1100}),
}

SNAP_REGS = [0x00, 0x01, 0x02, 0x05, 0x06, 0x07, 0x0B, 0x0C, 0x0D, 0x0E, 0x0F,
             0x10, 0x20, 0x30] + list(range(0x60, 0x80))
RESULT_REGS = list(range(0x60, 0x80))

# sel -> (target result register, label)
TARGETS = {
    0x0800: (0x7B, "VDD/2 (EXT3)"),
    0x1000: (0x7C, "DVDD/2 (EXT4)"),
    0x4000: (0x7E, "Vbg_ptat (EXT6)"),
    0x0001: (0x70, "core temp"),
}
SEL_ORDER = [0x0800, 0x1000, 0x4000, 0x0001]

CASES = [
    # (name, MBIAS, ctrl, two_step_start)
    ("C2", 0x8090, 0x0081, False),
    ("C3", 0x8091, 0x0081, False),
    ("C1", 0x8093, 0x0081, False),
    ("C4a", 0x8093, 0x0181, False),
    ("C4b", 0x8093, 0x0281, False),
    ("C5", 0x8093, 0x0083, False),
    ("C6", 0x8093, 0x0085, False),
    ("C7", 0x8093, 0x0081, True),
]


class AllowlistError(PermissionError):
    pass


class Abort(RuntimeError):
    pass


# ------------------------------------------------------------------ logging
T0 = time.perf_counter()
_logf = None


def now() -> float:
    return time.perf_counter() - T0


def log(msg: str) -> None:
    line = f"{now():10.6f} {msg}"
    print(line, flush=True)
    if _logf:
        _logf.write(line + "\n")
        _logf.flush()


def hx(b: bytes) -> str:
    return " ".join(f"{x:02X}" for x in b)


# ------------------------------------------------------------- guarded SPI
_t: FtdiTransport | None = None


def guard_write(reg: int, val: int) -> None:
    """Raise unless (reg, val) is in the user-approved allowlist."""
    allowed = ALLOW.get(reg)
    if allowed is None or val not in allowed:
        raise AllowlistError(f"write 0x{reg:02X}<-0x{val:04X} is NOT in the allowlist")


def xfer(frame: bytes) -> bytes:
    """The only path to the transport. Re-checks every frame before sending."""
    frame = bytes(frame)
    d = P.decode(frame)
    f = d.fields
    if d.mode == P.Mode.LCL_REG_RD:
        if f["chip"] != CHIP:
            raise AllowlistError(f"read to chip {f['chip']} refused")
    elif d.mode == P.Mode.LCL_REG_WR:
        if f["chip"] != CHIP or not f["latch"]:
            raise AllowlistError(f"write frame {d} refused (chip/latch)")
        guard_write(f["reg"], f["data"])
        a = safety.assess(frame)
        if a.tx or a.forbidden:
            raise AllowlistError(f"safety.assess flags {a.tx + a.forbidden} for {d}")
    else:
        raise AllowlistError(f"SPI mode {d.mode.name} is forbidden in this experiment")
    if _logf:  # TX logged before sending, so a frame that goes out and then fails is recorded
        _logf.write(f"{now():10.6f} TX[{hx(frame)}]\n")
        _logf.flush()
    rx = _t.transfer(frame)
    if d.mode == P.Mode.LCL_REG_RD:
        desc = f"RD 0x{f['reg']:02X} -> 0x{P.parse_read_response(rx):04X}"
    else:
        desc = f"WR 0x{f['reg']:02X} <- 0x{f['data']:04X}"
    if _logf:
        _logf.write(f"{now():10.6f}   RX[{hx(rx)}] {desc}\n")
        _logf.flush()
    return rx


def rd(reg: int) -> int:
    return P.parse_read_response(xfer(P.lcl_reg_rd(CHIP, reg)))


def wr(reg: int, val: int) -> None:
    guard_write(reg, val)  # check before the frame is even built
    xfer(P.lcl_reg_wr(CHIP, reg, val, latch=True))


# --------------------------------------------------------------- snapshots
def snapshot(tag: str) -> dict[int, int]:
    s = {r: rd(r) for r in SNAP_REGS}
    log(f"SNAPSHOT {tag}: " + " ".join(f"{r:02X}={v:04X}" for r, v in s.items()))
    return s


def tx_off(s: dict[int, int]) -> tuple[bool, str]:
    problems = []
    if s[0x00] & 0x000C:
        problems.append(f"CTRL_CFG TRn bits 0x{s[0x00] & 0xC:X}")
    if s[0x01] & 0x4000:
        problems.append("VLUT.TRn=1")
    if s[0x02] & 0x4000:
        problems.append("HLUT.TRn=1")
    for r in (0x20, 0x30):
        if s[r] & 0x1F00:
            problems.append(f"0x{r:02X} TX enables 0x{s[r] & 0x1F00:04X}")
    detail = (f"CTRL_CFG=0x{s[0x00]:04X} VLUT=0x{s[0x01]:04X} HLUT=0x{s[0x02]:04X} "
              f"ENV=0x{s[0x20]:04X} ENH=0x{s[0x30]:04X}")
    return (not problems), (detail + ("" if not problems else "  PROBLEMS: " + "; ".join(problems)))


def check_tx(where: str) -> None:
    s = {r: rd(r) for r in (0x00, 0x01, 0x02, 0x20, 0x30)}
    ok, detail = tx_off(s)
    log(f"TX-off check ({where}): {'OK' if ok else 'FAIL'}  {detail}")
    if not ok:
        raise Abort(f"TX enable bits found set after {where}. Nothing on the write allowlist can "
                    "turn TX off; stopping immediately, human action required.")


# ------------------------------------------------------------- measurement
def dv(v: int) -> str:
    return f"0x{v:04X}(D{(v >> 10) & 1},{v & 0x3FF})"


def measure(case: str, mbias: int, sel: int, ctrl: int = 0x0081, two_step: bool = False) -> dict:
    target, label = TARGETS[sel]
    rec = {"case": case, "mbias": mbias, "ctrl": ctrl, "sel": sel, "target": target,
           "label": label, "two_step": two_step}
    log(f"--- measure {case} MBIAS=0x{mbias:04X} sel=0x{sel:04X} ({label}) -> 0x{target:02X} "
        f"ctrl=0x{ctrl:04X}{' two-step' if two_step else ''}")
    wr(0x0D, 0x0000)
    pre = {r: rd(r) for r in RESULT_REGS}
    rec["pre_target"] = pre[target]
    rec["pre_all_same"] = len(set(pre.values())) == 1
    rec["pre_common"] = pre[target] if rec["pre_all_same"] else None
    wr(0x0B, sel)
    if two_step:
        wr(0x0D, 0x0080)
        time.sleep(0.010)
    wr(0x0D, ctrl)
    t_start = now()
    poll = []
    for _ in range(20):
        v = rd(target)
        poll.append((now() - t_start, v))
    time.sleep(0.050)
    v50 = rd(target)
    t50 = now() - t_start
    time.sleep(0.500)
    v550 = rd(target)
    t550 = now() - t_start
    post = {r: rd(r) for r in RESULT_REGS}
    ctrl_rb = rd(0x0D)
    wr(0x0D, 0x0000)
    after_stop = rd(target)
    rec.update(poll=poll, v50=(t50, v50), v550=(t550, v550), post=post,
               ctrl_rb=ctrl_rb, after_stop=after_stop)
    allv = [v for _, v in poll] + [v50, v550]
    rec["done_dropped"] = any(not (v >> 10) & 1 for _, v in poll)
    # Verdict uses the settled value (+550 ms). While DONE=0 the register still shows the
    # PREVIOUS VALUE (observed on hardware), so poll samples must not be used for VALUE!=0.
    final = v550
    rec["nonzero"] = bool(final & 0x3FF) and bool((final >> 10) & 1)
    # fresh = a new conversion demonstrably completed (DONE dropped then returned, or value changed)
    rec["fresh"] = (rec["done_dropped"] and bool((final >> 10) & 1)) or final != pre[target]
    rec["verdict"] = ("yes" if rec["fresh"] else "possibly stale") if rec["nonzero"] else "no"
    changed = [r for r in RESULT_REGS if post[r] != pre[r]]
    rec["changed_regs"] = changed
    log("  pre target " + dv(pre[target]) + (f"  (all 32 = 0x{pre[target]:04X})" if rec["pre_all_same"] else ""))
    log("  poll: " + "  ".join(f"{t * 1e3:.2f}ms:{dv(v)}" for t, v in poll))
    log(f"  +{t50 * 1e3:.1f}ms {dv(v50)}   +{t550 * 1e3:.1f}ms {dv(v550)}")
    log(f"  0x0D readback 0x{ctrl_rb:04X}; target after stop {dv(after_stop)}; "
        f"result regs changed: {[f'0x{r:02X}' for r in changed]}")
    if changed:
        log("  post: " + " ".join(f"{r:02X}={post[r]:04X}" for r in changed))
    dts = [b[0] - a[0] for a, b in zip(poll, poll[1:])]
    rec["poll_dt_us"] = 1e6 * sum(dts) / len(dts)
    log(f"  => DONE dropped during poll: {rec['done_dropped']}; VALUE!=0: {rec['verdict']}; "
        f"poll interval {rec['poll_dt_us']:.0f} us")
    return rec


def run_case(name: str, mbias: int, ctrl: int, two_step: bool, results: list) -> None:
    log(f"===== CASE {name}: MBIAS=0x{mbias:04X} ctrl=0x{ctrl:04X} two_step={two_step}")
    wr(0x05, mbias)
    rb = rd(0x05)
    log(f"  MBIAS readback 0x{rb:04X}")
    time.sleep(0.010)
    for sel in SEL_ORDER:
        if sel == 0x0001:
            wr(0x06, 0x1100)
            time.sleep(0.010)
        try:
            results.append(measure(name, mbias, sel, ctrl, two_step))
        finally:
            if sel == 0x0001:
                wr(0x06, 0x0000)
    check_tx(f"case {name}")


# --------------------------------------------------------------------- main
def ttys_present() -> bool:
    return os.path.exists("/dev/ttyUSB0") and os.path.exists("/dev/ttyUSB1")


def summary(results: list) -> None:
    log("===== SUMMARY")
    log(f"{'case':5} {'MBIAS':6} {'ctrl':6} {'sel':6} {'reg':4} {'pre':>14} "
        f"{'poll first..last':>32} {'+50ms':>14} {'+550ms':>14} {'0x0D rb':7} {'DONE drop':9} VALUE!=0")
    for r in results:
        p0, pN = r["poll"][0][1], r["poll"][-1][1]
        log(f"{r['case']:5} {r['mbias']:04X}   {r['ctrl']:04X}   {r['sel']:04X}   {r['target']:02X}  "
            f"{dv(r['pre_target']):>14} {dv(p0):>15}..{dv(pN):<15} {dv(r['v50'][1]):>14} "
            f"{dv(r['v550'][1]):>14} {r['ctrl_rb']:04X}    {str(r['done_dropped']):9} {r['verdict']}")


def main() -> int:
    global _t, _logf
    _logf = LOG_PATH.open("a")
    _logf.write("\n" + "#" * 78 + "\n")
    log(f"# RUN START (append mode) F5288 ADC experiment {dt.datetime.now().isoformat()}  script {pathlib.Path(__file__).name}")
    log("# allowlist: " + "; ".join(f"0x{r:02X}:{{{', '.join(f'0x{v:04X}' for v in sorted(s))}}}"
                                  for r, s in ALLOW.items()))
    pm = json.loads((EVAL / "pinmap.json").read_text())
    assert pm["serial"] == "FT9EXKR7" and "FT9EXKR7" in pm["url"]
    # Only channel/cs are passed: STRB/RESETB/LNASW stay unmapped and can never be driven.
    try:
        _t = FtdiTransport(pm["url"], PinMap(channel=pm["channel"], cs=pm["cs"]),
                           frequency=pm.get("spi_hz", 1e6), allow_writes=True)
    except Exception as e:  # noqa: BLE001
        log(f"OPEN FAILED: {e!r} -- stopping, nothing was sent")
        _logf.close()
        return 2
    log(f"opened {pm['url']} SPI {_t.frequency:.0f} Hz, writes armed (allowlist-guarded)")

    def _sigterm(signum, frame):
        raise KeyboardInterrupt(f"signal {signum}")
    signal.signal(signal.SIGTERM, _sigterm)
    signal.signal(signal.SIGHUP, _sigterm)

    results: list = []
    touched = False
    start = None
    start_mbias = None
    rc = 0
    try:
        cid = rd(0x08)
        log(f"CHIP_ID 0x{cid:04X}")
        if cid != EXPECTED_CHIP_ID:
            raise Abort(f"CHIP_ID 0x{cid:04X} != 0x{EXPECTED_CHIP_ID:04X}")
        start = snapshot("START")
        ok, detail = tx_off(start)
        log(f"TX-off check (before): {'OK' if ok else 'FAIL'}  {detail}")
        if not ok:
            raise Abort("TX enables not off at start")
        start_mbias = start[0x05]
        log(f"starting MBIAS 0x{start_mbias:04X}, ADC_CLK 0x{start[0x0E]:04X}")
        if start_mbias not in ALLOW[0x05]:
            start_mbias = None
            raise Abort("starting MBIAS not in allowlist; cannot restore it, not touching anything")
        touched = True
        wr(0x0D, 0x0000)  # first write (latch=1 also latches every buffered register)
        check_tx("first write")
        for name, mbias, ctrl, two in CASES:
            run_case(name, mbias, ctrl, two, results)
    except Abort as e:
        log(f"ABORT: {e}")
        rc = 1
    except BaseException as e:  # noqa: BLE001  (incl. KeyboardInterrupt / SIGTERM)
        log(f"ERROR: {e!r}")
        rc = 1
    finally:
        log("===== RESTORE")
        restore = [(0x0D, 0x0000), (0x0B, 0x0000), (0x06, 0x0000)]
        if start_mbias is not None:
            restore.append((0x05, start_mbias))
        if touched:  # only restore if the experiment actually wrote something
            for reg, val in restore:
                try:
                    wr(reg, val)
                except Exception as e:  # noqa: BLE001
                    log(f"RESTORE WRITE 0x{reg:02X} FAILED: {e!r}")
                    rc = 1
        try:
            if start is not None:
                end = snapshot("END")
                ok, detail = tx_off(end)
                log(f"TX-off check (after): {'OK' if ok else 'FAIL'}  {detail}")
                for reg, val in (restore if touched else []):
                    log(f"  restored 0x{reg:02X}: want 0x{val:04X} got 0x{end[reg]:04X} "
                        f"{'OK' if end[reg] == val else 'MISMATCH'}")
                diffs = [r for r in SNAP_REGS if r not in ALLOW and r not in RESULT_REGS
                         and end[r] != start[r]]
                log("non-allowlist registers vs START: "
                    + ("all match" if not diffs else "DIFF " + ", ".join(
                        f"0x{r:02X} 0x{start[r]:04X}->0x{end[r]:04X}" for r in diffs)))
                rdiff = [r for r in RESULT_REGS if end[r] != start[r]]
                log("result regs 0x60-0x7F (RO) vs START: "
                    + ("all match" if not rdiff else ", ".join(
                        f"0x{r:02X} 0x{start[r]:04X}->0x{end[r]:04X}" for r in rdiff)))
                for reg in ALLOW:
                    if end[reg] != start[reg]:
                        log(f"  note: allowlist reg 0x{reg:02X} start 0x{start[reg]:04X} end 0x{end[reg]:04X}")
        except Exception as e:  # noqa: BLE001
            log(f"END SNAPSHOT FAILED: {e!r}")
            rc = 1
        _t.close()
        log("transport closed")
        if results:
            summary(results)
        time.sleep(1.0)
        if ttys_present():
            log("ftdi_sio: /dev/ttyUSB0 and /dev/ttyUSB1 present")
        else:
            log("ftdi_sio: tty nodes missing -> running f5288cli reattach")
            p = subprocess.run([str(CLI), "reattach"], capture_output=True, text=True)
            log(f"  reattach rc={p.returncode} out={p.stdout.strip()!r} err={p.stderr.strip()!r}")
            time.sleep(1.0)
            log(f"ftdi_sio: tty nodes present now: {ttys_present()}")
        _logf.close()
    return rc


if __name__ == "__main__":
    sys.exit(main())
