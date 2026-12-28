// C interface to a patched bsnes-jg, used only by the test harness.
// This file links against GPL-3 code and is never part of a ROM or the converter.
// SPDX-License-Identifier: GPL-3.0-or-later
#include <cstdint>
#include <cstring>
#include <fstream>
#include <sstream>
#include <string>
#include <vector>
#include "bsnes.hpp"

extern "C" {
extern unsigned slip_ram_read_cost, slip_strict_bus, slip_bus_last;
extern unsigned long long slip_gsu_clocks, slip_ram_reads, slip_bus_rom, slip_bus_ram,
    slip_go_count, slip_go_clocks[4096];
}

static std::vector<uint8_t> rom;
static std::string dbdir, path = "test.sfc";
static uint32_t vbuf[512 * 512 * 2];
static float abuf[65536];
static unsigned vw, vh, vp, pads[2];

static bool openStream(void*, std::string name, std::stringstream& ss) {
  std::ifstream f(dbdir + "/" + name, std::ios::binary);
  if (!f.is_open()) return false;
  ss << f.rdbuf();
  return true;
}
static bool openFile(void*, std::string, std::vector<uint8_t>&) { return false; }
static bool openMsu(void*, std::string, std::istream**) { return false; }
static void writeFile(void*, std::string, const uint8_t*, unsigned) {}
static void logText(void*, int, std::string&) {}
static bool loadRom(void*, unsigned id) {
  if (id != Bsnes::GameType::SuperFamicom) return false;
  Bsnes::setRomSuperFamicom(rom, path);
  return true;
}
static void video(const void*, unsigned w, unsigned h, unsigned p) { vw = w; vh = h; vp = p; }
static void audio(const void*, size_t) {}
static int pad(const void*, unsigned port, unsigned) { return port < 2 ? pads[port] : 0; }

extern "C" {
int slip_load(const uint8_t* data, unsigned size, const char* db) {
  rom.assign(data, data + size);
  dbdir = db;
  Bsnes::setOpenFileCallback(nullptr, openFile);
  Bsnes::setOpenStreamCallback(nullptr, openStream);
  Bsnes::setOpenMsuCallback(nullptr, openMsu);
  Bsnes::setRomLoadCallback(nullptr, loadRom);
  Bsnes::setWriteCallback(nullptr, writeFile);
  Bsnes::setLogCallback(nullptr, logText);
  Bsnes::setAudioSpec({48000.0, 1600, 0, abuf, nullptr, audio});
  Bsnes::setVideoSpec({vbuf, nullptr, video});
  Bsnes::setVideoColourParams(100, 100, 100);   // plain colours, so tests can read them back
  if (!Bsnes::load()) return 0;
  Bsnes::power();
  Bsnes::setInputSpec({0, Bsnes::Input::Device::Gamepad, nullptr, pad});
  Bsnes::setInputSpec({1, Bsnes::Input::Device::Gamepad, nullptr, pad});
  return 1;
}
void slip_run() { Bsnes::run(); }
void slip_pad(unsigned port, unsigned bits) { if (port < 2) pads[port] = bits; }
void* slip_mem(unsigned type, unsigned* size) {
  auto r = Bsnes::getMemoryRaw(type);
  *size = r.second;
  return r.first;
}
uint32_t* slip_video(unsigned* w, unsigned* h, unsigned* p) { *w = vw; *h = vh; *p = vp; return vbuf; }
}
