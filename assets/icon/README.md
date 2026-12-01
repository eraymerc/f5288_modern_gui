# F5288 Control app icon

The only sources are two hand-written files: `icon.svg`, the master used for 48 px and up, and `icon-small.svg`, a pixel-snapped variant for 16/24/32 px. `build_icons.py` generates everything else from them: `png/icon-*.png` via `rsvg-convert`; `appicon.png`, a copy of the 1024 px PNG for Wails `build/appicon.png`; `icon.ico`, with PNG entries from 16 to 256, written by hand; and `icon.icns`, via Pillow, with slots ic07 to ic14 only.
Colours: the accent #2160c4 is `--accent` in `frontend/dist/css/app.css`, and the tint #8bb2f5 is the dark-theme `--accent-hover` in the same file. The tile's navy, #0c1a33, was chosen for the icon. `f5288-control.desktop` is a Linux desktop-entry template.
To regenerate, run the command below from the project root. It needs `rsvg-convert` and python3 with Pillow. Add `--sheet <out.png>` to also write a preview contact sheet.

    python3 -B assets/icon/build_icons.py
