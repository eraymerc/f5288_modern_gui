/*
 * f5288_dev.h - device API on top of a tiny port struct.
 * Mirrors eval_board/f5288/device.py.
 *
 * SINGLE WRITE PATH: every state-changing SPI frame goes through
 * f5288_write_frames(), which
 *   1. refuses everything unless policy.writes_armed            (F5288_ERR_LOCKED)
 *   2. classifies each frame with f5288_assess()
 *   3. refuses forbidden frames always                          (F5288_ERR_FORBIDDEN)
 *   4. refuses TX/PA frames unless policy.tx_allowed            (F5288_ERR_TX)
 *   5. calls the optional confirm callback once (aggregate)     (F5288_ERR_CANCELLED)
 *   6. sends the frames in order.
 * Pin actions (STRB / RESETB / LNASW) go through the same lock + confirm
 * (f5288_strobe, f5288_pin_write).  Reads never need arming.
 */
#ifndef F5288_DEV_H
#define F5288_DEV_H

#include "f5288_proto.h"
#include "f5288_regs.h"
#include "f5288_safety.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    /* Full-duplex transfer with CSB low for the whole frame; rx may be NULL.
     * Return 0 on success, negative on error. */
    int (*spi_xfer)(void *ctx, const uint8_t *tx, uint8_t *rx, size_t n);
    /* Drive a control pin; may be NULL if the board has none mapped. */
    int (*gpio_set)(void *ctx, f5288_pin_t pin, int level);
    /* Busy-wait / sleep for at least `us` microseconds.  REQUIRED for the
     * sensor functions (they return F5288_ERR_ARG without it): the ADC result
     * is only valid after the conversion time (~1 ms per channel).  Must
     * be a real delay, never a no-op.  May be NULL if sensors are unused. */
    void (*delay_us)(void *ctx, uint32_t us);
    void *ctx;
} f5288_port_t;

/* Return non-zero to proceed.  frames is NULL for pin actions (n = 0). */
typedef int (*f5288_confirm_fn)(void *user, const f5288_frame_t *frames, size_t n,
                                const f5288_assessment_t *agg);

typedef struct {
    uint8_t writes_armed; /* default 0: read-only                       */
    uint8_t tx_allowed;   /* default 0: TX/PA hazards refused            */
    f5288_confirm_fn confirm;
    void *confirm_user;
} f5288_policy_t;

typedef struct {
    const f5288_port_t *port;
    uint8_t chip; /* 7-bit chip address (pins ADD3..0) */
    f5288_policy_t policy;
    uint32_t writes_sent;
    f5288_assessment_t last;  /* assessment of the last write attempt      */
    f5288_frame_t last_frame; /* refused frame (or first frame) of the last
                                 write attempt - for logs of blocked writes */
} f5288_dev_t;

/* Initialise; policy is read-only with TX off. */
int f5288_init(f5288_dev_t *dev, const f5288_port_t *port, uint8_t chip);

/* ---- reads (LCL_REG_RD / LCL_LUT_RD only) ------------------------------ */
int f5288_read_reg(f5288_dev_t *dev, uint8_t reg, uint16_t *value);
int f5288_read_lut(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                   uint16_t *value);
int f5288_chip_id(f5288_dev_t *dev, uint16_t *id);
/* ID_CLASS = 0 (beamformer) and ID_FREQ = 1 (28 GHz): 0x1xxx, not 0x0000/0xFFFF.
 * Datasheet default 0x1300; the tested EVB reads 0x1421 (8.7). */
int f5288_chip_id_ok(uint16_t id);

/* ---- single write path -------------------------------------------------- */
int f5288_write_frames(f5288_dev_t *dev, const f5288_frame_t *frames, size_t n);

/* ---- writes (all via f5288_write_frames) -------------------------------- */
int f5288_write_reg(f5288_dev_t *dev, uint8_t reg, uint16_t value, int latch);
/* subarray < 0: no sub-array enable */
int f5288_write_reg_global(f5288_dev_t *dev, uint8_t reg, uint16_t value, int latch,
                           int subarray);
int f5288_write_lut(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                    uint16_t value);
int f5288_write_lut_global(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                           uint16_t value);
/* One LUT beam state = 4 channel words (5.2, Table 1), one confirmation. */
int f5288_write_lut_entry(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr,
                          const uint16_t words[4]);
/* Fast beam steering (7.1.7).  tx = 1 also enables TX -> needs tx_allowed. */
int f5288_beam_steer(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr, int tx, int latch);
int f5288_beam_steer_global(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr, int tx,
                            int latch, int toggle_en, int subarray);

/* Read-modify-write: new = (old & ~mask) | (value & mask).  For CTRL_CFG the
 * write-only bits outside mask are written as 0 (their read-back is not
 * meaningful).  new_value may be NULL. */
int f5288_modify_reg(f5288_dev_t *dev, uint8_t reg, uint16_t mask, uint16_t value, int latch,
                     uint16_t *new_value);

