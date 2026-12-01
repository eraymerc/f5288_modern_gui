#!/usr/bin/env python3
"""Generate docs/architecture-light.svg and docs/architecture-dark.svg.

    python3 tools/gen_arch_svg.py

Static SVG only (no scripts, fonts, images or foreignObject) so GitHub
renders it inside <picture>.  Edit the layout here, not the SVG files.
"""

import pathlib

ROOT = pathlib.Path(__file__).resolve().parent.parent
W, H = 900, 1290
SANS = "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif"
MONO = "ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace"

THEMES = {
    "light": dict(bg="#ffffff", box="#f6f8fa", stroke="#d0d7de", text="#1f2328", muted="#59636e",
                  acc_fill="#ddf4ff", acc_stroke="#0969da", acc_text="#0a3069", sub_fill="#ffffff",
                  sub_stroke="#54aeff", amb_fill="#fff8c5", amb_stroke="#bf8700", amb_text="#6b4a00",
                  arrow="#6e7781", port_fill="#b6e3ff",
                  ai="#8250df", ai_fill="#fbefff", proc="#8c959f"),
    "dark": dict(bg="#0d1117", box="#161b22", stroke="#3d444d", text="#e6edf3", muted="#9198a1",
                 acc_fill="#0c2d6b", acc_stroke="#4493f8", acc_text="#cae8ff", sub_fill="#0d1117",
                 sub_stroke="#1f6feb", amb_fill="#3d2e00", amb_stroke="#d29922", amb_text="#f2cc60",
                 arrow="#8b949e", port_fill="#12396f",
                 ai="#a371f7", ai_fill="#24153d", proc="#6e7681"),
}

LX, LW = 40, 440          # PC column
UX, UW = 40, 210          # UI path (inside the PC column)
MX, MW = 270, 210         # MCP path (inside the PC column)
RX, RW = 600, 260         # STM32 column
LC, RC = LX + LW // 2, RX + RW // 2
UC, MC = UX + UW // 2, MX + MW // 2

# vertical layout
CLIENT_Y, BRIDGE_Y = 64, 140
PROC_Y = 226               # GUI process boundary (top)
FRONT_Y, WAILS_Y = 270, 344
OPS_Y, CGO_Y = 432, 510
LIB_Y, LIB_H = 584, 172
FTDI_Y, FTDI_H = 794, 128
PROC_B = FTDI_Y + FTDI_H + 16   # GUI process boundary (bottom)
USB_Y = PROC_B + 28


def esc(s):
    return s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


class SVG:
    def __init__(self, t):
        self.t = t
        self.out = []

    def add(self, s):
        self.out.append(s)

    def rect(self, x, y, w, h, fill, stroke, r=8, sw=1.2, dash=None):
        d = f' stroke-dasharray="{dash}"' if dash else ""
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="{fill}" '
                 f'stroke="{stroke}" stroke-width="{sw}"{d}/>')

    def text(self, x, y, s, size=13, color=None, weight="normal", mono=False, anchor="middle"):
        fam = MONO if mono else SANS
        self.add(f'<text x="{x}" y="{y}" font-family="{fam}" font-size="{size}" '
                 f'font-weight="{weight}" fill="{color or self.t["text"]}" '
                 f'text-anchor="{anchor}">{esc(s)}</text>')

    def box(self, x, y, w, h, title, sub=None, mono_title=False, stroke=None, fill=None, sub2=None,
            tsize=14):
        t = self.t
        self.rect(x, y, w, h, fill or t["box"], stroke or t["stroke"])
        if sub2:
            self.text(x + w / 2, y + h / 2 - 10, title, tsize, weight="600", mono=mono_title)
            self.text(x + w / 2, y + h / 2 + 7, sub, 11, t["muted"], mono=True)
            self.text(x + w / 2, y + h / 2 + 22, sub2, 11, t["muted"], mono=True)
        elif sub:
            self.text(x + w / 2, y + h / 2 - 4, title, tsize, weight="600", mono=mono_title)
            self.text(x + w / 2, y + h / 2 + 14, sub, 11.5, t["muted"], mono=True)
        else:
            self.text(x + w / 2, y + h / 2 + 5, title, tsize, weight="600", mono=mono_title)

    def line(self, x1, y1, x2, y2, color=None, marker="ah", dash=None, sw=1.6):
        d = f' stroke-dasharray="{dash}"' if dash else ""
        m = f' marker-end="url(#{marker})"' if marker else ""
        self.add(f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{color or self.t["arrow"]}" '
                 f'stroke-width="{sw}"{d}{m}/>')

    def arrow(self, x1, y1, x2, y2):
        self.line(x1, y1, x2, y2)

    def ai_arrow(self, x1, y1, x2, y2):
        self.line(x1, y1, x2, y2, color=self.t["ai"], marker="ahai", sw=1.8)

    def shield(self, x, y, s=1.0):
        t = self.t
        self.add(f'<path transform="translate({x},{y}) scale({s})" d="M8 0 L16 3 V8 C16 13 12.5 16.5 8 18 '
                 f'C3.5 16.5 0 13 0 8 V3 Z" fill="{t["amb_stroke"]}"/>')
        self.add(f'<path transform="translate({x},{y}) scale({s})" d="M4.5 8.8 L7.2 11.5 L11.8 6.2" '
                 f'fill="none" stroke="{t["bg"]}" stroke-width="1.8" stroke-linecap="round" '
                 f'stroke-linejoin="round"/>')


