[English](README.md) | [Türkçe](README.tr.md)

# F5288 EVB Control

Unofficial tool — not affiliated with Renesas/Axiro.

Cross-platform desktop app (Go + Wails, plain HTML/CSS/JS) for the **F5288 28 GHz beamformer evaluation board**.
It replaces the Windows-only vendor GUI and talks to the board's FT2232H over MPSSE SPI.

## The STM32 library (`f5288_lib/`)

All F5288 knowledge lives in **[`f5288_lib/`](f5288_lib/README.md)**, a C99 library with no `malloc`, no OS calls and no floating point in its core.
It covers:

- the SPI frames,
- the register map,
- the safety classification,
- the single write path,
- the sensor procedures,
- the gain tables,
- the beam steering math.

The PC app uses it through cgo, and the **same files** compile for the STM32H723 (Cortex-M7) of the final board.
See [`f5288_lib/README.md`](f5288_lib/README.md) for the API and a step-by-step STM32CubeIDE guide.

## Architecture

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/architecture-dark.svg"><img alt="Architecture" src="docs/architecture-light.svg" width="900"></picture>

`eval_board/` (a sibling folder, not part of this project) holds the hardware-verified Python reference.
This project **ports** its behaviour, and golden test vectors exported from it prove the port matches byte for byte.

## Screens

The frontend (`frontend/dist`, plain JS) is described as it exists at the time of writing. Screenshots against the mock: [`docs/screenshot_mock_channels.png`](docs/screenshot_mock_channels.png), [`docs/screenshot_mock_beam.png`](docs/screenshot_mock_beam.png).

| Screen | What it does |
|---|---|
| **Connection bar** | Device picker (FTDI serials plus "Mock"), Connect/Disconnect, CHIP_ID decoded (class / 26-28-39 GHz / revisions), address, link state, and the safety switches. |
| **Channels** | Cards for V1–V4 and H1–H4: phase (degrees and 6-bit code, 5.625° LSB), gain (0 dB = max, negative = attenuation; datasheet Tables 5/7) and the channel's own enable (VLUT/HLUT bit, §8.2/8.3). Each polarization has its own enable and RX/TX switch (CTRL_CFG V_EN/H_EN, V_TRn/H_TRn). A channel is active only when both enables are on. |
| **Beam steering** | θ/φ inputs with a live polar and Cartesian array-factor plot (`PreviewSteer`), computed from the editable array geometry (element positions in mm, frequency). "Apply to hardware" writes the four SET registers. The LUT builder makes an angle list (or a sweep), writes it with LCL_LUT_WR, and steps through it with fast beam steering, by hand or automatically. **Live beam (hardware)** reads back the codes, enables and gains actually set in the chip (read-only) and draws that pattern as a solid line over the dashed preview, with peak / estimated angle and "Copy to preview"; it refreshes only after write frames (UI or AI). |
| **Sensors** | Core temperature (datasheet 5.1.4) and TX power detectors (5.1.1/5.1.2), shown as tiles and in charts of the last N readings, with optional auto-refresh. Starting the ADC is a register write, so this needs **Writes armed**. |
| **Registers (expert)** | All 114 registers: read / read all, search and filters (≠ default, RW, RO), field decode and field editor (gated), comparison with the recommended defaults, *Program defaults*, and CSV export in the same format as `dump_regs.py`. Comparing with a saved state is done in Profiles. |
| **Profiles** | Save or load a JSON file of all RW registers plus the array geometry, with a diff view (profile vs. current read-back). Loading writes through the normal write path. |
| **SPI log** | Every frame in hex with its decoded meaning (`LCL_REG_WR(chip=0x0, reg=0x6, latch=True, data=0x1100)`), its class, and whether it was blocked. |

## AI access (MCP)

The GUI hosts an MCP server so Claude Code / Claude Desktop can use the app as tools. It listens only on a local socket (`$XDG_RUNTIME_DIR/f5288-control/mcp.sock`, mode 0600; Windows: a per-user named pipe). There is no TCP port. `f5288-control mcp-bridge` relays stdio to it and never opens USB; if the GUI is not running it answers "F5288 Control is not running".

