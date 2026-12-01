/*
 * f5288_port_stm32.h - example f5288_port_t for the STM32 HAL (SPI + GPIO).
 * Target: STM32H723ZGT6 (Cortex-M7, NUCLEO-H723ZG); any STM32 HAL works by
 * defining F5288_STM32_HAL_HEADER (e.g. "stm32f4xx_hal.h").
 *
 * STATUS: compile-checked only (arm-none-eabi-gcc -mcpu=cortex-m7
 * -mfpu=fpv5-d16, stub HAL headers); NOT run on hardware yet.
 *
 * Multiple chips: one f5288_stm32_ctx_t + f5288_port_t + f5288_dev_t per
 * F5288 (each with its own SPI handle, CS pin and chip address).  Nothing in
 * f5288_lib or this port is a global singleton.
 *
 * SPI peripheral setup (CubeMX), from datasheet 7.1 / Table 21:
 *   Mode Full-Duplex Master, Data Size 8 bits, First Bit MSB,
 *   CPOL Low, CPHA 1 Edge (SPI mode 0),
 *   NSS = Software: CS is a plain GPIO driven by this port (recommended on H7:
 *   the H7 SPI hardware NSS / MasterKeepIOState / FIFO behaviour is not
 *   needed and a GPIO keeps CSB low for exactly one frame).
 *   SCLK <= 65 MHz for reads, <= 95 MHz for writes (start low, e.g. 1-10 MHz).
 * Logic levels: F5288 inputs max 2.1 V -> 1.8 V I/O or level shifters.
 *
 * delay_us is REQUIRED by the sensor functions (ADC conversion wait, up to
 * ~17 ms for 8 power detectors at 64x averaging).  This port implements it
 * as a calibrated busy loop on SystemCoreClock; replace it with a DWT
 * CYCCNT or timer based delay if needed, but never with a no-op.
 *
 * H7 caches: this port uses polling HAL_SPI_TransmitReceive, which is safe
 * with the D-cache enabled.  A DMA variant must place tx/rx buffers in
 * non-cacheable RAM (MPU) or clean/invalidate the D-cache around the
 * transfer (SCB_CleanDCache_by_Addr / SCB_InvalidateDCache_by_Addr), and
 * DMA1/2 cannot reach DTCM.
 */
#ifndef F5288_PORT_STM32_H
#define F5288_PORT_STM32_H

#ifndef F5288_STM32_HAL_HEADER
#define F5288_STM32_HAL_HEADER "stm32h7xx_hal.h"
#endif
#include F5288_STM32_HAL_HEADER

#include "f5288_dev.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    SPI_HandleTypeDef *hspi;
    GPIO_TypeDef *cs_port; /* CSB, active low */
    uint16_t cs_pin;
    /* optional control pins indexed by f5288_pin_t (STRB, RESETB, LNASW);
     * port == NULL -> not mapped, f5288_strobe()/f5288_pin_write() fail */
    GPIO_TypeDef *pin_port[3];
    uint16_t pin_pin[3];
    uint32_t timeout_ms;
    uint32_t cycles_per_us; /* for delay_us; 0 = SystemCoreClock / 1e6 */
} f5288_stm32_ctx_t;

/* Fill *port with the HAL callbacks; ctx must outlive the port. */
void f5288_stm32_port_init(f5288_port_t *port, f5288_stm32_ctx_t *ctx);

#ifdef __cplusplus
}
#endif
#endif