def build(name):
    t = THEMES[name]
    g = SVG(t)
    g.add(f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" '
          f'role="img" aria-labelledby="ttl">')
    g.add('<title id="ttl">f5288_modern_gui architecture: GUI and MCP paths, PC app and STM32 firmware '
          'share f5288_lib</title>')
    g.add('<defs>'
          f'<marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
          f'orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="{t["arrow"]}"/></marker>'
          f'<marker id="ahai" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
          f'orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="{t["ai"]}"/></marker>'
          '</defs>')
    g.rect(0, 0, W, H, t["bg"], t["bg"], r=0, sw=0)

    # column headers
    g.text(LC, 40, "PC app  (Go + Wails)", 15, weight="700")
    g.text(RC, 40, "MCU  (final board)", 15, weight="700")

    # ---- GUI process boundary (dashed); right edge interrupted where the
    # shared f5288_lib box leaves the process towards the MCU column
    px0, px1 = 24, 496
    pr = 14
    d = (f"M {px1} {LIB_Y - 8} V {PROC_Y + pr} Q {px1} {PROC_Y} {px1 - pr} {PROC_Y} "
         f"H {px0 + pr} Q {px0} {PROC_Y} {px0} {PROC_Y + pr} V {PROC_B - pr} "
         f"Q {px0} {PROC_B} {px0 + pr} {PROC_B} H {px1 - pr} Q {px1} {PROC_B} {px1} {PROC_B - pr} "
         f"V {LIB_Y + LIB_H + 8}")
    g.add(f'<path d="{d}" fill="none" stroke="{t["proc"]}" stroke-width="1.4" stroke-dasharray="6 5"/>')
    g.text(px0 + 14, PROC_Y + 18, "f5288-control  —  GUI process, sole USB owner", 12, t["muted"],
           weight="600", anchor="start")

    # ---- AI / MCP path, outside the process
    g.box(MX, CLIENT_Y, MW, 48, "Claude Code / Claude Desktop", "MCP client", stroke=t["ai"],
          fill=t["ai_fill"], tsize=12.5)
    g.ai_arrow(MC, CLIENT_Y + 48, MC, BRIDGE_Y - 2)
    g.text(MC + 8, CLIENT_Y + 66, "stdio", 11.5, t["ai"], weight="600", anchor="start")
    g.box(MX, BRIDGE_Y, MW, 50, "f5288-control mcp-bridge", "no USB · relay only", mono_title=True,
          stroke=t["ai"], fill=t["ai_fill"], tsize=12)
    g.ai_arrow(MC, BRIDGE_Y + 50, MC, FRONT_Y - 2)
    g.text(MC - 8, BRIDGE_Y + 66, "local socket 0600 /", 11.5, t["ai"], anchor="end")
    g.text(MC - 8, BRIDGE_Y + 80, "named pipe (no TCP)", 11.5, t["ai"], anchor="end")

    # ---- inside the process: UI path and MCP path
    g.box(UX, FRONT_Y, UW, 48, "Frontend", "HTML/CSS/JS · frontend/dist")
    g.box(UX, WAILS_Y, UW, 60, "Wails bindings", "window.go.app.App", sub2="events spi:frame, status")
    g.arrow(UC, FRONT_Y + 48, UC, WAILS_Y - 2)
    g.box(MX, FRONT_Y, MW, 48, "MCP server", "internal/app/mcp.go", stroke=t["ai"], fill=t["ai_fill"])
    # permission gate (amber, same language as the safety gate)
    g.rect(MX, WAILS_Y, MW, 60, t["amb_fill"], t["amb_stroke"], r=6, sw=1.4)
    g.shield(MX + 12, WAILS_Y + 9)
    g.text(MX + 36, WAILS_Y + 22, "Permission gate", 12.5, t["amb_text"], weight="700", anchor="start")
    g.text(MX + 12, WAILS_Y + 40, "level: read → write → write_tx", 11.5, t["amb_text"], anchor="start")
    g.text(MX + 12, WAILS_Y + 54, "set only in the GUI", 11, t["amb_text"], anchor="start")
    g.ai_arrow(MC, FRONT_Y + 48, MC, WAILS_Y - 2)

    # convergence
    g.box(LX, OPS_Y, LW, 50, "internal/app  (ops)", "UI lib.Dev + MCP lib.Dev (separate C policy ≤ level)")
    g.arrow(UC, WAILS_Y + 60, UC, OPS_Y - 2)
    g.ai_arrow(MC, WAILS_Y + 60, MC, OPS_Y - 2)
    g.box(LX, CGO_Y, LW, 46, "cgo binding", "internal/lib")
    g.arrow(LC, OPS_Y + 50, LC, CGO_Y - 2)
    g.arrow(LC, CGO_Y + 46, LC, LIB_Y - 2)

    # ---- STM32 column above the shared core
    fw_y = 450
    g.box(RX, fw_y, RW, 58, "STM32H723 firmware", "Cortex-M7 · STM32CubeIDE")
    g.arrow(RC, fw_y + 58, RC, LIB_Y - 2)
    g.text(RC - 10, fw_y + 90, "same source files", 11.5, t["muted"], anchor="end")

    # ---- legend (top right, empty area)
    ly = 92
    g.text(RX, ly, "Legend", 12.5, weight="700", anchor="start")
    items = [(t["acc_fill"], t["acc_stroke"], None, "shared C core (identical on PC and MCU)"),
             (t["amb_fill"], t["amb_stroke"], None, "safety: writes locked by default"),
             (t["ai_fill"], t["ai"], None, "AI / MCP path"),
             (t["box"], t["stroke"], None, "platform-specific layer"),
             ("none", t["proc"], "6 5", "process boundary")]
    for i, (f, s, dash, label) in enumerate(items):
        y = ly + 14 + 26 * i
        g.rect(RX, y, 26, 16, f, s, r=4, sw=1.4, dash=dash)
        g.text(RX + 36, y + 13, label, 11.5, t["muted"], anchor="start")

    # ---- shared core: f5288_lib (spans both columns)
    cy, ch = LIB_Y, LIB_H
    g.rect(LX, cy, RX + RW - LX, ch, t["acc_fill"], t["acc_stroke"], r=10, sw=1.8)
    g.text(LX + 16, cy + 26, "f5288_lib (C99)", 16, t["acc_text"], weight="700", anchor="start")
    g.text(LX + 152, cy + 26, "shared core · no malloc / OS / float · one f5288_dev_t per chip", 12.5,
           t["acc_text"], anchor="start")
    subs = ["proto", "regs", "safety", "dev", "gain", "beam"]
    inner = RX + RW - LX - 32
    sw_, gap = 116, (inner - 6 * 116) / 5
    for i, s in enumerate(subs):
        x = LX + 16 + i * (sw_ + gap)
        g.rect(x, cy + 40, sw_, 32, t["sub_fill"], t["sub_stroke"], r=6)
        g.text(x + sw_ / 2, cy + 61, s, 13, t["acc_text"], mono=True)
    g.text(LX + 16 + 5 * (sw_ + gap) + sw_ / 2, cy + 85, "(optional, float)", 10.5, t["acc_text"])
    gy = cy + 92
    g.rect(LX + 16, gy, inner, 34, t["amb_fill"], t["amb_stroke"], r=6, sw=1.4)
    g.shield(LX + 26, gy + 8)
    g.text(LX + 52, gy + 22, "Single write path / safety gate:", 12.5, t["amb_text"], weight="700",
           anchor="start")
    g.text(LX + 252, gy + 22, "writes_armed → classify (read / write / tx / forbidden) → tx_allowed → "
           "confirm → send", 12, t["amb_text"], anchor="start")
    py = cy + 134
    g.rect(LX + 16, py, inner, 28, t["port_fill"], t["acc_stroke"], r=6, sw=1)
    g.text(LX + 16 + inner / 2, py + 19, "port struct:  spi_xfer · gpio_set · delay_us · ctx", 12.5,
           t["acc_text"], mono=True)

    # ---- PC column below the shared core (still inside the process)
    fy, fh = FTDI_Y, FTDI_H
    g.arrow(LC, cy + ch, LC, fy - 2)
    g.rect(LX, fy, LW, fh, t["box"], t["stroke"])
    g.text(LX + 16, fy + 24, "internal/ftdi", 14, weight="600", mono=True, anchor="start")
    g.text(LX + 136, fy + 24, "SPI interface · MPSSE", 11.5, t["muted"], anchor="start")
    gx = LX + LW - 136
    g.rect(gx, fy + 9, 122, 22, t["amb_fill"], t["amb_stroke"], r=11, sw=1.2)
    g.shield(gx + 8, fy + 12, 0.85)
    g.text(gx + 70, fy + 24, "read-only guard", 11.5, t["amb_text"], weight="600")
    chips = [("usbfs", "Linux"), ("D2XX ftd2xx.dll", "Windows"), ("D2XX libftd2xx.dylib", "macOS"),
             ("mock", "emulated chip")]
    cw = (LW - 32 - 12) / 2
    for i, (a, b) in enumerate(chips):
        x = LX + 16 + (i % 2) * (cw + 12)
        y = fy + 42 + (i // 2) * 42
        g.rect(x, y, cw, 34, t["bg"], t["stroke"], r=6)
        g.text(x + 10, y + 22, a, 11, mono=True, anchor="start")
        g.text(x + cw - 10, y + 22, b, 10.5, t["muted"], anchor="end")

    # ---- hardware chain (outside the process)
    u = USB_Y
    g.box(LX + 110, u, LW - 220, 34, "USB")
    g.box(LX, u + 62, LW, 44, "FT2232H", "MPSSE, channel A")
    g.box(LX, u + 134, LW, 44, "SPI over J11", "SCLK · MOSI · MISO · CSB")
    g.box(LX, u + 206, LW, 44, "F5288 EVB", "28 GHz beamformer")
    g.arrow(LC, fy + fh, LC, u - 2)
    g.arrow(LC, u + 34, LC, u + 60)
    g.arrow(LC, u + 106, LC, u + 132)
    g.arrow(LC, u + 178, LC, u + 204)

    # ---- STM32 column below the shared core
    g.arrow(RC, cy + ch, RC, FTDI_Y - 2)
    g.box(RX, FTDI_Y, RW, 58, "ports/stm32_hal", "HAL_SPI_TransmitReceive · GPIO CS")
    g.box(RX, FTDI_Y + 88, RW, 44, "SPI1 … SPI5", "one bus + CS per chip")
    g.box(RX, FTDI_Y + 162, RW, 44, "F5288  × N", "chip address per device")
    g.arrow(RC, FTDI_Y + 58, RC, FTDI_Y + 86)
    g.arrow(RC, FTDI_Y + 132, RC, FTDI_Y + 160)

    # ---- CLI (separate process, same libraries)
    cly = u + 266
    g.rect(LX, cly, RX + RW - LX, 30, t["box"], t["stroke"], r=8, dash="5 4")
    g.text((LX + RX + RW) / 2, cly + 20, "cmd/f5288cli  —  read-only CLI, separate process, links the same "
           "internal/lib + f5288_lib (also: -mock mcp-serve)", 12, t["muted"])

    g.add("</svg>")
    return "\n".join(g.out) + "\n"


def main():
    for name in THEMES:
        p = ROOT / "docs" / f"architecture-{name}.svg"
        p.write_text(build(name))
        print("wrote", p)


if __name__ == "__main__":
    main()
