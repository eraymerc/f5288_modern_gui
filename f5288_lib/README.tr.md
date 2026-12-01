[English](README.md) | [Türkçe](README.tr.md)

# f5288_lib — F5288 beamformer için taşınabilir C99 kontrol kütüphanesi

`f5288_lib`, projede F5288 28 GHz beamformer ile konuşan kısımdır.
**Aynı C dosyaları** iki yerde çalışır:

- PC uygulamasında cgo üzerinden (`internal/lib`),
- son karttaki STM32H723 MCU'da küçük bir HAL portu üzerinden (`ports/stm32_hal/`).

Resmî olmayan araç — Renesas/Axiro ile bağlantısı yoktur.

## Tasarım kuralları

| Kural | Nasıl zorlanıyor |
|---|---|
| C99, sabit genişlikli tipler | `-std=c99 -Wall -Wextra -Wpedantic -Werror` (PC), `-Wconversion -Werror` (ARM) |
| `malloc` yok, işletim sistemi çağrısı yok, stdio yok | Çekirdek nesneler `f5288_*`, `memset` ve `memcpy` dışında bir sembole başvurursa `make stm32-check` hata verir |
| Çekirdekte kayan nokta yok | `make stm32-check` çekirdeği `-mfloat-abi=soft` ile yeniden derler; herhangi bir `__aeabi_f*`/`__aeabi_d*` çağrısında hata verir |
| Global değişken durum yok | Çekirdek nesnelerde `.data`/`.bss` sembolü varsa `make stm32-check` hata verir. Tüm durum `f5288_dev_t` içinde tutulduğu için istenen sayıda çip sürülebilir (SPI1…SPI5) |
| Kayan nokta sadece gerektiği yerde | Hüzme yönlendirme matematiği isteğe bağlı `f5288_beam.c` dosyasındadır |

**Çekirdek** dosyalar: `f5288_proto.c`, `f5288_regs.c`, `f5288_regs_table.c`, `f5288_safety.c`, `f5288_dev.c`, `f5288_gain.c`.
**İsteğe bağlı** dosya: `f5288_beam.c`.

## API özeti

