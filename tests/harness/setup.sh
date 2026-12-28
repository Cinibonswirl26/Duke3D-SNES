#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-or-later
# Fetch and build the test emulators into a cache outside the repository.
# Usage: tests/harness/setup.sh   (override the location with SLIPWAY_EXT)
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
EXT=${SLIPWAY_EXT:-$HOME/.cache/slipway-ext}
COMMIT=4e28383738826bd92261cac0e6c434cba338cc1f   # bsnes-jg 2.1.3
JOBS=$(nproc 2>/dev/null || echo 2)
mkdir -p "$EXT/cores"

if [ ! -d "$EXT/bsnes-jg/.git" ]; then
  git clone -q --depth 1 -b 2.1.3 https://gitlab.com/jgemu/bsnes "$EXT/bsnes-jg"
fi
cd "$EXT/bsnes-jg"
[ "$(git rev-parse HEAD)" = "$COMMIT" ] || { echo "unexpected bsnes-jg commit" >&2; exit 1; }
if ! git diff | cmp -s - "$HERE/bsnes-jg-2.1.3.patch"; then
  git checkout -q -- src && git apply "$HERE/bsnes-jg-2.1.3.patch"
fi
make -s -j"$JOBS" DISABLE_MODULE=1 ENABLE_STATIC=1 USE_VENDORED_SAMPLERATE=1 \
  CXXFLAGS='-O3 -fPIC -w' CFLAGS='-O3 -fPIC -w' >/dev/null
c++ -std=c++11 -O2 -fPIC -shared -Isrc "$HERE/shim.cpp" -Wl,--whole-archive objs/libbsnes.a \
  -Wl,--no-whole-archive -o "$EXT/libslipbsnes.so" -lm

# Independent second opinions, and what players use: Snes9x and bsnes. Nightly builds
# change, so these are cached, not pinned.
for c in mesen-s mednafen_supafaust snes9x bsnes; do
  [ -f "$EXT/cores/${c}_libretro.so" ] && continue
  curl -fsSL -m 120 -o "$EXT/$c.zip" \
    "https://buildbot.libretro.com/nightly/linux/x86_64/latest/${c}_libretro.so.zip"
  unzip -oq "$EXT/$c.zip" -d "$EXT/cores"
done
echo "emulators ready in $EXT"
