package conformance_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func sanitizerEnv(t *testing.T, cc string) []string {
	t.Helper()
	if os.Getenv("ASAN_OPTIONS") != "" {
		return nil
	}
	if runtime.GOOS == "linux" {
		probeDir := t.TempDir()
		src := filepath.Join(probeDir, "lsan_probe.c")
		bin := filepath.Join(probeDir, "lsan_probe")
		writeFile(t, src, "int main(void) { return 0; }\n")
		compile := exec.Command(cc, "-fsanitize=address", src, "-o", bin)
		if compile.Run() == nil {
			run := exec.Command(bin)
			run.Env = append(os.Environ(), "ASAN_OPTIONS=detect_leaks=1")
			if run.Run() == nil {
				return []string{"ASAN_OPTIONS=detect_leaks=1"}
			}
		}
	}
	// LeakSanitizer is unsupported on Darwin and blocked in some container ptrace policies;
	// ASan memory-safety and UBSan undefined-behaviour checks still run.
	return []string{"ASAN_OPTIONS=detect_leaks=0"}
}

// TestSanitizers compiles and runs C and C++ runtime and generated tests under
// AddressSanitizer and UndefinedBehaviorSanitizer.
func TestSanitizers(t *testing.T) {
	root := repoRoot(t)
	fixtures := hardeningFixtures(t, root)

	t.Run("c", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "gcc")
		asanEnv := sanitizerEnv(t, "gcc")
		scratch := t.TempDir()
		cTest := filepath.Join(scratch, "c-test")
		cHardening := filepath.Join(scratch, "c-hardening")

		runCmd(t, root, asanEnv, "gcc",
			"-std=c17", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c/test.c", "-o", cTest)
		runCmd(t, scratch, asanEnv, cTest)

		runCmd(t, root, asanEnv, "gcc",
			"-std=c17", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c/hardening_test.c", "-o", cHardening)
		runCmd(t, scratch, asanEnv, cHardening)
	})

	t.Run("cpp", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "g++")
		asanEnv := sanitizerEnv(t, "g++")
		scratch := t.TempDir()
		cppTest := filepath.Join(scratch, "cpp-test")

		runCmd(t, root, asanEnv, "g++",
			"-std=c++20", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c++/test.cpp", "-o", cppTest)
		runCmd(t, scratch, asanEnv, cppTest)
	})

	t.Run("generated-c", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "gcc")
		asanEnv := sanitizerEnv(t, "gcc")
		scratch := t.TempDir()
		modelPath := filepath.Join(scratch, "model.go")
		copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), modelPath)
		generateTarget(t, parseSource(t, modelPath), "c")

		cStdDir := filepath.Join(root, "std", "c")
		copyFile(t, filepath.Join(root, "testdata", "conformance", "values", "value.c"), filepath.Join(scratch, "value.c"))
		writeHardeningWires(t, filepath.Join(scratch, "wires.txt"), fixtures)
		writeFile(t, filepath.Join(scratch, "san_neg.c"), `#include "model_benc.h"
#include <assert.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
  char name[32];
  uint8_t* data;
  size_t len;
} wire_case;

static int hex_val(char c) {
  if (c >= '0' && c <= '9') return c - '0';
  if (c >= 'a' && c <= 'f') return c - 'a' + 10;
  if (c >= 'A' && c <= 'F') return c - 'A' + 10;
  return -1;
}

static size_t load_wires(wire_case* out, size_t max_cases) {
  FILE* f = fopen("wires.txt", "rb");
  assert(f != NULL);
  char line[65536];
  size_t count = 0;
  while (count < max_cases && fgets(line, sizeof(line), f)) {
    char* eq = strchr(line, '=');
    if (!eq) continue;
    *eq = '\0';
    char* hex = eq + 1;
    size_t hlen = strlen(hex);
    while (hlen > 0 && (hex[hlen - 1] == '\n' || hex[hlen - 1] == '\r' || hex[hlen - 1] == ' ')) {
      hex[--hlen] = '\0';
    }
    assert(hlen % 2 == 0);
    size_t blen = hlen / 2;
    uint8_t* buf = malloc(blen ? blen : 1);
    assert(buf != NULL);
    for (size_t i = 0; i < blen; i++) {
      int hi = hex_val(hex[i * 2]);
      int lo = hex_val(hex[i * 2 + 1]);
      assert(hi >= 0 && lo >= 0);
      buf[i] = (uint8_t)((hi << 4) | lo);
    }
    snprintf(out[count].name, sizeof(out[count].name), "%s", line);
    out[count].data = buf;
    out[count].len = blen;
    count++;
  }
  fclose(f);
  return count;
}

static const wire_case* find_wire(const wire_case* cases, size_t count, const char* name) {
  for (size_t i = 0; i < count; i++) {
    if (strcmp(cases[i].name, name) == 0) return &cases[i];
  }
  assert(0 && "missing wire case");
  return NULL;
}

static void check_rejected(const uint8_t* data, size_t len, bstd_status want_exact) {
  const size_t init_off = 5;
  size_t total = init_off + len;
  uint8_t* padded = malloc(total);
  assert(padded != NULL);
  memset(padded, 0xAA, init_off);
  if (len > 0) memcpy(padded + init_off, data, len);

  Root sentinel;
  memset(&sentinel, 0xA5, sizeof(sentinel));
  Root out = sentinel;
  size_t off = init_off;
  bstd_status st = Root_unmarshal(padded, total, &off, &out);
  assert(st == want_exact);
  assert(off == init_off);
  assert(memcmp(&out, &sentinel, sizeof(out)) == 0);
  free(padded);
}

int main(void) {
  wire_case cases[16];
  size_t count = load_wires(cases, 16);
  const wire_case* valid = find_wire(cases, count, "valid");

#ifdef TEST_DEPTH_ONE
  check_rejected(valid->data, valid->len, BSTD_ERR_DECODE_LIMIT);
#else
  {
    Root out = {0};
    size_t off = 0;
    assert(Root_unmarshal(valid->data, valid->len, &off, &out) == BSTD_OK);
    assert(off == valid->len);
    Root_free(&out);
  }
  for (size_t prefix = 0; prefix < valid->len; prefix++) {
    check_rejected(valid->data, prefix, BSTD_ERR_BUF_TOO_SMALL);
  }
  const wire_case* bad_utf8 = find_wire(cases, count, "bad_utf8");
  check_rejected(bad_utf8->data, bad_utf8->len, BSTD_ERR_INVALID_UTF8);
  const wire_case* bad_term = find_wire(cases, count, "bad_term");
  check_rejected(bad_term->data, bad_term->len, BSTD_ERR_INVALID_TERMINATOR);
  const wire_case* mid_err = find_wire(cases, count, "mid_err");
  check_rejected(mid_err->data, mid_err->len, BSTD_ERR_INVALID_UTF8);
#endif

  for (size_t i = 0; i < count; i++) {
    free(cases[i].data);
  }
  return 0;
}
`)

		sanFlags := []string{"-std=c17", "-Wall", "-Wextra", "-Werror", "-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined"}
		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd.o")...)
		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-I"+cStdDir, "model_benc.c", "model_benc_test.c", "bstd.o", "-o", "gen-c-test")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-c-test"))

		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-I"+cStdDir, "model_benc.c", "value.c", "bstd.o", "-o", "gen-c-value")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-c-value"))

		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-I"+cStdDir, "model_benc.c", "san_neg.c", "bstd.o", "-o", "gen-c-neg")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-c-neg"))

		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-DBSTD_MAX_DECODE_DEPTH=1", "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd_d1.o")...)
		runCmd(t, scratch, asanEnv, "gcc", append(append([]string(nil), sanFlags...), "-DBSTD_MAX_DECODE_DEPTH=1", "-DTEST_DEPTH_ONE", "-I"+cStdDir, "model_benc.c", "san_neg.c", "bstd_d1.o", "-o", "gen-c-d1")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-c-d1"))
	})

	t.Run("generated-cpp", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "g++")
		asanEnv := sanitizerEnv(t, "g++")
		scratch := t.TempDir()
		modelPath := filepath.Join(scratch, "model.go")
		copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), modelPath)
		generateTarget(t, parseSource(t, modelPath), "cpp")

		cppStdDir := filepath.Join(root, "std", "c++")
		copyFile(t, filepath.Join(root, "testdata", "conformance", "values", "value.cpp"), filepath.Join(scratch, "value.cpp"))
		writeHardeningWires(t, filepath.Join(scratch, "wires.txt"), fixtures)
		writeFile(t, filepath.Join(scratch, "san_neg.cpp"), `#include "model_benc.hpp"
#include <cassert>
#include <cstddef>
#include <fstream>
#include <map>
#include <span>
#include <string>
#include <variant>
#include <vector>

using namespace models;

static std::vector<std::byte> parse_hex(const std::string& hex) {
  assert(hex.size() % 2 == 0);
  std::vector<std::byte> out;
  out.reserve(hex.size() / 2);
  auto val = [](char c) -> unsigned {
    if (c >= '0' && c <= '9') return static_cast<unsigned>(c - '0');
    if (c >= 'a' && c <= 'f') return static_cast<unsigned>(c - 'a' + 10);
    if (c >= 'A' && c <= 'F') return static_cast<unsigned>(c - 'A' + 10);
    assert(false && "invalid hex char");
    return 0;
  };
  for (std::size_t i = 0; i < hex.size(); i += 2) {
    out.push_back(static_cast<std::byte>((val(hex[i]) << 4) | val(hex[i + 1])));
  }
  return out;
}

static std::map<std::string, std::vector<std::byte>> load_wires() {
  std::ifstream in("wires.txt");
  assert(in.is_open());
  std::map<std::string, std::vector<std::byte>> wires;
  std::string line;
  while (std::getline(in, line)) {
    while (!line.empty() && (line.back() == '\r' || line.back() == ' ')) line.pop_back();
    auto eq = line.find('=');
    if (eq == std::string::npos) continue;
    wires[line.substr(0, eq)] = parse_hex(line.substr(eq + 1));
  }
  return wires;
}

int main() {
  auto wires = load_wires();
  const auto& valid = wires.at("valid");

  {
    Root out{};
    auto r = out.Unmarshal(valid, 0);
    assert(std::holds_alternative<std::size_t>(r) && std::get<std::size_t>(r) == valid.size());
  }

  {
    Root sentinel{};
    sentinel.I = 9999;
    sentinel.S = "keep";
    bstd::DecodeDepth d1(1);
    auto r = sentinel.UnmarshalWithDepth(valid, 0, d1);
    assert(std::holds_alternative<bstd::Error>(r) && std::get<bstd::Error>(r) == bstd::Error::DecodeLimit);
    assert(sentinel.I == 9999 && sentinel.S == "keep");
  }

  for (std::size_t prefix = 0; prefix < valid.size(); prefix++) {
    Root sentinel{};
    sentinel.I = 9999;
    sentinel.S = "keep";
    auto r = sentinel.Unmarshal(std::span<const std::byte>(valid.data(), prefix), 0);
    assert(std::holds_alternative<bstd::Error>(r));
    assert(std::get<bstd::Error>(r) == bstd::Error::BufferTooSmall);
    assert(sentinel.I == 9999 && sentinel.S == "keep");
  }

  for (const char* name : {"bad_utf8", "bad_term", "dup_key", "mid_err"}) {
    Root sentinel{};
    sentinel.I = 9999;
    sentinel.S = "keep";
    auto r = sentinel.Unmarshal(wires.at(name), 0);
    assert(std::holds_alternative<bstd::Error>(r));
    assert(sentinel.I == 9999 && sentinel.S == "keep");
  }
  return 0;
}
`)

		sanFlags := []string{"-std=c++20", "-Wall", "-Wextra", "-Werror", "-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined"}
		runCmd(t, scratch, asanEnv, "g++", append(append([]string(nil), sanFlags...), "-I"+cppStdDir, "model_benc_test.cpp", "-o", "gen-cpp-test")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-cpp-test"))

		runCmd(t, scratch, asanEnv, "g++", append(append([]string(nil), sanFlags...), "-I"+cppStdDir, "value.cpp", "-o", "gen-cpp-value")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-cpp-value"))

		runCmd(t, scratch, asanEnv, "g++", append(append([]string(nil), sanFlags...), "-I"+cppStdDir, "san_neg.cpp", "-o", "gen-cpp-neg")...)
		runCmd(t, scratch, asanEnv, filepath.Join(scratch, "gen-cpp-neg"))
	})
}
