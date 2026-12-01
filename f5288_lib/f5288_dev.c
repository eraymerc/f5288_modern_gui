/*
 * f5288_dev.c - see f5288_dev.h.  Mirrors eval_board/f5288/device.py.
 */
#include "f5288_dev.h"

int f5288_init(f5288_dev_t *dev, const f5288_port_t *port, uint8_t chip)
{
    if (dev == NULL || port == NULL || port->spi_xfer == NULL || chip > F5288_CHIP_ADDR_MAX)
        return F5288_ERR_ARG;
    dev->port = port;
    dev->chip = chip;
    dev->policy.writes_armed = 0;
    dev->policy.tx_allowed = 0;
    dev->policy.confirm = NULL;
    dev->policy.confirm_user = NULL;
    dev->writes_sent = 0;
    f5288_assess(NULL, 0, &dev->last);
    dev->last.forbidden = 0;
    dev->last.cls = F5288_CLASS_READ;
    dev->last_frame.len = 0;
    return F5288_OK;
}

static void delay(f5288_dev_t *dev, uint32_t us)
{
    if (dev->port->delay_us) dev->port->delay_us(dev->port->ctx, us);
}

/* ------------------------------------------------------------------ reads */

static int xfer_read(f5288_dev_t *dev, const uint8_t *tx, uint16_t *value)
{
    uint8_t rx[5] = {0, 0, 0, 0, 0};
    /* defensive: this helper only ever sends read modes */
    if (!f5288_is_read_mode(f5288_frame_mode(tx, 5))) return F5288_ERR_ARG;
    if (dev->port->spi_xfer(dev->port->ctx, tx, rx, 5) < 0) return F5288_ERR_IO;
    return f5288_parse_read(rx, 5, value);
}

int f5288_read_reg(f5288_dev_t *dev, uint8_t reg, uint16_t *value)
{
    uint8_t f[5];
    if (f5288_lcl_reg_rd(f, dev->chip, reg) < 0) return F5288_ERR_ARG;
    return xfer_read(dev, f, value);
}

int f5288_read_lut(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                   uint16_t *value)
{
    uint8_t f[5];
    if (f5288_lcl_lut_rd(f, dev->chip, channel, pol, lut_addr) < 0) return F5288_ERR_ARG;
    return xfer_read(dev, f, value);
}

int f5288_chip_id(f5288_dev_t *dev, uint16_t *id)
{
    return f5288_read_reg(dev, F5288_REG_CHIP_ID, id);
}

int f5288_chip_id_ok(uint16_t id)
{
    return (id >> 12) == 0x1 && id != 0x0000 && id != 0xFFFF;
}

/* ------------------------------------------------------- single write path */

int f5288_write_frames(f5288_dev_t *dev, const f5288_frame_t *frames, size_t n)
{
    f5288_assessment_t agg, a;
    size_t i;
    if (n == 0) return F5288_OK;
    if (frames == NULL) return F5288_ERR_ARG;
    dev->last_frame = frames[0];
    /* 1. hardware lock: nothing is classified, confirmed or sent */
    if (!dev->policy.writes_armed) {
        f5288_assess(frames[0].b, frames[0].len, &dev->last);
        return F5288_ERR_LOCKED;
    }
    /* 2.-4. classify every frame first */
    for (i = 0; i < n; i++) {
        f5288_assess(frames[i].b, frames[i].len, &a);
        if (i == 0) agg = a;
        else f5288_assess_merge(&agg, &a);
        if (a.cls == F5288_CLASS_FORBIDDEN) {
            dev->last = a;
            dev->last_frame = frames[i];
            return F5288_ERR_FORBIDDEN;
        }
        if (a.cls == F5288_CLASS_TX && !dev->policy.tx_allowed) {
            dev->last = a;
            dev->last_frame = frames[i];
            return F5288_ERR_TX;
        }
    }
    dev->last = agg;
    /* 5. one confirmation for the batch */
    if (dev->policy.confirm != NULL &&
        !dev->policy.confirm(dev->policy.confirm_user, frames, n, &agg))
        return F5288_ERR_CANCELLED;
    /* 6. send */
    for (i = 0; i < n; i++) {
        if (dev->port->spi_xfer(dev->port->ctx, frames[i].b, NULL, frames[i].len) < 0)
            return F5288_ERR_IO;
        dev->writes_sent++;
    }
    return F5288_OK;
}

