/*
 * f5288_regs.h - F5288 register map (Datasheet Rev 2.00, section 8,
 * pages 39-55) as const tables + field helpers + SET-word helpers
 * (section 6.3/6.4, Tables 9 and 10).
 *
 * The table itself (f5288_regs_table.c) is GENERATED from the verified
 * Python reference by tools/gen_regs.py - do not edit it by hand.
 *
 * Define F5288_NO_DESC to drop the description strings (saves ~8 kB flash).
 */
#ifndef F5288_REGS_H
#define F5288_REGS_H

#include "f5288_types.h"

#ifdef __cplusplus
extern "C" {
#endif

#ifdef F5288_NO_DESC
#define F5288_D(s) ""
#else
#define F5288_D(s) s
#endif

#define F5288_REG_COUNT 114

/* Access type as printed in the datasheet */
#define F5288_ACC_RW 0
#define F5288_ACC_RO 1
#define F5288_ACC_WO 2

typedef struct {
    const char *name;
    uint8_t msb;
    uint8_t lsb;
    uint8_t access;
    const char *desc;
} f5288_field_t;

typedef struct {
    const char *name;
    uint8_t offset;
    uint16_t default_val; /* datasheet *recommended* value (section 8 intro) */
    const char *section;  /* e.g. "8.1" */
    const char *title;
    const char *note;
    const f5288_field_t *fields;
    uint8_t nfields;
} f5288_reg_t;

extern const f5288_reg_t f5288_regs[F5288_REG_COUNT];
extern const int8_t f5288_reg_index[128];

/* Well-known offsets */
#define F5288_REG_CTRL_CFG  0x00 /* 8.1 */
#define F5288_REG_VLUT      0x01 /* 8.2 */
#define F5288_REG_HLUT      0x02 /* 8.3 */
#define F5288_REG_MBIAS     0x05 /* 8.4 */
#define F5288_REG_SENS_EN   0x06 /* 8.5 */
#define F5288_REG_SENS_CTRL 0x07 /* 8.6 */
#define F5288_REG_CHIP_ID   0x08 /* 8.7 */
#define F5288_REG_ADC_SEL1  0x0B /* 8.10 */
#define F5288_REG_ADC_SEL2  0x0C /* 8.11 */
#define F5288_REG_ADC_CTRL  0x0D /* 8.12 */
#define F5288_REG_ADC_CLK   0x0E /* 8.13 */
#define F5288_REG_OTP_CTRL  0x0F /* 8.14 */
#define F5288_REG_ENV       0x20 /* 8.29 */
#define F5288_REG_ENH       0x30 /* 8.40 */
#define F5288_REG_ADC_DATA0 0x60 /* 8.59 */
#define F5288_REG_TSENSE_CORE 0x70 /* 8.10: TSENSE_CORE result */

const f5288_reg_t *f5288_reg_by_offset(uint8_t offset);
const f5288_reg_t *f5288_reg_by_name(const char *name);
const f5288_field_t *f5288_reg_field(const f5288_reg_t *r, const char *name);

uint16_t f5288_field_mask(const f5288_field_t *f);
uint16_t f5288_field_get(const f5288_field_t *f, uint16_t value);
/* returns F5288_ERR_ARG if fv does not fit in the field */
int f5288_field_set(const f5288_field_t *f, uint16_t *value, uint16_t fv);

/* any RW/RO field -> readable (Python Register.readable) */
int f5288_reg_readable(const f5288_reg_t *r);
/* union of RW and WO field masks */
uint16_t f5288_reg_writable_mask(const f5288_reg_t *r);
/* union of WO field masks (read-back value of these bits is meaningless) */
uint16_t f5288_reg_wo_mask(const f5288_reg_t *r);

/* ---- channel SET words, sections 6.3 / 6.4 ----------------------------- */
#define F5288_PHASE_STEPS 64           /* 6-bit phase, LSB = 360/64 deg   */
#define F5288_PHASE_LSB_UDEG 5625000L  /* 5.625 deg in micro-degrees      */

/* Phase code (0..63) for an angle in micro-degrees, any sign/range.
 * Rounds half to even, identical to Python round() in registers.py. */
uint8_t f5288_phase_code_udeg(int32_t udeg);
/* Table 9 (TX): D7..D2 = phase code, D1..D0 = process correction */
uint8_t f5288_tx_phase_byte(uint8_t code, uint8_t corr);
/* Table 10 (RX): D7..D6 = process correction, D5..D0 = phase code */
uint8_t f5288_rx_phase_byte(uint8_t code, uint8_t corr);
uint8_t f5288_tx_phase_code(uint8_t phase_byte);
uint8_t f5288_rx_phase_code(uint8_t phase_byte);
uint8_t f5288_tx_phase_corr(uint8_t phase_byte);
uint8_t f5288_rx_phase_corr(uint8_t phase_byte);
/* SET register / LUT entry word: [15:8] phase byte, [7:0] VGA gain code */
uint16_t f5288_set_word(uint8_t phase_byte, uint8_t gain_code);
/* RXV1_SET .. TXH4_SET offset (8.51-8.58); returns -1 on bad args */
int f5288_set_reg_offset(uint8_t pol, uint8_t channel, int tx);

#ifdef __cplusplus
}
#endif
#endif
