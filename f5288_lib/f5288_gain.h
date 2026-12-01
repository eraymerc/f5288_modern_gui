/*
 * f5288_gain.h - VGA gain code <-> typical attenuation (integer, centi-dB).
 *
 * Source: F5288 Datasheet Rev 2.00 section 6.3,
 *   Table 5 "TX VGA Gain Attenuation Control: LUT"        (29.2 dB range)
 *   Table 7 "RX VGA Gain Attenuation Control in High-Gain Mode: LUT" (15.5 dB)
 * These are the public datasheet's typical values at 28 GHz, NOT the vendor
 * software's calibrated VGA LUT files (which we do not use, ethics rule 2.3).
 * Between table points the attenuation is linearly interpolated; codes below
 * the lowest table code are clamped to the last table value.
 */
#ifndef F5288_GAIN_H
#define F5288_GAIN_H

#include "f5288_types.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    uint8_t code;
    uint16_t atten_cdb; /* attenuation in 0.01 dB */
} f5288_gain_point_t;

extern const f5288_gain_point_t f5288_tx_gain_table[];
extern const size_t f5288_tx_gain_table_len;
extern const f5288_gain_point_t f5288_rx_gain_table[];
extern const size_t f5288_rx_gain_table_len;

/* Typical attenuation (centi-dB) for a gain code; tx selects Table 5 vs 7. */
uint16_t f5288_gain_atten_cdb(int tx, uint8_t code);
/* Table code whose attenuation is closest to atten_cdb. */
uint8_t f5288_gain_code_for_atten(int tx, uint16_t atten_cdb);

#ifdef __cplusplus
}
#endif
#endif