static int write_one(f5288_dev_t *dev, const uint8_t *b, int len)
{
    f5288_frame_t f;
    int i;
    if (len < 0) return len;
    for (i = 0; i < len; i++) f.b[i] = b[i];
    f.len = (uint8_t)len;
    return f5288_write_frames(dev, &f, 1);
}

int f5288_write_reg(f5288_dev_t *dev, uint8_t reg, uint16_t value, int latch)
{
    uint8_t b[5];
    return write_one(dev, b, f5288_lcl_reg_wr(b, dev->chip, reg, value, latch));
}

int f5288_write_reg_global(f5288_dev_t *dev, uint8_t reg, uint16_t value, int latch,
                           int subarray)
{
    uint8_t b[5];
    int se = subarray >= 0;
    return write_one(dev, b, f5288_gbl_reg_wr(b, reg, value, latch, se,
                                              (uint8_t)(se ? subarray : 0)));
}

int f5288_write_lut(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                    uint16_t value)
{
    uint8_t b[5];
    return write_one(dev, b, f5288_lcl_lut_wr(b, dev->chip, channel, pol, lut_addr, value));
}

int f5288_write_lut_global(f5288_dev_t *dev, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                           uint16_t value)
{
    uint8_t b[5];
    return write_one(dev, b, f5288_gbl_lut_wr(b, channel, pol, lut_addr, value));
}

int f5288_write_lut_entry(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr,
                          const uint16_t words[4])
{
    f5288_frame_t f[4];
    uint8_t ch;
    for (ch = 1; ch <= 4; ch++) {
        int n = f5288_lcl_lut_wr(f[ch - 1].b, dev->chip, ch, pol, lut_addr, words[ch - 1]);
        if (n < 0) return n;
        f[ch - 1].len = (uint8_t)n;
    }
    return f5288_write_frames(dev, f, 4);
}

int f5288_beam_steer(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr, int tx, int latch)
{
    uint8_t b[5];
    return write_one(dev, b, f5288_lcl_fst_bm_str(b, dev->chip, pol, lut_addr, tx, latch));
}

int f5288_beam_steer_global(f5288_dev_t *dev, uint8_t pol, uint16_t lut_addr, int tx,
                            int latch, int toggle_en, int subarray)
{
    uint8_t b[5];
    int se = subarray >= 0;
    return write_one(dev, b, f5288_gbl_fst_bm_str(b, pol, lut_addr, tx, latch, toggle_en, se,
                                                  (uint8_t)(se ? subarray : 0)));
}

int f5288_modify_reg(f5288_dev_t *dev, uint8_t reg, uint16_t mask, uint16_t value, int latch,
                     uint16_t *new_value)
{
    uint16_t old, v;
    const f5288_reg_t *r = f5288_reg_by_offset(reg);
    int rc;
    if (r == NULL) return F5288_ERR_ARG;
    rc = f5288_read_reg(dev, reg, &old);
    if (rc < 0) return rc;
    old = (uint16_t)(old & ~f5288_reg_wo_mask(r)); /* WO read-back meaningless */
    v = (uint16_t)((old & ~mask) | (value & mask));
    if (new_value) *new_value = v;
    return f5288_write_reg(dev, reg, v, latch);
}

/* ------------------------------------------------------------------- pins */

static int pin_action(f5288_dev_t *dev, f5288_assessment_t *a, f5288_pin_t pin, int level)
{
    if (!dev->policy.writes_armed) return F5288_ERR_LOCKED;
    if (a->cls == F5288_CLASS_TX && !dev->policy.tx_allowed) return F5288_ERR_TX;
    if (dev->port->gpio_set == NULL) return F5288_ERR_NOPIN;
    if (dev->policy.confirm != NULL && !dev->policy.confirm(dev->policy.confirm_user, NULL, 0, a))
        return F5288_ERR_CANCELLED;
    if (dev->port->gpio_set(dev->port->ctx, pin, level) < 0) return F5288_ERR_IO;
    return F5288_OK;
}