> **Quick start with Claude Code**
> 1. Start the GUI (`f5288-control`) and connect a device (or "Mock"). The MCP server listens at level `read`.
> 2. Run `claude mcp add f5288 -- <path>/f5288-control mcp-bridge`.
> 3. In Claude Code, run `/mcp` and check that `f5288` is connected.
>
> Example prompts:
> - "What is the F5288 status?" (`get_status`)
> - "Dump all registers and compare them with the power-on state." (`dump_registers` with `compare_to_poweron`)
> - "Preview steering to 30°: which phase codes, and where is the peak?" (`preview_steer`)
>
> To let Claude write, turn on "Writes armed", then click the AI badge in the top bar and choose `write` (or `write_tx`; the GUI asks for confirmation). **Stop AI** drops it back to `read` at any time.

Claude Code:

```sh
claude mcp add f5288 -- <path>/f5288-control mcp-bridge
```

Claude Desktop (`claude_desktop_config.json`, a local stdio server):

```json
{ "mcpServers": { "f5288": { "command": "/path/to/f5288-control", "args": ["mcp-bridge"] } } }
```

Use the stdio entry above, not a "custom connector": custom connectors are reached from Anthropic's cloud and cannot see a local socket.

| Level (set only in the GUI) | Tools | Also requires |
|---|---|---|
| `off` | server not listening | — |
| `read` (default at every start) | `get_status`, `read_registers`, `dump_registers`, `get_channels`, `get_live_beam`, `preview_steer`, `read_lut`, `get_register_info` | — |
| `write` | + `set_channel`, `set_polarization`, `steer_beam`, `build_and_write_lut`, `fast_beam_step`, `program_defaults`, `read_temperature`, `read_power_detectors`, `write_register` (no TX) | "Writes armed" |
| `write_tx` | + TX-capable modes (`mode: "tx"`, TX/PA register bits), expires after 10 min | "Writes armed" + "TX / PA allowed" |

- No tool can change the level or the safety switches. Raising needs a GUI confirmation; lowering is one click.
- Grants drop to `read` on restart, disconnect and "Writes armed" off; `write_tx` drops to `write` when TX is turned off.
- "Confirm every write" also holds every AI write until you confirm it in the GUI (60 s timeout).
- OTP and the other forbidden bits are refused at every level.
- **Stop AI** (top bar) drops access to `read` immediately. AI frames show an "MCP" tag in the SPI log.
- Resources: `f5288://registers`, `f5288://spi-log`, `f5288://safety`.
- Headless test server on the emulated chip: `f5288cli -mock mcp-serve -socket <path>`.

## Safety model

1. **Read-only by default.** On connect, writes are locked in two independent places:
   - the C policy (`writes_armed = 0`), and
   - the transport guard in `internal/ftdi`, which refuses every frame that is not `LCL_REG_RD` or `LCL_LUT_RD`, and every STRB/RESETB/LNASW drive.

   The STRB/RESETB/LNASW pins are not even mapped, because their ACBUS positions come only from the silkscreen and are unverified.
2. **"Writes armed".** The UI asks for confirmation before arming. Disarming also turns TX off.
3. **"TX / PA allowed"** is a separate switch, also confirmed, and only possible while armed. Without it, these are refused:
   - CTRL_CFG V_TRn/H_TRn = 1, VLUT/HLUT TRn = 1;
   - the ENV/ENH TX block enables (the recommended default 0x1F0F contains TX_PA_EN, so *Program defaults* masks it);
   - fast beam steering with TRn = 1;
   - STRB in TRX-toggle mode.
4. **Always forbidden**, whatever the switches say: OTP_PROG (burns fuses), IO_TEST, SCAN_MODE, SHIFTREG_ADDR_PROG, and malformed frames.
5. **"Confirm every write"** (optional) is a prompt in the UI before each write action. The backend only reports the flag in its status.
6. Blocked attempts appear in the SPI log with `blocked: true`.

Do not enable TX unless the RF ports are terminated.

## Sensors

