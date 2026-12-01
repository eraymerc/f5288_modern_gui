[English](README.md) | [Türkçe](README.tr.md)

# F5288 EVB Control

Resmî olmayan araç — Renesas/Axiro ile bağlantısı yoktur.

**F5288 28 GHz beamformer değerlendirme kartı** için çok platformlu masaüstü uygulaması (Go + Wails, sade HTML/CSS/JS).
Yalnızca Windows'ta çalışan üretici arayüzünün yerine geçer; karttaki FT2232H ile MPSSE SPI üzerinden konuşur.

## STM32 kütüphanesi (`f5288_lib/`)

F5288 ile ilgili tüm bilgi **[`f5288_lib/`](f5288_lib/README.tr.md)** içindedir. Bu, çekirdeğinde `malloc`, işletim sistemi çağrısı ve kayan nokta olmayan bir C99 kütüphanesidir.
Şunları kapsar:

- SPI çerçeveleri,
- register haritası,
- güvenlik sınıflaması,
- tek yazma yolu,
- sensör prosedürleri,
- kazanç tabloları,
- hüzme yönlendirme matematiği.

PC uygulaması bu kütüphaneyi cgo ile kullanır; **aynı dosyalar** son karttaki STM32H723 (Cortex-M7) için de derlenir.
API ve adım adım STM32CubeIDE rehberi için [`f5288_lib/README.tr.md`](f5288_lib/README.tr.md) dosyasına bakın.

## Mimari

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/architecture-dark.svg"><img alt="Architecture" src="docs/architecture-light.svg" width="900"></picture>

*Mimari: GUI ve MCP (yapay zekâ) yolları aynı izin/güvenlik kapılarından geçerek birleşir; PC uygulaması ve STM32 yazılımı aynı C çekirdeğini (f5288_lib) kullanır.*

Yandaki `eval_board/` klasörü (bu projenin parçası değildir) donanımda doğrulanmış Python referansını içerir.
Bu proje onun davranışını **taşır**; ondan dışa aktarılan altın test vektörleri, taşımanın bayt bayt aynı olduğunu kanıtlar.

## Ekranlar

Arayüz (`frontend/dist`, sade JS) bu metnin yazıldığı andaki haliyle anlatılmıştır. Mock'a karşı ekran görüntüleri: [`docs/screenshot_mock_channels.png`](docs/screenshot_mock_channels.png), [`docs/screenshot_mock_beam.png`](docs/screenshot_mock_beam.png).

