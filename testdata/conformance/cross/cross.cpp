#include "model_benc.hpp"
#include <cassert>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <string>
#include <variant>
#include <vector>

using namespace models;

static Root make_cross_root() {
  Root v{};
  v.S = std::string("A\0B", 3);
  v.EmptyS = "";
  v.Flag = true;
  v.I = -7;
  v.U = 300;
  v.PtrVal = 9001;
  v.I8 = -42;
  v.I16 = -1234;
  v.I32 = -123456;
  v.I64Min = INT64_MIN;
  v.I64Max = INT64_MAX;
  v.Count = 201;
  v.U16 = 65000;
  v.U32 = 4000000000U;
  v.U64Max = UINT64_MAX;
  v.F32 = -12.5f;
  v.F64 = 12345.625;
  v.R = 1071;
  v.Fixed = {1, 2, 3};
  v.Numbers = {-2, 5};
  v.FixedChildren = {
      Child{11, "fc1", {std::byte{1}, std::byte{2}}},
      Child{12, "fc2", {}},
  };
  v.Raw = {std::byte{0}, std::byte{255}};
  v.EmptyRaw = {};
  v.Children = {Child{-9, "x", {std::byte{4}, std::byte{5}}}};
  v.EmptyChildren = {};
  v.Groups = {{std::byte{0}, std::byte{1}}};
  v.Matrix = {{1, -2}, {}, {3}};
  v.P = Child{3, "p", {std::byte{6}}};
  v.NilP = std::nullopt;
  v.OptNums = std::array<int32_t, 2>{-10, 20};
  v.Dict["alpha"] = Child{101, std::string("a\0" "1", 3), {std::byte{1}, std::byte{2}}};
  v.Dict["beta"] = Child{-202, "", {}};
  v.Dict["gamma"] = Child{303, "\xd0\xbf\xd1\x80\xd0\xb8\xd0\xb2\xd0\xb5\xd1\x82", {std::byte{255}}};
  v.EmptyDict = {};
  v.MapSlices["k1"] = {-3, 0, 7};
  v.MapSlices["k2"] = {};
  v.PtrMap[0] = std::nullopt;
  v.PtrMap[UINT64_MAX] = Child{8, "pm", {std::byte{9}}};
  v.Named["n1"] = -5;
  v.Named["n2"] = 42;
  v.When = bstd::time_point{std::chrono::nanoseconds{123456789000000123LL}};
  v.NegWhen = bstd::time_point{std::chrono::nanoseconds{-1LL}};
  return v;
}

static bool child_eq(const Child& a, const Child& b) {
  return a.ID == b.ID && a.Text == b.Text && a.Scores == b.Scores;
}

static bool root_eq(const Root& a, const Root& b) {
  if (a.S != b.S || a.EmptyS != b.EmptyS || a.Flag != b.Flag) return false;
  if (a.I != b.I || a.U != b.U || a.PtrVal != b.PtrVal) return false;
  if (a.I8 != b.I8 || a.I16 != b.I16 || a.I32 != b.I32) return false;
  if (a.I64Min != b.I64Min || a.I64Max != b.I64Max) return false;
  if (a.Count != b.Count || a.U16 != b.U16 || a.U32 != b.U32 || a.U64Max != b.U64Max) return false;
  if (a.F32 != b.F32 || a.F64 != b.F64 || a.R != b.R) return false;
  if (a.Fixed != b.Fixed || a.Numbers != b.Numbers) return false;
  if (!child_eq(a.FixedChildren[0], b.FixedChildren[0]) || !child_eq(a.FixedChildren[1], b.FixedChildren[1])) return false;
  if (a.Raw != b.Raw || a.EmptyRaw != b.EmptyRaw || a.Children.size() != b.Children.size()) return false;
  for (std::size_t i = 0; i < a.Children.size(); i++) {
    if (!child_eq(a.Children[i], b.Children[i])) return false;
  }
  if (a.EmptyChildren.size() != b.EmptyChildren.size() || a.Groups != b.Groups || a.Matrix != b.Matrix) return false;
  if (a.P.has_value() != b.P.has_value() || !child_eq(*a.P, *b.P)) return false;
  if (a.NilP.has_value() || b.NilP.has_value() || a.OptNums != b.OptNums) return false;
  if (a.Dict.size() != b.Dict.size() || !a.EmptyDict.empty() || !b.EmptyDict.empty()) return false;
  for (const auto& [k, v] : a.Dict) {
    auto it = b.Dict.find(k);
    if (it == b.Dict.end() || !child_eq(v, it->second)) return false;
  }
  if (a.MapSlices != b.MapSlices || a.PtrMap.size() != b.PtrMap.size()) return false;
  for (const auto& [k, v] : a.PtrMap) {
    auto it = b.PtrMap.find(k);
    if (it == b.PtrMap.end() || v.has_value() != it->second.has_value()) return false;
    if (v.has_value() && !child_eq(*v, *it->second)) return false;
  }
  if (static_cast<const std::map<std::string, int32_t>&>(a.Named) !=
      static_cast<const std::map<std::string, int32_t>&>(b.Named)) return false;
  return a.When == b.When && a.NegWhen == b.NegWhen;
}

static std::vector<std::byte> parse_hex(const std::string& hex) {
  std::vector<std::byte> out;
  out.reserve(hex.size() / 2);
  auto val = [](char c) -> unsigned {
    if (c >= '0' && c <= '9') return static_cast<unsigned>(c - '0');
    if (c >= 'a' && c <= 'f') return static_cast<unsigned>(c - 'a' + 10);
    return static_cast<unsigned>(c - 'A' + 10);
  };
  for (std::size_t i = 0; i < hex.size(); i += 2) {
    out.push_back(static_cast<std::byte>((val(hex[i]) << 4) | val(hex[i + 1])));
  }
  return out;
}

int main() {
  const char* mode = std::getenv("BENC_CROSS_MODE");
  assert(mode != nullptr);
  Root want = make_cross_root();
  if (std::strcmp(mode, "encode") == 0) {
    std::vector<std::byte> b(want.Size());
    assert(want.Marshal(b, 0) == b.size());
    std::printf("WIRE=");
    for (auto x : b) std::printf("%02x", std::to_integer<unsigned>(x));
    std::puts("");
    return 0;
  }
  assert(std::strcmp(mode, "decode") == 0);
  std::ifstream in("wires.txt");
  assert(in.is_open());
  std::string line;
  while (std::getline(in, line)) {
    while (!line.empty() && (line.back() == '\r' || line.back() == ' ')) line.pop_back();
    auto eq = line.find('=');
    if (eq == std::string::npos) continue;
    auto buf = parse_hex(line.substr(eq + 1));
    Root got{};
    auto r = got.Unmarshal(buf, 0);
    assert(std::holds_alternative<std::size_t>(r) && std::get<std::size_t>(r) == buf.size());
    assert(root_eq(want, got));
  }
  return 0;
}
