/*
 * f5288_types.h - common types / error codes of the F5288 control library.
 *
 * Unofficial, not affiliated with Renesas / Axiro.  Written only from the
 * public F5288 Datasheet Rev 2.00 and our own measurements.
 *
 * Core library rules (so it can be dropped into an STM32 project unchanged):
 *   C99, fixed-width types, no malloc, no OS calls, no stdio, no floating
 *   point (float helpers live only in f5288_beam.c).
 */
#ifndef F5288_TYPES_H
#define F5288_TYPES_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

/* ---- return codes (>= 0 = success / length) --------------------------- */
#define F5288_OK              0
#define F5288_ERR_ARG        (-1)  /* argument out of range                  */
#define F5288_ERR_LEN        (-2)  /* wrong frame length / malformed frame   */
#define F5288_ERR_LOCKED     (-3)  /* write attempted while writes not armed */
#define F5288_ERR_TX         (-4)  /* TX/PA hazard and tx_allowed == 0       */
#define F5288_ERR_FORBIDDEN  (-5)  /* OTP_PROG / IO_TEST / SCAN / ADDR_PROG  */
#define F5288_ERR_CANCELLED  (-6)  /* confirm callback said no               */
#define F5288_ERR_IO         (-7)  /* port spi_xfer / gpio_set failed        */
#define F5288_ERR_NOPIN      (-8)  /* port has no gpio_set                   */
#define F5288_ERR_TIMEOUT    (-9)  /* e.g. ADC DONE bit never set            */
#define F5288_ERR_BIAS_OFF   (-10) /* master bias off (MBIAS_EN = 0): sensors
                                      would read a saturated ADC (5.1, 8.4)  */
#define F5288_ERR_ADC_NODATA (-11) /* ADC result DONE=1 but VALUE=0: no valid
                                      conversion (seen on the EVB with bias on) */

/* Polarisation: HVn bit in the SPI frames (datasheet 7.1.4-7.1.8). */
#define F5288_POL_V 0
#define F5288_POL_H 1

/* Control pins on the EVB interface header (EVS manual Table 1 / J11). */
typedef enum {
    F5288_PIN_STRB = 0,   /* datasheet 6.1 */
    F5288_PIN_RESETB = 1, /* datasheet 6.5 */
    F5288_PIN_LNASW = 2   /* datasheet 6.2 */
} f5288_pin_t;

const char *f5288_strerror(int err);

#ifdef __cplusplus
}
#endif
#endif