| Ekran | Ne yapar |
|---|---|
| **Bağlantı çubuğu** | Cihaz seçimi (FTDI seri numaraları ve "Mock"), bağlan/kes, çözülmüş CHIP_ID (sınıf / 26-28-39 GHz / revizyonlar), adres, bağlantı durumu ve güvenlik anahtarları. |
| **Kanallar** | V1–V4 ve H1–H4 için kartlar: faz (derece ve 6 bitlik kod, 5,625° LSB), kazanç (0 dB = en yüksek, negatif = zayıflatma; datasheet Tablo 5/7) ve kanalın kendi etkinleştirme biti (VLUT/HLUT, §8.2/8.3). Her polarizasyonun kendi etkinleştirme ve RX/TX anahtarı vardır (CTRL_CFG V_EN/H_EN, V_TRn/H_TRn). Kanal ancak ikisi de açıkken aktiftir. |
| **Hüzme yönlendirme** | θ/φ girişleri ve canlı kutupsal + Kartezyen dizi faktörü grafiği (`PreviewSteer`); düzenlenebilir dizi geometrisinden (mm cinsinden eleman konumları, frekans) hesaplanır. "Apply to hardware" dört SET register'ını yazar. LUT oluşturucu bir açı listesi (veya tarama) hazırlar, bunu LCL_LUT_WR ile yazar ve hızlı hüzme yönlendirme ile elle ya da otomatik olarak adımlar. **Canlı hüzme (donanım)**, çipte gerçekten ayarlı olan kodları, etkinleştirmeleri ve kazançları geri okur (salt okuma) ve bu deseni kesikli önizlemenin üzerine düz çizgiyle çizer; tepe / tahmini açı ve "Önizlemeye kopyala" vardır. Yalnızca yazma çerçevelerinden (arayüz veya YZ) sonra yenilenir. |
| **Sensörler** | Çekirdek sıcaklığı (datasheet 5.1.4) ve TX güç dedektörleri (5.1.1/5.1.2); kutucuklar ve son N ölçümün grafikleri, isteğe bağlı otomatik yenileme. ADC'yi başlatmak bir register yazması olduğu için **Writes armed** gerekir. |
| **Register'lar (uzman)** | 114 register'ın hepsi: okuma / tümünü okuma, arama ve filtreler (≠ varsayılan, RW, RO), alan çözümü ve alan düzenleyici (kilitli), önerilen varsayılanlarla karşılaştırma, *Program defaults*, `dump_regs.py` ile aynı biçimde CSV dışa aktarma. Kaydedilmiş bir durumla karşılaştırma Profiller ekranındadır. |
| **Profiller** | Tüm RW register'ları ve dizi geometrisini JSON olarak kaydetme veya yükleme; fark görünümü (profil ve mevcut geri okuma). Yükleme normal yazma yolundan geçer. |
| **SPI kaydı** | Her çerçeve onaltılık olarak, çözülmüş anlamıyla (`LCL_REG_WR(chip=0x0, reg=0x6, latch=True, data=0x1100)`), sınıfıyla ve engellenip engellenmediğiyle gösterilir. |

## Yapay zekâ erişimi (MCP)

GUI, Claude Code / Claude Desktop'un uygulamayı araç olarak kullanabilmesi için bir MCP sunucusu çalıştırır. Yalnızca yerel bir sokette dinler (`$XDG_RUNTIME_DIR/f5288-control/mcp.sock`, izin 0600; Windows: kullanıcıya özel adlandırılmış boru). TCP portu yoktur. `f5288-control mcp-bridge` stdio'yu bu sokete aktarır ve USB'ye hiç dokunmaz; GUI çalışmıyorsa "F5288 Control is not running" cevabını verir.

> **Claude Code ile hızlı başlangıç**
> 1. GUI'yi (`f5288-control`) açın ve bir cihaza (veya "Mock"a) bağlanın. MCP sunucusu `read` seviyesinde dinler.
> 2. `claude mcp add f5288 -- <yol>/f5288-control mcp-bridge` komutunu çalıştırın.
> 3. Claude Code içinde `/mcp` yazın ve `f5288`'in bağlı olduğunu kontrol edin.
>
> Örnek istekler:
> - "F5288'in durumu ne?" (`get_status`)
> - "Tüm register'ları oku ve güç açılışı durumuyla karşılaştır." (`dump_registers`, `compare_to_poweron`)
> - "30°'ye yönlendirmeyi önizle: hangi faz kodları, tepe nerede?" (`preview_steer`)
>
> Claude'un yazabilmesi için "Writes armed"ı açın, sonra üst çubuktaki YZ rozetine tıklayıp `write` (veya `write_tx`) seçin; GUI onay ister. **YZ'yi durdur** her an `read`'e geri düşürür.

Claude Code:

```sh
claude mcp add f5288 -- <yol>/f5288-control mcp-bridge
```

Claude Desktop (`claude_desktop_config.json`, yerel stdio sunucusu):

```json
{ "mcpServers": { "f5288": { "command": "/yol/f5288-control", "args": ["mcp-bridge"] } } }
```

"Özel bağlayıcı" (custom connector) değil, yukarıdaki stdio kaydını kullanın: özel bağlayıcılara Anthropic'in bulutundan bağlanılır ve yerel sokete ulaşılamaz.