| Başlık dosyası | İçerik |
|---|---|
| `f5288.h` | Tamsayı çekirdeğinin şemsiye başlığı. |
| `f5288_types.h` | Hata kodları (`F5288_OK`, `F5288_ERR_LOCKED`, `F5288_ERR_TX`, `F5288_ERR_FORBIDDEN`, `F5288_ERR_CANCELLED`, `F5288_ERR_BIAS_OFF`, `F5288_ERR_ADC_NODATA` …), `F5288_POL_V/H`, `f5288_pin_t` (STRB, RESETB, LNASW), `f5288_strerror()`. |
| `f5288_proto.h` | 8 SPI modunun hepsi için çerçeve üreticileri (§7.1, Tablo 12–20): `f5288_lcl_reg_rd/wr`, `f5288_gbl_reg_wr`, `f5288_lcl_lut_rd/wr`, `f5288_gbl_lut_wr`, `f5288_lcl_fst_bm_str`, `f5288_gbl_fst_bm_str`. Ayrıca `f5288_parse_read()`, `f5288_decode()`, `f5288_frame_mode/len()` ve `f5288_is_read_mode()`. |
| `f5288_regs.h` | `f5288_regs[114]`: üretilmiş register haritası (§8). Her kayıtta offset, ad, önerilen varsayılan değer, bölüm, başlık ve alanlar bulunur; her alanın bit aralığı ve RW/RO/WO erişimi vardır. Arama yardımcıları: `f5288_reg_by_offset/name`, `f5288_reg_field`, `f5288_field_get/set/mask`, `f5288_reg_writable_mask`, `f5288_reg_wo_mask`. SET kelimesi yardımcıları (§6.3/6.4, Tablo 9/10): `f5288_phase_code_udeg`, `f5288_tx/rx_phase_byte`, `f5288_set_word`, `f5288_set_reg_offset`. Açıklama metinlerini çıkarmak için `F5288_NO_DESC` tanımlanır. |
| `f5288_safety.h` | `f5288_assess(frame)` bir çerçeveyi **read / write / tx / forbidden** olarak sınıflar. Bozuk çerçeve forbidden sayılır. `f5288_assess_strobe(strobe_prog)` bir STRB darbesini sınıflar. |
| `f5288_dev.h` | Port yapısı üzerinde çalışan cihaz API'si. |
| `f5288_gain.h` | Datasheet Tablo 5 (TX) ve Tablo 7'ye (RX high-gain) göre VGA kodu ↔ tipik zayıflama: `f5288_gain_atten_cdb`, `f5288_gain_code_for_atten`. |
| `f5288_beam.h` *(isteğe bağlı, float)* | Dizi geometrisi (`f5288_array_t`; varsayılan 28 GHz'de 4 elemanlı λ/2 ULA) ve `f5288_steer_phases/codes`. `f5288_array_factor[_codes]` bir hüzmeyi değerlendirir, `f5288_estimate_angle` tersini verir (kod → açı). `f5288_phase_code_deg`, Python `round()` ile birebir aynı sonucu verir. |

### Port yapısı

```c
typedef struct {
    int  (*spi_xfer)(void *ctx, const uint8_t *tx, uint8_t *rx, size_t n); /* çerçeve boyunca CSB düşük; rx NULL olabilir */
    int  (*gpio_set)(void *ctx, f5288_pin_t pin, int level);              /* NULL olabilir */
    void (*delay_us)(void *ctx, uint32_t us);                              /* gerçek gecikme, sensörler için ZORUNLU */
    void *ctx;
} f5288_port_t;
```

### Cihaz API'si (`f5288_dev.h`)

```c
f5288_dev_t dev;                          /* her çip için bir tane              */
f5288_init(&dev, &port, chip_addr);       /* salt okuma, TX kapalı              */
f5288_read_reg(&dev, 0x08, &id);          /* LCL_REG_RD - hiç kilit açma gerekmez */
f5288_read_lut(&dev, ch, pol, addr, &v);  /* LCL_LUT_RD                         */

dev.policy.writes_armed = 1;              /* bilinçli kullanıcı kararı          */
dev.policy.tx_allowed   = 0;              /* TX / PA kapalı kalır               */
dev.policy.confirm      = my_confirm;     /* isteğe bağlı: her grupta bir kez   */

f5288_write_reg(&dev, reg, value, latch);
f5288_write_lut_entry(&dev, pol, addr, words4);       /* bir hüzme durumu, 1 onay */
f5288_beam_steer(&dev, pol, addr, tx, latch);         /* hızlı hüzme yönlendirme  */
f5288_set_channel(&dev, pol, ch, tx, phase_code, gain_code, latch);
f5288_get_channel(&dev, pol, ch, tx, &chan);
f5288_set_pol_enable / f5288_set_channel_enable / f5288_set_trx / f5288_modify_reg
f5288_strobe(&dev);  f5288_pin_write(&dev, F5288_PIN_RESETB, level);
f5288_bias_enabled(&dev, &on);  f5288_standby(&dev, &sb);   /* yalnızca okuma (8.4, 5.1) */
f5288_read_temp_code(&dev, &code);        /* datasheet 5.1.4, yazma kilidi açık olmalı */
f5288_read_pdet_codes(&dev, pol_mask, c); /* datasheet 5.1.1-5.1.3              */
```

**Tek yazma yolu.** Durum değiştiren her çerçeve `f5288_write_frames()` üzerinden geçer:

1. Yazma kilidi açık değilse `F5288_ERR_LOCKED` döner; hiçbir şey sınıflanmaz ve gönderilmez.
2. Her çerçeveyi sınıflar.
3. Yasaklı çerçeveleri `F5288_ERR_FORBIDDEN` ile reddeder. Bu her zaman geçerlidir.
4. `tx_allowed` açık değilse TX/PA çerçevelerini `F5288_ERR_TX` ile reddeder.
5. Onay geri çağrısı tanımlıysa grup için bir kez çağrılır. "Hayır" cevabı `F5288_ERR_CANCELLED` döndürür.
6. Çerçeveleri gönderir.

Bir ret sonrasında `dev.last` ve `dev.last_frame` reddedilen çerçeveyi tarif eder; böylece kayda geçirilebilir.
Pin işlemleri (STRB/RESETB/LNASW) de aynı kilit ve onaydan geçer.

| Tehlike | Kural |
|---|---|
| CTRL_CFG V_TRn/H_TRn, VLUT/HLUT TRn, ENV/ENH TX enable bitleri (12:8), TRn=1 ile FBS, TRX-toggle modunda STRB | `tx_allowed` gerekir |
| CTRL_CFG IO_TEST / SCAN_MODE / SHIFTREG_ADDR_PROG, OTP_CTRL OTP_PROG, bozuk çerçeve | **her zaman reddedilir** |

Sensör yardımcıları önce MBIAS_EN'e (0x05 bit 0) bakar; bias kapalıysa `F5288_ERR_BIAS_OFF` döner ve hiçbir şey yazmaz.
Ölçüm: ADC_CTRL ← 0, sensör etkinleştirme, 1 ms oturma, seçim + START, sonra `delay_us` ile `2 × f5288_adc_conv_us(ADC_CLK, n) + 200 µs` bekleme, okuma, geri yükleme (START temizlenmiş).
DONE (bit 10) kanal başınadır: START yalnızca seçili sonuç register'larında DONE'u temizler; bu register'lar dönüşüm bitene kadar (80 MHz ve ADC_CLK 0x6B30 ile ≈1 ms) önceki değeri göstermeye devam eder. START kendiliğinden temizlenmez. Kütüphane önce bekler, sonra DONE=1 şartı arar ve DONE=0 iken asla değer döndürmez (`F5288_ERR_TIMEOUT`). DONE=1 ve VALUE=0 durumunda `F5288_ERR_ADC_NODATA` döner.
`f5288_standby`, bias açıkken hiçbir polarizasyonun aktif olmadığını bildirir (V_EN/H_EN ve herhangi bir ENV/ENH blok biti).
Sensör yardımcıları 0x06, 0x07, 0x0B, 0x0C ve 0x0D register'larının önceki değerlerini saklar ve iş bitince geri yazar.
Bu davranış datasheet'ten farklıdır: datasheet prosedürü sabit "kapalı" değerler yazar.

## STM32CubeIDE'ye ekleme (STM32H723ZG / NUCLEO-H723ZG)

1. **CubeMX: SPI** (her F5288 için bir SPIx; datasheet §7.1 / Tablo 21'e göre):
   - Mode: *Full-Duplex Master*, Data Size *8 bits*, First Bit *MSB First*.
   - CPOL *Low*, CPHA *1 Edge*. Bu, SPI mod 0'dır.
   - NSS: *Disable / Software*. CSB, başlangıçta **yüksek** olan sıradan bir GPIO çıkışıdır. H7'de bu yöntem donanım NSS'ine, `MasterKeepIOState`'e ve FIFO davranışına tercih edilir.
   - Hız: datasheet sınırları **okuma ≤ 65 MHz, yazma ≤ 95 MHz**. Düşük hızla başlayın (ör. 1–10 MHz), CHIP_ID kontrolünden sonra artırın.
   - F5288 lojik girişleri en fazla **2,1 V** kabul eder; 1,8 V I/O veya seviye çevirici kullanın.
2. **CubeMX: GPIO.** Her çip için bir CS pini ayarlayın. STRB, RESETB ve LNASW isteğe bağlıdır; kullanılıyorsa güvenli durumda başlamalıdır (RESETB yüksek).
3. **Dosyaları kopyalayın**, ör. `Drivers/f5288_lib/` altına:
   - `f5288.h f5288_types.h f5288_proto.[ch] f5288_regs.[ch] f5288_regs_table.c f5288_safety.[ch] f5288_dev.[ch] f5288_gain.[ch]`
   - isteğe bağlı olarak `f5288_beam.[ch]`
   - `ports/stm32_hal/f5288_port_stm32.[ch]`
   - `ports/stm32_hal/stub_hal/` klasörünü **kopyalamayın**; o yalnızca PC'deki derleme kontrolü içindir.
4. **Include yolları.** *Project → Properties → C/C++ Build → Settings → MCU GCC Compiler → Include paths* altına `Drivers/f5288_lib` ekleyin.
   - Port varsayılan olarak `stm32h7xx_hal.h` dosyasını içerir.
   - Başka bir aile için `F5288_STM32_HAL_HEADER="stm32f4xx_hal.h"` tanımlayın.
   - Flash'tan kazanmak için `-DF5288_NO_DESC` ekleyin.
5. **Kod.** Örnek için `ports/stm32_hal/example_main.c` dosyasına bakın; iki ayrı SPI hattında iki çip sürer:

   ```c
   static f5288_stm32_ctx_t ctx = { .hspi = &hspi1, .cs_port = GPIOA, .cs_pin = GPIO_PIN_4 };
   static f5288_port_t port;  static f5288_dev_t dev;
   f5288_stm32_port_init(&port, &ctx);
   f5288_init(&dev, &port, 0);
   uint16_t id;  f5288_chip_id(&dev, &id);   /* 0x1xxx beklenir (EVB: 0x1421) */
   ```

   Port `HAL_SPI_TransmitReceive`, `HAL_SPI_Transmit` ve `HAL_GPIO_WritePin` kullanır.
   `delay_us`, `SystemCoreClock`'a göre ayarlanmış bir bekleme döngüsüdür.
6. **H7 önbellekleri.** Yoklamalı (polling) HAL çağrıları D-cache açıkken sorunsuzdur. İleride yazılacak bir DMA portu ise şunlardan birini gerektirir:
   - tamponların önbelleğe alınmayan RAM'de (MPU) olması, ya da
   - her aktarım etrafında `SCB_CleanDCache_by_Addr` / `SCB_InvalidateDCache_by_Addr` çağrılması.

   Ayrıca DMA1/2'nin DTCM'e erişemediğini unutmayın.

Bu klasördeki ve `ports/stm32_hal/` içindeki `compile_flags.txt` dosyaları clangd'yi stub HAL'e yönlendirir; böylece editördeki yanlış "header bulunamadı" hataları kaybolur.

## PC ve MCU aynı kodu kullanır

```
PC uygulaması (Go/Wails) ── cgo ──► f5288_lib (bu klasör) ◄── HAL portu ── STM32H723
                             port.spi_xfer = Go → FTDI MPSSE        port.spi_xfer = HAL_SPI_TransmitReceive
```

`internal/lib/core_*.c` dosyaları bu klasördeki dosyaları doğrudan `#include` eder. Böylece PC ve MCU derlemeleri birebir aynı kaynak kodu derler.
Uygulamanın MCP (yapay zekâ) yolu da burada biter: yazmaları aynı tek yazma yolundan ve güvenlik kapısından geçer; politikası verilen MCP seviyesini asla aşmayan ayrı bir `f5288_dev_t` kullanılır.

## Testler: Python referansıyla bayt eşitliği

`eval_board/` altındaki Python uygulaması donanımda doğrulanmıştır. `tools/export_vectors.py` ondan altın vektörleri üretip `tests/test_vectors.h` ve `../testdata/test_vectors.json` dosyalarına yazar.

`make test` (PC, `zig cc` veya `cc`) şunları kontrol eder:

- **Çerçeveler:** 332 üretici çağrısı `protocol.py` ile bayt bayt aynı olmalıdır; aralık hataları da dahildir.
- **Çözümleme ve güvenlik:** 348 çerçeve çözülür ve `safety.py`'ye göre sınıflanır. Her STROBE_PROG değeri için strobe sınıflaması da kontrol edilir.
- **Faz:** 62 faz yuvarlama durumu; eşit uzaklık durumları da dahildir (Python gibi çifte yuvarlama).
- **Register'lar:** 114 register'ın hepsi `registers.py` ile karşılaştırılır (offset, ad, varsayılan, okunabilirlik, yazılabilir maske, alan sayısı). Her register'ın alanları 16 biti tam olarak kaplamalıdır.
- **Yazma yolu:** cihaz politikası sahte (mock) bir porta karşı test edilir: varsayılan kilit, yasaklı bitler, TX kapısı, tek onay, iptal, düzeltme bitlerinin korunması ve sensörlerin register'ları geri yüklemesi. Kazanç tabloları ve hüzme matematiği de kontrol edilir: 28 GHz'de λ/2, 30° için kodlar {0,48,32,16}, ters dönüşüm −60…60° aralığında 1,5° içinde.

Şu anki sonuç: `f5288_lib tests: 8885 checks, 0 failed`.

`make regen-check`, `f5288_regs_table.c` dosyasını `registers.py`'den yeniden üretip farkı kontrol eder. Böylece tablo zamanla kayamaz.

Register tablosu `tools/gen_regs.py` ile üretilir; elle değiştirmeyin.

```sh
make test          # PC birim testleri
make regen-check   # register tablosu == registers.py
make stm32-check   # arm-none-eabi-gcc -mcpu=cortex-m7 -mfpu=fpv5-d16 -mfloat-abi=hard -DSTM32H723xx
make vectors       # altın vektörleri yeniden üret (pyftdi kurulu eval_board/.venv gerekir)
```

## Durum

| Konu | Durum |
|---|---|
| Çerçeve üreticileri, register haritası, güvenlik sınıflaması | ✅ Python referansıyla bayt bayt aynı (PC testleri) |
| Gerçek donanımda okuma yolu (LCL_REG_RD) | ✅ PC uygulamasının Go usbfs transport'u ve bu kütüphaneyle. CHIP_ID 0x1421; tam döküm Python dökümüyle aynı |
| Gerçek donanımda yazma yolu | ❌ hiç gönderilmedi; yalnızca mock ile test edildi |
| STM32 HAL portu | ⚠️ **yalnızca derleme kontrolü** yapıldı (Cortex-M7, stub HAL). MCU'da çalıştırılmadı |
| Sensör prosedürleri (5.1.x) | ⚠️ yalnızca mock |
| Kazanç dB tabloları | datasheet tipik değerleri (Tablo 5/7), kalibre edilmemiş |
