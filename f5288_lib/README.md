[English](README.md) | [Türkçe](README.tr.md)

# f5288_lib — portable C99 control library for the F5288 beamformer

`f5288_lib` is the part of this project that talks to the F5288 28 GHz beamformer.
The **same C files** run in two places:

- inside the PC app, through cgo (`internal/lib`), and
- on the STM32H723 MCU of the final board, through a small HAL port (`ports/stm32_hal/`).

Unofficial tool — not affiliated with Renesas/Axiro.

## Design rules

| Rule | How it is enforced |
|---|---|
| C99, fixed-width types | `-std=c99 -Wall -Wextra -Wpedantic -Werror` (host), `-Wconversion -Werror` (ARM) |
| no `malloc`, no OS calls, no stdio | `make stm32-check` fails if the core objects reference anything except `f5288_*`, `memset`, `memcpy` |
| no floating point in the core | `make stm32-check` recompiles the core with `-mfloat-abi=soft` and fails on any `__aeabi_f*`/`__aeabi_d*` call |
| no global mutable state | `make stm32-check` fails if a core object has `.data`/`.bss` symbols. All state is in `f5288_dev_t`, so any number of chips can be driven (SPI1…SPI5) |
| float only where useful | the beam-steering math lives in the optional `f5288_beam.c` |

The **core** is `f5288_proto.c`, `f5288_regs.c`, `f5288_regs_table.c`, `f5288_safety.c`,
`f5288_dev.c` and `f5288_gain.c`. The **optional** file is `f5288_beam.c`.

## API overview

| Header | Contents |
|---|---|
| `f5288.h` | Umbrella header for the integer core. |
| `f5288_types.h` | Error codes (`F5288_OK`, `F5288_ERR_LOCKED`, `F5288_ERR_TX`, `F5288_ERR_FORBIDDEN`, `F5288_ERR_CANCELLED`, `F5288_ERR_BIAS_OFF`, `F5288_ERR_ADC_NODATA`, …), `F5288_POL_V/H`, `f5288_pin_t` (STRB, RESETB, LNASW), `f5288_strerror()`. |
| `f5288_proto.h` | Frame builders for all 8 SPI modes (§7.1, Tables 12–20): `f5288_lcl_reg_rd/wr`, `f5288_gbl_reg_wr`, `f5288_lcl_lut_rd/wr`, `f5288_gbl_lut_wr`, `f5288_lcl_fst_bm_str`, `f5288_gbl_fst_bm_str`. Also `f5288_parse_read()`, `f5288_decode()`, `f5288_frame_mode/len()` and `f5288_is_read_mode()`. |
| `f5288_regs.h` | `f5288_regs[114]`: the generated register map (§8). Each entry has its offset, name, recommended default, section, title and fields, and each field has its bit range and RW/RO/WO access. Lookup helpers: `f5288_reg_by_offset/name`, `f5288_reg_field`, `f5288_field_get/set/mask`, `f5288_reg_writable_mask`, `f5288_reg_wo_mask`. SET-word helpers (§6.3/6.4, Tables 9/10): `f5288_phase_code_udeg`, `f5288_tx/rx_phase_byte`, `f5288_set_word`, `f5288_set_reg_offset`. Define `F5288_NO_DESC` to drop the description strings. |
| `f5288_safety.h` | `f5288_assess(frame)` classifies a frame as **read / write / tx / forbidden**. A malformed frame is classified forbidden. `f5288_assess_strobe(strobe_prog)` classifies an STRB pulse. |
| `f5288_dev.h` | The device API over a port struct. |
| `f5288_gain.h` | VGA code ↔ typical attenuation, from datasheet Tables 5 (TX) and 7 (RX high-gain): `f5288_gain_atten_cdb`, `f5288_gain_code_for_atten`. |
| `f5288_beam.h` *(optional, float)* | Array geometry (`f5288_array_t`, default 4-element λ/2 ULA at 28 GHz) and `f5288_steer_phases/codes`. `f5288_array_factor[_codes]` evaluates a beam, and `f5288_estimate_angle` gives the inverse (codes → angle). `f5288_phase_code_deg` matches Python `round()` exactly. |

### Port struct

```c
typedef struct {
    int  (*spi_xfer)(void *ctx, const uint8_t *tx, uint8_t *rx, size_t n); /* CSB low for the whole frame; rx may be NULL */
    int  (*gpio_set)(void *ctx, f5288_pin_t pin, int level);              /* may be NULL */
    void (*delay_us)(void *ctx, uint32_t us);                              /* real delay, REQUIRED for sensors */
    void *ctx;
} f5288_port_t;
```

### Device API (`f5288_dev.h`)

