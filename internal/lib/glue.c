#include <stdlib.h>
#include "glue.h"
#include "_cgo_export.h"

static int cb_xfer(void *ctx, const uint8_t *tx, uint8_t *rx, size_t n)
{
    return goSpiXfer(((gb_dev_t *)ctx)->handle, (uint8_t *)tx, rx, n);
}

static int cb_gpio(void *ctx, f5288_pin_t pin, int level)
{
    return goGpioSet(((gb_dev_t *)ctx)->handle, (int)pin, level);
}

static void cb_delay(void *ctx, uint32_t us)
{
    goDelayUs(((gb_dev_t *)ctx)->handle, us);
}

static int cb_confirm(void *user, const f5288_frame_t *frames, size_t n,
                      const f5288_assessment_t *agg)
{
    return goConfirm(((gb_dev_t *)user)->handle, (f5288_frame_t *)frames, n,
                     (f5288_assessment_t *)agg);
}

gb_dev_t *gb_new(uintptr_t handle, uint8_t chip, int *rc)
{
    gb_dev_t *g = (gb_dev_t *)calloc(1, sizeof(gb_dev_t));
    if (g == NULL) {
        *rc = F5288_ERR_IO;
        return NULL;
    }
    g->handle = handle;
    g->port.spi_xfer = cb_xfer;
    g->port.gpio_set = cb_gpio;
    g->port.delay_us = cb_delay;
    g->port.ctx = g;
    *rc = f5288_init(&g->dev, &g->port, chip);
    if (*rc != F5288_OK) {
        free(g);
        return NULL;
    }
    return g;
}

void gb_free(gb_dev_t *g)
{
    free(g);
}

void gb_set_confirm(gb_dev_t *g, int on)
{
    g->dev.policy.confirm = on ? cb_confirm : NULL;
    g->dev.policy.confirm_user = on ? g : NULL;
}
