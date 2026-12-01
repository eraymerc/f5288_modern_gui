/*
 * f5288_safety.c - see f5288_safety.h (mirrors eval_board/f5288/safety.py).
 */
#include "f5288_safety.h"

static void clear(f5288_assessment_t *a)
{
    a->cls = F5288_CLASS_READ;
    a->action = F5288_ACT_FRAME;
    a->mode = -1;
    a->forbidden = 0;
    a->notes = 0;
    a->tx_count = 0;
    a->tx_reg = -1;
    a->tx_bits = 0;
    a->tx_fbs = 0;
    a->strobe_prog = -1;
    a->pin = -1;
    a->level = -1;
}

static uint16_t tx_mask(int reg)
{
    switch (reg) {
    case 0x00: return F5288_TXMASK_CTRL_CFG; /* 8.1 H_TRn | V_TRn */
    case 0x01:                               /* 8.2 VLUT.TRn      */
    case 0x02: return F5288_TXMASK_LUT;      /* 8.3 HLUT.TRn      */
    case 0x20:                               /* 8.29 ENV TX_*_EN  */
    case 0x30: return F5288_TXMASK_EN;       /* 8.40 ENH TX_*_EN  */
    default: return 0;
    }
}

static void reg_write(int reg, uint16_t data, f5288_assessment_t *a)
{
    uint16_t m = tx_mask(reg);
    if (m && (data & m)) {
        a->tx_count++;
        a->tx_reg = (int16_t)reg;
        a->tx_bits = (uint16_t)(data & m);
    }
    if (reg == 0x00) { /* 8.1 */
        if (data & (1u << 15)) a->forbidden |= F5288_FORBID_IO_TEST;
        if (data & (1u << 13)) a->forbidden |= F5288_FORBID_SCAN_MODE;
        if (data & (1u << 10)) a->forbidden |= F5288_FORBID_SHIFTREG_ADDR_PROG;
        if (data & (1u << 12)) a->notes |= F5288_NOTE_RESET;
    }
    if (reg == 0x0F && (data & (1u << 5))) a->forbidden |= F5288_FORBID_OTP_PROG; /* 8.14 */
}

static f5288_class_t finish(f5288_assessment_t *a, int is_write)
{
    if (a->forbidden) a->cls = F5288_CLASS_FORBIDDEN;
    else if (a->tx_count) a->cls = F5288_CLASS_TX;
    else a->cls = is_write ? F5288_CLASS_WRITE : F5288_CLASS_READ;
    return (f5288_class_t)a->cls;
}

f5288_class_t f5288_assess(const uint8_t *frame, size_t len, f5288_assessment_t *a)
{
    f5288_decoded_t d;
    clear(a);
    if (f5288_decode(frame, len, &d) != F5288_OK) {
        a->forbidden = F5288_FORBID_MALFORMED; /* fail closed */
        return finish(a, 1);
    }
    a->mode = d.mode;
    switch (d.mode) {
    case F5288_LCL_REG_WR:
    case F5288_GBL_REG_WR:
        reg_write(d.reg, (uint16_t)d.data, a);
        if (d.mode == F5288_GBL_REG_WR) a->notes |= F5288_NOTE_BROADCAST;
        break;
    case F5288_LCL_FST_BM_STR:
    case F5288_GBL_FST_BM_STR:
        if (d.tx) {
            a->tx_count++;
            a->tx_fbs = 1;
        }
        break;
    default:
        break;
    }
    return finish(a, !f5288_is_read_mode(d.mode));
}

f5288_class_t f5288_assess_strobe(int strobe_prog, f5288_assessment_t *a)
{
    clear(a);
    a->action = F5288_ACT_STROBE;
    a->strobe_prog = (int8_t)(strobe_prog < 0 || strobe_prog > 7 ? -1 : strobe_prog);
    /* 6.1 Table 3: 001/010/011 are TRX toggle modes */
    if (a->strobe_prog < 0 || (a->strobe_prog >= 1 && a->strobe_prog <= 3)) a->tx_count = 1;
    return finish(a, 1);
}

void f5288_assess_merge(f5288_assessment_t *agg, const f5288_assessment_t *b)
{
    if (b->cls > agg->cls) agg->cls = b->cls;
    agg->forbidden |= b->forbidden;
    agg->notes |= b->notes;
    agg->tx_count = (uint8_t)(agg->tx_count + b->tx_count);
    if (b->tx_reg >= 0) {
        agg->tx_reg = b->tx_reg;
        agg->tx_bits = b->tx_bits;
    }
    agg->tx_fbs |= b->tx_fbs;
    agg->mode = b->mode;
}

const char *f5288_class_name(int cls)
{
    switch (cls) {
    case F5288_CLASS_READ: return "read";
    case F5288_CLASS_WRITE: return "write";
    case F5288_CLASS_TX: return "tx";
    case F5288_CLASS_FORBIDDEN: return "forbidden";
    default: return "?";
    }
}
