/* GENERATED FILE - do not edit.
 * Source : eval_board/f5288/registers.py (sha256 prefix 3c02fce1c2fedda3)
 * Tool   : f5288_lib/tools/gen_regs.py
 * Content: F5288 Datasheet Rev 2.00 section 8 register map (8.1-8.59).
 */
#include "f5288_regs.h"
#if F5288_REG_COUNT != 114
#error register count mismatch with generator
#endif

static const f5288_field_t F_CTRL_CFG[] = {
    {"IO_TEST", 15, 15, F5288_ACC_WO, F5288_D("IO test mode (VIL/VIH, MISO VOL/VOH). Cleared only by power-on reset.")},
    {"RSV", 14, 14, F5288_ACC_WO, F5288_D("Reserved.")},
    {"SCAN_MODE", 13, 13, F5288_ACC_WO, F5288_D("Enable scan mode.")},
    {"RESET", 12, 12, F5288_ACC_WO, F5288_D("1 = reset the chip (self-clearing).")},
    {"SHIFTREG_ADDR_EN", 11, 11, F5288_ACC_RO, F5288_D("1 = shift-register address programmed and effective.")},
    {"SHIFTREG_ADDR_PROG", 10, 10, F5288_ACC_WO, F5288_D("Set, then (CSB kept low) shift 8 bits LSB-first into ADD0; old data out of ADD1. New chip address = shift_reg[7:0].")},
    {"SA_IDX", 9, 7, F5288_ACC_RW, F5288_D("Sub-array index.")},
    {"STROBE_PROG", 6, 4, F5288_ACC_RW, F5288_D("STRB function: 0 latch, 1 V TRX toggle, 2 H TRX toggle, 3 H+V TRX toggle, 4 V LUT inc, 5 H LUT inc, 6 H+V LUT inc.")},
    {"H_TRn", 3, 3, F5288_ACC_RW, F5288_D("Mirror of HLUT[14]. 0 = RXH, 1 = TXH.")},
    {"V_TRn", 2, 2, F5288_ACC_RW, F5288_D("Mirror of VLUT[14]. 0 = RXV, 1 = TXV.")},
    {"H_EN", 1, 1, F5288_ACC_RW, F5288_D("Enable H channels.")},
    {"V_EN", 0, 0, F5288_ACC_RW, F5288_D("Enable V channels.")},
};
static const f5288_field_t F_VLUT[] = {
    {"RSV", 15, 15, F5288_ACC_RO, F5288_D("Reserved.")},
    {"TRn", 14, 14, F5288_ACC_RW, F5288_D("Mirror of CTRL_CFG[2]. 0 = RXV, 1 = TXV.")},
    {"VLUT_PTR", 13, 4, F5288_ACC_RW, F5288_D("Updated by FBS commands. Writing loads SET buffers with LUT data.")},
    {"V4_EN", 3, 3, F5288_ACC_RW, F5288_D("Enable channel V4 when V_EN = 1.")},
    {"V3_EN", 2, 2, F5288_ACC_RW, F5288_D("Enable channel V3 when V_EN = 1.")},
    {"V2_EN", 1, 1, F5288_ACC_RW, F5288_D("Enable channel V2 when V_EN = 1.")},
    {"V1_EN", 0, 0, F5288_ACC_RW, F5288_D("Enable channel V1 when V_EN = 1.")},
};
static const f5288_field_t F_HLUT[] = {
    {"RSV", 15, 15, F5288_ACC_RO, F5288_D("Reserved.")},
    {"TRn", 14, 14, F5288_ACC_RW, F5288_D("Mirror of CTRL_CFG[3]. 0 = RXH, 1 = TXH.")},
    {"HLUT_PTR", 13, 4, F5288_ACC_RW, F5288_D("Updated by FBS commands. Writing loads SET buffers with LUT data.")},
    {"H4_EN", 3, 3, F5288_ACC_RW, F5288_D("Enable channel H4 when H_EN = 1.")},
    {"H3_EN", 2, 2, F5288_ACC_RW, F5288_D("Enable channel H3 when H_EN = 1.")},
    {"H2_EN", 1, 1, F5288_ACC_RW, F5288_D("Enable channel H2 when H_EN = 1.")},
    {"H1_EN", 0, 0, F5288_ACC_RW, F5288_D("Enable channel H1 when H_EN = 1.")},
};
static const f5288_field_t F_MBIAS[] = {
    {"SCTAT_CTRL", 15, 12, F5288_ACC_RW, F5288_D("Super CTAT bias control.")},
    {"SCTAT_TRIM", 11, 9, F5288_ACC_RW, F5288_D("Super CTAT bias trim.")},
    {"SCTAT_EN", 8, 8, F5288_ACC_RW, F5288_D("Super CTAT bias enable.")},
    {"PTAT2_SLOPE", 7, 5, F5288_ACC_RW, F5288_D("PTAT2 slope control.")},
    {"PTADJ", 4, 2, F5288_ACC_RW, F5288_D("Reference current level (+-30 %).")},
    {"VBG_SEL", 1, 1, F5288_ACC_RW, F5288_D("0 = BG from PTAT source, 1 = Brokaw BG.")},
    {"MBIAS_EN", 0, 0, F5288_ACC_RW, F5288_D("Master bias enable.")},
};
static const f5288_field_t F_SENS_EN[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TSENS_SEL", 12, 9, F5288_ACC_RW, F5288_D("1xxx = core sensor; 0111-0100 = H4-H1; 0011-0000 = V4-V1.")},
    {"TSENS_EN", 8, 8, F5288_ACC_RW, F5288_D("TSENSE engine enable.")},
    {"HTX4_PDET_EN", 7, 7, F5288_ACC_RW, F5288_D("PDET H4 enable.")},
    {"HTX3_PDET_EN", 6, 6, F5288_ACC_RW, F5288_D("PDET H3 enable.")},
    {"HTX2_PDET_EN", 5, 5, F5288_ACC_RW, F5288_D("PDET H2 enable.")},
    {"HTX1_PDET_EN", 4, 4, F5288_ACC_RW, F5288_D("PDET H1 enable.")},
    {"VTX4_PDET_EN", 3, 3, F5288_ACC_RW, F5288_D("PDET V4 enable.")},
    {"VTX3_PDET_EN", 2, 2, F5288_ACC_RW, F5288_D("PDET V3 enable.")},
    {"VTX2_PDET_EN", 1, 1, F5288_ACC_RW, F5288_D("PDET V2 enable.")},
    {"VTX1_PDET_EN", 0, 0, F5288_ACC_RW, F5288_D("PDET V1 enable.")},
};
static const f5288_field_t F_SENS_CTRL[] = {
    {"RSV", 15, 12, F5288_ACC_RW, F5288_D("Reserved.")},
    {"PD_BIAS_BUF_PROF", 11, 10, F5288_ACC_RW, F5288_D("PDET buffer bias profile.")},
    {"PD_BIAS_BUF_CTRL", 9, 7, F5288_ACC_RW, F5288_D("PDET buffer bias control.")},
    {"PD_BIAS_PROF", 6, 5, F5288_ACC_RW, F5288_D("PDET bias profile.")},
    {"PD_BIAS_CTRL", 4, 2, F5288_ACC_RW, F5288_D("PDET bias control.")},
    {"PD_BIAS_EN", 1, 1, F5288_ACC_RW, F5288_D("PDET bias enable.")},
    {"TSENS_CHOPPER_EN", 0, 0, F5288_ACC_RW, F5288_D("TSENS chopper enable.")},
};
static const f5288_field_t F_CHIP_ID[] = {
    {"ID_CLASS", 15, 14, F5288_ACC_RO, F5288_D("0 = beamformer.")},
    {"ID_FREQ", 13, 12, F5288_ACC_RO, F5288_D("0 = 26 GHz, 1 = 28 GHz, 2 = 39 GHz.")},
    {"BASE_REV", 11, 8, F5288_ACC_RO, F5288_D("Base layer revision (1 = V1XY ... 4 = V4XY).")},
    {"METAL_REV", 7, 4, F5288_ACC_RO, F5288_D("Metal layer revision (X in V1XY).")},
    {"VARIANTS", 3, 0, F5288_ACC_RO, F5288_D("Variant number (Y in V1XY).")},
};
static const f5288_field_t F_BIST[] = {
    {"RSV", 15, 8, F5288_ACC_RO, F5288_D("Reserved.")},
    {"SRAM_DONE", 7, 7, F5288_ACC_RO, F5288_D("0 = SRAM access requested, 1 = done.")},
    {"SRAM_ERR", 6, 4, F5288_ACC_RO, F5288_D("SRAM BIST error count (saturates at 7).")},
    {"SRAM_SEL", 3, 3, F5288_ACC_RW, F5288_D("0 = V SRAM, 1 = H SRAM.")},
    {"SRAM_CRC", 2, 2, F5288_ACC_RW, F5288_D("Write 1: request SRAM CRC (CRC-16 x^16+x^12+x^5+1, init 0xFFFF).")},
    {"SRAM_BIST", 1, 1, F5288_ACC_RW, F5288_D("Write 1: request SRAM BIST.")},
    {"SRAM_INIT", 0, 0, F5288_ACC_RW, F5288_D("Write 1: initialise all SRAM to 0.")},
};
static const f5288_field_t F_CRC_RESULT[] = {
    {"CRC_RESULT", 15, 0, F5288_ACC_RO, F5288_D("16-bit SRAM CRC result.")},
};
static const f5288_field_t F_ADC_SEL1[] = {
    {"EXT7", 15, 15, F5288_ACC_RW, F5288_D("-> 0x7F.")},
    {"EXT6", 14, 14, F5288_ACC_RW, F5288_D("Vbg_ptat.")},
    {"EXT5", 13, 13, F5288_ACC_RW, F5288_D("Vbg_por.")},
    {"EXT4", 12, 12, F5288_ACC_RW, F5288_D("DVDD/2.")},
    {"EXT3", 11, 11, F5288_ACC_RW, F5288_D("VDD/2.")},
    {"EXT2", 10, 10, F5288_ACC_RW, F5288_D("IDC_TEST 50 uA to AOUT pin.")},
    {"EXT1", 9, 9, F5288_ACC_RW, F5288_D("IDC_TEST 50 uA into internal 10 k (expect 0.5 V).")},
    {"TSENSE_H4", 8, 8, F5288_ACC_RW, F5288_D("-> 0x78.")},
    {"TSENSE_H3", 7, 7, F5288_ACC_RW, F5288_D("-> 0x77.")},
    {"TSENSE_H2", 6, 6, F5288_ACC_RW, F5288_D("-> 0x76.")},
    {"TSENSE_H1", 5, 5, F5288_ACC_RW, F5288_D("-> 0x75.")},
    {"TSENSE_V4", 4, 4, F5288_ACC_RW, F5288_D("-> 0x74.")},
    {"TSENSE_V3", 3, 3, F5288_ACC_RW, F5288_D("-> 0x73.")},
    {"TSENSE_V2", 2, 2, F5288_ACC_RW, F5288_D("-> 0x72.")},
    {"TSENSE_V1", 1, 1, F5288_ACC_RW, F5288_D("-> 0x71.")},
    {"TSENSE_CORE", 0, 0, F5288_ACC_RW, F5288_D("-> 0x70.")},
};
static const f5288_field_t F_ADC_SEL2[] = {
    {"PDREF_H4", 15, 15, F5288_ACC_RW, F5288_D("-> 0x6F.")},
    {"PDREF_H3", 14, 14, F5288_ACC_RW, F5288_D("-> 0x6E.")},
    {"PDREF_H2", 13, 13, F5288_ACC_RW, F5288_D("-> 0x6D.")},
    {"PDREF_H1", 12, 12, F5288_ACC_RW, F5288_D("-> 0x6C.")},
    {"PDREF_V4", 11, 11, F5288_ACC_RW, F5288_D("-> 0x6B.")},
    {"PDREF_V3", 10, 10, F5288_ACC_RW, F5288_D("-> 0x6A.")},
    {"PDREF_V2", 9, 9, F5288_ACC_RW, F5288_D("-> 0x69.")},
    {"PDREF_V1", 8, 8, F5288_ACC_RW, F5288_D("-> 0x68.")},
    {"PD_H4", 7, 7, F5288_ACC_RW, F5288_D("-> 0x67.")},
    {"PD_H3", 6, 6, F5288_ACC_RW, F5288_D("-> 0x66.")},
    {"PD_H2", 5, 5, F5288_ACC_RW, F5288_D("-> 0x65.")},
    {"PD_H1", 4, 4, F5288_ACC_RW, F5288_D("-> 0x64.")},
    {"PD_V4", 3, 3, F5288_ACC_RW, F5288_D("-> 0x63.")},
    {"PD_V3", 2, 2, F5288_ACC_RW, F5288_D("-> 0x62.")},
    {"PD_V2", 1, 1, F5288_ACC_RW, F5288_D("-> 0x61.")},
    {"PD_V1", 0, 0, F5288_ACC_RW, F5288_D("-> 0x60.")},
};
static const f5288_field_t F_ADC_CTRL[] = {
    {"RSV", 15, 14, F5288_ACC_RW, F5288_D("Reserved.")},
    {"IDC_TEST", 13, 11, F5288_ACC_RW, F5288_D("0 off, 1 Ibg, 2 Ipt, 3 Ipt2, 4 Isct (50 uA, on EXT1).")},
    {"PD_DIFF_MODE", 10, 10, F5288_ACC_RW, F5288_D("0 = software diff (PD-PDREF), 1 = no diff.")},
    {"OSC_FREQ", 9, 8, F5288_ACC_RW, F5288_D("0 = 80 MHz, 1 = 40 MHz, 2 = 20 MHz, 3 = off.")},
    {"OSC_EN", 7, 7, F5288_ACC_RW, F5288_D("Oscillator enable.")},
    {"AOUT_SEL", 6, 5, F5288_ACC_RW, F5288_D("0 = ADC input (ADC_SEL1/2), 1 cbn1_test, 2 vref 1.5 V, 3 vcm 0.9 V.")},
    {"AOUT_EN", 4, 4, F5288_ACC_RW, F5288_D("AOUT mux enable.")},
    {"LSB_SEL", 3, 3, F5288_ACC_RW, F5288_D("0 = LSB Vref/1023, 1 = Vref/1055.")},
    {"CHOPPER_EN", 2, 2, F5288_ACC_RW, F5288_D("Chopper enable.")},
    {"ADC_I_2X", 1, 1, F5288_ACC_RW, F5288_D("Double ADC bias current.")},
    {"ADC_START", 0, 0, F5288_ACC_RW, F5288_D("Start ADC operation.")},
};
static const f5288_field_t F_ADC_CLK[] = {
    {"RSV", 15, 15, F5288_ACC_RW, F5288_D("Reserved.")},
    {"ADC_AVG", 14, 12, F5288_ACC_RW, F5288_D("0 = none, 1-6 = 2^N averages, 7 = 2^6.")},
    {"BASE_CLK_CTRL", 11, 8, F5288_ACC_RW, F5288_D("BASE_CLK = OSC_60MHz/(N+1).")},
    {"ADC_CLK_HIGH", 7, 4, F5288_ACC_RW, F5288_D("ADC clock high width = BASE_CLK*(N+1).")},
    {"ADC_CLK_LOW", 3, 0, F5288_ACC_RW, F5288_D("ADC clock low width = BASE_CLK*(N+1).")},
};
static const f5288_field_t F_OTP_CTRL[] = {
    {"RSV", 15, 13, F5288_ACC_RO, F5288_D("Reserved.")},
    {"OTP_WR_BIT", 12, 10, F5288_ACC_RW, F5288_D("Bit number to burn during program mode.")},
    {"OTP_RW_ADDRESS", 9, 6, F5288_ACC_RW, F5288_D("OTP read/write address.")},
    {"OTP_PROG", 5, 5, F5288_ACC_RW, F5288_D("OTP program mode (IRREVERSIBLE fuse burning).")},
    {"OTP_POR", 4, 4, F5288_ACC_RW, F5288_D("OTP POR.")},
    {"OTP_CUR", 3, 2, F5288_ACC_RW, F5288_D("OTP current control.")},
    {"OTP_READ", 1, 1, F5288_ACC_RW, F5288_D("OTP read enable.")},
    {"OTP_EN", 0, 0, F5288_ACC_RW, F5288_D("OTP enable.")},
};
static const f5288_field_t F_PCM_CTRL[] = {
    {"RSV", 15, 7, F5288_ACC_RO, F5288_D("Reserved.")},
    {"PCM_CLK_DIV", 6, 3, F5288_ACC_RW, F5288_D("Counter duration = Tspi_clk/(N+1).")},
    {"PCM_CH_SEL", 2, 1, F5288_ACC_RW, F5288_D("0 = BJT, 1 = R, 2 = RC ring oscillator.")},
    {"PCM_START", 0, 0, F5288_ACC_RW, F5288_D("PCM start (auto-reset).")},
};
static const f5288_field_t F_SPARE1[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_SPARE2[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_DATA_PCM1[] = {
    {"RSV", 15, 12, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DATA_CH1", 11, 0, F5288_ACC_RO, F5288_D("CH1: BJT.")},
};
static const f5288_field_t F_DATA_PCM2[] = {
    {"RSV", 15, 12, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DATA_CH2", 11, 0, F5288_ACC_RO, F5288_D("CH2: R.")},
};
static const f5288_field_t F_DATA_PCM3[] = {
    {"RSV", 15, 12, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DATA_CH3", 11, 0, F5288_ACC_RO, F5288_D("CH3: RC.")},
};
static const f5288_field_t F_DATA_OTP1[] = {
    {"DATA_OTP_REG1", 15, 8, F5288_ACC_RO, F5288_D("OTP address 1.")},
    {"DATA_OTP_REG0", 7, 0, F5288_ACC_RO, F5288_D("OTP address 0.")},
};
static const f5288_field_t F_DATA_OTP2[] = {
    {"DATA_OTP_REG3", 15, 8, F5288_ACC_RO, F5288_D("OTP address 3.")},
    {"DATA_OTP_REG2", 7, 0, F5288_ACC_RO, F5288_D("OTP address 2.")},
};
static const f5288_field_t F_DATA_OTP3[] = {
    {"DATA_OTP_REG5", 15, 8, F5288_ACC_RO, F5288_D("OTP address 5.")},
    {"DATA_OTP_REG4", 7, 0, F5288_ACC_RO, F5288_D("OTP address 4.")},
};
static const f5288_field_t F_DATA_OTP4[] = {
    {"DATA_OTP_REG7", 15, 8, F5288_ACC_RO, F5288_D("OTP address 7.")},
    {"DATA_OTP_REG6", 7, 0, F5288_ACC_RO, F5288_D("OTP address 6.")},
};
static const f5288_field_t F_DATA_OTP5[] = {
    {"DATA_OTP_REG9", 15, 8, F5288_ACC_RO, F5288_D("OTP address 9.")},
    {"DATA_OTP_REG8", 7, 0, F5288_ACC_RO, F5288_D("OTP address 8.")},
};
static const f5288_field_t F_DATA_OTP6[] = {
    {"DATA_OTP_REG11", 15, 8, F5288_ACC_RO, F5288_D("OTP address 11.")},
    {"DATA_OTP_REG10", 7, 0, F5288_ACC_RO, F5288_D("OTP address 10.")},
};
static const f5288_field_t F_DATA_OTP7[] = {
    {"DATA_OTP_REG13", 15, 8, F5288_ACC_RO, F5288_D("OTP address 13.")},
    {"DATA_OTP_REG12", 7, 0, F5288_ACC_RO, F5288_D("OTP address 12.")},
};
static const f5288_field_t F_DATA_OTP8[] = {
    {"DATA_OTP_REG15", 15, 8, F5288_ACC_RO, F5288_D("OTP address 15.")},
    {"DATA_OTP_REG14", 7, 0, F5288_ACC_RO, F5288_D("OTP address 14.")},
};
static const f5288_field_t F_ENV[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PA_EN", 12, 12, F5288_ACC_RW, F5288_D("TX PA enable.")},
    {"TX_DA_EN", 11, 11, F5288_ACC_RW, F5288_D("TX DA enable.")},
    {"TX_PS_EN", 10, 10, F5288_ACC_RW, F5288_D("TX phase shifter enable.")},
    {"TX_VGA2_EN", 9, 9, F5288_ACC_RW, F5288_D("TX VGA2 enable.")},
    {"TX_VGA1_EN", 8, 8, F5288_ACC_RW, F5288_D("TX VGA1 enable.")},
    {"RSV", 7, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_LNA1_EN", 3, 3, F5288_ACC_RW, F5288_D("RX LNA1 enable.")},
    {"RX_LNA2_EN", 2, 2, F5288_ACC_RW, F5288_D("RX LNA2 enable.")},
    {"RX_PS_EN", 1, 1, F5288_ACC_RW, F5288_D("RX phase shifter enable.")},
    {"RX_VGA_EN", 0, 0, F5288_ACC_RW, F5288_D("RX VGA enable.")},
};
static const f5288_field_t F_RXV_LNA[] = {
    {"RSV", 15, 12, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_LNA2_PT", 11, 11, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_LNA2_BIAS", 10, 8, F5288_ACC_RW, F5288_D("Set LNA2 bias.")},
    {"RX_LNA1_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_LNA1_BIAS", 6, 3, F5288_ACC_RW, F5288_D("Set LNA1 bias.")},
    {"RX_LinMode", 2, 1, F5288_ACC_RW, F5288_D("0 = max gain, 1 = LNA1 -3 dB, 2 = LNA2 -3 dB, 3 = both (-6 dB).")},
    {"RX_LinMode_ExtPinEN", 0, 0, F5288_ACC_RW, F5288_D("1 = linearity mode gated by LNASW pin (LNASW=1 -> max gain).")},
};
static const f5288_field_t F_RXV_PS_VGA[] = {
    {"RSV", 15, 11, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_VGA_PT", 10, 10, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_VGA_BIAS", 9, 7, F5288_ACC_RW, F5288_D("Set VGA bias.")},
    {"RX_PS_CORR", 6, 4, F5288_ACC_RW, F5288_D("Phase shifter correction.")},
    {"RX_PS_PT", 3, 3, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_PS_BIAS", 2, 0, F5288_ACC_RW, F5288_D("Set phase shifter bias.")},
};
static const f5288_field_t F_RXV_SPARE1[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_RXV_SPARE2[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_TXV_PA[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PA_FB", 12, 12, F5288_ACC_RW, F5288_D("PA RC feedback control.")},
    {"TX_PA_BIASR", 11, 10, F5288_ACC_RW, F5288_D("PA bias resistor tuning.")},
    {"TX_PA_CASCCAP", 9, 8, F5288_ACC_RW, F5288_D("PA cascode capacitor tuning.")},
    {"TX_PA_BG", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = band-gap current source.")},
    {"TX_PA_CASCBIAS", 6, 4, F5288_ACC_RW, F5288_D("PA cascode bias.")},
    {"TX_PA_BIAS", 3, 0, F5288_ACC_RW, F5288_D("PA core bias.")},
};
static const f5288_field_t F_TXV_DRV[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_DA_INPUTRTUNE", 12, 12, F5288_ACC_RW, F5288_D("Driver input resistor tuning.")},
    {"TX_DA_INTERCTUNE", 11, 10, F5288_ACC_RW, F5288_D("Driver inter-stage capacitor tuning.")},
    {"TX_DA_INPUTCTUNE", 9, 8, F5288_ACC_RW, F5288_D("Driver input capacitor tuning.")},
    {"TX_DA_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_DA_CASCBIAS", 6, 4, F5288_ACC_RW, F5288_D("Driver cascode bias.")},
    {"TX_DA_BIAS", 3, 0, F5288_ACC_RW, F5288_D("Driver core bias.")},
};
static const f5288_field_t F_TXV_PS_VGA[] = {
    {"RSV", 15, 15, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PS_CORR", 14, 12, F5288_ACC_RW, F5288_D("Phase shifter correction.")},
    {"TX_PS_PT", 11, 11, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_PS_BIAS", 10, 8, F5288_ACC_RW, F5288_D("Set phase shifter bias.")},
    {"TX_VGA2_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_VGA2_BIAS", 6, 4, F5288_ACC_RW, F5288_D("Set VGA2 bias.")},
    {"TX_VGA1_PT", 3, 3, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_VGA1_BIAS", 2, 0, F5288_ACC_RW, F5288_D("Set VGA1 bias.")},
};
static const f5288_field_t F_TXV_SPARE1[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_TXV_SPARE2[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_PDETV[] = {
    {"RSV", 15, 8, F5288_ACC_RW, F5288_D("Reserved.")},
    {"PDET_ATEST", 7, 5, F5288_ACC_RW, F5288_D("PDET Atest control.")},
    {"PDET_Range", 4, 3, F5288_ACC_RW, F5288_D("Power range.")},
    {"PDET_AMPEN", 2, 2, F5288_ACC_RW, F5288_D("PDET differential amplifier enable.")},
    {"SW_BIAS", 1, 0, F5288_ACC_RW, F5288_D("RX antenna switch bias.")},
};
static const f5288_field_t F_ENH[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PA_EN", 12, 12, F5288_ACC_RW, F5288_D("TX PA enable.")},
    {"TX_DA_EN", 11, 11, F5288_ACC_RW, F5288_D("TX DA enable.")},
    {"TX_PS_EN", 10, 10, F5288_ACC_RW, F5288_D("TX phase shifter enable.")},
    {"TX_VGA2_EN", 9, 9, F5288_ACC_RW, F5288_D("TX VGA2 enable.")},
    {"TX_VGA1_EN", 8, 8, F5288_ACC_RW, F5288_D("TX VGA1 enable.")},
    {"RSV", 7, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_LNA1_EN", 3, 3, F5288_ACC_RW, F5288_D("RX LNA1 enable.")},
    {"RX_LNA2_EN", 2, 2, F5288_ACC_RW, F5288_D("RX LNA2 enable.")},
    {"RX_PS_EN", 1, 1, F5288_ACC_RW, F5288_D("RX phase shifter enable.")},
    {"RX_VGA_EN", 0, 0, F5288_ACC_RW, F5288_D("RX VGA enable.")},
};
static const f5288_field_t F_RXH_LNA[] = {
    {"RSV", 15, 12, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_LNA2_PT", 11, 11, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_LNA2_BIAS", 10, 8, F5288_ACC_RW, F5288_D("Set LNA2 bias.")},
    {"RX_LNA1_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_LNA1_BIAS", 6, 3, F5288_ACC_RW, F5288_D("Set LNA1 bias.")},
    {"RX_LinMode", 2, 1, F5288_ACC_RW, F5288_D("0 = max gain, 1 = LNA1 -3 dB, 2 = LNA2 -3 dB, 3 = both (-6 dB).")},
    {"RX_LinMode_ExtPinEN", 0, 0, F5288_ACC_RW, F5288_D("1 = linearity mode gated by LNASW pin (LNASW=1 -> max gain).")},
};
static const f5288_field_t F_RXH_PS_VGA[] = {
    {"RSV", 15, 11, F5288_ACC_RW, F5288_D("Reserved.")},
    {"RX_VGA_PT", 10, 10, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_VGA_BIAS", 9, 7, F5288_ACC_RW, F5288_D("Set VGA bias.")},
    {"RX_PS_CORR", 6, 4, F5288_ACC_RW, F5288_D("Phase shifter correction.")},
    {"RX_PS_PT", 3, 3, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"RX_PS_BIAS", 2, 0, F5288_ACC_RW, F5288_D("Set phase shifter bias.")},
};
static const f5288_field_t F_RXH_SPARE1[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_RXH_SPARE2[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_TXH_PA[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PA_FB", 12, 12, F5288_ACC_RW, F5288_D("PA RC feedback control.")},
    {"TX_PA_BIASR", 11, 10, F5288_ACC_RW, F5288_D("PA bias resistor tuning.")},
    {"TX_PA_CASCCAP", 9, 8, F5288_ACC_RW, F5288_D("PA cascode capacitor tuning.")},
    {"TX_PA_BG", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = band-gap current source.")},
    {"TX_PA_CASCBIAS", 6, 4, F5288_ACC_RW, F5288_D("PA cascode bias.")},
    {"TX_PA_BIAS", 3, 0, F5288_ACC_RW, F5288_D("PA core bias.")},
};
static const f5288_field_t F_TXH_DRV[] = {
    {"RSV", 15, 13, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_DA_INPUTRTUNE", 12, 12, F5288_ACC_RW, F5288_D("Driver input resistor tuning.")},
    {"TX_DA_INTERCTUNE", 11, 10, F5288_ACC_RW, F5288_D("Driver inter-stage capacitor tuning.")},
    {"TX_DA_INPUTCTUNE", 9, 8, F5288_ACC_RW, F5288_D("Driver input capacitor tuning.")},
    {"TX_DA_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_DA_CASCBIAS", 6, 4, F5288_ACC_RW, F5288_D("Driver cascode bias.")},
    {"TX_DA_BIAS", 3, 0, F5288_ACC_RW, F5288_D("Driver core bias.")},
};
static const f5288_field_t F_TXH_PS_VGA[] = {
    {"RSV", 15, 15, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_PS_CORR", 14, 12, F5288_ACC_RW, F5288_D("Phase shifter correction.")},
    {"TX_PS_PT", 11, 11, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_PS_BIAS", 10, 8, F5288_ACC_RW, F5288_D("Set phase shifter bias.")},
    {"TX_VGA2_PT", 7, 7, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_VGA2_BIAS", 6, 4, F5288_ACC_RW, F5288_D("Set VGA2 bias.")},
    {"TX_VGA1_PT", 3, 3, F5288_ACC_RW, F5288_D("0 = PTAT, 1 = PTAT2 current source.")},
    {"TX_VGA1_BIAS", 2, 0, F5288_ACC_RW, F5288_D("Set VGA1 bias.")},
};
static const f5288_field_t F_TXH_SPARE1[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_TXH_SPARE2[] = {
    {"RSV", 15, 0, F5288_ACC_RW, F5288_D("Reserved.")},
};
static const f5288_field_t F_PDETH[] = {
    {"RSV", 15, 8, F5288_ACC_RW, F5288_D("Reserved.")},
    {"PDET_ATEST", 7, 5, F5288_ACC_RW, F5288_D("PDET Atest control.")},
    {"PDET_Range", 4, 3, F5288_ACC_RW, F5288_D("Power range.")},
    {"PDET_AMPEN", 2, 2, F5288_ACC_RW, F5288_D("PDET differential amplifier enable.")},
    {"SW_BIAS", 1, 0, F5288_ACC_RW, F5288_D("RX antenna switch bias.")},
};
static const f5288_field_t F_RXV1_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXV1_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXV1_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXV1_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXV2_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXV2_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXV2_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXV2_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXV3_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXV3_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXV3_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXV3_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXV4_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXV4_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXV4_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXV4_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXH1_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXH1_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXH1_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXH1_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXH2_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXH2_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXH2_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXH2_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXH3_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXH3_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXH3_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXH3_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_RXH4_SET[] = {
    {"RX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("RX phase: [7:6] process corr., [5:0] phase x 5.625 deg.")},
    {"RX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("RX VGA gain code (255 = max).")},
};
static const f5288_field_t F_TXH4_SET[] = {
    {"TX_PHASE_CTRL", 15, 8, F5288_ACC_RW, F5288_D("TX phase: [7:2] phase x 5.625 deg, [1:0] process corr.")},
    {"TX_GAIN_CTRL", 7, 0, F5288_ACC_RW, F5288_D("TX VGA gain code (255 = max).")},
};
static const f5288_field_t F_RXH4_BIAS[] = {
    {"SPARE", 15, 4, F5288_ACC_RW, F5288_D("Spare.")},
    {"RX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("RX gain mode (1 = low-gain mode).")},
    {"RX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("RX channel bias.")},
};
static const f5288_field_t F_TXH4_BIAS[] = {
    {"RSV", 15, 4, F5288_ACC_RW, F5288_D("Reserved.")},
    {"TX_GAIN_MODE", 3, 3, F5288_ACC_RW, F5288_D("TX gain mode.")},
    {"TX_CH_BIAS", 2, 0, F5288_ACC_RW, F5288_D("TX channel bias.")},
};
static const f5288_field_t F_DATA_ADC_CH1[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH2[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH3[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH4[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH5[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH6[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH7[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH8[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH9[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH10[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH11[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH12[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH13[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH14[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH15[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH16[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH17[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH18[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH19[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH20[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH21[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH22[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH23[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH24[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH25[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH26[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH27[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH28[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH29[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH30[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH31[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};
static const f5288_field_t F_DATA_ADC_CH32[] = {
    {"RSV", 15, 11, F5288_ACC_RO, F5288_D("Reserved.")},
    {"DONE", 10, 10, F5288_ACC_RO, F5288_D("ADC status.")},
    {"VALUE", 9, 0, F5288_ACC_RO, F5288_D("ADC data.")},
};

const f5288_reg_t f5288_regs[F5288_REG_COUNT] = {
    {"CTRL_CFG", 0x00, 0x0000, "8.1", F5288_D("Control Configuration"), F5288_D(""), F_CTRL_CFG, 12},
    {"VLUT", 0x01, 0x000F, "8.2", F5288_D("V-pol LUT Address Pointer"), F5288_D(""), F_VLUT, 7},
    {"HLUT", 0x02, 0x000F, "8.3", F5288_D("H-pol LUT Address Pointer"), F5288_D(""), F_HLUT, 7},
    {"MBIAS", 0x05, 0x8093, "8.4", F5288_D("Master Bias Control 1"), F5288_D(""), F_MBIAS, 7},
    {"SENS_EN", 0x06, 0x0000, "8.5", F5288_D("PDET Enable"), F5288_D(""), F_SENS_EN, 11},
    {"SENS_CTRL", 0x07, 0x0630, "8.6", F5288_D("Master Bias Control 2"), F5288_D(""), F_SENS_CTRL, 7},
    {"CHIP_ID", 0x08, 0x1300, "8.7", F5288_D("Chip ID"), F5288_D(""), F_CHIP_ID, 5},
    {"BIST", 0x09, 0x0000, "8.8", F5288_D("SRAM BIST"), F5288_D(""), F_BIST, 7},
    {"CRC_RESULT", 0x0A, 0x0000, "8.9", F5288_D("SRAM CRC Result"), F5288_D(""), F_CRC_RESULT, 1},
    {"ADC_SEL1", 0x0B, 0x0000, "8.10", F5288_D("ADC Channel Select 1"), F5288_D(""), F_ADC_SEL1, 16},
    {"ADC_SEL2", 0x0C, 0x0000, "8.11", F5288_D("ADC Channel Select 2"), F5288_D(""), F_ADC_SEL2, 16},
    {"ADC_CTRL", 0x0D, 0x0000, "8.12", F5288_D("ADC Control"), F5288_D(""), F_ADC_CTRL, 11},
    {"ADC_CLK", 0x0E, 0x6B30, "8.13", F5288_D("ADC Clock Control"), F5288_D(""), F_ADC_CLK, 5},
    {"OTP_CTRL", 0x0F, 0x0000, "8.14", F5288_D("OTP Control"), F5288_D(""), F_OTP_CTRL, 8},
    {"PCM_CTRL", 0x10, 0x0000, "8.15", F5288_D("PCM Control"), F5288_D(""), F_PCM_CTRL, 4},
    {"SPARE1", 0x11, 0x0000, "8.16", F5288_D("TOP Spare 1"), F5288_D(""), F_SPARE1, 1},
    {"SPARE2", 0x12, 0x0000, "8.17", F5288_D("TOP Spare 2"), F5288_D(""), F_SPARE2, 1},
    {"DATA_PCM1", 0x15, 0x0000, "8.18", F5288_D("PCM Data 1"), F5288_D(""), F_DATA_PCM1, 2},
    {"DATA_PCM2", 0x16, 0x0000, "8.19", F5288_D("PCM Data 2"), F5288_D(""), F_DATA_PCM2, 2},
    {"DATA_PCM3", 0x17, 0x0000, "8.20", F5288_D("PCM Data 3"), F5288_D(""), F_DATA_PCM3, 2},
    {"DATA_OTP1", 0x18, 0x0000, "8.21", F5288_D("OTP Data 1"), F5288_D(""), F_DATA_OTP1, 2},
    {"DATA_OTP2", 0x19, 0x0000, "8.22", F5288_D("OTP Data 2"), F5288_D(""), F_DATA_OTP2, 2},
    {"DATA_OTP3", 0x1A, 0x0000, "8.23", F5288_D("OTP Data 3"), F5288_D(""), F_DATA_OTP3, 2},
    {"DATA_OTP4", 0x1B, 0x0000, "8.24", F5288_D("OTP Data 4"), F5288_D(""), F_DATA_OTP4, 2},
    {"DATA_OTP5", 0x1C, 0x0000, "8.25", F5288_D("OTP Data 5"), F5288_D(""), F_DATA_OTP5, 2},
    {"DATA_OTP6", 0x1D, 0x0000, "8.26", F5288_D("OTP Data 6"), F5288_D(""), F_DATA_OTP6, 2},
    {"DATA_OTP7", 0x1E, 0x0000, "8.27", F5288_D("OTP Data 7"), F5288_D(""), F_DATA_OTP7, 2},
    {"DATA_OTP8", 0x1F, 0x0000, "8.28", F5288_D("OTP Data 8"), F5288_D(""), F_DATA_OTP8, 2},
    {"ENV", 0x20, 0x1F0F, "8.29", F5288_D("V TRX Block Enable"), F5288_D(""), F_ENV, 11},
    {"RXV_LNA", 0x21, 0x0BA8, "8.30", F5288_D("V LNA Control"), F5288_D(""), F_RXV_LNA, 7},
    {"RXV_PS_VGA", 0x22, 0x020C, "8.31", F5288_D("V RX PS/VGA Control"), F5288_D(""), F_RXV_PS_VGA, 6},
    {"RXV_SPARE1", 0x23, 0x0000, "8.32", F5288_D("V RX Spare 1"), F5288_D(""), F_RXV_SPARE1, 1},
    {"RXV_SPARE2", 0x24, 0x0000, "8.33", F5288_D("V RX Spare 2"), F5288_D(""), F_RXV_SPARE2, 1},
    {"TXV_PA", 0x25, 0x1CB7, "8.34", F5288_D("V TX PA Control"), F5288_D("Recommended 0x1CD8 for VDDPA = 3.3 V."), F_TXV_PA, 7},
    {"TXV_DRV", 0x26, 0x00E9, "8.35", F5288_D("V TX Driver Control"), F5288_D(""), F_TXV_DRV, 7},
    {"TXV_PS_VGA", 0x27, 0x0C5C, "8.36", F5288_D("V TX PS/VGA Control"), F5288_D(""), F_TXV_PS_VGA, 8},
    {"TXV_SPARE1", 0x28, 0x0000, "8.37", F5288_D("V TX Spare 1"), F5288_D(""), F_TXV_SPARE1, 1},
    {"TXV_SPARE2", 0x29, 0x0000, "8.38", F5288_D("V TX Spare 2"), F5288_D(""), F_TXV_SPARE2, 1},
    {"PDETV", 0x2A, 0x0042, "8.39", F5288_D("V PDET Control"), F5288_D(""), F_PDETV, 5},
    {"ENH", 0x30, 0x1F0F, "8.40", F5288_D("H TRX Block Enable"), F5288_D(""), F_ENH, 11},
    {"RXH_LNA", 0x31, 0x0BA8, "8.41", F5288_D("H LNA Control"), F5288_D(""), F_RXH_LNA, 7},
    {"RXH_PS_VGA", 0x32, 0x020C, "8.42", F5288_D("H RX PS/VGA Control"), F5288_D(""), F_RXH_PS_VGA, 6},
    {"RXH_SPARE1", 0x33, 0x0000, "8.43", F5288_D("H RX Spare 1"), F5288_D(""), F_RXH_SPARE1, 1},
    {"RXH_SPARE2", 0x34, 0x0000, "8.44", F5288_D("H RX Spare 2"), F5288_D(""), F_RXH_SPARE2, 1},
    {"TXH_PA", 0x35, 0x1CB7, "8.45", F5288_D("H TX PA Control"), F5288_D("Recommended 0x1CD8 for VDDPA = 3.3 V."), F_TXH_PA, 7},
    {"TXH_DRV", 0x36, 0x00E9, "8.46", F5288_D("H TX Driver Control"), F5288_D(""), F_TXH_DRV, 7},
    {"TXH_PS_VGA", 0x37, 0x0C5C, "8.47", F5288_D("H TX PS/VGA Control"), F5288_D(""), F_TXH_PS_VGA, 8},
    {"TXH_SPARE1", 0x38, 0x0000, "8.48", F5288_D("H TX Spare 1"), F5288_D(""), F_TXH_SPARE1, 1},
    {"TXH_SPARE2", 0x39, 0x0000, "8.49", F5288_D("H TX Spare 2"), F5288_D(""), F_TXH_SPARE2, 1},
    {"PDETH", 0x3A, 0x0042, "8.50", F5288_D("H PDET Control"), F5288_D(""), F_PDETH, 5},
    {"RXV1_SET", 0x40, 0x40FF, "8.51", F5288_D("V1 RX SET"), F5288_D(""), F_RXV1_SET, 2},
    {"TXV1_SET", 0x41, 0x00FF, "8.52", F5288_D("V1 TX SET"), F5288_D(""), F_TXV1_SET, 2},
    {"RXV1_BIAS", 0x42, 0x0003, "8.53", F5288_D("V1 RX Bias"), F5288_D(""), F_RXV1_BIAS, 3},
    {"TXV1_BIAS", 0x43, 0x000C, "8.54", F5288_D("V1 TX Bias"), F5288_D(""), F_TXV1_BIAS, 3},
    {"RXV2_SET", 0x44, 0x40FF, "8.51", F5288_D("V2 RX SET"), F5288_D(""), F_RXV2_SET, 2},
    {"TXV2_SET", 0x45, 0x00FF, "8.52", F5288_D("V2 TX SET"), F5288_D(""), F_TXV2_SET, 2},
    {"RXV2_BIAS", 0x46, 0x0003, "8.53", F5288_D("V2 RX Bias"), F5288_D(""), F_RXV2_BIAS, 3},
    {"TXV2_BIAS", 0x47, 0x000C, "8.54", F5288_D("V2 TX Bias"), F5288_D(""), F_TXV2_BIAS, 3},
    {"RXV3_SET", 0x48, 0x40FF, "8.51", F5288_D("V3 RX SET"), F5288_D(""), F_RXV3_SET, 2},
    {"TXV3_SET", 0x49, 0x00FF, "8.52", F5288_D("V3 TX SET"), F5288_D(""), F_TXV3_SET, 2},
    {"RXV3_BIAS", 0x4A, 0x0003, "8.53", F5288_D("V3 RX Bias"), F5288_D(""), F_RXV3_BIAS, 3},
    {"TXV3_BIAS", 0x4B, 0x000C, "8.54", F5288_D("V3 TX Bias"), F5288_D(""), F_TXV3_BIAS, 3},
    {"RXV4_SET", 0x4C, 0x40FF, "8.51", F5288_D("V4 RX SET"), F5288_D(""), F_RXV4_SET, 2},
    {"TXV4_SET", 0x4D, 0x00FF, "8.52", F5288_D("V4 TX SET"), F5288_D(""), F_TXV4_SET, 2},
    {"RXV4_BIAS", 0x4E, 0x0003, "8.53", F5288_D("V4 RX Bias"), F5288_D(""), F_RXV4_BIAS, 3},
    {"TXV4_BIAS", 0x4F, 0x000C, "8.54", F5288_D("V4 TX Bias"), F5288_D(""), F_TXV4_BIAS, 3},
    {"RXH1_SET", 0x50, 0x40FF, "8.55", F5288_D("H1 RX SET"), F5288_D(""), F_RXH1_SET, 2},
    {"TXH1_SET", 0x51, 0x00FF, "8.56", F5288_D("H1 TX SET"), F5288_D(""), F_TXH1_SET, 2},
    {"RXH1_BIAS", 0x52, 0x0003, "8.57", F5288_D("H1 RX Bias"), F5288_D(""), F_RXH1_BIAS, 3},
    {"TXH1_BIAS", 0x53, 0x000C, "8.58", F5288_D("H1 TX Bias"), F5288_D(""), F_TXH1_BIAS, 3},
    {"RXH2_SET", 0x54, 0x40FF, "8.55", F5288_D("H2 RX SET"), F5288_D(""), F_RXH2_SET, 2},
    {"TXH2_SET", 0x55, 0x00FF, "8.56", F5288_D("H2 TX SET"), F5288_D(""), F_TXH2_SET, 2},
    {"RXH2_BIAS", 0x56, 0x0003, "8.57", F5288_D("H2 RX Bias"), F5288_D(""), F_RXH2_BIAS, 3},
    {"TXH2_BIAS", 0x57, 0x000C, "8.58", F5288_D("H2 TX Bias"), F5288_D(""), F_TXH2_BIAS, 3},
    {"RXH3_SET", 0x58, 0x40FF, "8.55", F5288_D("H3 RX SET"), F5288_D(""), F_RXH3_SET, 2},
    {"TXH3_SET", 0x59, 0x00FF, "8.56", F5288_D("H3 TX SET"), F5288_D(""), F_TXH3_SET, 2},
    {"RXH3_BIAS", 0x5A, 0x0003, "8.57", F5288_D("H3 RX Bias"), F5288_D(""), F_RXH3_BIAS, 3},
    {"TXH3_BIAS", 0x5B, 0x000C, "8.58", F5288_D("H3 TX Bias"), F5288_D(""), F_TXH3_BIAS, 3},
    {"RXH4_SET", 0x5C, 0x40FF, "8.55", F5288_D("H4 RX SET"), F5288_D(""), F_RXH4_SET, 2},
    {"TXH4_SET", 0x5D, 0x00FF, "8.56", F5288_D("H4 TX SET"), F5288_D(""), F_TXH4_SET, 2},
    {"RXH4_BIAS", 0x5E, 0x0003, "8.57", F5288_D("H4 RX Bias"), F5288_D(""), F_RXH4_BIAS, 3},
    {"TXH4_BIAS", 0x5F, 0x000C, "8.58", F5288_D("H4 TX Bias"), F5288_D(""), F_TXH4_BIAS, 3},
    {"DATA_ADC_CH1", 0x60, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_V1"), F_DATA_ADC_CH1, 3},
    {"DATA_ADC_CH2", 0x61, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_V2"), F_DATA_ADC_CH2, 3},
    {"DATA_ADC_CH3", 0x62, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_V3"), F_DATA_ADC_CH3, 3},
    {"DATA_ADC_CH4", 0x63, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_V4"), F_DATA_ADC_CH4, 3},
    {"DATA_ADC_CH5", 0x64, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_H1"), F_DATA_ADC_CH5, 3},
    {"DATA_ADC_CH6", 0x65, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_H2"), F_DATA_ADC_CH6, 3},
    {"DATA_ADC_CH7", 0x66, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_H3"), F_DATA_ADC_CH7, 3},
    {"DATA_ADC_CH8", 0x67, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PD_H4"), F_DATA_ADC_CH8, 3},
    {"DATA_ADC_CH9", 0x68, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_V1"), F_DATA_ADC_CH9, 3},
    {"DATA_ADC_CH10", 0x69, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_V2"), F_DATA_ADC_CH10, 3},
    {"DATA_ADC_CH11", 0x6A, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_V3"), F_DATA_ADC_CH11, 3},
    {"DATA_ADC_CH12", 0x6B, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_V4"), F_DATA_ADC_CH12, 3},
    {"DATA_ADC_CH13", 0x6C, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_H1"), F_DATA_ADC_CH13, 3},
    {"DATA_ADC_CH14", 0x6D, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_H2"), F_DATA_ADC_CH14, 3},
    {"DATA_ADC_CH15", 0x6E, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_H3"), F_DATA_ADC_CH15, 3},
    {"DATA_ADC_CH16", 0x6F, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("PDREF_H4"), F_DATA_ADC_CH16, 3},
    {"DATA_ADC_CH17", 0x70, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_CORE"), F_DATA_ADC_CH17, 3},
    {"DATA_ADC_CH18", 0x71, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_V1"), F_DATA_ADC_CH18, 3},
    {"DATA_ADC_CH19", 0x72, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_V2"), F_DATA_ADC_CH19, 3},
    {"DATA_ADC_CH20", 0x73, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_V3"), F_DATA_ADC_CH20, 3},
    {"DATA_ADC_CH21", 0x74, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_V4"), F_DATA_ADC_CH21, 3},
    {"DATA_ADC_CH22", 0x75, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_H1"), F_DATA_ADC_CH22, 3},
    {"DATA_ADC_CH23", 0x76, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_H2"), F_DATA_ADC_CH23, 3},
    {"DATA_ADC_CH24", 0x77, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_H3"), F_DATA_ADC_CH24, 3},
    {"DATA_ADC_CH25", 0x78, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("TSENSE_H4"), F_DATA_ADC_CH25, 3},
    {"DATA_ADC_CH26", 0x79, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH26, 3},
    {"DATA_ADC_CH27", 0x7A, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH27, 3},
    {"DATA_ADC_CH28", 0x7B, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH28, 3},
    {"DATA_ADC_CH29", 0x7C, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH29, 3},
    {"DATA_ADC_CH30", 0x7D, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH30, 3},
    {"DATA_ADC_CH31", 0x7E, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D(""), F_DATA_ADC_CH31, 3},
    {"DATA_ADC_CH32", 0x7F, 0x0000, "8.59", F5288_D("ADC Data"), F5288_D("EXT7"), F_DATA_ADC_CH32, 3},
};

/* offset -> index into f5288_regs, -1 = undefined offset */
const int8_t f5288_reg_index[128] = {
    0, 1, 2, -1, -1, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13,
    14, 15, 16, -1, -1, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27,
    28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, -1, -1, -1, -1, -1,
    39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, -1, -1, -1, -1, -1,
    50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 64, 65,
    66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81,
    82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 92, 93, 94, 95, 96, 97,
    98, 99, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113,
};