/* ---- pins (6.1, 6.2, 6.5) ---------------------------------------------- */
int f5288_strobe(f5288_dev_t *dev);
int f5288_pin_write(f5288_dev_t *dev, f5288_pin_t pin, int level);

/* ---- channel helpers (6.3, 6.4, 8.51-8.58) ----------------------------- */
typedef struct {
    uint16_t raw;
    uint8_t phase_code; /* 0..63, x 5.625 deg */
    uint8_t corr;       /* process correction bits */
    uint8_t gain_code;  /* VGA code, 255 = max gain */
} f5288_chan_t;

int f5288_get_channel(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int tx,
                      f5288_chan_t *out);
/* Keeps the current process-correction bits (like device.py set_channel). */
int f5288_set_channel(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int tx,
                      uint8_t phase_code, uint8_t gain_code, int latch);
/* CTRL_CFG V_EN / H_EN (8.1) */
int f5288_set_pol_enable(f5288_dev_t *dev, uint8_t pol, int enable);
/* VLUT/HLUT Vn_EN / Hn_EN (8.2/8.3).  NOTE: writing VLUT/HLUT reloads the
 * SET buffers from the LUT at the current pointer (8.2). */
int f5288_set_channel_enable(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int enable);
/* CTRL_CFG V_TRn / H_TRn (8.1): tx = 1 is a TX hazard */
int f5288_set_trx(f5288_dev_t *dev, uint8_t pol, int tx);

/* ---- bias / standby (read-only) --------------------------------------- */
/* MBIAS.MBIAS_EN (reg 0x05 bit 0, datasheet 8.4).  Power-on value on the EVB
 * is 0x8090 (bias OFF); the recommended value 0x8093 turns it on. */
int f5288_bias_enabled(f5288_dev_t *dev, int *on);
/* "Standby" as used by the datasheet 5.1 temperature calibration: master
 * bias enabled and all RF channels disabled.  A polarization counts as
 * active when its CTRL_CFG V_EN/H_EN (8.1) is set AND any block enable of
 * ENV/ENH (8.29/8.40: TX bits 12:8, RX bits 3:0) is set.  Reads only. */
int f5288_standby(f5288_dev_t *dev, int *standby);
/* Is polarization pol transmitting?  Read-only: CTRL_CFG V_EN/H_EN = 1 and
 * V_TRn/H_TRn = 1 (TX) (8.1) and any ENV/ENH TX block enable (bits 12:8,
 * 8.29/8.40) set.  The TX power detectors (5.1.1/5.1.2) measure TX output
 * power, so a PDET read is meaningless when this is 0. */
int f5288_pol_transmitting(f5288_dev_t *dev, uint8_t pol, int *on);

/* Worst-case ADC conversion time in microseconds for nch selected channels,
 * computed from ADC_CLK (reg 0x0E, 8.13) and 16 ADC clocks per digitization
 * (5.1.1): 2^AVG x 16 x (HIGH+1 + LOW+1) x (BASE_CLK_CTRL+1) / 60 MHz.
 * E.g. 0x6B30 (recommended, 64x averaging): 1024 us per channel. */
uint32_t f5288_adc_conv_us(uint16_t adc_clk, unsigned nch);

/* ---- sensors (datasheet 5.1.1-5.1.4) ------------------------------------
 * Both first read MBIAS (0x05): with MBIAS_EN = 0 they return
 * F5288_ERR_BIAS_OFF without writing anything (datasheet 5.1: the sensors
 * are read with the master bias enabled; otherwise the ADC saturates).
 * They need register writes (writes_armed) but never touch TX bits.  The
 * previous values of 0x06, 0x07, 0x0B, 0x0C, 0x0D are restored afterwards. */
/* Sequence: ADC_CTRL <- 0, sensor enables, ~1 ms settle, channel select +
 * START, then the port's delay_us for 2 x f5288_adc_conv_us() + 200 us,
 * read the results, restore (ADC_CTRL with START cleared).
 * REQUIRES port.delay_us to be a real delay (not NULL / no-op): DONE is a
 * per-channel bit (cleared by START, set when the conversion ends; the old
 * VALUE stays visible meanwhile), so the wait + DONE check guarantees a
 * finished conversion.  Returns F5288_ERR_ADC_NODATA for DONE=1, VALUE=0;
 * F5288_ERR_ARG if the port has no delay_us. */
/* 5.1.4: core temperature sensor raw ADC code (10 bit) */
int f5288_read_temp_code(f5288_dev_t *dev, uint16_t *code);
/* 5.1.1-5.1.3: TX power detectors; pol_mask bit0 = V, bit1 = H.
 * codes[0..3] = PD_V1..4, codes[4..7] = PD_H1..4 (unselected left 0). */
int f5288_read_pdet_codes(f5288_dev_t *dev, uint8_t pol_mask, uint16_t codes[8]);

#ifdef __cplusplus
}
#endif
#endif
