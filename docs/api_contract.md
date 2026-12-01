# Go ↔ Frontend API contract (Wails v2)

Owner: designer (main session). Both agents implement against this file; change it only via the designer.

- Bound struct: `internal/app.App` → JS: `window.go.app.App.<Method>(...)` (returns a Promise; Go `error` → rejected Promise with message string).
- Events: Go emits with `runtime.EventsEmit`, JS listens with `window.runtime.EventsOn`.
- Frontend lives in `frontend/dist/` as plain static files (no npm, no build step). Go embeds `//go:embed all:frontend/dist`.
- Frontend must also run in a normal browser without Wails: `frontend/dist/js/api.js` uses `window.go.app.App` if present, else an in-JS mock implementing this same contract.
- All numbers are plain JSON numbers. Register addresses/values are integers (UI formats hex). Polarization `"V"|"H"`, channel `1..4`, mode `"rx"|"tx"`.

## Types

```
DeviceInfo   { id: string, kind: "ftdi"|"mock", serial: string, description: string }
ChipInfo     { chipId: int, chipIdHex: string, idClass: int, freqGHz: number,
               baseRev: int, metalRev: int, variant: int, address: int,
               spiHz: number, backend: string }          // backend: "usbfs"|"d2xx"|"mock"
Status       { connected: bool, device: DeviceInfo|null, chip: ChipInfo|null,
               writesArmed: bool, txAllowed: bool, confirmEveryWrite: bool }
FieldDef     { name: string, msb: int, lsb: int, access: string, desc: string }
RegDef       { addr: int, name: string, title: string, access: "RW"|"RO"|"WO",
               default: int, fields: FieldDef[] }
RegValue     { addr: int, value: int, ok: bool, error: string }
WriteClass   { class: "read"|"write"|"tx"|"forbidden", reasons: string[] }
WriteResult  { ok: bool, class: WriteClass, error: string }
ChannelState { pol: "V"|"H", ch: int, mode: "rx"|"tx", enabled: bool,
               phaseCode: int, phaseDeg: number, gainCode: int, gainDb: number }
Element      { xMm: number, yMm: number }
ArrayConfig  { freqGHz: number, elements: Element[] }    // index i → channel i+1
PatternPoint { thetaDeg: number, dB: number }
SteerPreview { thetaDeg: number, phiDeg: number, phaseCodes: int[], phaseDeg: number[],
               pattern: PatternPoint[], achievedThetaDeg: number }
LutEntry     { index: int, thetaDeg: number, phiDeg: number, phaseCodes: int[], gainCodes: int[] }
SensorRead   { name: string, raw: int, value: number, unit: string,
               valid: bool, note: string }   // valid=false → UI shows "invalid" + note, not the number
TempCal      { t0: number, calibrated: bool, knownC: number, code: int }  // t0 default -263 (typical)
SpiFrame     { ts: number, dir: "tx"|"rx", hex: string, mode: string, decoded: string,
               class: string, blocked: bool }
ProfileDiff  { addr: int, name: string, current: int, other: int }[]
```

## Methods

Connection
- `ListDevices() → DeviceInfo[]` (always includes one `mock` entry)
- `Connect(id: string) → ChipInfo`
- `Disconnect() → void`
- `GetStatus() → Status`

Safety (UI shows its own confirm dialog *before* calling the enabling setters; backend still enforces every rule)
- `SetWritesArmed(on: bool) → Status`
- `SetTxAllowed(on: bool) → Status`
- `SetConfirmEveryWrite(on: bool) → Status`
- `ClassifyWrite(addr: int, value: int) → WriteClass` (pure, no hardware; UI uses it to warn before writing)

Registers
- `RegisterMap() → RegDef[]`
- `ReadRegister(addr: int) → RegValue`
- `ReadAll() → RegValue[]`
- `WriteRegister(addr: int, value: int) → WriteResult`
- `ProgramDefaults() → WriteResult[]` (TX bits masked unless txAllowed)
- `ExportCSV() → string` (opens save dialog, returns path or "" if cancelled)

Channels
- `GetChannels() → ChannelState[]` (8 entries: V1..V4, H1..H4)
- `SetChannel(pol, ch, mode, enabled: bool, phaseDeg: number, gainDb: number) → ChannelState`
- `SetPolarization(pol, enabled: bool, mode) → ChannelState[]`

Beam
- `GetArray() → ArrayConfig` / `SetArray(cfg: ArrayConfig) → ArrayConfig`
- `PreviewSteer(thetaDeg, phiDeg) → SteerPreview` (pure math, no hardware)
- `Steer(pol, mode, thetaDeg, phiDeg) → ChannelState[]`
- `BuildLut(angles: {thetaDeg, phiDeg}[]) → LutEntry[]` (pure)
- `WriteLut(pol, mode, entries: LutEntry[]) → WriteResult`
- `ReadLut(pol, ch: int, index: int) → RegValue`
- `FastBeamStep(pol, mode, index: int) → WriteResult`