| Seviye (yalnızca GUI'den) | Araçlar | Ek koşul |
|---|---|---|
| `off` | sunucu dinlemiyor | — |
| `read` (her açılışta varsayılan) | `get_status`, `read_registers`, `dump_registers`, `get_channels`, `get_live_beam`, `preview_steer`, `read_lut`, `get_register_info` | — |
| `write` | + `set_channel`, `set_polarization`, `steer_beam`, `build_and_write_lut`, `fast_beam_step`, `program_defaults`, `read_temperature`, `read_power_detectors`, `write_register` (TX yok) | "Writes armed" |
| `write_tx` | + TX açabilen modlar (`mode: "tx"`, TX/PA register bitleri), 10 dk sonra biter | "Writes armed" + "TX / PA allowed" |

- Hiçbir araç seviyeyi veya güvenlik anahtarlarını değiştiremez. Yükseltmek GUI onayı ister; düşürmek tek tıktır.
- İzinler yeniden başlatmada, bağlantı kesilince ve "Writes armed" kapanınca `read`'e düşer; TX kapanınca `write_tx` → `write`.
- "Confirm every write" açıksa her YZ yazması GUI'de onaylanana kadar bekler (60 sn zaman aşımı).
- OTP ve diğer yasaklı bitler her seviyede reddedilir.
- **YZ'yi durdur** (üst çubuk) erişimi hemen `read`'e düşürür. YZ çerçeveleri SPI kaydında "MCP" etiketiyle görünür.
- Kaynaklar: `f5288://registers`, `f5288://spi-log`, `f5288://safety`.
- Emüle çip üzerinde başsız test sunucusu: `f5288cli -mock mcp-serve -socket <yol>`.

## Güvenlik modeli

1. **Varsayılan olarak salt okuma.** Bağlanınca yazmalar birbirinden bağımsız iki yerde kilitlenir:
   - C politikasında (`writes_armed = 0`),
   - `internal/ftdi` içindeki transport kilidinde. Bu kilit `LCL_REG_RD` veya `LCL_LUT_RD` olmayan her çerçeveyi ve her STRB/RESETB/LNASW sürme isteğini reddeder.

   STRB/RESETB/LNASW pinleri haritaya bile eklenmemiştir, çünkü ACBUS konumları yalnızca serigrafiden alınmıştır ve doğrulanmamıştır.
2. **"Writes armed".** Arayüz, yazma kilidini açmadan önce onay ister. Kilidi kapatmak TX iznini de kapatır.
3. **"TX / PA allowed"** ayrı bir anahtardır; o da onay ister ve yalnızca yazma kilidi açıkken açılabilir. Bu anahtar kapalıyken şunlar reddedilir:
   - CTRL_CFG V_TRn/H_TRn = 1, VLUT/HLUT TRn = 1;
   - ENV/ENH TX blok enable bitleri (önerilen varsayılan 0x1F0F TX_PA_EN içerdiği için *Program defaults* bu biti maskeler);
   - TRn = 1 ile hızlı hüzme yönlendirme;
   - TRX-toggle modunda STRB.
4. **Her zaman yasak** (anahtarlar ne olursa olsun): OTP_PROG (sigorta yakar), IO_TEST, SCAN_MODE, SHIFTREG_ADDR_PROG ve bozuk çerçeveler.
5. **"Confirm every write"** (isteğe bağlı), her yazma işleminden önce arayüzde bir onay sorusu gösterir. Backend bu bayrağı yalnızca durum bilgisinde bildirir.
6. Engellenen denemeler SPI kaydında `blocked: true` ile görünür.

RF portları sonlandırılmadan TX açmayın.

## Sensörler

| Kural | Ayrıntı |
|---|---|
| Ana bias açık olmalı | Okumalar önce MBIAS (0x05) bit 0'a bakar. EVB 0x8090 ile (bias kapalı) açılır; ADC doyar (≈500 °C). Bu durumda okuma `BIAS_OFF:` hatası verir ve hiçbir şey yazmaz. Çözüm: *Program defaults* veya MBIAS = 0x8093. |
| ADC zamanlaması | Bekleme süresi ADC_CLK'tan (0x0E) hesaplanır: 2 × dönüşüm süresi + 200 µs (64× ortalama ≈ kanal başına 1 ms). DONE kanal başınadır (START temizler; dönüşüm bitene kadar önceki değer görünür), bu yüzden değer yalnızca DONE=1 iken kullanılır. DONE=1 ve VALUE=0 geçersiz gösterilir. *Program defaults* OTP_CTRL/PCM_CTRL'e asla yazmaz. |
| Güç dedektörleri | TX çıkış gücünü ölçerler. Polarizasyon yayın yapmıyorsa (pol EN, TRn = TX, ENV/ENH TX bloğu açık değilse) hiçbir şey yazılmaz; arayüz nötr bir `TX_OFF` bilgi satırı gösterir. |
| Makullük | Sıcaklık kodu ≥ 1000 veya −40…125 °C dışı, PD kodu 0 veya 1023 geçersiz gösterilir. |
| Doğruluk | Kalibrasyonsuz (T0 = −263, datasheet §5.1): ±25 °C. |
| Kalibrasyon | Bekleme modu (bias açık, V_EN/H_EN kapalı), bilinen ortam sıcaklığı → *Calibrate*: T0 = T − 0,7715·D. `<kullanıcı config klasörü>/f5288-control/config.json` içine ve profillere kaydedilir. Aksi halde `NOT_STANDBY:` ile reddedilir. |

## Kurulum ve çalıştırma

### Linux (test edildi)

- Gerekenler: Go ≥ 1.26, zig (yalnızca Windows çapraz derlemesi için), webkit2gtk-4.1 ve GTK3 geliştirme paketleri, arm-none-eabi-gcc (yalnızca `stm32-check` için).
- USB erişimi: uygulama **usbfs'i doğrudan** kullanır (libusb yok, FTDI sürücüsü yok). Kullanıcınızın `/dev/bus/usb/BBB/DDD` dosyasına okuma-yazma erişimi olmalıdır. Masaüstü oturumunun verdiği ACL'i kullanabilir ya da bir udev kuralı ekleyebilirsiniz:

  ```
  # /etc/udev/rules.d/70-f5288-ftdi.rules
  SUBSYSTEM=="usb", ATTR{idVendor}=="0403", ATTR{idProduct}=="6010", MODE="0660", TAG+="uaccess"
  ```

- Bağlanınca `ftdi_sio` yalnızca **arayüz 0**'dan (A kanalı) ayrılır (USBDEVFS_DISCONNECT). Bağlantı kesilince, pencere kapanınca veya SIGINT/SIGTERM/SIGHUP gelince geri bağlanır; böylece `/dev/ttyUSB0/1` geri gelir. (Donanımda CLI ile doğrulandı; GUI aynı kodu kullanır ama yalnızca mock ile çalıştırıldı.)
- Bir çökme sürücüyü ayrık bırakırsa `build/bin/linux-amd64/f5288cli reattach` komutunu çalıştırın.

### Windows

- FTDI D2XX programla gelmez; FTDI'nin **CDM sürücü paketini** kurun (`ftd2xx.dll` sağlar, çalışma anında yüklenir).
- WebView2 çalışma ortamı gerekir; Windows 10/11'de hazır yüklüdür.
- Durum: **Linux'tan çapraz derlendi, Windows donanımında çalıştırılmadı.** CLI, Wine altında mock ile çalıştırıldı.

### macOS

- FTDI D2XX programla gelmez; FTDI'nin **D2XX** paketini kurun ve `libftd2xx.dylib` dosyasını `/usr/local/lib` altına kopyalayın.
- Arama sırası: `F5288_D2XX_PATH`, `/usr/local/lib`, `/opt/homebrew/lib`, programın yanı, .app içindeki `../Frameworks`.
- Eski macOS sürümlerinde Apple'ın `AppleUSBFTDI` sürücüsü cihazı önce sahiplenebilir. `sudo kextunload -b com.apple.driver.AppleUSBFTDI` komutunu çalıştırın veya FTDI'nin *D2xxHelper* aracını kullanın. FTDI'nin D2XX 1.4.30 notlarına göre yeni Apple VCP sürücüsü çakışmadan birlikte çalışır; bu doğrulanmadı.
- Durum: **yalnızca derleme kontrolü** yapıldı (`make darwin-check`); Mac'te veya donanımda test edilmedi.

### Derleme hedefleri

| Komut | Sonuç |
|---|---|
| `make` | Çalışılan platform için derler. |
| `make linux` | `build/bin/linux-amd64/` altına Wails derlemesi (`f5288-control`, `f5288cli`, `THIRD_PARTY_LICENSES.txt`). |
| `make windows` | Linux'tan `CC="zig cc -target x86_64-windows-gnu"` ile `build/bin/windows-amd64/` altına çapraz derleme. Windows'ta çalıştırılırsa yerel Wails derlemesi yapar. |
| `make darwin` | Mac'te `build/bin/darwin-universal/` altına universal `.app` üretir. Başka bir sistemde tek satırlık bir açıklamayla durur, çünkü Wails macOS SDK'sı ister. |
| `make darwin-check` | USB katmanının darwin/arm64, darwin/amd64 ve windows/amd64 için `go vet` kontrolü ve derlemesi. |
| `make test` | C kütüphanesi testleri, register tablosu kayma kontrolü, Go vet ve Go testleri (donanım gerekmez). |
| `make lib-test` | Yalnızca C kütüphanesi testleri ve kayma kontrolü. |
| `make stm32-check` | `f5288_lib` ve STM32H7 HAL portunun `arm-none-eabi-gcc -mcpu=cortex-m7` ile derlenmesi; float / malloc / global değişken yokluğu kontrolleriyle birlikte. |
| `make cli` | Yalnızca salt-okuma CLI. |
| `make icons` | `assets/icon/` dosyalarını Wails için `build/` altına kopyalar (uygulama simgesi, Windows `.exe` simgesi). Otomatik çalışır. |
| `make install-linux` | Programı, `.desktop` kaydını ve simgeleri `~/.local` altına kurar (sudo gerekmez). Önce `make linux` çalıştırın. |
| `make vectors` | Altın vektörleri `eval_board/` klasöründen yeniden üretir. |
| `make clean` | Derleme çıktılarını siler. |

Makefile, Wails v2.13.0 CLI'ını daha yeni bir `golang.org/x/tools` ile kendisi derleyip `build/tools/wails` altına koyar (`tools/wailscli` modülünden).
Bu gereklidir, çünkü hazır CLI Go 1.27'de `internal error: package "errors" without types` hatası verir.
Arayüz `window.go.app.App.*` metotlarını doğrudan çağırdığı için bağlama (binding) üretimi atlanır (`-skipbindings`).

Simgeler: kaynak `assets/icon/` klasörüdür (README'sine bakın). Linux pencere simgesi programa gömülüdür, `.exe` dosyası `icon.ico`'yu taşır, macOS `.app` içine `icon.icns` konur, favicon `frontend/dist/img/icon.svg`'dir. `make linux` ayrıca `build/bin/linux-amd64/` içine kopyalanmaya hazır bir `share/` ağacı (desktop dosyası ve hicolor PNG'ler) yazar.

Çalıştırma:

```sh
build/bin/linux-amd64/f5288-control                 # GUI (kendiliğinden bağlanmaz; denemek için "Mock" seçin)
build/bin/linux-amd64/f5288cli read 0x08            # salt-okuma CLI
build/bin/linux-amd64/f5288cli dump -compare ../eval_board/regdump_poweron_2026-12-01.csv
```

## Testler

`make test` dört test takımını çalıştırır:

- **C kütüphanesi**: Python referansından dışa aktarılan vektörlere karşı 8885 kontrol (çerçeveler, çözümleme, güvenlik, register'lar, faz yuvarlama, yazma yolu, kazanç, hüzme).
- **`internal/ftdi`**:
  - bir okuma dizisi için Go'nun ürettiği MPSSE bayt akışı, `transport.py`'nin gönderdiğiyle bayt bayt karşılaştırılır;
  - pyftdi'nin açılış ve kapanış çağrı sırası birebir kontrol edilir;
  - salt-okuma kilidi kontrol edilir;
  - Go mock'u, Python `MockTransport`'unun 46 adımına karşı yeniden oynatılır;
  - D2XX mantığı sahte bir fonksiyon tablosuyla çalıştırılır.
- **`internal/lib`**: cgo bağlayıcısı aynı vektörlere karşı ve mock üzerinde cihaz yazma yoluyla kontrol edilir.
- **`internal/app`**: bağlanan API'nin tamamı mock'a karşı test edilir: varsayılan salt okuma, engellenen çerçevelerin kaydı, kilit kuralları, her yazmayı onaylama, kanallar, hüzme/LUT/FBS, sensörler, profiller ve CSV.

Python referansının kendi testleri `make test`'in parçası değildir. `eval_board/` içine dosya yazılmaması için onları `-B -p no:cacheprovider` ile çalıştırın.

## Doğrulananlar ve doğrulanmayanlar

| Konu | Durum |
|---|---|
| Go usbfs transport'u ve C kütüphanesiyle CHIP_ID okuma | ✅ **donanımda**: `0x1421` (FT2232H FT9EXKR7, A kanalı, 1 MHz ve 3,75 MHz) |
| Tam salt-okuma register dökümü | ✅ **donanımda**: 114 register'ın 114'ü `eval_board/regdump_poweron_2026-12-01.csv` ile aynı; CSV dosyası bayt bayt aynı. Bkz. `docs/hw/HARDWARE_CHECK.txt` |
| LCL_LUT_RD | ✅ donanımda cevap veriyor (güç açılışında başlatılmamış SRAM); kanal/adres kodlaması kanıtlanmadı |
| Çıkışta / hatada / SIGINT'te ftdi_sio'nun geri bağlanması | ✅ donanımda (CLI) |
| GUI'nin gerçek donanımla kullanımı | ❌ yapılmadı: GUI yalnızca mock ile çalıştırıldı (ekran görüntüleri `docs/` altında) |
| SPI çerçeve biçimleri, register haritası, güvenlik kuralları | ✅ Python referansıyla bayt bayt aynı (PC testleri). Python referansının kendisi donanımda yalnızca okuma için doğrulanmıştır |
| **Herhangi bir yazma** (register, LUT, FBS, sensör, profil, varsayılanlar) | ❌ **donanıma hiç gönderilmedi**; yalnızca mock ile doğrulandı |
| STRB / RESETB / LNASW pinleri (ACBUS0/2/4) | ❌ yalnızca serigrafiden; doğrulanmadı, varsayılan olarak haritada yok |
| Mock'taki sensör ADC değerleri | ⚠️ yapay: mock DONE bitini ve makul kodları modeller; Python mock'u bunu yapmaz |
| Windows derlemesi | ⚠️ çapraz derlendi; CLI Wine altında mock ile çalıştı. Gerçek Windows'ta veya D2XX ile çalıştırılmadı |
| macOS | ⚠️ USB katmanı yalnızca derleme kontrolünden geçti |
| STM32 portu | ⚠️ yalnızca derleme kontrolü |
| Kazanç dB değerleri | datasheet tipik değerleri (Tablo 5/7), kalibre edilmemiş |
| Sıcaklık | kalibrasyona kadar ±25 °C (T0 = −263). BIAS_OFF / kalibrasyon mantığı yalnızca mock ile test edildi |

## Lisanslar

Üçüncü taraf Go modüllerinin lisansları her derleme çıktısının yanına `THIRD_PARTY_LICENSES.txt` olarak yazılır (`tools/collect_licenses.sh`).