int f5288_strobe(f5288_dev_t *dev)
{
    uint16_t cfg;
    int prog = -1, rc;
    if (f5288_read_reg(dev, F5288_REG_CTRL_CFG, &cfg) == F5288_OK) prog = (cfg >> 4) & 0x7;
    f5288_assess_strobe(prog, &dev->last);
    rc = pin_action(dev, &dev->last, F5288_PIN_STRB, 1);
    if (rc < 0) return rc;
    if (dev->port->gpio_set(dev->port->ctx, F5288_PIN_STRB, 0) < 0) return F5288_ERR_IO;
    dev->writes_sent++;
    return F5288_OK;
}

int f5288_pin_write(f5288_dev_t *dev, f5288_pin_t pin, int level)
{
    int rc;
    if (pin == F5288_PIN_STRB) return F5288_ERR_ARG; /* use f5288_strobe */
    f5288_assess_strobe(0, &dev->last);              /* clears to a plain write */
    dev->last.action = F5288_ACT_PIN;
    dev->last.strobe_prog = -1;
    dev->last.pin = (int8_t)pin;
    dev->last.level = (int8_t)(level ? 1 : 0);
    rc = pin_action(dev, &dev->last, pin, level ? 1 : 0);
    if (rc == F5288_OK) dev->writes_sent++;
    return rc;
}

/* --------------------------------------------------------------- channels */

int f5288_get_channel(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int tx,
                      f5288_chan_t *out)
{
    int off = f5288_set_reg_offset(pol, channel, tx);
    uint16_t v;
    int rc;
    uint8_t pb;
    if (off < 0) return F5288_ERR_ARG;
    rc = f5288_read_reg(dev, (uint8_t)off, &v);
    if (rc < 0) return rc;
    pb = (uint8_t)(v >> 8);
    out->raw = v;
    out->gain_code = (uint8_t)v;
    out->phase_code = tx ? f5288_tx_phase_code(pb) : f5288_rx_phase_code(pb);
    out->corr = tx ? f5288_tx_phase_corr(pb) : f5288_rx_phase_corr(pb);
    return F5288_OK;
}

int f5288_set_channel(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int tx,
                      uint8_t phase_code, uint8_t gain_code, int latch)
{
    f5288_chan_t cur;
    uint8_t pb;
    int rc;
    if (phase_code > 63) return F5288_ERR_ARG;
    rc = f5288_get_channel(dev, pol, channel, tx, &cur);
    if (rc < 0) return rc;
    pb = tx ? f5288_tx_phase_byte(phase_code, cur.corr) : f5288_rx_phase_byte(phase_code, cur.corr);
    return f5288_write_reg(dev, (uint8_t)f5288_set_reg_offset(pol, channel, tx),
                           f5288_set_word(pb, gain_code), latch);
}

int f5288_set_pol_enable(f5288_dev_t *dev, uint8_t pol, int enable)
{
    uint16_t bit = (uint16_t)(pol == F5288_POL_V ? 0x0001 : 0x0002);
    if (pol > 1) return F5288_ERR_ARG;
    return f5288_modify_reg(dev, F5288_REG_CTRL_CFG, bit, enable ? bit : 0, 1, NULL);
}

int f5288_set_channel_enable(f5288_dev_t *dev, uint8_t pol, uint8_t channel, int enable)
{
    uint16_t bit;
    if (pol > 1 || channel < 1 || channel > 4) return F5288_ERR_ARG;
    bit = (uint16_t)(1u << (channel - 1));
    return f5288_modify_reg(dev, pol == F5288_POL_V ? F5288_REG_VLUT : F5288_REG_HLUT, bit,
                            enable ? bit : 0, 1, NULL);
}

int f5288_set_trx(f5288_dev_t *dev, uint8_t pol, int tx)
{
    uint16_t bit = (uint16_t)(pol == F5288_POL_V ? 0x0004 : 0x0008);
    if (pol > 1) return F5288_ERR_ARG;
    return f5288_modify_reg(dev, F5288_REG_CTRL_CFG, bit, tx ? bit : 0, 1, NULL);
}

