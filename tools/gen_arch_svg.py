#!/usr/bin/env python3
"""Generate docs/architecture-light.svg and docs/architecture-dark.svg.

    python3 tools/gen_arch_svg.py

Static SVG only (no scripts, fonts, images or foreignObject) so GitHub
renders it inside <picture>.  Edit the layout here, not the SVG files.
"""

import pathlib

ROOT = pathlib.Path(__file__).resolve().parent.parent
W, H = 900, 1000
SANS = "-apple-system, BlinkMacSystemFont, 'Segoe UI', 'Noto Sans', Helvetica, Arial, sans-serif"
MONO = "ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace"

THEMES = {
    "light": dict(bg="#ffffff", box="#f6f8fa", stroke="#d0d7de", text="#1f2328", muted="#59636e",
                  acc_fill="#ddf4ff", acc_stroke="#0969da", acc_text="#0a3069", sub_fill="#ffffff",
                  sub_stroke="#54aeff", amb_fill="#fff8c5", amb_stroke="#bf8700", amb_text="#6b4a00",
                  arrow="#6e7781", port_fill="#b6e3ff"),
    "dark": dict(bg="#0d1117", box="#161b22", stroke="#3d444d", text="#e6edf3", muted="#9198a1",
                 acc_fill="#0c2d6b", acc_stroke="#4493f8", acc_text="#cae8ff", sub_fill="#0d1117",
                 sub_stroke="#1f6feb", amb_fill="#3d2e00", amb_stroke="#d29922", amb_text="#f2cc60",
                 arrow="#8b949e", port_fill="#12396f"),
}

