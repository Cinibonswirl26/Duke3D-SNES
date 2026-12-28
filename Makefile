# SPDX-License-Identifier: GPL-2.0-or-later
B := build
PY := python3
CA := ca65 --cpu 65816 -g -I engine/include
CFG := engine/cfg/gsu2_2m.cfg
CORE := $(B)/engine/boot.o $(B)/engine/gsu.o

.PHONY: all rom test unit emu emulators guard clean
.SECONDARY:
all: rom
rom: $(B)/optest.sfc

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

$(B)/%.sfc: $(B)/%.bin tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@

$(B)/engine $(B)/optest:
	mkdir -p $@

unit:
	$(PY) -m unittest discover -s tests/unit -p 'test_*.py'
emu: rom
	$(PY) -m unittest discover -s tests/emu -p 'test_*.py'
test: unit emu guard
guard:
	$(PY) tools/guard/guard.py

clean:
	rm -rf $(B)
