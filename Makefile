# SPDX-License-Identifier: GPL-2.0-or-later
B := build
PY := python3
CA := ca65 --cpu 65816 -g -I engine/include
CFG := engine/cfg/gsu2_2m.cfg
CORE := $(B)/engine/boot.o $(B)/engine/gsu.o

.PHONY: all rom test unit emu emulators guard clean
.SECONDARY:
all: rom
rom: $(B)/optest.sfc $(B)/display_tall.sfc $(B)/display_wide.sfc $(B)/scene_tall.sfc $(B)/scene_wide.sfc

emulators:
	tests/harness/setup.sh

$(B)/engine/%.o: engine/cpu/%.s engine/include/snes.inc | $(B)/engine
	$(CA) -o $@ $<

$(B)/optest/optest.gsu $(B)/optest/optable.s &: tests/rom/optest/gen.py tests/rom/optest/cases.py | $(B)/optest
	$(PY) tests/rom/optest/gen.py $(B)/optest
$(B)/optest/%.gsu.s: $(B)/optest/%.gsu tools/xas/xas.py
	$(PY) tools/xas/xas.py $< -o $@
$(B)/optest/%.o: $(B)/optest/%.s
	$(CA) -o $@ $<
$(B)/optest/main.o: tests/rom/optest/main.s engine/include/snes.inc | $(B)/optest
	$(CA) -o $@ $<
$(B)/optest.bin: $(CORE) $(B)/optest/main.o $(B)/optest/optable.o $(B)/optest/optest.gsu.o $(CFG)
	ld65 -C $(CFG) -o $@ -Ln $(B)/optest.lbl -m $(B)/optest.map $(filter %.o,$^)

# The engine is built once per window shape
$(B)/display/assets_tall.bin $(B)/display/assets_wide.bin &: tests/rom/display/picture.py tools/vidbank.py | $(B)/display
	$(PY) tests/rom/display/picture.py $(B)/display
CONTENT := $(wildcard content/original/gen/*.py) tools/tables.py tools/portal.py tools/draw_spec.py tools/vidbank.py
S := tall
F :=
include mk/shape.mk
S := wide
F := -D WIDE
include mk/shape.mk

$(B)/%.sfc: $(B)/%.bin tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@

$(B)/engine $(B)/optest $(B)/display $(B)/tall $(B)/wide:
	mkdir -p $@

unit:
	$(PY) -m unittest discover -s tests/unit -p 'test_*.py'
EMU_TESTS := $(basename $(notdir $(wildcard tests/emu/test_*.py)))
.PHONY: $(EMU_TESTS)
$(EMU_TESTS): rom
	$(PY) tests/emu/$@.py
emu: $(EMU_TESTS)
test: unit emu guard
guard:
	$(PY) tools/guard/guard.py

clean:
	rm -rf $(B)
