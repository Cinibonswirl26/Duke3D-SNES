# SPDX-License-Identifier: GPL-2.0-or-later
# Rules for one window shape. The Makefile includes this twice, with S set to the
# shape name and F to its assembler flag.
SHAPE_DIR := $(B)/$(S)

$(SHAPE_DIR)/%.o: FLAG := $(F)
$(SHAPE_DIR)/%.o: engine/cpu/%.s engine/include/snes.inc engine/include/view.inc | $(SHAPE_DIR)
	$(CA) $(FLAG) -o $@ $<
$(SHAPE_DIR)/disp_%.o: tests/rom/display/%.s engine/include/view.inc | $(SHAPE_DIR)
	$(CA) $(FLAG) -o $@ $<
$(SHAPE_DIR)/disp_%.gsu.s: tests/rom/display/%.gsu tools/xas/xas.py | $(SHAPE_DIR)
	$(PY) tools/xas/xas.py $< -o $@
$(SHAPE_DIR)/%.gsu.o: $(SHAPE_DIR)/%.gsu.s engine/include/view.inc
	$(CA) $(FLAG) -o $@ $<

$(B)/display_$(S).bin: $(CORE) $(SHAPE_DIR)/video.o $(SHAPE_DIR)/disp_main.o $(SHAPE_DIR)/disp_pattern.gsu.o $(CFG)
	ld65 -C $(CFG) -o $@ -Ln $(@:.bin=.lbl) -m $(@:.bin=.map) $(filter %.o,$^)
$(B)/display_$(S).sfc: $(B)/display_$(S).bin $(B)/display/assets_$(S).bin tools/mkrom.py
	$(PY) tools/mkrom.py $< -o $@ --bank $(word 2,$^)
