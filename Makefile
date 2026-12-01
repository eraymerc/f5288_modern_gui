# F5288 EVB control - top-level build (GNU make; needs go and zig - the Wails
# v2.13.0 CLI is built from tools/wailscli into build/tools/wails).
#
#   make            build for the host platform (linux / darwin / windows)
#   make linux      native Wails build            -> build/bin/linux-amd64/
#   make windows    cross-build from Linux (zig cc as the cgo compiler)
#                                                   -> build/bin/windows-amd64/
#   make darwin     native build on macOS only (universal binary)
#                                                   -> build/bin/darwin-universal/
#   make darwin-check  compile/vet the macOS + Windows USB backends from Linux
#   make cli        read-only command line tool    -> build/bin/<os>/f5288cli
#   make test       C library tests + Go tests (no hardware)
#   make lib-test   C library host tests only
#   make stm32-check   compile f5288_lib + STM32 HAL port for Cortex-M7 (H723)
#   make vectors    re-export golden vectors from the Python reference
#   make icons      copy assets/icon/* to where Wails expects them (build/)
#   make install-linux  install binary, .desktop and icons under ~/.local
#   make clean      remove build outputs (keeps Wails' build/ assets)

GO      ?= go
# Wails v2.13.0 CLI rebuilt with a newer golang.org/x/tools (the stock CLI
# fails on Go 1.27 export data, see tools/wailscli/tools.go).  Override with
# WAILS=wails to use an installed CLI.
WAILS   ?= $(CURDIR)/build/tools/wails$(EXE)
ZIG     ?= zig
UNAME_S := $(shell uname -s)
OUT     := build/bin
WAILS_DEP := $(if $(filter $(CURDIR)/build/tools/%,$(WAILS)),$(WAILS))
TAGS_LINUX ?= webkit2_41

ifeq ($(UNAME_S),Linux)
  HOST := linux
else ifeq ($(UNAME_S),Darwin)
  HOST := darwin
else
  HOST := windows
  EXE  := .exe
endif

.PHONY: all linux windows darwin darwin-check cli test lib-test stm32-check go-test vectors \
        check-no-ftd2xx clean icons linux-bundle install-linux

all: $(HOST)

$(CURDIR)/build/tools/wails$(EXE): tools/wailscli/go.mod tools/wailscli/go.sum
	cd tools/wailscli && $(GO) build -o $@ github.com/wailsapp/wails/v2/cmd/wails

# ---------------------------------------------------------------- icons
# assets/icon is the source (see assets/icon/README.md).  Wails reads
# build/appicon.png (all platforms) and build/windows/icon.ico (the .exe
# resource it compiles into a .syso).  The Linux window icon is embedded
# in main.go; macOS gets icon.icns copied into the .app by "make darwin".
ICON_SIZES := 16 24 32 48 64 128 256 512
icons:
	@mkdir -p build/windows
	cp -f assets/icon/appicon.png build/appicon.png
	cp -f assets/icon/icon.ico build/windows/icon.ico

# ---------------------------------------------------------------- Linux
linux: icons $(if $(filter linux,$(HOST)),$(WAILS_DEP))
ifneq ($(HOST),linux)
	@echo "make linux: run this on a Linux host (Wails cannot cross-compile to Linux)"; exit 1
endif
	$(WAILS) build -platform linux/amd64 -tags $(TAGS_LINUX) -trimpath -m -nosyncgomod -skipbindings
	@mkdir -p $(OUT)/linux-amd64
	mv -f $(OUT)/f5288-control $(OUT)/linux-amd64/f5288-control
	sh tools/collect_licenses.sh $(OUT)/linux-amd64/f5288-control $(OUT)/linux-amd64/THIRD_PARTY_LICENSES.txt
	CGO_ENABLED=1 $(GO) build -trimpath -o $(OUT)/linux-amd64/f5288cli ./cmd/f5288cli
	@$(MAKE) --no-print-directory linux-bundle
	@$(MAKE) --no-print-directory check-no-ftd2xx
	@echo "linux build: $(OUT)/linux-amd64/"

# ---------------------------------------------------------------- Windows
# On Linux: cross-compile with zig as the C compiler (cgo is needed for
# f5288_lib).  zig's linker ignores Go's -mwindows, so the GUI subsystem is
# requested explicitly (otherwise a console window opens with the app).
# On Windows: plain native wails build (needs a cgo C compiler, e.g. MSYS2 gcc).
windows: icons $(WAILS_DEP)
ifeq ($(HOST),windows)
	$(WAILS) build -platform windows/amd64 -trimpath -m -nosyncgomod -skipbindings
else
	CGO_ENABLED=1 CC="$(ZIG) cc -target x86_64-windows-gnu" CXX="$(ZIG) c++ -target x86_64-windows-gnu" \
	  $(WAILS) build -platform windows/amd64 -trimpath -m -nosyncgomod -skipbindings \
	  -ldflags "-extldflags=-Wl,--subsystem,windows"
endif
	@mkdir -p $(OUT)/windows-amd64
	mv -f $(OUT)/f5288-control.exe $(OUT)/windows-amd64/f5288-control.exe
	sh tools/collect_licenses.sh $(OUT)/windows-amd64/f5288-control.exe $(OUT)/windows-amd64/THIRD_PARTY_LICENSES.txt
	CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="$(ZIG) cc -target x86_64-windows-gnu" \
	  $(GO) build -trimpath -o $(OUT)/windows-amd64/f5288cli.exe ./cmd/f5288cli
	@$(MAKE) --no-print-directory check-no-ftd2xx
	@echo "windows build: $(OUT)/windows-amd64/ (install FTDI's CDM driver for ftd2xx.dll; not bundled)"

