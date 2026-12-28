# SPDX-License-Identifier: GPL-2.0-or-later
# GSU images for one window shape. The Makefile includes this twice, with S set to
# the shape name and F to its assembler flag.
SHAPE_DIR := $(B)/$(S)

$(SHAPE_DIR)/%.gsu.s: engine/gsu/%.gsu tools/xas/xas.py | $(SHAPE_DIR)
	$(PY) tools/xas/xas.py $< -o $@
$(SHAPE_DIR)/%.gsu.s: tests/rom/display/%.gsu tools/xas/xas.py | $(SHAPE_DIR)
	$(PY) tools/xas/xas.py $< -o $@
$(SHAPE_DIR)/%.gsu.o: FLAG := $(F)
$(SHAPE_DIR)/%.gsu.o: $(SHAPE_DIR)/%.gsu.s engine/include/view.inc engine/include/draw.inc engine/include/jobs.inc
	$(CA) $(FLAG) -o $@ $<
$(SHAPE_DIR)/tables.bin: tools/tables.py | $(SHAPE_DIR)
	$(PY) $< $(notdir $(@D)) -o $@
$(SHAPE_DIR)/tables.o: engine/gsu/tables.s $(SHAPE_DIR)/tables.bin
	$(CA) --bin-include-dir $(@D) -o $@ $<

GSU_LINK = ld65 -C engine/cfg/gsu_image.cfg -o $@ -Ln $(@:.img=.lbl) -m $(@:.img=.map) $(filter %.o,$^)
$(SHAPE_DIR)/pattern.img: $(SHAPE_DIR)/pattern.gsu.o engine/cfg/gsu_image.cfg
	$(GSU_LINK)
$(SHAPE_DIR)/draw.img: $(addprefix $(SHAPE_DIR)/,tables.o draw.gsu.o sprites.gsu.o unpack.gsu.o jobs.gsu.o) engine/cfg/gsu_image.cfg
	$(GSU_LINK)