| Rule | Detail |
|---|---|
| Master bias must be on | Reads check MBIAS (0x05) bit 0 first. The EVB powers up with 0x8090 (bias off), so the ADC would saturate (≈500 °C). Reads then fail with `BIAS_OFF:` and write nothing. Fix: *Program defaults* or MBIAS = 0x8093. |
| ADC timing | The wait comes from ADC_CLK (0x0E): 2 × conversion time + 200 µs (64× averaging ≈ 1 ms per channel). DONE is per channel (START clears it; the previous value stays visible until the conversion ends), so a value is used only with DONE=1. DONE=1 with VALUE=0 is shown as invalid. *Program defaults* never writes OTP_CTRL/PCM_CTRL. |
| Power detectors | They measure TX output power. If the polarization is not transmitting (pol EN, TRn = TX, an ENV/ENH TX block on), nothing is written and the UI shows a neutral `TX_OFF` info line. |
| Plausibility | Temperature code ≥ 1000 or outside −40…125 °C, and PD code 0 or 1023, are shown as invalid. |
| Accuracy | Uncalibrated (T0 = −263, datasheet §5.1): ±25 °C. |
| Calibration | Standby (bias on, V_EN/H_EN off), known ambient temperature → *Calibrate*: T0 = T − 0.7715·D. Stored in `<user config dir>/f5288-control/config.json` and in profiles. Otherwise rejected with `NOT_STANDBY:`. |

## Install and run

### Linux (tested)

- Needs: Go ≥ 1.26, zig (only for the Windows cross-build), webkit2gtk-4.1 and GTK3 dev packages, and arm-none-eabi-gcc (only for `stm32-check`).
- USB access: the app uses **usbfs directly** (no libusb, no FTDI driver). Your user needs rw access to `/dev/bus/usb/BBB/DDD`. Either keep the ACL your desktop session gives, or add a udev rule:

  ```
  # /etc/udev/rules.d/70-f5288-ftdi.rules
  SUBSYSTEM=="usb", ATTR{idVendor}=="0403", ATTR{idProduct}=="6010", MODE="0660", TAG+="uaccess"
  ```

- On connect, only **interface 0** (channel A) is detached from `ftdi_sio` (USBDEVFS_DISCONNECT). On disconnect, window close, or SIGINT/SIGTERM/SIGHUP it is re-attached, so `/dev/ttyUSB0/1` come back. (Verified on hardware with the CLI; the GUI uses the same code path but has only been run against the mock.)
- If a crash ever leaves it detached, run `build/bin/linux-amd64/f5288cli reattach`.

### Windows

- FTDI D2XX is not bundled; install FTDI's **CDM driver package** (provides `ftd2xx.dll`, loaded at run time).
- The WebView2 runtime is needed; it is preinstalled on Windows 10/11.
- Status: **cross-built from Linux and not run on Windows hardware.** The CLI was run under Wine against the mock.

### macOS

- FTDI D2XX is not bundled; install FTDI's **D2XX** package and copy `libftd2xx.dylib` to `/usr/local/lib`.
- Search order: `F5288_D2XX_PATH`, `/usr/local/lib`, `/opt/homebrew/lib`, next to the executable, `../Frameworks` in the .app.
- On older macOS, Apple's `AppleUSBFTDI` driver may claim the device first. Run `sudo kextunload -b com.apple.driver.AppleUSBFTDI` or use FTDI's *D2xxHelper*. FTDI's D2XX 1.4.30 notes say the newer Apple VCP driver coexists without conflict; this is unverified.
- Status: **compile-checked only** (`make darwin-check`), not tested on a Mac or on hardware.

### Build targets

| Command | Result |
|---|---|
| `make` | Build for the host platform. |
| `make linux` | Wails build into `build/bin/linux-amd64/` (`f5288-control`, `f5288cli`, `THIRD_PARTY_LICENSES.txt`). |
| `make windows` | Cross-build from Linux with `CC="zig cc -target x86_64-windows-gnu"` into `build/bin/windows-amd64/`. On a Windows host it runs a native Wails build instead. |
| `make darwin` | On a Mac: universal `.app` into `build/bin/darwin-universal/`. On any other host it stops with a one-line explanation, because Wails needs the macOS SDK. |
| `make darwin-check` | `go vet` and build of the USB layer for darwin/arm64, darwin/amd64 and windows/amd64. |
| `make test` | C library tests, register-table drift check, Go vet and Go tests (no hardware). |
| `make lib-test` | C library tests and drift check only. |
| `make stm32-check` | `f5288_lib` and the STM32H7 HAL port built with `arm-none-eabi-gcc -mcpu=cortex-m7`, plus the no-float / no-malloc / no-globals checks. |
| `make cli` | Read-only CLI only. |
| `make icons` | Copy `assets/icon/` into `build/` for Wails (app icon, Windows `.exe` icon). Runs automatically. |
| `make install-linux` | Install the binary, `.desktop` entry and icons under `~/.local` (no sudo). Run `make linux` first. |
| `make vectors` | Re-export the golden vectors from `eval_board/`. |
| `make clean` | Remove the build outputs. |

