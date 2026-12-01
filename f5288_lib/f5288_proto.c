/*
 * f5288_proto.c - see f5288_proto.h.  Datasheet Rev 2.00 section 7.1.
 * Mirrors eval_board/f5288/protocol.py byte for byte.
 */
#include "f5288_proto.h"

const char *f5288_strerror(int err)
{
    switch (err) {
    case F5288_OK: return "ok";
    case F5288_ERR_ARG: return "argument out of range";
    case F5288_ERR_LEN: return "bad frame length";
    case F5288_ERR_LOCKED: return "writes not armed (read-only)";
    case F5288_ERR_TX: return "TX/PA not allowed by user";
    case F5288_ERR_FORBIDDEN: return "forbidden (OTP_PROG/IO_TEST/SCAN_MODE/SHIFTREG_ADDR_PROG)";
    case F5288_ERR_CANCELLED: return "cancelled by user";
    case F5288_ERR_IO: return "I/O error";
    case F5288_ERR_NOPIN: return "pin not available";
    case F5288_ERR_TIMEOUT: return "timeout";
    case F5288_ERR_BIAS_OFF: return "master bias off (MBIAS 0x05 bit 0 = 0)";
    case F5288_ERR_ADC_NODATA: return "no valid ADC conversion (DONE=1, VALUE=0)";
    default: return "unknown error";
    }
}

/* Table 12 + 7.1.x figure lengths */
static const uint8_t k_len[8] = {
    5, /* LCL_REG_RD     7.1.1 */
    5, /* LCL_REG_WR     7.1.2 */
    4, /* GBL_LUT_WR     7.1.6 */
    4, /* GBL_REG_WR     7.1.3 */
    3, /* GBL_FST_BM_STR 7.1.8 */
    3, /* LCL_FST_BM_STR 7.1.7 */
    5, /* LCL_LUT_WR     7.1.5 */
    5  /* LCL_LUT_RD     7.1.4 */
};

static const char *const k_names[8] = {
    "LCL_REG_RD", "LCL_REG_WR", "GBL_LUT_WR", "GBL_REG_WR",
    "GBL_FST_BM_STR", "LCL_FST_BM_STR", "LCL_LUT_WR", "LCL_LUT_RD"
};

int f5288_frame_len(f5288_mode_t mode)
{
    if ((unsigned)mode > 7u) return F5288_ERR_ARG;
    return k_len[mode];
}

int f5288_frame_mode(const uint8_t *frame, size_t len)
{
    if (frame == NULL || len == 0) return -1;
    return (frame[0] >> 5) & 0x7;
}

int f5288_is_read_mode(int mode)
{
    return mode == F5288_LCL_REG_RD || mode == F5288_LCL_LUT_RD;
}

const char *f5288_mode_name(int mode)
{
    if (mode < 0 || mode > 7) return "?";
    return k_names[mode];
}

/* "00b = 1 ... 11b = 4" (Table 1): channel 1..4 -> CH[1:0] = channel-1 */
static int lut_b1(uint8_t mode, uint8_t channel, uint8_t pol, uint16_t lut_addr, uint8_t *b1)
{
    if (channel < 1 || channel > 4 || pol > 1 || lut_addr > F5288_LUT_ADDR_MAX)
        return F5288_ERR_ARG;
    *b1 = (uint8_t)((mode << 5) | ((channel - 1u) << 3) | (pol << 2) | ((lut_addr >> 8) & 0x3));
    return F5288_OK;
}

int f5288_lcl_reg_rd(uint8_t *out, uint8_t chip, uint8_t reg)
{
    if (chip > F5288_CHIP_ADDR_MAX || reg > F5288_REG_ADDR_MAX) return F5288_ERR_ARG;
    out[0] = (uint8_t)(F5288_LCL_REG_RD << 5);
    out[1] = chip;
    out[2] = reg;
    out[3] = 0;
    out[4] = 0;
    return 5;
}

