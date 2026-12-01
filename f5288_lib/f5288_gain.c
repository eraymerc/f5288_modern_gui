/*
 * f5288_gain.c - datasheet section 6.3, Tables 5 and 7 (typical, 28 GHz).
 * Values transcribed from the public datasheet (dB x 100).
 */
#include "f5288_gain.h"

/* Table 5 - TX VGA gain attenuation control (code descending) */
const f5288_gain_point_t f5288_tx_gain_table[] = {
    {255, 0},    {251, 50},   {247, 100},  {243, 140},  {239, 190},  {232, 260},
    {228, 310},  {224, 360},  {220, 400},  {216, 450},  {213, 500},  {208, 570},
    {207, 590},  {201, 640},  {196, 710},  {193, 750},  {189, 800},  {184, 860},
    {178, 910},  {177, 940},  {173, 1000}, {169, 1050}, {164, 1110}, {160, 1160},
    {155, 1200}, {152, 1250}, {148, 1310}, {145, 1360}, {140, 1400}, {135, 1450},
    {133, 1500}, {129, 1550}, {123, 1600}, {120, 1640}, {114, 1710}, {112, 1750},
    {106, 1800}, {105, 1830}, {101, 1890}, {97, 1940},  {94, 1970},  {90, 2020},
    {85, 2090},  {80, 2130},  {76, 2180},  {72, 2220},  {68, 2280},  {64, 2330},
    {60, 2360},  {56, 2400},  {52, 2470},  {51, 2500},  {45, 2550},  {40, 2590},
    {34, 2660},  {32, 2710},  {28, 2760},  {24, 2800},  {22, 2820},  {17, 2890},
    {12, 2920},
};
const size_t f5288_tx_gain_table_len = sizeof(f5288_tx_gain_table) / sizeof(f5288_tx_gain_table[0]);

/* Table 7 - RX VGA gain attenuation control, high-gain mode (code descending) */
const f5288_gain_point_t f5288_rx_gain_table[] = {
    {255, 0},    {251, 20},   {247, 50},   {243, 80},   {238, 100},  {236, 120},
    {231, 150},  {227, 170},  {223, 200},  {219, 220},  {215, 250},  {212, 270},
    {207, 300},  {203, 320},  {199, 350},  {194, 370},  {191, 390},  {188, 410},
    {183, 440},  {179, 470},  {176, 490},  {171, 520},  {168, 540},  {162, 570},
    {159, 590},  {156, 610},  {151, 640},  {147, 660},  {142, 690},  {138, 710},
    {135, 740},  {131, 770},  {126, 790},  {124, 810},  {117, 840},  {115, 850},
    {111, 880},  {106, 910},  {103, 930},  {98, 960},   {94, 980},   {90, 1000},
    {88, 1030},  {83, 1050},  {81, 1080},  {74, 1100},  {71, 1120},  {65, 1150},
    {62, 1170},  {59, 1190},  {58, 1220},  {49, 1250},  {46, 1270},  {45, 1300},
    {41, 1320},  {36, 1350},  {32, 1370},  {29, 1390},  {21, 1420},  {20, 1440},
    {16, 1470},  {10, 1500},  {7, 1510},   {3, 1550},
};
const size_t f5288_rx_gain_table_len = sizeof(f5288_rx_gain_table) / sizeof(f5288_rx_gain_table[0]);

uint16_t f5288_gain_atten_cdb(int tx, uint8_t code)
{
    const f5288_gain_point_t *t = tx ? f5288_tx_gain_table : f5288_rx_gain_table;
    size_t n = tx ? f5288_tx_gain_table_len : f5288_rx_gain_table_len;
    size_t i;
    if (code >= t[0].code) return t[0].atten_cdb;
    for (i = 1; i < n; i++) {
        if (code >= t[i].code) {
            /* interpolate between t[i] (lower code) and t[i-1] (higher code) */
            int32_t c0 = t[i].code, c1 = t[i - 1].code;
            int32_t a0 = t[i].atten_cdb, a1 = t[i - 1].atten_cdb;
            int32_t num = (a0 - a1) * (c1 - (int32_t)code);
            int32_t den = c1 - c0;
            return (uint16_t)(a1 + (num + den / 2) / den);
        }
    }
    return t[n - 1].atten_cdb;
}

uint8_t f5288_gain_code_for_atten(int tx, uint16_t atten_cdb)
{
    const f5288_gain_point_t *t = tx ? f5288_tx_gain_table : f5288_rx_gain_table;
    size_t n = tx ? f5288_tx_gain_table_len : f5288_rx_gain_table_len;
    size_t i, best = 0;
    uint16_t bd = 0xFFFF;
    for (i = 0; i < n; i++) {
        uint16_t d = (uint16_t)(t[i].atten_cdb > atten_cdb ? t[i].atten_cdb - atten_cdb
                                                           : atten_cdb - t[i].atten_cdb);
        if (d < bd) {
            bd = d;
            best = i;
        }
    }
    return t[best].code;
}
