/*
 * f5288_port_stm32.c - STM32 HAL port (see header).  Compile-checked only.
 */
#include "f5288_port_stm32.h"

static int stm32_spi_xfer(void *ctx, const uint8_t *tx, uint8_t *rx, size_t n)
{
    f5288_stm32_ctx_t *c = (f5288_stm32_ctx_t *)ctx;
    HAL_StatusTypeDef st;
    if (n == 0 || n > 0xFFFFu) return -1;
    /* CSB low for the whole frame (datasheet 7.1) */
    HAL_GPIO_WritePin(c->cs_port, c->cs_pin, GPIO_PIN_RESET);
    if (rx != NULL)
        st = HAL_SPI_TransmitReceive(c->hspi, tx, rx, (uint16_t)n, c->timeout_ms);
    else
        st = HAL_SPI_Transmit(c->hspi, tx, (uint16_t)n, c->timeout_ms);
    HAL_GPIO_WritePin(c->cs_port, c->cs_pin, GPIO_PIN_SET);
    return st == HAL_OK ? 0 : -1;
}

static int stm32_gpio_set(void *ctx, f5288_pin_t pin, int level)
{
    f5288_stm32_ctx_t *c = (f5288_stm32_ctx_t *)ctx;
    if ((unsigned)pin > 2u || c->pin_port[pin] == NULL) return -1;
    HAL_GPIO_WritePin(c->pin_port[pin], c->pin_pin[pin], level ? GPIO_PIN_SET : GPIO_PIN_RESET);
    return 0;
}

static void stm32_delay_us(void *ctx, uint32_t us)
{
    f5288_stm32_ctx_t *c = (f5288_stm32_ctx_t *)ctx;
    uint32_t cpu = c->cycles_per_us ? c->cycles_per_us : SystemCoreClock / 1000000u;
    /* ~4 cycles per iteration; coarse but sufficient for ADC waits */
    volatile uint32_t n = (cpu / 4u + 1u) * us;
    while (n--) {
    }
}

void f5288_stm32_port_init(f5288_port_t *port, f5288_stm32_ctx_t *ctx)
{
    if (ctx->timeout_ms == 0) ctx->timeout_ms = 10;
    port->spi_xfer = stm32_spi_xfer;
    port->gpio_set = stm32_gpio_set;
    port->delay_us = stm32_delay_us;
    port->ctx = ctx;
    /* idle state: CSB high */
    HAL_GPIO_WritePin(ctx->cs_port, ctx->cs_pin, GPIO_PIN_SET);
}
