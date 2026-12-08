#include "model_benc.hpp"
#include <cassert>
#include <cstdint>
#include <cstdio>

using namespace models;

int main() {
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
  v.Dict["d"] = Child{4, "z", {std::byte{7}}};
  v.EmptyDict = {};
  v.MapSlices["ms"] = {-3, 7};
  v.PtrMap[UINT64_MAX] = Child{8, "pm", {std::byte{9}}};
  v.Named["n"] = -5;
  v.When = bstd::time_point{std::chrono::nanoseconds{123456789000000123LL}};
  v.NegWhen = bstd::time_point{std::chrono::nanoseconds{-1LL}};

  std::vector<std::byte> b(v.Size());
  if (v.Marshal(b, 0) != b.size()) return 1;

  Root copy{};
  auto r = copy.Unmarshal(b, 0);
  if (!std::holds_alternative<std::size_t>(r) || std::get<std::size_t>(r) != b.size()) return 2;

  assert(copy.S == v.S && copy.EmptyS.empty() && copy.Flag);
  assert(copy.I == v.I && copy.U == v.U && copy.PtrVal == v.PtrVal);
  assert(copy.I8 == v.I8 && copy.I16 == v.I16 && copy.I32 == v.I32);
  assert(copy.I64Min == INT64_MIN && copy.I64Max == INT64_MAX && copy.U64Max == UINT64_MAX);
  assert(copy.Count == v.Count && copy.U16 == v.U16 && copy.U32 == v.U32);
  assert(copy.F32 == v.F32 && copy.F64 == v.F64 && copy.R == v.R);
  assert(copy.Fixed == v.Fixed && copy.Numbers == v.Numbers);
  assert(copy.FixedChildren[0].ID == 11 && copy.FixedChildren[1].ID == 12 && copy.FixedChildren[1].Scores.empty());
  assert(copy.EmptyRaw.empty() && copy.EmptyChildren.empty() && copy.EmptyDict.empty());
  assert(copy.Matrix == v.Matrix && copy.P && !copy.NilP && copy.OptNums == v.OptNums);
  assert(copy.MapSlices == v.MapSlices && copy.PtrMap.at(UINT64_MAX)->ID == 8);
  assert(copy.When == v.When && copy.NegWhen == v.NegWhen);

  std::vector<std::byte> again(copy.Size());
  if (copy.Marshal(again, 0) != again.size() || again != b) return 3;

  for (auto x : b) {
    std::printf("%02x", std::to_integer<unsigned>(x));
  }
  std::puts("");
  return 0;
}