The Makefile builds the Wails v2.13.0 CLI itself into `build/tools/wails` (from `tools/wailscli`), using a newer `golang.org/x/tools`.
This is needed because the stock CLI fails on Go 1.27 with `internal error: package "errors" without types`.
Bindings are skipped (`-skipbindings`), since the frontend calls `window.go.app.App.*` directly.

Icons: the source is `assets/icon/` (see its README). The window icon is embedded for Linux, the `.exe` carries `icon.ico`, the macOS `.app` gets `icon.icns`, and the favicon is `frontend/dist/img/icon.svg`. `make linux` also writes a ready-to-copy `share/` tree (desktop file and hicolor PNGs) into `build/bin/linux-amd64/`.

Run:

```sh
build/bin/linux-amd64/f5288-control                 # GUI (never auto-connects; pick "Mock" to try it)
build/bin/linux-amd64/f5288cli read 0x08            # read-only CLI
build/bin/linux-amd64/f5288cli dump -compare ../eval_board/regdump_poweron_2026-12-01.csv
```

## Tests

`make test` runs four suites:

- **C library**: 8885 checks against vectors exported from the Python reference (frames, decode, safety, registers, phase rounding, write path, gain, beam).
- **`internal/ftdi`**:
  - the Go MPSSE byte stream for a read sequence is compared, byte for byte, with what `transport.py` sends;
  - the exact pyftdi init and close call sequence is checked;
  - the read-only guard is checked;
  - the Go mock is replayed against 46 steps of the Python `MockTransport`;
  - the D2XX logic is driven through a fake function table.
- **`internal/lib`**: the cgo binding, checked against the same vectors plus the device write path over the mock.
- **`internal/app`**: the whole bound API against the mock — read-only default, blocked-frame logging, gating, confirm-every-write, channels, beam/LUT/FBS, sensors, profiles and CSV.

The Python reference's own tests are not part of `make test`. Run them with `-B -p no:cacheprovider` so nothing is written into `eval_board/`.

## Verified vs. not verified

| Item | Status |
|---|---|
| Go usbfs transport + C library reading CHIP_ID | ✅ **on hardware**: `0x1421` (FT2232H FT9EXKR7, channel A, 1 MHz and 3.75 MHz) |
| Full read-only register dump | ✅ **on hardware**: 114 of 114 registers identical to `eval_board/regdump_poweron_2026-12-01.csv`, and the CSV file is byte-identical. See `docs/hw/HARDWARE_CHECK.txt` |
| LCL_LUT_RD | ✅ answers on hardware (uninitialised SRAM after power-on); channel/address encoding not proven |
| ftdi_sio re-attach on exit / error / SIGINT | ✅ on hardware (CLI) |
| GUI on real hardware | ❌ not done: the GUI was only run against the mock (screenshots in `docs/`) |
| SPI frame formats, register map, safety rules | ✅ byte-identical to the Python reference (host tests). The Python reference itself is hardware-verified for reads only |
| **Any write** (registers, LUT, FBS, sensors, profiles, defaults) | ❌ **never sent to hardware**; verified against the mock only |
| STRB / RESETB / LNASW pins (ACBUS0/2/4) | ❌ silkscreen only, unverified, unmapped by default |
| Sensor ADC values on the mock | ⚠️ synthetic: the mock models DONE + plausible codes, which the Python mock does not |
| Windows build | ⚠️ cross-built and the CLI ran under Wine with the mock. Not run on real Windows or with D2XX |
| macOS | ⚠️ USB layer compile-checked only |
| STM32 port | ⚠️ compile-checked only |
| Gain dB values | typical datasheet values (Tables 5/7), not calibrated |
| Temperature | ±25 °C until calibrated (T0 = −263). BIAS_OFF / calibration logic tested on the mock only |

## Licenses

Third-party Go module licenses are written to `THIRD_PARTY_LICENSES.txt` next to every build output (`tools/collect_licenses.sh`).
