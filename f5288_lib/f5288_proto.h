/*
 * f5288_proto.h - SPI frame builders / parsers for all 8 F5288 SPI modes.
 *
 * Reference: F5288 Datasheet Rev 2.00, section 7.1 "Serial Peripheral
 * Interface", Tables 12-20, Figures 44-58.  Ported byte-for-byte from the
 * hardware-verified eval_board/f5288/protocol.py (errata reconciled there:
 * GBL_FST_BM_STR follows Table 20, not Figure 58).
 *
 * Electrical (7.1, Table 21): SPI mode 0, MSB first, CSB active low.
 * Every frame is clocked out with CSB low; for reads the frame already
 * contains the 2 trailing dummy bytes and the 16-bit answer is what SDO
 * carries during them (f5288_parse_read).
 *
 * Builders write into a caller buffer (>= 5 bytes) and return the frame
 * length, or F5288_ERR_ARG on a range error.  Pure: no I/O.
 */
#ifndef F5288_PROTO_H
#define F5288_PROTO_H

#include "f5288_types.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Table 12 - SPI modes, byte 1 bits [7:5] */
typedef enum {
    F5288_LCL_REG_RD = 0,     /* 7.1.1 */
    F5288_LCL_REG_WR = 1,     /* 7.1.2 */
    F5288_GBL_LUT_WR = 2,     /* 7.1.6 */
    F5288_GBL_REG_WR = 3,     /* 7.1.3 */
    F5288_GBL_FST_BM_STR = 4, /* 7.1.8 */
    F5288_LCL_FST_BM_STR = 5, /* 7.1.7 */
    F5288_LCL_LUT_WR = 6,     /* 7.1.5 */
    F5288_LCL_LUT_RD = 7      /* 7.1.4 */
} f5288_mode_t;

#define F5288_FRAME_MAX     5
#define F5288_CHIP_ADDR_MAX 0x7F
#define F5288_REG_ADDR_MAX  0x7F
#define F5288_LUT_ADDR_MAX  0x3FF
#define F5288_SUBARRAY_MAX  0x7

/* A frame as passed around the device layer. */
typedef struct {
    uint8_t b[F5288_FRAME_MAX];
    uint8_t len;
} f5288_frame_t;

/* Frame length per mode (bytes, incl. data / dummy bytes). */
int f5288_frame_len(f5288_mode_t mode);
/* Mode in byte 1 [7:5]; returns -1 for an empty frame. */
int f5288_frame_mode(const uint8_t *frame, size_t len);
/* 1 for LCL_REG_RD / LCL_LUT_RD (the only modes that do not change state). */
int f5288_is_read_mode(int mode);
const char *f5288_mode_name(int mode);

/* 7.1.1 LCL_REG_RD  B1=000 00000, B2=0 ADD6..0, B3=0 A6..0, B4/B5 dummy */
int f5288_lcl_reg_rd(uint8_t *out, uint8_t chip, uint8_t reg);
/* 7.1.2 LCL_REG_WR  B1=001 0 LATCH 000 (LATCH = bit 3) */
int f5288_lcl_reg_wr(uint8_t *out, uint8_t chip, uint8_t reg, uint16_t data, int latch);
/* 7.1.3 GBL_REG_WR  B1=011 LATCH SE SA2..0, B2=0 A6..0, B3/B4 data */
int f5288_gbl_reg_wr(uint8_t *out, uint8_t reg, uint16_t data, int latch,
                     int subarray_en, uint8_t subarray);
/* 7.1.4 LCL_LUT_RD  B1=111 CH1 CH0 HVn LA9 LA8, B2=0 ADD, B3=LA7..0 */
int f5288_lcl_lut_rd(uint8_t *out, uint8_t chip, uint8_t channel, uint8_t pol,
                     uint16_t lut_addr);
/* 7.1.5 LCL_LUT_WR  as LUT_RD with mode 110 and data in B4/B5 */
int f5288_lcl_lut_wr(uint8_t *out, uint8_t chip, uint8_t channel, uint8_t pol,
                     uint16_t lut_addr, uint16_t data);
/* 7.1.6 GBL_LUT_WR  B1=010 CH HVn LA9 LA8, B2=LA7..0, B3/B4 data */
int f5288_gbl_lut_wr(uint8_t *out, uint8_t channel, uint8_t pol, uint16_t lut_addr,
                     uint16_t data);
/* 7.1.7 LCL_FST_BM_STR  B1=101 HVn LA9 LA8 LA7 LATCH, B2=TRn ADD, B3=LA6..0 RES */
int f5288_lcl_fst_bm_str(uint8_t *out, uint8_t chip, uint8_t pol, uint16_t lut_addr,
                         int tx, int latch);
/* 7.1.8 GBL_FST_BM_STR (Table 20) B1=100 TE SE SA2..0,
 *        B2=HVn TRn LATCH RES RES LA9 LA8 LA7, B3=LA6..0 RES */
int f5288_gbl_fst_bm_str(uint8_t *out, uint8_t pol, uint16_t lut_addr, int tx, int latch,
                         int toggle_en, int subarray_en, uint8_t subarray);

/* Data[15:0] from the 5 bytes seen on SDO during a read frame (B4,B5). */
int f5288_parse_read(const uint8_t *rx, size_t len, uint16_t *value);

/* Decoder (inverse of the builders).  Fields that a mode does not carry
 * are set to -1. */
typedef struct {
    int8_t mode;
    uint8_t len;
    int16_t chip;
    int16_t reg;
    int8_t channel;   /* 1..4 */
    int8_t pol;       /* F5288_POL_V / F5288_POL_H */
    int16_t lut_addr;
    int32_t data;
    int8_t latch;
    int8_t tx;
    int8_t toggle_en;
    int8_t subarray_en;
    int8_t subarray;
} f5288_decoded_t;

int f5288_decode(const uint8_t *frame, size_t len, f5288_decoded_t *d);

#ifdef __cplusplus
}
#endif
#endif