```c
f5288_dev_t dev;                          /* one per chip                       */
f5288_init(&dev, &port, chip_addr);       /* read-only, TX off                  */
f5288_read_reg(&dev, 0x08, &id);          /* LCL_REG_RD - never needs arming    */
f5288_read_lut(&dev, ch, pol, addr, &v);  /* LCL_LUT_RD                         */

dev.policy.writes_armed = 1;              /* deliberate user decision           */
dev.policy.tx_allowed   = 0;              /* TX / PA stays blocked              */
dev.policy.confirm      = my_confirm;     /* optional: called once per batch    */

f5288_write_reg(&dev, reg, value, latch);
f5288_write_lut_entry(&dev, pol, addr, words4);       /* one beam state, 1 confirm */
f5288_beam_steer(&dev, pol, addr, tx, latch);         /* fast beam steering        */
f5288_set_channel(&dev, pol, ch, tx, phase_code, gain_code, latch);
f5288_get_channel(&dev, pol, ch, tx, &chan);
f5288_set_pol_enable / f5288_set_channel_enable / f5288_set_trx / f5288_modify_reg
f5288_strobe(&dev);  f5288_pin_write(&dev, F5288_PIN_RESETB, level);
f5288_bias_enabled(&dev, &on);  f5288_standby(&dev, &sb);   /* reads only (8.4, 5.1) */
f5288_read_temp_code(&dev, &code);        /* datasheet 5.1.4, needs writes armed */
f5288_read_pdet_codes(&dev, pol_mask, c); /* datasheet 5.1.1-5.1.3              */
```

**Single write path.** Every state-changing frame goes through `f5288_write_frames()`:

1. If writes are not armed, it returns `F5288_ERR_LOCKED`. Nothing is classified or sent.
2. It classifies every frame.
3. It refuses forbidden frames with `F5288_ERR_FORBIDDEN`. This is always on.
4. It refuses TX/PA frames with `F5288_ERR_TX` unless `tx_allowed` is set.
5. If a confirm callback is set, it is called once for the batch. A "no" returns `F5288_ERR_CANCELLED`.
6. It sends the frames.

After a refusal, `dev.last` and `dev.last_frame` describe the refused frame, so it can be logged.
The pin actions (STRB/RESETB/LNASW) go through the same lock and confirm.

| Hazard | Rule |
|---|---|
| CTRL_CFG V_TRn/H_TRn, VLUT/HLUT TRn, ENV/ENH TX enables (bits 12:8), FBS with TRn=1, STRB in TRX-toggle mode | needs `tx_allowed` |
| CTRL_CFG IO_TEST / SCAN_MODE / SHIFTREG_ADDR_PROG, OTP_CTRL OTP_PROG, malformed frames | **always refused** |

The sensor helpers first check MBIAS_EN (0x05 bit 0); with the bias off they return `F5288_ERR_BIAS_OFF` and write nothing.
Measurement: ADC_CTRL ← 0, sensor enables, 1 ms settle, select + START, then wait `2 × f5288_adc_conv_us(ADC_CLK, n) + 200 µs` via `delay_us`, read, restore (START cleared).
DONE (bit 10) is per channel: START clears it on the selected result registers, which keep showing the previous value until the conversion ends (~1 ms at 80 MHz with ADC_CLK 0x6B30); START does not self-clear. The library waits first, then requires DONE=1, and never returns a value with DONE=0 (`F5288_ERR_TIMEOUT`). DONE=1 with VALUE=0 returns `F5288_ERR_ADC_NODATA`.
`f5288_standby` reports bias on with no polarization active (V_EN/H_EN set and any ENV/ENH block enabled).
The sensor helpers save the previous values of 0x06, 0x07, 0x0B, 0x0C and 0x0D and restore them afterwards.
This differs from the datasheet, whose procedure writes fixed "off" values.

## Using it in STM32CubeIDE (STM32H723ZG / NUCLEO-H723ZG)

1. **CubeMX: SPI** (one SPIx per F5288, following datasheet §7.1 / Table 21):
   - Mode: *Full-Duplex Master*, Data Size *8 bits*, First Bit *MSB First*.
   - CPOL *Low*, CPHA *1 Edge*. This is SPI mode 0.
   - NSS: *Disable / Software*. CSB is a plain GPIO output, initially **high**. On the H7 this is recommended over hardware NSS, `MasterKeepIOState` and the FIFO behaviour.
   - Baud rate: datasheet limits are **≤ 65 MHz for reads and ≤ 95 MHz for writes**. Start low, for example 1–10 MHz, and raise it after a CHIP_ID check.
   - The F5288 logic inputs are max **2.1 V**, so use 1.8 V I/O or level shifters.
2. **CubeMX: GPIO.** Configure one CS pin per chip. STRB, RESETB and LNASW are optional, and if you use them they start in a safe state (RESETB high).
3. **Copy the files** into, for example, `Drivers/f5288_lib/`:
   - `f5288.h f5288_types.h f5288_proto.[ch] f5288_regs.[ch] f5288_regs_table.c f5288_safety.[ch] f5288_dev.[ch] f5288_gain.[ch]`
   - optionally `f5288_beam.[ch]`
   - `ports/stm32_hal/f5288_port_stm32.[ch]`
   - **Do not** copy `ports/stm32_hal/stub_hal/`. It exists only for the PC compile check.