int f5288_lcl_reg_wr(uint8_t *out, uint8_t chip, uint8_t reg, uint16_t data, int latch)
{
    if (chip > F5288_CHIP_ADDR_MAX || reg > F5288_REG_ADDR_MAX) return F5288_ERR_ARG;
    out[0] = (uint8_t)((F5288_LCL_REG_WR << 5) | ((latch ? 1u : 0u) << 3));
    out[1] = chip;
    out[2] = reg;
    out[3] = (uint8_t)(data >> 8);
    out[4] = (uint8_t)data;
    return 5;
}

int f5288_gbl_reg_wr(uint8_t *out, uint8_t reg, uint16_t data, int latch,
                     int subarray_en, uint8_t subarray)
{
    if (reg > F5288_REG_ADDR_MAX || subarray > F5288_SUBARRAY_MAX) return F5288_ERR_ARG;
    out[0] = (uint8_t)((F5288_GBL_REG_WR << 5) | ((latch ? 1u : 0u) << 4) |
                       ((subarray_en ? 1u : 0u) << 3) | subarray);
    out[1] = reg;
    out[2] = (uint8_t)(data >> 8);
    out[3] = (uint8_t)data;
    return 4;
}

int f5288_lcl_lut_rd(uint8_t *out, uint8_t chip, uint8_t channel, uint8_t pol,
                     uint16_t lut_addr)
{
    uint8_t b1;
    if (chip > F5288_CHIP_ADDR_MAX) return F5288_ERR_ARG;
    if (lut_b1(F5288_LCL_LUT_RD, channel, pol, lut_addr, &b1) != F5288_OK) return F5288_ERR_ARG;
    out[0] = b1;
    out[1] = chip;
    out[2] = (uint8_t)lut_addr;
    out[3] = 0;
    out[4] = 0;
    return 5;
}

int f5288_lcl_lut_wr(uint8_t *out, uint8_t chip, uint8_t channel, uint8_t pol,
                     uint16_t lut_addr, uint16_t data)
{
    uint8_t b1;
    if (chip > F5288_CHIP_ADDR_MAX) return F5288_ERR_ARG;
    if (lut_b1(F5288_LCL_LUT_WR, channel, pol, lut_addr, &b1) != F5288_OK) return F5288_ERR_ARG;
    out[0] = b1;
    out[1] = chip;
    out[2] = (uint8_t)lut_addr;
    out[3] = (uint8_t)(data >> 8);
    out[4] = (uint8_t)data;
    return 5;
}

int f5288_gbl_lut_wr(uint8_t *out, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                     uint16_t data)
{
    uint8_t b1;
    if (lut_b1(F5288_GBL_LUT_WR, channel, pol, lut_addr, &b1) != F5288_OK) return F5288_ERR_ARG;
    out[0] = b1;
    out[1] = (uint8_t)lut_addr;
    out[2] = (uint8_t)(data >> 8);
    out[3] = (uint8_t)data;
    return 4;
}

int f5288_lcl_fst_bm_str(uint8_t *out, uint8_t chip, uint8_t pol, uint16_t lut_addr,
                         int tx, int latch)
{
    if (chip > F5288_CHIP_ADDR_MAX || pol > 1 || lut_addr > F5288_LUT_ADDR_MAX)
        return F5288_ERR_ARG;
    out[0] = (uint8_t)((F5288_LCL_FST_BM_STR << 5) | (pol << 4) |
                       (((lut_addr >> 7) & 0x7) << 1) | (latch ? 1u : 0u));
    out[1] = (uint8_t)(((tx ? 1u : 0u) << 7) | chip);
    out[2] = (uint8_t)((lut_addr & 0x7F) << 1);
    return 3;
}

int f5288_gbl_fst_bm_str(uint8_t *out, uint8_t pol, uint16_t lut_addr, int tx, int latch,
                         int toggle_en, int subarray_en, uint8_t subarray)
{
    if (pol > 1 || lut_addr > F5288_LUT_ADDR_MAX || subarray > F5288_SUBARRAY_MAX)
        return F5288_ERR_ARG;
    /* Table 20 is authoritative: byte-1 bit 1 is SA1 (Figure 58 says LATCH). */
    out[0] = (uint8_t)((F5288_GBL_FST_BM_STR << 5) | ((toggle_en ? 1u : 0u) << 4) |
                       ((subarray_en ? 1u : 0u) << 3) | subarray);
    out[1] = (uint8_t)((pol << 7) | ((tx ? 1u : 0u) << 6) | ((latch ? 1u : 0u) << 5) |
                       ((lut_addr >> 7) & 0x7));
    out[2] = (uint8_t)((lut_addr & 0x7F) << 1);
    return 3;
}

