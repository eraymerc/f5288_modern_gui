/*
 * f5288_beam.c - optional float helpers, see f5288_beam.h.
 * Phase quantisation per datasheet 6.4 (Tables 9, 10): 6 bits, 5.625 deg.
 */
#include "f5288_beam.h"
#include "f5288_regs.h"

#include <math.h>

#define DEG2RAD 0.017453292519943295
#define PI_F 3.14159265358979f

void f5288_array_default(f5288_array_t *a)
{
    uint8_t i;
    double lambda_mm;
    a->n = 4;
    a->freq_hz = 28.0e9;
    lambda_mm = F5288_C0_MPS / a->freq_hz * 1e3;
    for (i = 0; i < F5288_BEAM_MAX_EL; i++) {
        a->x_mm[i] = (float)(i * lambda_mm / 2.0);
        a->y_mm[i] = 0.0f;
        a->offset_deg[i] = 0.0f;
    }
}

uint8_t f5288_phase_code_deg(double deg)
{
    /* deg % 360 with Python semantics (result in [0, 360)) */
    double m = fmod(deg, 360.0);
    if (m < 0) m += 360.0;
    if (m >= 360.0) m = 0.0;
    /* round(m / 5.625) with ties to even (Python round) -> nearbyint in the
     * default rounding mode; then % 64 */
    return (uint8_t)(((long)nearbyint(m / 5.625)) & 63);
}

double f5288_phase_code_to_deg(uint8_t code)
{
    return (code & 63) * 5.625;
}

static int check(const f5288_array_t *a)
{
    return a != NULL && a->n >= 1 && a->n <= F5288_BEAM_MAX_EL && a->freq_hz > 0;
}

int f5288_steer_phases(const f5288_array_t *a, float theta_deg, float phi_deg,
                       float phase_deg[F5288_BEAM_MAX_EL])
{
    uint8_t i;
    float k_per_mm, st, u, v;
    if (!check(a)) return F5288_ERR_ARG;
    k_per_mm = (float)(2.0 * 3.141592653589793 * a->freq_hz / F5288_C0_MPS / 1e3);
    st = sinf((float)(theta_deg * DEG2RAD));
    u = st * cosf((float)(phi_deg * DEG2RAD));
    v = st * sinf((float)(phi_deg * DEG2RAD));
    for (i = 0; i < F5288_BEAM_MAX_EL; i++) {
        float p;
        if (i >= a->n) {
            phase_deg[i] = 0.0f;
            continue;
        }
        p = -k_per_mm * (a->x_mm[i] * u + a->y_mm[i] * v) * (180.0f / PI_F) + a->offset_deg[i];
        p = fmodf(p, 360.0f);
        if (p < 0) p += 360.0f;
        if (p >= 360.0f) p = 0.0f;
        phase_deg[i] = p;
    }
    return F5288_OK;
}

int f5288_steer_codes(const f5288_array_t *a, float theta_deg, float phi_deg,
                      uint8_t codes[F5288_BEAM_MAX_EL])
{
    float ph[F5288_BEAM_MAX_EL];
    uint8_t i;
    int rc = f5288_steer_phases(a, theta_deg, phi_deg, ph);
    if (rc < 0) return rc;
    for (i = 0; i < F5288_BEAM_MAX_EL; i++) codes[i] = f5288_phase_code_deg(ph[i]);
    return F5288_OK;
}

float f5288_array_factor(const f5288_array_t *a, const float phase_deg[F5288_BEAM_MAX_EL],
                         const float amp[F5288_BEAM_MAX_EL], float theta_deg, float phi_deg)
{
    uint8_t i;
    float k_per_mm, st, u, v, re = 0, im = 0, norm = 0;
    if (!check(a)) return 0.0f;
    k_per_mm = (float)(2.0 * 3.141592653589793 * a->freq_hz / F5288_C0_MPS / 1e3);
    st = sinf((float)(theta_deg * DEG2RAD));
    u = st * cosf((float)(phi_deg * DEG2RAD));
    v = st * sinf((float)(phi_deg * DEG2RAD));
    for (i = 0; i < a->n; i++) {
        float w = amp ? amp[i] : 1.0f;
        /* remove the calibration offset: it compensates the hardware path */
        float ph = (phase_deg[i] - a->offset_deg[i]) * (PI_F / 180.0f) +
                   k_per_mm * (a->x_mm[i] * u + a->y_mm[i] * v);
        re += w * cosf(ph);
        im += w * sinf(ph);
        norm += w;
    }
    if (norm <= 0) return 0.0f;
    return sqrtf(re * re + im * im) / norm;
}

float f5288_array_gain_rel(const f5288_array_t *a, const float phase_deg[F5288_BEAM_MAX_EL],
                           const float amp[F5288_BEAM_MAX_EL], float theta_deg, float phi_deg)
{
    uint8_t i;
    float k_per_mm, st, u, v, re = 0, im = 0;
    if (!check(a)) return 0.0f;
    k_per_mm = (float)(2.0 * 3.141592653589793 * a->freq_hz / F5288_C0_MPS / 1e3);
    st = sinf((float)(theta_deg * DEG2RAD));
    u = st * cosf((float)(phi_deg * DEG2RAD));
    v = st * sinf((float)(phi_deg * DEG2RAD));
    for (i = 0; i < a->n; i++) {
        float w = amp ? amp[i] : 1.0f;
        float ph = (phase_deg[i] - a->offset_deg[i]) * (PI_F / 180.0f) +
                   k_per_mm * (a->x_mm[i] * u + a->y_mm[i] * v);
        re += w * cosf(ph);
        im += w * sinf(ph);
    }
    return sqrtf(re * re + im * im) / (float)a->n;
}

float f5288_array_factor_codes(const f5288_array_t *a, const uint8_t codes[F5288_BEAM_MAX_EL],
                               const float amp[F5288_BEAM_MAX_EL], float theta_deg,
                               float phi_deg)
{
    float ph[F5288_BEAM_MAX_EL];
    uint8_t i;
    for (i = 0; i < F5288_BEAM_MAX_EL; i++) ph[i] = (float)f5288_phase_code_to_deg(codes[i]);
    return f5288_array_factor(a, ph, amp, theta_deg, phi_deg);
}

float f5288_estimate_angle(const f5288_array_t *a, const uint8_t codes[F5288_BEAM_MAX_EL],
                           float phi_deg, float step_deg)
{
    float t, best_t = 0.0f, best = -1.0f;
    if (step_deg <= 0.0f) step_deg = 0.5f;
    for (t = -90.0f; t <= 90.0f + 1e-3f; t += step_deg) {
        float af = f5288_array_factor_codes(a, codes, NULL, t, phi_deg);
        /* prefer the angle closest to broadside on ties (grating lobes) */
        if (af > best + 1e-6f || (af > best - 1e-6f && fabsf(t) < fabsf(best_t))) {
            best = af;
            best_t = t;
        }
    }
    return best_t;
}