LX, LW = 40, 440          # PC column
RX, RW = 600, 260         # STM32 column
LC, RC = LX + LW // 2, RX + RW // 2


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

    def box(self, x, y, w, h, title, sub=None, mono_title=False):
        t = self.t
        self.rect(x, y, w, h, t["box"], t["stroke"])
        if sub:
            self.text(x + w / 2, y + h / 2 - 4, title, 14, weight="600", mono=mono_title)
            self.text(x + w / 2, y + h / 2 + 14, sub, 11.5, t["muted"], mono=True)
        else:
            self.text(x + w / 2, y + h / 2 + 5, title, 14, weight="600", mono=mono_title)

    def arrow(self, x1, y1, x2, y2, dash=None):
        d = f' stroke-dasharray="{dash}"' if dash else ""
        self.add(f'<line x1="{x1}" y1="{y1}" x2="{x2}" y2="{y2}" stroke="{self.t["arrow"]}" '
                 f'stroke-width="1.6"{d} marker-end="url(#ah)"/>')

    def path(self, d, dash=None, marker=True):
        da = f' stroke-dasharray="{dash}"' if dash else ""
        m = ' marker-end="url(#ah)"' if marker else ""
        self.add(f'<path d="{d}" fill="none" stroke="{self.t["arrow"]}" stroke-width="1.6"{da}{m}/>')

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
    g.add('<title id="ttl">f5288_modern_gui architecture: PC app and STM32 firmware share f5288_lib</title>')
    g.add(f'<defs><marker id="ah" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" '
          f'orient="auto-start-reverse"><path d="M0 0 L10 5 L0 10 z" fill="{t["arrow"]}"/></marker></defs>')
    g.rect(0, 0, W, H, t["bg"], t["bg"], r=0, sw=0)

    # column headers
    g.text(LC, 40, "PC app  (Go + Wails)", 15, weight="700")
    g.text(RC, 40, "MCU  (final board)", 15, weight="700")

    # ---- PC column, above the shared core
    g.box(LX, 64, LW, 50, "Frontend", "HTML / CSS / JS  ·  frontend/dist")
    g.box(LX, 144, LW, 58, "Wails bindings",
          "internal/app · window.go.app.App · events spi:frame / status")
    g.box(LX, 232, LW, 50, "cgo binding", "internal/lib")
    g.arrow(LC, 114, LC, 142)
    g.arrow(LC, 202, LC, 230)
    g.arrow(LC, 282, LC, 310)

    # ---- STM32 column, above the shared core
    g.box(RX, 144, RW, 58, "STM32H723 firmware", "Cortex-M7 · STM32CubeIDE")
    g.arrow(RC, 202, RC, 310)
    g.text(RC - 10, 262, "same source files", 11.5, t["muted"], anchor="end")

    # ---- shared core: f5288_lib (spans both columns)
    cy, ch = 312, 172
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
    # safety gate
    gy = cy + 92
    g.rect(LX + 16, gy, inner, 34, t["amb_fill"], t["amb_stroke"], r=6, sw=1.4)
    g.shield(LX + 26, gy + 8)
    g.text(LX + 52, gy + 22, "Single write path / safety gate:", 12.5, t["amb_text"], weight="700",
           anchor="start")
    g.text(LX + 252, gy + 22, "writes_armed → classify (read / write / tx / forbidden) → tx_allowed → "
           "confirm → send", 12, t["amb_text"], anchor="start")
    # port struct band
    py = cy + 134
    g.rect(LX + 16, py, inner, 28, t["port_fill"], t["acc_stroke"], r=6, sw=1)
    g.text(LX + 16 + inner / 2, py + 19, "port struct:  spi_xfer · gpio_set · delay_us · ctx", 12.5,
           t["acc_text"], mono=True)

    # ---- PC column, below the shared core
    fy, fh = 522, 128
    g.arrow(LC, cy + ch, LC, fy - 2)
    g.rect(LX, fy, LW, fh, t["box"], t["stroke"])
    g.text(LX + 16, fy + 24, "internal/ftdi", 14, weight="600", mono=True, anchor="start")
    g.text(LX + 136, fy + 24, "SPI interface · MPSSE", 11.5, t["muted"], anchor="start")
    # read-only guard chip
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

    g.box(LX + 110, 680, LW - 220, 34, "USB")
    g.box(LX, 744, LW, 44, "FT2232H", "MPSSE, channel A")
    g.box(LX, 818, LW, 44, "SPI over J11", "SCLK · MOSI · MISO · CSB")
    g.box(LX, 892, LW, 44, "F5288 EVB", "28 GHz beamformer")
    g.arrow(LC, fy + fh, LC, 678)
    g.arrow(LC, 714, LC, 742)
    g.arrow(LC, 788, LC, 816)
    g.arrow(LC, 862, LC, 890)

    # ---- STM32 column, below the shared core
    g.arrow(RC, cy + ch, RC, 520)
    g.box(RX, 522, RW, 58, "ports/stm32_hal", "HAL_SPI_TransmitReceive · GPIO CS")
    g.box(RX, 610, RW, 44, "SPI1 … SPI5", "one bus + CS per chip")
    g.box(RX, 684, RW, 44, "F5288  × N", "chip address per device")
    g.arrow(RC, 580, RC, 608)
    g.arrow(RC, 654, RC, 682)

    # ---- legend
    ly = 790
    g.text(RX, ly, "Legend", 12.5, weight="700", anchor="start")
    g.rect(RX, ly + 12, 26, 16, t["acc_fill"], t["acc_stroke"], r=4, sw=1.4)
    g.text(RX + 36, ly + 25, "shared C core (identical on PC and MCU)", 11.5, t["muted"], anchor="start")
    g.rect(RX, ly + 38, 26, 16, t["amb_fill"], t["amb_stroke"], r=4, sw=1.4)
    g.text(RX + 36, ly + 51, "safety: writes locked by default", 11.5, t["muted"], anchor="start")
    g.rect(RX, ly + 64, 26, 16, t["box"], t["stroke"], r=4)
    g.text(RX + 36, ly + 77, "platform-specific layer", 11.5, t["muted"], anchor="start")

    # ---- CLI (bottom), dashed route along the left margin into the cgo binding
    g.rect(LX, 958, LW, 30, t["box"], t["stroke"], r=8, dash="5 4")
    g.text(LC, 978, "cmd/f5288cli  —  read-only CLI (list / read / dump), also uses internal/lib", 12,
           t["muted"])
    g.path(f"M {LX} 973 H 20 V 257 H {LX - 2}", dash="5 4")

    g.add("</svg>")
    return "\n".join(g.out) + "\n"


def main():
    for name in THEMES:
        p = ROOT / "docs" / f"architecture-{name}.svg"
        p.write_text(build(name))
        print("wrote", p)


if __name__ == "__main__":
    main()