/* ---------------------------------------------------------------- sensors */

static const uint8_t k_sens_regs[5] = {
    F5288_REG_SENS_EN, F5288_REG_SENS_CTRL, F5288_REG_ADC_SEL1, F5288_REG_ADC_SEL2,
    F5288_REG_ADC_CTRL
};

static int sens_save(f5288_dev_t *dev, uint16_t saved[5])
{
    int i, rc;
    for (i = 0; i < 5; i++) {
        rc = f5288_read_reg(dev, k_sens_regs[i], &saved[i]);
        if (rc < 0) return rc;
    }
    return F5288_OK;
}

static int sens_restore(f5288_dev_t *dev, const uint16_t saved[5])
{
    /* ADC_CTRL first (stop the oscillator), then the rest.  ADC_CTRL is
     * restored with ADC_START cleared, so the next measurement always gets a
     * 0 -> 1 START edge (F3). */
    static const uint8_t order[5] = {4, 0, 1, 2, 3};
    f5288_frame_t f[5];
    int i, n;
    for (i = 0; i < 5; i++) {
        uint8_t k = order[i];
        uint16_t v = saved[k];
        if (k == 4) v = (uint16_t)(v & ~0x0001u);
        n = f5288_lcl_reg_wr(f[i].b, dev->chip, k_sens_regs[k], v, 1);
        if (n < 0) return n;
        f[i].len = (uint8_t)n;
    }
    return f5288_write_frames(dev, f, 5);
}

static int build_writes(f5288_dev_t *dev, f5288_frame_t *f, const uint8_t *regs,
                        const uint16_t *vals, int n)
{
    int i, len;
    for (i = 0; i < n; i++) {
        len = f5288_lcl_reg_wr(f[i].b, dev->chip, regs[i], vals[i], 1);
        if (len < 0) return len;
        f[i].len = (uint8_t)len;
    }
    return F5288_OK;
}

static unsigned popcount16(uint16_t v)
{
    unsigned n = 0;
    while (v) {
        n += v & 1u;
        v = (uint16_t)(v >> 1);
    }
    return n;
}

uint32_t f5288_adc_conv_us(uint16_t adc_clk, unsigned nch)
{
    /* ADC_CLK (8.13): [14:12] ADC_AVG (0 none, 1-6 = 2^N, 7 = 2^6),
     * [11:8] BASE_CLK_CTRL N (BASE = OSC/(N+1)), [7:4] HIGH, [3:0] LOW
     * (ADC clock = (HIGH+1 + LOW+1) BASE periods).  16 ADC clocks per
     * digitization (5.1.1 note).  Worst case OSC = 60 MHz (8.13; 8.12 says
     * 80 MHz for OSC_FREQ = 0, which is faster).  32-bit integer only:
     * max 64*16*32*16*32 = 16.8e6 cycles. */
    uint32_t avg = (adc_clk >> 12) & 7u, n = (adc_clk >> 8) & 0xFu;
    uint32_t hi = (adc_clk >> 4) & 0xFu, lo = adc_clk & 0xFu;
    uint32_t samples = 1u << (avg == 7u ? 6u : avg);
    uint32_t cycles;
    if (nch == 0) nch = 1;
    if (nch > 32) nch = 32;
    cycles = samples * 16u * (hi + lo + 2u) * (n + 1u) * nch;
    return (cycles + 59u) / 60u;
}

/* Read an ADC result after the conversion time has elapsed.  DONE (bit 10,
 * 8.59) is per channel (controlled ADC test 2026-12-01): a START edge clears
 * it on the selected result registers only, which keep showing the
 * PREVIOUS value until DONE returns to 1 (~1 ms at 80 MHz / ADC_CLK
 * 0x6B30).  So: wait the computed time first (F1), then require DONE=1
 * (a short extra poll), never return a value with DONE=0.  DONE=1 with
 * VALUE=0 is reported by the callers as F5288_ERR_ADC_NODATA (F2). */