# ---------------------------------------------------------------- macOS
darwin: $(if $(filter darwin,$(HOST)),icons $(WAILS_DEP))
ifneq ($(HOST),darwin)
	@echo "make darwin: must be run on a Mac (Wails cannot cross-compile to macOS: it needs the macOS SDK). From Linux use 'make darwin-check'."; exit 1
else
	$(WAILS) build -platform darwin/universal -trimpath -m -nosyncgomod -skipbindings
	@mkdir -p $(OUT)/darwin-universal
	rm -rf $(OUT)/darwin-universal/f5288-control.app
	mv -f $(OUT)/f5288-control.app $(OUT)/darwin-universal/
	cp -f assets/icon/icon.icns $(OUT)/darwin-universal/f5288-control.app/Contents/Resources/iconfile.icns
	sh tools/collect_licenses.sh $(OUT)/darwin-universal/f5288-control.app/Contents/MacOS/f5288-control $(OUT)/darwin-universal/THIRD_PARTY_LICENSES.txt
	$(GO) build -trimpath -o $(OUT)/darwin-universal/f5288cli ./cmd/f5288cli
	@$(MAKE) --no-print-directory check-no-ftd2xx
	@echo "darwin build: $(OUT)/darwin-universal/ (install FTDI D2XX: libftd2xx.dylib, not bundled)"
endif

# The USB layers are pure Go (purego / syscall) and can be checked from any host.
darwin-check:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) vet ./internal/ftdi/...
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) vet ./internal/ftdi/...
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) vet ./internal/ftdi/...
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build -o /dev/null ./internal/ftdi/
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -o /dev/null ./internal/ftdi/
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) vet ./internal/mcpipc/
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) vet ./internal/mcpipc/
	@echo "darwin-check OK: darwin/arm64, darwin/amd64 and windows/amd64 USB backends compile and vet clean"

# ---------------------------------------------------------------- tools / tests
cli:
	@mkdir -p $(OUT)/$(HOST)
	CGO_ENABLED=1 $(GO) build -trimpath -o $(OUT)/$(HOST)/f5288cli ./cmd/f5288cli

lib-test:
	$(MAKE) -C f5288_lib test regen-check

stm32-check:
	$(MAKE) -C f5288_lib stm32-check

go-test:
	CGO_ENABLED=1 $(GO) vet ./internal/... ./cmd/...
	CGO_ENABLED=1 $(GO) test -count=1 ./internal/... ./cmd/...

test: lib-test go-test

vectors:
	$(MAKE) -C f5288_lib vectors

# Ethics rule 4.1: FTDI D2XX binaries are never bundled.
check-no-ftd2xx:
	@if find . -path ./f5288_lib/build -prune -o \( -iname '*ftd2xx*.dll' -o -iname 'libftd2xx*' \) -print | grep -q .; then \
	   echo "ERROR: FTDI D2XX binary found in the tree / build output"; exit 1; fi
	@echo "check-no-ftd2xx: OK (no ftd2xx.dll / libftd2xx.* in the project or build output)"

# ---------------------------------------------------------------- Linux desktop integration
# Ready-to-copy bundle next to the binary: .desktop file + hicolor PNGs.
linux-bundle:
	@mkdir -p $(OUT)/linux-amd64/share/applications
	cp -f assets/icon/f5288-control.desktop $(OUT)/linux-amd64/share/applications/
	@for s in $(ICON_SIZES); do \
	  mkdir -p $(OUT)/linux-amd64/share/icons/hicolor/$${s}x$${s}/apps; \
	  cp -f assets/icon/png/icon-$$s.png $(OUT)/linux-amd64/share/icons/hicolor/$${s}x$${s}/apps/f5288-control.png; \
	done
	cp -f assets/icon/png/icon-256.png $(OUT)/linux-amd64/f5288-control.png

# Installs for the current user only (no sudo): ~/.local/bin and ~/.local/share.
PREFIX ?= $(HOME)/.local
install-linux:
	@test -x $(OUT)/linux-amd64/f5288-control || { echo "run 'make linux' first"; exit 1; }
	install -Dm755 $(OUT)/linux-amd64/f5288-control $(PREFIX)/bin/f5288-control
	install -Dm755 $(OUT)/linux-amd64/f5288cli $(PREFIX)/bin/f5288cli
	@for s in $(ICON_SIZES); do \
	  install -Dm644 assets/icon/png/icon-$$s.png $(PREFIX)/share/icons/hicolor/$${s}x$${s}/apps/f5288-control.png; \
	done
	install -Dm644 assets/icon/f5288-control.desktop $(PREFIX)/share/applications/f5288-control.desktop
	sed -i 's|^Exec=.*|Exec=$(PREFIX)/bin/f5288-control|' $(PREFIX)/share/applications/f5288-control.desktop
	-update-desktop-database $(PREFIX)/share/applications 2>/dev/null
	-gtk-update-icon-cache -q -t $(PREFIX)/share/icons/hicolor 2>/dev/null
	@echo "installed: $(PREFIX)/bin/f5288-control, desktop entry and icons"

clean:
	rm -rf ./build/bin ./build/wailsjs
	$(MAKE) -C f5288_lib clean