4. **Include paths.** Under *Project → Properties → C/C++ Build → Settings → MCU GCC Compiler → Include paths*, add `Drivers/f5288_lib`.
   - The port includes `stm32h7xx_hal.h` by default.
   - For another family, define `F5288_STM32_HAL_HEADER="stm32f4xx_hal.h"`.
   - Add `-DF5288_NO_DESC` to save flash.
5. **Code.** See `ports/stm32_hal/example_main.c`. It drives two chips on two SPI buses:

   ```c
   static f5288_stm32_ctx_t ctx = { .hspi = &hspi1, .cs_port = GPIOA, .cs_pin = GPIO_PIN_4 };
   static f5288_port_t port;  static f5288_dev_t dev;
   f5288_stm32_port_init(&port, &ctx);
   f5288_init(&dev, &port, 0);
   uint16_t id;  f5288_chip_id(&dev, &id);   /* expect 0x1xxx (EVB: 0x1421) */
   ```

   The port uses `HAL_SPI_TransmitReceive`, `HAL_SPI_Transmit` and `HAL_GPIO_WritePin`.
   `delay_us` is a calibrated busy loop based on `SystemCoreClock`.
6. **H7 caches.** The polling HAL calls are safe with the D-cache on. A future DMA port needs one of two things:
   - buffers in non-cacheable RAM (MPU), or
   - `SCB_CleanDCache_by_Addr` / `SCB_InvalidateDCache_by_Addr` around each transfer.

   Note also that DMA1/2 cannot access DTCM.

`compile_flags.txt` files here and in `ports/stm32_hal/` point clangd at the stub HAL, which stops false "header not found" errors in editors.

## Same code on the PC and the MCU

```
PC app (Go/Wails) ── cgo ──► f5288_lib (this directory) ◄── HAL port ── STM32H723
                             port.spi_xfer = Go → FTDI MPSSE        port.spi_xfer = HAL_SPI_TransmitReceive
```

`internal/lib/core_*.c` simply `#include` the files of this directory, so the PC build and the MCU build compile identical sources.
The app's MCP (AI) path also ends here: its writes go through the same single write path and safety gate, on a separate `f5288_dev_t` whose policy never exceeds the granted MCP level.

## Tests: byte equality with the Python reference

The Python implementation in `eval_board/` is hardware-verified. `tools/export_vectors.py` exports golden vectors from it into `tests/test_vectors.h` and `../testdata/test_vectors.json`.

`make test` (host, `zig cc` or `cc`) checks:

- **Frames:** 332 builder calls must match `protocol.py` byte for byte, including range errors.
- **Decode and safety:** 348 frames are decoded and classified against `safety.py`, plus the strobe classification for every STROBE_PROG value.
- **Phase:** 62 phase-rounding cases, including ties (half-to-even like Python).
- **Registers:** all 114 registers against `registers.py` (offset, name, default, readable, writable mask, field count), and the fields of each register must tile 16 bits exactly.
- **Write path:** the device policy is tested against a mock port (locked by default, forbidden, TX gating, single confirm, cancel, correction bits kept, sensors restore registers). The gain tables and the beam math are also checked: λ/2 at 28 GHz, 30° gives codes {0,48,32,16}, and the inverse is within 1.5° for −60…60°.

Current result: `f5288_lib tests: 8882 checks, 0 failed`.

`make regen-check` regenerates `f5288_regs_table.c` from `registers.py` and diffs it, so the table cannot drift.

The register table is generated by `tools/gen_regs.py`; do not edit it by hand.

```sh
make test          # host unit tests
make regen-check   # register table == registers.py
make stm32-check   # arm-none-eabi-gcc -mcpu=cortex-m7 -mfpu=fpv5-d16 -mfloat-abi=hard -DSTM32H723xx
make vectors       # re-export golden vectors (needs eval_board/.venv with pyftdi)
```

## Status

| Item | Status |
|---|---|
| Frame builders, register map, safety classification | ✅ byte-identical to the Python reference (host tests) |
| Read path (LCL_REG_RD) on real hardware | ✅ via the PC app's Go usbfs transport + this library. CHIP_ID 0x1421, and a full dump identical to the Python dump |
| Write path on real hardware | ❌ never sent. Tested only against mocks |
| STM32 HAL port | ⚠️ **compile-checked only** (Cortex-M7, stub HAL). Not run on an MCU |
| Sensor procedures (5.1.x) | ⚠️ mock only |
| Gain dB tables | typical datasheet values (Tables 5/7), not calibrated |