static int adc_wait(f5288_dev_t *dev, uint8_t reg, uint16_t *value)
{
    int tries, rc;
    for (tries = 0; tries < 10; tries++) {
        rc = f5288_read_reg(dev, reg, value);
        if (rc < 0) return rc;
        if (*value & 0x0400) return F5288_OK;
        delay(dev, 100);
    }
    return F5288_ERR_TIMEOUT;
}

/* One sensor measurement (5.1.1-5.1.4), shared by temperature and PDET:
 *   1. ADC_CTRL <- 0 (guaranteed START 0->1 edge, F3) and the sensor
 *      enables (0x06 / 0x07),
 *   2. ~1 ms for the sensor / detector bias to settle (F4),
 *   3. channel select (0x0B / 0x0C) and ADC_CTRL <- 0x0081 (OSC_EN | START),
 *   4. wait 2 x the conversion time computed from ADC_CLK + 200 us (F1),
 *   5. caller reads the results, then sens_restore(). */
#define F5288_SENSOR_SETTLE_US 1000u

static int adc_start(f5288_dev_t *dev, const uint8_t *en_regs, const uint16_t *en_vals, int n_en,
                     uint8_t sel_reg, uint16_t sel_val, unsigned nch)
{
    f5288_frame_t f[4];
    uint8_t r[3];
    uint16_t v[3], clk;
    int rc, i;
    rc = f5288_read_reg(dev, F5288_REG_ADC_CLK, &clk);
    if (rc < 0) return rc;
    r[0] = F5288_REG_ADC_CTRL;
    v[0] = 0x0000;
    for (i = 0; i < n_en; i++) {
        r[1 + i] = en_regs[i];
        v[1 + i] = en_vals[i];
    }
    rc = build_writes(dev, f, r, v, 1 + n_en);
    if (rc < 0) return rc;
    rc = f5288_write_frames(dev, f, (size_t)(1 + n_en));
    if (rc < 0) return rc;
    delay(dev, F5288_SENSOR_SETTLE_US);
    r[0] = sel_reg;
    v[0] = sel_val;
    r[1] = F5288_REG_ADC_CTRL;
    v[1] = 0x0081;
    rc = build_writes(dev, f, r, v, 2);
    if (rc < 0) return rc;
    rc = f5288_write_frames(dev, f, 2);
    if (rc < 0) return rc;
    delay(dev, 2u * f5288_adc_conv_us(clk, nch) + 200u);
    return F5288_OK;
}

int f5288_bias_enabled(f5288_dev_t *dev, int *on)
{
    uint16_t v;
    int rc = f5288_read_reg(dev, F5288_REG_MBIAS, &v);
    if (rc < 0) return rc;
    *on = (v & 0x0001) ? 1 : 0; /* MBIAS_EN, 8.4 */
    return F5288_OK;
}

int f5288_standby(f5288_dev_t *dev, int *standby)
{
    uint16_t cfg, en[2];
    int bias, rc, p;
    rc = f5288_bias_enabled(dev, &bias);
    if (rc < 0) return rc;
    if ((rc = f5288_read_reg(dev, F5288_REG_CTRL_CFG, &cfg)) < 0) return rc;
    if ((rc = f5288_read_reg(dev, F5288_REG_ENV, &en[0])) < 0) return rc;
    if ((rc = f5288_read_reg(dev, F5288_REG_ENH, &en[1])) < 0) return rc;
    *standby = bias;
    for (p = 0; p < 2; p++) {
        /* CTRL_CFG bit 0 = V_EN, bit 1 = H_EN (8.1); ENx 12:8 TX, 3:0 RX */
        if ((cfg & (1u << p)) && (en[p] & 0x1F0F)) *standby = 0;
    }
    return F5288_OK;
}

int f5288_pol_transmitting(f5288_dev_t *dev, uint8_t pol, int *on)
{
    uint16_t cfg, en;
    int rc;
    if (pol > 1) return F5288_ERR_ARG;
    if ((rc = f5288_read_reg(dev, F5288_REG_CTRL_CFG, &cfg)) < 0) return rc;
    if ((rc = f5288_read_reg(dev, pol == F5288_POL_V ? F5288_REG_ENV : F5288_REG_ENH, &en)) < 0)
        return rc;
    *on = (cfg & (1u << pol)) && (cfg & (0x4u << pol)) && (en & 0x1F00u);
    return F5288_OK;
}

