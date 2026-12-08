#include "bench_model_benc.hpp"
#include <cassert>
#include <chrono>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <limits>
#include <new>
#include <variant>
#include <vector>

using namespace benchmodels;

static thread_local bool g_track = false;
static thread_local std::size_t g_alloc_calls = 0;
static thread_local std::size_t g_free_calls = 0;
static thread_local std::size_t g_alloc_bytes = 0;

void* operator new(std::size_t sz) {
  if (g_track) {
    g_alloc_calls++;
    g_alloc_bytes += sz;
  }
  void* p = std::malloc(sz ? sz : 1);
  if (!p) throw std::bad_alloc();
  return p;
}

void* operator new[](std::size_t sz) { return ::operator new(sz); }

void operator delete(void* p) noexcept {
  if (g_track && p != nullptr) g_free_calls++;
  std::free(p);
}

void operator delete[](void* p) noexcept { ::operator delete(p); }
void operator delete(void* p, std::size_t) noexcept { ::operator delete(p); }
void operator delete[](void* p, std::size_t) noexcept { ::operator delete(p); }

static void reset_track() {
  g_alloc_calls = 0;
  g_free_calls = 0;
  g_alloc_bytes = 0;
}

int main() {
  volatile std::size_t sink = 0;

  Flat f{};
  f.Flag = true; f.I = -7; f.U = 300; f.PtrVal = 9001;
  f.I8 = -42; f.I16 = -1234; f.I32 = -123456; f.I64 = INT64_MAX;
  f.Count = 201; f.U16 = 65000; f.U32 = 4000000000U; f.U64 = UINT64_MAX;
  f.F32 = -12.5f; f.F64 = 12345.625; f.R = 1071;
  f.Fixed = {1, 2, 3}; f.Numbers = {-2, 5};
  f.When = bstd::time_point{std::chrono::nanoseconds{123456789000000123LL}};

  std::vector<std::byte> flat_buf(f.Size());
  assert(f.Marshal(flat_buf, 0) == flat_buf.size());

  Root r{};
  r.S = std::string("A\0B", 3); r.Flag = true; r.I = -7;
  r.Fixed = {1, 2, 3}; r.Numbers = {-2, 5};
  r.FixedChildren = {
      Child{11, "fc1", {std::byte{1}, std::byte{2}}},
      Child{12, "fc2", {std::byte{3}}},
  };
  r.Raw = {std::byte{0}, std::byte{255}, std::byte{42}};
  r.Children = {Child{-9, "x", {std::byte{4}, std::byte{5}}}};
  r.Matrix = {{1, -2}, {3, 4}};
  r.P = Child{3, "p", {std::byte{6}}};
  r.OptNums = std::array<int32_t, 2>{-10, 20};
  r.Dict["alpha"] = Child{4, "z", {std::byte{7}}};
  r.Dict["beta"] = Child{5, "w", {std::byte{8}}};
  r.MapSlices["ms"] = {-3, 7};
  r.Named["n1"] = -5;
  r.Named["n2"] = 42;
  r.When = bstd::time_point{std::chrono::nanoseconds{123456789000000123LL}};

  std::vector<std::byte> root_buf(r.Size());
  assert(r.Marshal(root_buf, 0) == root_buf.size());

  using clk = std::chrono::steady_clock;
  const std::size_t N = 50000;
  Flat fout{};
  bstd::DecodeDepth depth{};

  auto run = [&](const char* op, std::size_t count, auto fn) {
    reset_track();
    g_track = true;
    auto t0 = clk::now();
    for (std::size_t i = 0; i < count; i++) fn();
    auto t1 = clk::now();
    g_track = false;
    double ns = std::chrono::duration<double, std::nano>(t1 - t0).count() / static_cast<double>(count);
    std::printf("cpp %s: %.2f ns/op, %zu allocs/op, %zu B/op\n", op, ns, g_alloc_calls / count, g_alloc_bytes / count);
  };

  run("Flat.Size", N, [&] { sink += f.Size(); });
  assert(g_alloc_calls == 0);
  run("Flat.Marshal", N, [&] { sink += f.Marshal(flat_buf, 0); });
  assert(g_alloc_calls == 0);
  run("Flat.Unmarshal", N, [&] { auto res = fout.Unmarshal(flat_buf, 0); sink += std::get<std::size_t>(res); });
  assert(g_alloc_calls == 0);
  run("Flat.UnmarshalWithDepth", N, [&] { depth = bstd::DecodeDepth{}; auto res = fout.UnmarshalWithDepth(flat_buf, 0, depth); sink += std::get<std::size_t>(res); });
  assert(g_alloc_calls == 0);
  run("Root.Size", N, [&] { sink += r.Size(); });
  assert(g_alloc_calls == 0);
  run("Root.Marshal", N, [&] { sink += r.Marshal(root_buf, 0); });
  assert(g_alloc_calls == 0);

  const std::size_t RN = 5000;
  run("Root.UnmarshalWithDepth", RN, [&] {
    Root rout{};
    depth = bstd::DecodeDepth{};
    auto res = rout.UnmarshalWithDepth(root_buf, 0, depth);
    sink += std::get<std::size_t>(res);
  });
  assert(g_alloc_calls == g_free_calls);
  (void)sink;
  return 0;
}