Sensors (start ADC = register writes → requires writesArmed)
- `ReadTemperature() → SensorRead`
- `ReadPowerDetectors(pol) → SensorRead[]`
- Both reads first check MBIAS_EN (reg 0x05 bit 0). If the master bias is off they do NOT start the ADC and
  reject with an error whose message starts with `BIAS_OFF:` (UI shows "Master bias is off — program defaults
  or set MBIAS 0x05 = 0x8093 first" with a button that jumps to Registers/Program defaults).
- Plausibility: temperature code ≥ 1000 or result outside −40…125 °C → `valid:false`, note explains
  (saturated / out of range). PD code 0 or ≥ 1023 → `valid:false`.
- `GetTempCalibration() → TempCal`
- `CalibrateTemperature(knownC: number) → TempCal` (datasheet §5.1 single-point: reads code D in standby,
  T0 = knownC − 0.7715·D; requires writesArmed, bias on, and all RF channels disabled — otherwise reject with
  `NOT_STANDBY:` message). T0 is stored in the app config and included in saved profiles.
- `ResetTempCalibration() → TempCal` (back to typical −263)

Profiles
- `SaveProfile() → string` (save dialog → path)
- `LoadProfile() → Status` (open dialog; applies via the normal write path)
- `DiffProfile() → ProfileDiff` (open dialog; compares with current readback)

## Events
- `spi:frame` → `SpiFrame` (every frame, including blocked ones with `blocked: true`)
- `status` → `Status` (on any change)
- `error` → `{ message: string }`

## Clarifications (designer decisions, 2026-12-01)
1. `gainDb`: 0 = maximum gain, negative = attenuation (TX −29.2…0 dB, RX −15.5…0 dB).
2. `RegDef.access`: all fields RO → "RO", all WO → "WO", anything else → "RW".
3. `confirmEveryWrite`: the **UI** shows the prompt (single place in `api.js`). The backend keeps the flag for `Status` only and shows **no** native dialog.
4. `ChannelState` gains `polEnabled: bool` (CTRL_CFG V_EN / H_EN). `SetChannel(enabled)` changes **only that channel's own enable bit** (VLUT[3:0] / HLUT[3:0] Vn_EN/Hn_EN, datasheet §8.2/§8.3; ENV/ENH are per-polarization block enables) — never the polarization enable, never other channels. Polarization enable is only changed by `SetPolarization`.
5. Cancelled file dialogs (`SaveProfile`, `LoadProfile`, `DiffProfile`, `ExportCSV`): reject with the message `cancelled`; UI shows nothing.
6. `SpiFrame.ts`: milliseconds since Unix epoch.
7. `PatternPoint`: cut in the φ plane, θ −90…90° in 1° steps, normalized dB, floor −40 dB.
8. Calibration "standby" (`NOT_STANDBY`): master bias on AND, for each polarization, NOT (CTRL_CFG pol EN set AND any ENV/ENH block enable set).
9. Power detectors with TX off (designer decision): `ReadPowerDetectors(pol)` first checks (read-only) whether that
   polarization is actually transmitting — CTRL_CFG pol EN = 1, pol TRn = TX, and the ENV/ENH TX block enables set.
   If not, it does **not** start the ADC (no writes at all) and returns 4 `SensorRead` with `valid:false`,
   `raw:0`, and `note` starting with `TX_OFF:` ("TX is off — power detectors measure TX output power; nothing to
   measure"). This is **information, not an error**: the UI shows a neutral info state (ⓘ, muted colour, no red,
   no toast), keeps the PD tiles at "—", and shows one info line above the PD tiles instead of per-tile errors.

## MCP server (designer decisions, 2026-12-01)

Goal: let Claude Code / Claude Desktop use the app as MCP tools, without ever bypassing the human's safety controls.

### Transport
- The GUI process owns the device and hosts the MCP server. No second process ever opens the FTDI device.
- Local IPC only: Linux/macOS Unix socket `$XDG_RUNTIME_DIR/f5288-control/mcp.sock` (dir 0700, socket 0600;
  fallback `os.UserConfigDir()/f5288-control/mcp.sock`), Windows named pipe `\\.\pipe\f5288-control-mcp-<username>`
  with an ACL for the current user only. **No TCP port.**
- `f5288-control mcp-bridge` (same binary, no GUI): speaks MCP over stdio and relays to the socket/pipe.
  If the GUI is not running → MCP error "F5288 Control is not running". The bridge never opens USB.
  - Claude Code: `claude mcp add f5288 -- <path>/f5288-control mcp-bridge`
  - Claude Desktop: `claude_desktop_config.json` stdio entry (optionally an `.mcpb` bundle later).
- Library: official `github.com/modelcontextprotocol/go-sdk`.

### Permission levels (set ONLY from the GUI)
| Level | Tools exposed | Also requires |
|---|---|---|
| `off` | server not listening | — |
| `read` (default at every start) | read-only tools | — |
| `write` | + write tools (no TX) | GUI "Writes armed" on |
| `write_tx` | + TX-capable operations | GUI "Writes armed" AND "TX / PA allowed" on |

Rules:
1. No MCP tool can change the MCP level, writes-armed, tx-allowed or confirm-every-write. Raising the level needs a
   GUI confirm dialog; lowering is one click, no dialog. A prominent "Stop AI" button sets `read` immediately.
2. Tools not permitted at the current level are **not listed**; level changes send `notifications/tools/list_changed`.
   The backend still enforces every rule per call (defence in depth) — the C single write path is unchanged.
3. Grants are never persisted. `write`/`write_tx` drop back to `read` on: app restart, device disconnect, GUI
   "Writes armed" turned off (and `write_tx` → `write` when "TX / PA allowed" is turned off), and `write_tx`
   auto-expires after 10 minutes.
4. "Confirm every write" applies to MCP writes too: the GUI shows the prompt; while it is pending the MCP call blocks
   (timeout 60 s → rejected).
5. OTP and other forbidden bits stay blocked at every level.
6. Visibility: top-bar badge "AI: read" (neutral) / "AI can write" (amber) / "AI can enable TX" (red, with countdown);
   every MCP-originated SPI frame is tagged `origin: "mcp"` in `spi:frame` and shown with an "MCP" tag in the log;
   an MCP activity line shows the last tool call.

### Tools (intent level; JSON results + one-line text summary)
- read: `get_status`, `read_registers(addrs[])`, `dump_registers(compare_to_poweron?)`, `get_channels`,
  `preview_steer(theta, phi)`, `read_lut(pol, ch, index)`, `get_register_info(addr|name)`.
- write: `set_channel`, `set_polarization`, `steer_beam(theta, phi, pol, mode)` (mode "tx" only at `write_tx`),
  `build_and_write_lut`, `fast_beam_step`, `program_defaults`, `read_temperature`, `read_power_detectors`,
  `write_register(addr, value)` (runs ClassifyWrite first; class `tx` only at `write_tx`; `forbidden` always refused).
- MCP tool annotations: `readOnlyHint` true for read tools; `destructiveHint` true for write tools.
- Resources: `f5288://registers` (map with fields + datasheet sections), `f5288://spi-log` (last 500 frames),
  `f5288://safety` (current level + rules).

### Contract additions for the frontend
- `Status` gains `mcp: { level: "off"|"read"|"write"|"write_tx", clients: int, txExpiresAt: number|null,
  lastCall: { tool: string, ts: number, ok: bool } | null }`.
- `SetMcpLevel(level) → Status` (UI shows confirm before raising), `StopAI() → Status`.
- `SpiFrame` gains `origin: "ui"|"mcp"`.
- Event `mcp:call` → `{ tool, args, ok, error, ts }`.
- (accepted 2026-12-01) MCP confirm-every-write prompt: event `mcp:confirm` → `{id, tool, args, summary, ts, timeoutSec}`;
  method `McpConfirm(id: string, ok: bool) → void`. Unanswered → rejected after `timeoutSec` (60).

## Live beam from hardware (designer decision, 2026-12-01)
- New type `LiveBeam { pol: "V"|"H", mode: "rx"|"tx", polEnabled: bool, enabled: bool[4], phaseCodes: int[4],
  gainCodes: int[4], gainDb: number[4], pattern: PatternPoint[], peakThetaDeg: number, peakDb: number,
  estimatedThetaDeg: number, ts: number }`.
- `GetLiveBeam(pol) → LiveBeam`: **read-only** (LCL_REG_RD only: CTRL_CFG, VLUT/HLUT, the 4 SET registers of the
  current mode). Pattern = array factor of the *actual* codes with the current `ArrayConfig`: phase from codes,
  amplitude from gain dB, disabled channels (or polarization disabled) weight 0. Same cut/range/floor as
  `PatternPoint` (φ-plane given by the last `phiDeg` used, default 0). `peakDb` is relative to the ideal
  uniform full-gain array (0 dB = all 4 on at max gain, in phase toward the peak), so gain/disabled losses show.
  `estimatedThetaDeg` from `f5288_estimate_angle`. Polarization off → `pattern: []`, note in UI.
- MCP: new read tool `get_live_beam(pol)` (readOnlyHint), listed at every level.
- UI (Beam page): a "Live beam (hardware)" toggle + V/H selector + "Read current beam" button. When on, the live
  pattern is drawn on both plots as a solid line in its own colour, the preview stays dashed; a small table shows
  the live codes per channel and peak/estimated angle and peak dB; a "Copy to preview" button sets θ/φ inputs to the
  estimated angle. Auto-refresh (debounced ~300 ms) only after write/steer events (`spi:frame` with a write mode,
  from UI or MCP), never after reads (no read loops). Works with the mock and the JS mock.
