/*
 * f5288_regs.c - register lookup / field helpers (datasheet section 8)
 * and SET-word helpers (sections 6.3, 6.4; Tables 9, 10).
 */
#include "f5288_regs.h"

static int str_eq(const char *a, const char *b)
{
    while (*a && *a == *b) {
        a++;
        b++;
    }
    return *a == *b;
}

const f5288_reg_t *f5288_reg_by_offset(uint8_t offset)
{
    if (offset > 0x7F) return NULL;
    int8_t i = f5288_reg_index[offset];
    return i < 0 ? NULL : &f5288_regs[i];
}

const f5288_reg_t *f5288_reg_by_name(const char *name)
{
    size_t i;
    if (name == NULL) return NULL;
    for (i = 0; i < F5288_REG_COUNT; i++)
        if (str_eq(f5288_regs[i].name, name)) return &f5288_regs[i];
    return NULL;
}

const f5288_field_t *f5288_reg_field(const f5288_reg_t *r, const char *name)
{
    uint8_t i;
    if (r == NULL || name == NULL) return NULL;
    for (i = 0; i < r->nfields; i++)
        if (str_eq(r->fields[i].name, name)) return &r->fields[i];
    return NULL;
}

uint16_t f5288_field_mask(const f5288_field_t *f)
{
    uint32_t w = (uint32_t)f->msb - f->lsb + 1u;
    return (uint16_t)(((1u << w) - 1u) << f->lsb);
}

uint16_t f5288_field_get(const f5288_field_t *f, uint16_t value)
{
    return (uint16_t)((value & f5288_field_mask(f)) >> f->lsb);
}

int f5288_field_set(const f5288_field_t *f, uint16_t *value, uint16_t fv)
{
    uint32_t w = (uint32_t)f->msb - f->lsb + 1u;
    if ((uint32_t)fv >= (1u << w)) return F5288_ERR_ARG;
    *value = (uint16_t)((*value & (uint16_t)~f5288_field_mask(f)) | (uint16_t)(fv << f->lsb));
    return F5288_OK;
}

int f5288_reg_readable(const f5288_reg_t *r)
{
    uint8_t i;
    for (i = 0; i < r->nfields; i++)
        if (r->fields[i].access == F5288_ACC_RW || r->fields[i].access == F5288_ACC_RO) return 1;
    return 0;
}

uint16_t f5288_reg_writable_mask(const f5288_reg_t *r)
{
    uint16_t m = 0;
    uint8_t i;
    for (i = 0; i < r->nfields; i++)
        if (r->fields[i].access != F5288_ACC_RO) m |= f5288_field_mask(&r->fields[i]);
    return m;
}

uint16_t f5288_reg_wo_mask(const f5288_reg_t *r)
{
    uint16_t m = 0;
    uint8_t i;
    for (i = 0; i < r->nfields; i++)
        if (r->fields[i].access == F5288_ACC_WO) m |= f5288_field_mask(&r->fields[i]);
    return m;
}

/* ---- SET words -------------------------------------------------------- */

uint8_t f5288_phase_code_udeg(int32_t udeg)
{
    const int32_t full = 360000000L;
    int32_t q, r;
    udeg %= full;
    if (udeg < 0) udeg += full;
    q = udeg / F5288_PHASE_LSB_UDEG;
    r = udeg % F5288_PHASE_LSB_UDEG;
    if (2 * r > F5288_PHASE_LSB_UDEG || (2 * r == F5288_PHASE_LSB_UDEG && (q & 1)))
        q++; /* round half to even, like Python round() */
    return (uint8_t)(q & 63);
}

uint8_t f5288_tx_phase_byte(uint8_t code, uint8_t corr)
{
    return (uint8_t)(((code & 0x3F) << 2) | (corr & 0x3));
}

uint8_t f5288_rx_phase_byte(uint8_t code, uint8_t corr)
{
    return (uint8_t)(((corr & 0x3) << 6) | (code & 0x3F));
}

uint8_t f5288_tx_phase_code(uint8_t b) { return (uint8_t)((b >> 2) & 0x3F); }
uint8_t f5288_rx_phase_code(uint8_t b) { return (uint8_t)(b & 0x3F); }
uint8_t f5288_tx_phase_corr(uint8_t b) { return (uint8_t)(b & 0x3); }
uint8_t f5288_rx_phase_corr(uint8_t b) { return (uint8_t)((b >> 6) & 0x3); }

uint16_t f5288_set_word(uint8_t phase_byte, uint8_t gain_code)
{
    return (uint16_t)(((uint16_t)phase_byte << 8) | gain_code);
}

int f5288_set_reg_offset(uint8_t pol, uint8_t channel, int tx)
{
    if (pol > 1 || channel < 1 || channel > 4) return -1;
    return (pol == F5288_POL_V ? 0x40 : 0x50) + 4 * (channel - 1) + (tx ? 1 : 0);
}
