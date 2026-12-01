/*
 * f5288_beam.h - OPTIONAL floating-point beam-steering helpers.
 *
 * Not part of the integer core: link f5288_beam.c only if you want them
 * (needs <math.h>; on Cortex-M4F single precision maps to the FPU).
 *
 * Model: narrow-band phased array, element n at position (x_n, y_n) in mm,
 * free-space wavelength lambda = c / f.  To steer the main beam to
 * (theta, phi) - theta from broadside (z), phi azimuth from +x - element n
 * gets the progressive phase
 *     psi_n = -k (x_n sin(theta) cos(phi) + y_n sin(theta) sin(phi)) + off_n
 * with k = 2 pi / lambda and off_n an optional per-channel calibration
 * offset (degrees, e.g. from your own measurements).  The F5288 phase
 * shifter has 6 bits, LSB = 360/64 = 5.625 deg (datasheet 6.4, Tables 9/10).
 *
 * Default geometry: 4-element uniform linear array along x, d = lambda/2
 * at 28 GHz (5.353 mm), channel n = element n.
 */
#ifndef F5288_BEAM_H
#define F5288_BEAM_H

#include "f5288_types.h"

#ifdef __cplusplus
extern "C" {
#endif

#define F5288_BEAM_MAX_EL 4
#define F5288_C0_MPS 299792458.0

typedef struct {
    uint8_t n;                         /* number of elements (1..4)     */
    float x_mm[F5288_BEAM_MAX_EL];
    float y_mm[F5288_BEAM_MAX_EL];
    float offset_deg[F5288_BEAM_MAX_EL]; /* per-channel calibration      */
    double freq_hz;
} f5288_array_t;

void f5288_array_default(f5288_array_t *a);

/* Python-compatible phase code: round((deg mod 360)/5.625) % 64, half-even. */
uint8_t f5288_phase_code_deg(double deg);
double f5288_phase_code_to_deg(uint8_t code);

/* Ideal (continuous) element phases in [0,360) for a steering direction. */
int f5288_steer_phases(const f5288_array_t *a, float theta_deg, float phi_deg,
                       float phase_deg[F5288_BEAM_MAX_EL]);
/* Same, quantised to 6-bit phase codes. */
int f5288_steer_codes(const f5288_array_t *a, float theta_deg, float phi_deg,
                      uint8_t codes[F5288_BEAM_MAX_EL]);

/* Normalised |array factor| (0..1) at (theta, phi) for given element phases
 * (degrees) and linear amplitudes (NULL = all 1). */
float f5288_array_factor(const f5288_array_t *a, const float phase_deg[F5288_BEAM_MAX_EL],
                         const float amp[F5288_BEAM_MAX_EL], float theta_deg, float phi_deg);
/* |sum w_n e^(j psi_n)| / n: the field relative to the IDEAL array (all n
 * elements at amplitude 1, in phase toward theta), so 1.0 = 0 dB and gain
 * reductions or disabled elements (w = 0) lower it.  Used for the live beam
 * read back from the chip (amplitude = 10^(gain_dB/20)). */
float f5288_array_gain_rel(const f5288_array_t *a, const float phase_deg[F5288_BEAM_MAX_EL],
                           const float amp[F5288_BEAM_MAX_EL], float theta_deg, float phi_deg);

/* Same from phase codes. */
float f5288_array_factor_codes(const f5288_array_t *a, const uint8_t codes[F5288_BEAM_MAX_EL],
                               const float amp[F5288_BEAM_MAX_EL], float theta_deg,
                               float phi_deg);

/* Inverse for display: steering angle (deg, -90..90 in the phi plane) that
 * maximises |AF| for the given codes; step_deg = search resolution. */
float f5288_estimate_angle(const f5288_array_t *a, const uint8_t codes[F5288_BEAM_MAX_EL],
                           float phi_deg, float step_deg);

#ifdef __cplusplus
}
#endif
#endif
