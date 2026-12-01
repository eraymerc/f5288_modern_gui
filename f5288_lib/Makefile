# f5288_lib - host tests, STM32 compile check, register-table drift check.
#   make test         build + run host unit tests (zig cc if available, else cc)
#   make stm32-check  compile core + ports/stm32_hal with arm-none-eabi-gcc,
#                     and prove the core has no float / malloc / stdio symbols
#   make regen-check  regenerate f5288_regs_table.c from eval_board and diff
#   make vectors      re-export golden vectors from the Python reference

REF      ?= ../../eval_board
PY       ?= python3
VENV_PY  ?= $(REF)/.venv/bin/python
HOSTCC   ?= $(shell command -v zig >/dev/null 2>&1 && echo "zig cc" || echo cc)
CFLAGS   ?= -std=c99 -O2 -Wall -Wextra -Wpedantic -Werror -Wshadow
BUILD    := build

CORE_SRC := f5288_proto.c f5288_regs.c f5288_regs_table.c f5288_safety.c f5288_dev.c f5288_gain.c
OPT_SRC  := f5288_beam.c
CORE_OBJ := $(patsubst %.c,$(BUILD)/arm/%.o,$(CORE_SRC))

ARMCC    ?= arm-none-eabi-gcc
ARMNM    ?= arm-none-eabi-nm
ARMSIZE  ?= arm-none-eabi-size
ARMFLAGS := -std=c99 -mcpu=cortex-m7 -mthumb -mfpu=fpv5-d16 -mfloat-abi=hard -Os \
            -ffunction-sections -fdata-sections -Wall -Wextra -Werror -Wconversion \
            -DSTM32H723xx -I. -Iports/stm32_hal -Iports/stm32_hal/stub_hal
SOFTFLAGS := $(subst -mfloat-abi=hard -mfpu=fpv5-d16,-mfloat-abi=soft,$(ARMFLAGS))

.PHONY: all test stm32-check regen-check vectors clean
all: test

$(BUILD)/test_f5288: $(CORE_SRC) $(OPT_SRC) tests/test_main.c tests/test_vectors.h $(wildcard *.h)
	@mkdir -p $(BUILD)
	$(HOSTCC) $(CFLAGS) -I. -o $@ $(CORE_SRC) $(OPT_SRC) tests/test_main.c -lm

test: $(BUILD)/test_f5288
	./$(BUILD)/test_f5288

$(BUILD)/arm/%.o: %.c $(wildcard *.h)
	@mkdir -p $(dir $@)
	$(ARMCC) $(ARMFLAGS) -c $< -o $@

stm32-check: $(CORE_OBJ) $(BUILD)/arm/f5288_beam.o $(BUILD)/arm/ports/stm32_hal/f5288_port_stm32.o \
             $(BUILD)/arm/ports/stm32_hal/example_main.o $(BUILD)/arm/ports/stm32_hal/stub_hal/stub_hal.o
	@echo "--- external symbols needed by the integer core (expect none; memset/memcpy are compiler-implied, allowed by GCC freestanding rules):"
	@u=$$($(ARMNM) -u $(CORE_OBJ) | grep ' U ' | grep -v ' U f5288_' | grep -Ev ' U (memset|memcpy)$$' | sort -u); \
	 if [ -n "$$u" ]; then echo "$$u"; echo "FAIL: core pulls in external symbols"; exit 1; fi; \
	 echo "    (none)"
	@if $(ARMNM) $(CORE_OBJ) | grep -Eq 'malloc|printf|fopen'; then \
	   echo "FAIL: malloc/stdio in core"; exit 1; fi
	@# no floating point: recompile the core with the soft-float ABI, where any
	@# float/double operation would show up as an __aeabi_f*/__aeabi_d* call
	@mkdir -p $(BUILD)/softcheck
	@set -e; for f in $(CORE_SRC); do \
	  $(ARMCC) $(SOFTFLAGS) -c $$f -o $(BUILD)/softcheck/$${f%.c}.o; done
	@if $(ARMNM) $(BUILD)/softcheck/*.o | grep -Eq '__aeabi_[fdil]*2[fd]|__aeabi_[fd]'; then \
	   $(ARMNM) $(BUILD)/softcheck/*.o | grep -E '__aeabi_'; echo "FAIL: floating point in core"; exit 1; fi
	@echo "--- floating point in the integer core: none (soft-float recompile has no __aeabi_f*/d* calls)"
	@# no mutable global state (multi-instance safe): no .data/.bss symbols
	@if $(ARMNM) $(CORE_OBJ) | grep -E ' [BbDd] '; then echo "FAIL: mutable globals in core"; exit 1; fi
	@echo "--- mutable global/static variables in the core: none (all state lives in f5288_dev_t instances)"
	$(ARMCC) $(ARMFLAGS) -Wl,--gc-sections -specs=nosys.specs -specs=nano.specs \
	  -nostartfiles -Wl,-e,main \
	  -o $(BUILD)/arm/example.elf $^ -lm
	$(ARMSIZE) $(BUILD)/arm/example.elf
	@echo "stm32-check OK"

regen-check:
	@mkdir -p $(BUILD)
	$(PY) -B tools/gen_regs.py $(REF) $(BUILD)/regs_regen.c >/dev/null
	diff -u f5288_regs_table.c $(BUILD)/regs_regen.c && echo "regen-check OK: table matches registers.py"

vectors:
	cd .. && $(VENV_PY) -B tools/export_vectors.py $(abspath $(REF))

clean:
	rm -rf ./build
