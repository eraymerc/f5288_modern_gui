/* Link-only stubs for `make stm32-check` (never used on a real target). */
#include "stm32h7xx_hal.h"

HAL_StatusTypeDef HAL_SPI_Transmit(SPI_HandleTypeDef *hspi, const uint8_t *pData, uint16_t Size,
                                   uint32_t Timeout)
{
    (void)hspi; (void)pData; (void)Size; (void)Timeout;
    return HAL_OK;
}

HAL_StatusTypeDef HAL_SPI_TransmitReceive(SPI_HandleTypeDef *hspi, const uint8_t *pTxData,
                                          uint8_t *pRxData, uint16_t Size, uint32_t Timeout)
{
    uint16_t i;
    (void)hspi; (void)pTxData; (void)Timeout;
    for (i = 0; i < Size; i++) pRxData[i] = 0;
    return HAL_OK;
}

void HAL_GPIO_WritePin(GPIO_TypeDef *GPIOx, uint16_t GPIO_Pin, GPIO_PinState PinState)
{
    if (PinState == GPIO_PIN_SET) GPIOx->BSRR = GPIO_Pin;
    else GPIOx->BSRR = (uint32_t)GPIO_Pin << 16;
}

void HAL_Delay(uint32_t Delay)
{
    (void)Delay;
}
