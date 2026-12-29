# SPDX-License-Identifier: GPL-2.0-or-later
B := build
PY := python3
CA := ca65 --cpu 65816 -g -I engine/include
CFG := engine/cfg/engine.cfg
GO := $(or $(shell command -v go),/usr/local/go/bin/go)
CORE := $(B)/engine/boot.o $(B)/engine/gsu.o

.PHONY: all rom test unit emu go emulators guard clean
.SECONDARY:
all: rom
rom: $(B)/optest.sfc $(B)/trespass.sfc $(B)/display.sfc $(B)/scene.sfc

emulators:
	tests/harness/setup.sh

$(B)/engine/%.o: engine/cpu/%.s engine/include/snes.inc engine/include/view.inc | $(B)/engine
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

# A ROM that breaks the bus rules, to test the test emulator
$(B)/trespass/spin.gsu.s: tests/rom/trespass/spin.gsu tools/xas/xas.py | $(B)/trespass
	$(PY) tools/xas/xas.py $< -o $@
$(B)/trespass/spin.gsu.o: $(B)/trespass/spin.gsu.s
	$(CA) -o $@ $<
$(B)/trespass/main.o: tests/rom/trespass/main.s engine/include/snes.inc | $(B)/trespass
	$(CA) -o $@ $<
$(B)/trespass.bin: $(CORE) $(B)/trespass/main.o $(B)/trespass/spin.gsu.o $(CFG)
	ld65 -C $(CFG) -o $@ -Ln $(B)/trespass.lbl -m $(B)/trespass.map $(filter %.o,$^)

# GSU code is built once per window shape
S := tall
F := -D TALL
include mk/shape.mk
S := wide
F := -D WIDE
include mk/shape.mk

# Display test
$(B)/display/assets.bin: tests/rom/display/picture.py tools/vidbank.py | $(B)/display
	$(PY) $< $@
$(B)/display/main.o: tests/rom/display/main.s engine/include/snes.inc engine/include/view.inc | $(B)/display
	$(CA) -o $@ $<
$(B)/display.bin: $(CORE) $(B)/engine/video.o $(B)/display/main.o $(CFG)
	ld65 -C $(CFG) -o $@ -Ln $(B)/display.lbl -m $(B)/display.map $(filter %.o,$^)
$(B)/display.sfc: $(B)/display.bin $(B)/tall/pattern.img $(B)/wide/pattern.img $(B)/display/assets.bin tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@ --gsu $(B)/tall/pattern.img $(B)/wide/pattern.img --data $(B)/display/assets.bin

# The M2 scene: original art, a prepared camera path, and the real drawing code
CONTENT := $(wildcard content/original/gen/*.py) tools/tables.py tools/portal.py tools/draw_spec.py tools/vidbank.py
$(B)/scene/art.bin $(B)/scene/art.inc &: $(CONTENT) | $(B)/scene
	$(PY) content/original/gen/build.py art -o $(B)/scene/art.bin
$(B)/scene/tall.bin $(B)/scene/wide.bin: $(B)/scene/%.bin: $(CONTENT) $(B)/scene/art.bin $(B)/%/draw.img
	$(PY) content/original/gen/build.py $* --art $(B)/scene/art.bin -o $@
$(B)/scene/main.o: tests/rom/scene/main.s engine/include/snes.inc engine/include/view.inc engine/include/jobs.inc $(B)/scene/art.inc
	$(CA) -I $(B)/scene -o $@ $<
$(B)/scene.bin: $(CORE) $(B)/engine/video.o $(B)/scene/main.o $(CFG)
	ld65 -C $(CFG) -o $@ -Ln $(B)/scene.lbl -m $(B)/scene.map $(filter %.o,$^)
SCENE_BANKS := $(B)/scene/art.bin $(B)/scene/tall.bin $(B)/scene/wide.bin
$(B)/scene.sfc: $(B)/scene.bin $(B)/tall/draw.img $(B)/wide/draw.img $(SCENE_BANKS) tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@ --gsu $(B)/tall/draw.img $(B)/wide/draw.img $(addprefix --data ,$(SCENE_BANKS))

$(B)/%.sfc: $(B)/%.bin tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@

$(B)/engine $(B)/optest $(B)/trespass $(B)/display $(B)/scene $(B)/tall $(B)/wide:
	mkdir -p $@

unit:
	$(PY) -m unittest discover -s tests/unit -p 'test_*.py'
EMU_TESTS := $(basename $(notdir $(wildcard tests/emu/test_*.py)))
.PHONY: $(EMU_TESTS)
$(EMU_TESTS): rom
	$(PY) tests/emu/$@.py
emu: $(EMU_TESTS)
test_go: $(B)/drawlists
$(B)/drawlists: $(wildcard converter/internal/spec/*.go converter/internal/spec/drawlists/*.go)
	cd converter && $(GO) build -o ../$@ ./internal/spec/drawlists
# Levels made by rules, as the converter stores them, and views into any levels
CONVERTER := $(filter-out %_test.go,$(wildcard converter/internal/*/*.go converter/internal/*/*/*.go))
test_walk: $(B)/lists $(B)/made/index.json
unit: $(B)/made/index.json
$(B)/lists: $(CONVERTER)
	cd converter && $(GO) build -o ../$@ ./internal/views/lists
$(B)/made/index.json: $(CONVERTER)
	mkdir -p $(@D)
	cd converter && $(GO) run ./internal/made/files ../$(@D)
go:
	cd converter && $(GO) vet ./... && $(GO) test ./...
test: unit go emu guard
guard:
	$(PY) tools/guard/guard.py

clean:
	rm -rf $(B)
