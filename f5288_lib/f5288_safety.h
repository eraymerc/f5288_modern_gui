/*
 * f5288_safety.h - classification of SPI frames / pin actions.
 * Mirrors eval_board/f5288/safety.py.
 *
 * TX hazard (needs policy.tx_allowed):
 *   - CTRL_CFG (0x00) V_TRn/H_TRn bits 2/3                         (8.1)
 *   - VLUT/HLUT (0x01/0x02) TRn bit 14                              (8.2, 8.3)
 *   - ENV/ENH (0x20/0x30) TX block enables bits 12:8                (8.29, 8.40)
 *     (the recommended default 0x1F0F has TX_PA_EN = 1)
 *   - LCL/GBL_FST_BM_STR with TRn = 1 (enables the TX channels)     (7.1.7/7.1.8)
 *   - STRB pulse while STROBE_PROG is a TRX toggle mode or unknown  (6.1, Table 3)
 * Forbidden (always refused):
 *   - CTRL_CFG IO_TEST (bit 15), SCAN_MODE (13), SHIFTREG_ADDR_PROG (10)  (8.1)
 *   - OTP_CTRL OTP_PROG (0x0F bit 5): burns fuses, irreversible           (8.14)
 *   - any frame that does not decode (wrong length) - fail closed.
 */
#ifndef F5288_SAFETY_H
#define F5288_SAFETY_H

#include "f5288_proto.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef enum {
    F5288_CLASS_READ = 0,      /* LCL_REG_RD / LCL_LUT_RD           */
    F5288_CLASS_WRITE = 1,     /* ordinary state change             */
    F5288_CLASS_TX = 2,        /* can enable TX / PA                */
    F5288_CLASS_FORBIDDEN = 3  /* never sent                        */
} f5288_class_t;

/* forbidden flags */
#define F5288_FORBID_IO_TEST            0x01u
#define F5288_FORBID_SCAN_MODE          0x02u
#define F5288_FORBID_SHIFTREG_ADDR_PROG 0x04u
#define F5288_FORBID_OTP_PROG           0x08u
#define F5288_FORBID_MALFORMED          0x80u

/* note flags */
#define F5288_NOTE_RESET     0x01u /* CTRL_CFG.RESET: registers return to power-on values */
#define F5288_NOTE_BROADCAST 0x02u /* broadcast to every chip on the bus */

/* action kinds (what the assessment describes) */
#define F5288_ACT_FRAME  0
#define F5288_ACT_STROBE 1
#define F5288_ACT_PIN    2

/* TX TX-hazard register masks (safety.TX_REG_MASKS) */
#define F5288_TXMASK_CTRL_CFG 0x000Cu
#define F5288_TXMASK_LUT      0x4000u
#define F5288_TXMASK_EN       0x1F00u

typedef struct {
    uint8_t cls;        /* f5288_class_t (worst of all aggregated)   */
    uint8_t action;     /* F5288_ACT_*                               */
    int8_t mode;        /* SPI mode of the (last) frame, -1 n/a      */
    uint8_t forbidden;  /* F5288_FORBID_* flags                      */
    uint8_t notes;      /* F5288_NOTE_* flags                        */
    uint8_t tx_count;   /* number of TX hazards (len(a.tx) in Python) */
    int16_t tx_reg;     /* register with TX bits, -1 if none/FBS     */
    uint16_t tx_bits;   /* data & TX mask                            */
    uint8_t tx_fbs;     /* FBS frame with TRn = 1                    */
    int8_t strobe_prog; /* for F5288_ACT_STROBE, -1 = unknown        */
    int8_t pin;         /* for F5288_ACT_PIN                         */
    int8_t level;       /* for F5288_ACT_PIN                         */
} f5288_assessment_t;

/* Classify one frame.  Returns the class (also stored in a->cls). */
f5288_class_t f5288_assess(const uint8_t *frame, size_t len, f5288_assessment_t *a);
/* STRB pulse with the current CTRL_CFG.STROBE_PROG (-1 if unknown). */
f5288_class_t f5288_assess_strobe(int strobe_prog, f5288_assessment_t *a);
/* Merge b into agg (agg must be initialised, e.g. by f5288_assess). */
void f5288_assess_merge(f5288_assessment_t *agg, const f5288_assessment_t *b);
const char *f5288_class_name(int cls);

#ifdef __cplusplus
}
#endif
#endif