int f5288_parse_read(const uint8_t *rx, size_t len, uint16_t *value)
{
    /* Bytes 1..3 undefined (SDO high-Z while the command shifts in). */
    if (rx == NULL || len != 5) return F5288_ERR_LEN;
    *value = (uint16_t)((rx[3] << 8) | rx[4]);
    return F5288_OK;
}

int f5288_decode(const uint8_t *b, size_t len, f5288_decoded_t *d)
{
    int m = f5288_frame_mode(b, len);
    if (m < 0) return F5288_ERR_LEN;
    if (len != k_len[m]) return F5288_ERR_LEN;
    d->mode = (int8_t)m;
    d->len = (uint8_t)len;
    d->chip = -1;
    d->reg = -1;
    d->channel = -1;
    d->pol = -1;
    d->lut_addr = -1;
    d->data = -1;
    d->latch = -1;
    d->tx = -1;
    d->toggle_en = -1;
    d->subarray_en = -1;
    d->subarray = -1;
    switch (m) {
    case F5288_LCL_REG_RD:
    case F5288_LCL_REG_WR:
        d->chip = b[1] & 0x7F;
        d->reg = b[2] & 0x7F;
        if (m == F5288_LCL_REG_WR) {
            d->latch = (b[0] & 0x08) ? 1 : 0;
            d->data = (b[3] << 8) | b[4];
        }
        break;
    case F5288_GBL_REG_WR:
        d->reg = b[1] & 0x7F;
        d->data = (b[2] << 8) | b[3];
        d->latch = (b[0] & 0x10) ? 1 : 0;
        d->subarray_en = (b[0] & 0x08) ? 1 : 0;
        d->subarray = b[0] & 0x7;
        break;
    case F5288_LCL_LUT_RD:
    case F5288_LCL_LUT_WR:
    case F5288_GBL_LUT_WR:
        d->channel = (int8_t)(((b[0] >> 3) & 0x3) + 1);
        d->pol = (b[0] & 0x04) ? F5288_POL_H : F5288_POL_V;
        if (m == F5288_GBL_LUT_WR) {
            d->lut_addr = (int16_t)(((b[0] & 0x3) << 8) | b[1]);
            d->data = (b[2] << 8) | b[3];
        } else {
            d->chip = b[1] & 0x7F;
            d->lut_addr = (int16_t)(((b[0] & 0x3) << 8) | b[2]);
            if (m == F5288_LCL_LUT_WR) d->data = (b[3] << 8) | b[4];
        }
        break;
    case F5288_LCL_FST_BM_STR:
        d->pol = (b[0] & 0x10) ? F5288_POL_H : F5288_POL_V;
        d->lut_addr = (int16_t)((((b[0] >> 1) & 0x7) << 7) | (b[2] >> 1));
        d->latch = (b[0] & 0x01) ? 1 : 0;
        d->tx = (b[1] & 0x80) ? 1 : 0;
        d->chip = b[1] & 0x7F;
        break;
    default: /* GBL_FST_BM_STR */
        d->toggle_en = (b[0] & 0x10) ? 1 : 0;
        d->subarray_en = (b[0] & 0x08) ? 1 : 0;
        d->subarray = b[0] & 0x7;
        d->pol = (b[1] & 0x80) ? F5288_POL_H : F5288_POL_V;
        d->tx = (b[1] & 0x40) ? 1 : 0;
        d->latch = (b[1] & 0x20) ? 1 : 0;
        d->lut_addr = (int16_t)(((b[1] & 0x7) << 7) | (b[2] >> 1));
        break;
    }
    return F5288_OK;
}
