/*
 * example_main.c - how an STM32H7 application uses f5288_lib with several
 * F5288 chips on separate SPI buses (compile check only).
 * In CubeIDE, call f5288_app() from main() after MX_SPIx_Init()/MX_GPIO_Init().
 */
#include "f5288_beam.h"
#include "f5288_port_stm32.h"

#ifdef STUB_STM32H7XX_HAL_H
/* stand-ins for what CubeMX generates (only for the PC compile check) */
SPI_HandleTypeDef hspi1, hspi2;
static GPIO_TypeDef gpioa_stub, gpiob_stub;
#define GPIOA (&gpioa_stub)
#define GPIOB (&gpiob_stub)
uint32_t SystemCoreClock = 550000000u;
#else
extern SPI_HandleTypeDef hspi1, hspi2;
#endif

#define N_CHIPS 2

/* one instance per chip: own SPI handle, CS pin, chip address */
static f5288_stm32_ctx_t g_ctx[N_CHIPS];
static f5288_port_t g_port[N_CHIPS];
static f5288_dev_t g_dev[N_CHIPS];

int f5288_app(void);

int f5288_app(void)
{
    SPI_HandleTypeDef *spi[N_CHIPS] = {&hspi1, &hspi2};
    GPIO_TypeDef *cs_port[N_CHIPS] = {GPIOA, GPIOB};
    const uint16_t cs_pin[N_CHIPS] = {GPIO_PIN_4, GPIO_PIN_0};
    const uint8_t chip_addr[N_CHIPS] = {0, 0}; /* ADD3..0 strap of each chip */
    uint8_t codes[4];
    f5288_array_t arr;
    int i, ch, rc;

    for (i = 0; i < N_CHIPS; i++) {
        uint16_t id = 0;
        g_ctx[i].hspi = spi[i];
        g_ctx[i].cs_port = cs_port[i];
        g_ctx[i].cs_pin = cs_pin[i];
        /* STRB/RESETB/LNASW left unmapped (NULL) */
        f5288_stm32_port_init(&g_port[i], &g_ctx[i]);
        if (f5288_init(&g_dev[i], &g_port[i], chip_addr[i]) != F5288_OK) return -1;
        /* read-only bring-up: CHIP_ID (datasheet 8.7) */
        rc = f5288_chip_id(&g_dev[i], &id);
        if (rc != F5288_OK || !f5288_chip_id_ok(id)) return -2;
        /* deliberate decision to write: arm writes, keep TX off */
        g_dev[i].policy.writes_armed = 1;
        g_dev[i].policy.tx_allowed = 0;
    }

    /* steer the RX V beam of every chip to +20 deg (default lambda/2 ULA) */
    f5288_array_default(&arr);
    f5288_steer_codes(&arr, 20.0f, 0.0f, codes);
    for (i = 0; i < N_CHIPS; i++) {
        for (ch = 1; ch <= 4; ch++) {
            rc = f5288_set_channel(&g_dev[i], F5288_POL_V, (uint8_t)ch, 0, codes[ch - 1], 255, 1);
            if (rc != F5288_OK) return rc;
        }
    }
    return 0;
}

int main(void)
{
    return f5288_app();
}