static int sensor_precheck(f5288_dev_t *dev)
{
    int on = 0;
    int rc = f5288_bias_enabled(dev, &on); /* read-only: nothing written with bias off */
    if (rc < 0) return rc;
    if (!on) return F5288_ERR_BIAS_OFF;
    if (!dev->policy.writes_armed) return F5288_ERR_LOCKED;
    if (dev->port->delay_us == NULL) return F5288_ERR_ARG; /* a real delay is required */
    return F5288_OK;
}

int f5288_read_temp_code(f5288_dev_t *dev, uint16_t *code)
{
    /* 5.1.4: 0x06 <- 0x1100 (TSENS_EN, core sensor), 0x0B <- 0x0001
     * (TSENSE_CORE), 0x0D <- 0x0081, read 0x70 [9:0]; afterwards the
     * previous register values are restored (datasheet: 0x0D <- 0, 0x06 <- 0). */
    static const uint8_t en_r[1] = {F5288_REG_SENS_EN};
    static const uint16_t en_v[1] = {0x1100};
    uint16_t saved[5], v = 0;
    int rc, rc2;
    rc = sensor_precheck(dev);
    if (rc < 0) return rc;
    rc = sens_save(dev, saved);
    if (rc < 0) return rc;
    rc = adc_start(dev, en_r, en_v, 1, F5288_REG_ADC_SEL1, 0x0001, 1);
    if (rc == F5288_OK) rc = adc_wait(dev, F5288_REG_TSENSE_CORE, &v); /* read BEFORE restore */
    rc2 = sens_restore(dev, saved);
    if (rc < 0) return rc;
    if ((v & 0x03FF) == 0) return F5288_ERR_ADC_NODATA; /* DONE=1, VALUE=0 (F2) */
    *code = (uint16_t)(v & 0x03FF);
    return rc2;
}

int f5288_read_pdet_codes(f5288_dev_t *dev, uint8_t pol_mask, uint16_t codes[8])
{
    /* 5.1.1-5.1.3: 0x07 <- 0x0632 (PD bias), 0x06 <- PDET enables,
     * 0x0C <- PD|PDREF select (8 channels per polarization), 0x0D <- 0x0081,
     * read 0x60..0x67 [9:0], then restore. */
    uint8_t en_r[2] = {F5288_REG_SENS_CTRL, F5288_REG_SENS_EN};
    uint16_t en_v[2] = {0x0632, 0};
    uint16_t saved[5], v, sel = 0;
    int rc, rc2, i, nonzero = 0;
    if (pol_mask == 0 || pol_mask > 3) return F5288_ERR_ARG;
    rc = sensor_precheck(dev);
    if (rc < 0) return rc;
    if (pol_mask & 1) {
        en_v[1] |= 0x000F;
        sel |= 0x0F0F;
    }
    if (pol_mask & 2) {
        en_v[1] |= 0x00F0;
        sel |= 0xF0F0;
    }
    for (i = 0; i < 8; i++) codes[i] = 0;
    rc = sens_save(dev, saved);
    if (rc < 0) return rc;
    rc = adc_start(dev, en_r, en_v, 2, F5288_REG_ADC_SEL2, sel, popcount16(sel));
    for (i = 0; i < 8 && rc == F5288_OK; i++) {
        if (!((i < 4) ? (pol_mask & 1) : (pol_mask & 2))) continue;
        rc = adc_wait(dev, (uint8_t)(F5288_REG_ADC_DATA0 + i), &v);
        if (rc == F5288_OK) {
            codes[i] = (uint16_t)(v & 0x03FF);
            if (codes[i]) nonzero = 1;
        }
    }
    rc2 = sens_restore(dev, saved);
    if (rc < 0) return rc;
    if (!nonzero) return F5288_ERR_ADC_NODATA; /* every selected PD: DONE=1, VALUE=0 */
    return rc2;
}
