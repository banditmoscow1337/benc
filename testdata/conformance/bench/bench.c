#include <assert.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

static int g_track = 0;
static size_t g_alloc_calls = 0;
static size_t g_free_calls = 0;
static size_t g_alloc_bytes = 0;

static void* bench_malloc(size_t sz) {
  if (g_track) {
    g_alloc_calls++;
    g_alloc_bytes += sz;
  }
  return malloc(sz);
}

static void* bench_calloc(size_t n, size_t sz) {
  if (g_track) {
    g_alloc_calls++;
    g_alloc_bytes += n * sz;
  }
  return calloc(n, sz);
}

static inline void* bench_realloc(void* p, size_t sz) {
  if (g_track) {
    g_alloc_calls++;
    g_alloc_bytes += sz;
  }
  return realloc(p, sz);
}

static void bench_free(void* p) {
  if (g_track && p != NULL) {
    g_free_calls++;
  }
  free(p);
}

#define malloc(sz) bench_malloc(sz)
#define calloc(n, sz) bench_calloc(n, sz)
#define realloc(p, sz) bench_realloc(p, sz)
#define free(p) bench_free(p)

#define BSTD_IMPLEMENTATION
#include "bench_model_benc.c"

static double now_ns(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1e9 + (double)ts.tv_nsec;
}

static void reset_track(void) {
  g_alloc_calls = 0;
  g_free_calls = 0;
  g_alloc_bytes = 0;
}

int main(void) {
  volatile size_t sink = 0;
  Flat f = {0};
  f.Flag = true;
  f.I = -7;
  f.U = 300;
  f.PtrVal = 9001;
  f.I8 = -42;
  f.I16 = -1234;
  f.I32 = -123456;
  f.I64 = INT64_MAX;
  f.Count = 201;
  f.U16 = 65000;
  f.U32 = 4000000000U;
  f.U64 = UINT64_MAX;
  f.F32 = -12.5f;
  f.F64 = 12345.625;
  f.R = 1071;
  f.Fixed.item[0] = 1; f.Fixed.item[1] = 2; f.Fixed.item[2] = 3;
  f.Numbers.item[0] = -2; f.Numbers.item[1] = 5;
  f.When.unix_nano = 123456789000000123LL;

  size_t flat_sz = Flat_size(&f);
  uint8_t* flat_buf = (malloc)(flat_sz);
  assert(flat_buf != NULL);
  size_t off = 0;
  assert(Flat_marshal(flat_buf, flat_sz, &off, &f) == BSTD_OK && off == flat_sz);

  Root r = {0};
  char rs[3] = {'A', 0, 'B'};
  r.S.data = rs; r.S.data_len = 3; r.Flag = true; r.I = -7;
  r.Fixed.item[0] = 1; r.Fixed.item[1] = 2; r.Fixed.item[2] = 3;
  r.Numbers.item[0] = -2; r.Numbers.item[1] = 5;
  uint8_t fc1s[2] = {1, 2}, fc2s[1] = {3};
  r.FixedChildren.item[0].ID = 11; r.FixedChildren.item[0].Text.data = "fc1"; r.FixedChildren.item[0].Text.data_len = 3; r.FixedChildren.item[0].Scores.item = fc1s; r.FixedChildren.item[0].Scores.item_count = 2;
  r.FixedChildren.item[1].ID = 12; r.FixedChildren.item[1].Text.data = "fc2"; r.FixedChildren.item[1].Text.data_len = 3; r.FixedChildren.item[1].Scores.item = fc2s; r.FixedChildren.item[1].Scores.item_count = 1;
  uint8_t raw[3] = {0, 255, 42}; r.Raw.item = raw; r.Raw.item_count = 3;
  uint8_t chs[2] = {4, 5};
  Child ch = {0}; ch.ID = -9; ch.Text.data = "x"; ch.Text.data_len = 1; ch.Scores.item = chs; ch.Scores.item_count = 2;
  r.Children.item = &ch; r.Children.item_count = 1;
  int32_t m0[2] = {1, -2}, m1[2] = {3, 4};
  benc_generated_t25 mrows[2] = {{m0, 2}, {m1, 2}};
  r.Matrix.item = mrows; r.Matrix.item_count = 2;
  uint8_t ps[1] = {6};
  Child p = {0}; p.ID = 3; p.Text.data = "p"; p.Text.data_len = 1; p.Scores.item = ps; p.Scores.item_count = 1;
  r.P.item = &p;
  benc_generated_t16 optn = {{-10, 20}};
  r.OptNums.item = &optn;
  uint8_t d0s[1] = {7}, d1s[1] = {8};
  benc_generated_t18 dkeys[2] = {{"alpha", 5}, {"beta", 4}};
  Child dvals[2] = {{4, {"z", 1}, {d0s, 1}}, {5, {"w", 1}, {d1s, 1}}};
  r.Dict.item_keys = dkeys; r.Dict.item_values = dvals; r.Dict.item_count = 2;
  benc_generated_t18 mskeys[1] = {{"ms", 2}};
  int32_t msvals[2] = {-3, 7};
  benc_generated_t25 mss[1] = {{msvals, 2}};
  r.MapSlices.item_keys = mskeys; r.MapSlices.item_values = mss; r.MapSlices.item_count = 1;
  benc_generated_t18 nkeys[2] = {{"n1", 2}, {"n2", 2}};
  int32_t nvals[2] = {-5, 42};
  r.Named.benc_value.item_keys = nkeys; r.Named.benc_value.item_values = nvals; r.Named.benc_value.item_count = 2;
  r.When.unix_nano = 123456789000000123LL;

  size_t root_sz = Root_size(&r);
  uint8_t* root_buf = (malloc)(root_sz);
  assert(root_buf != NULL);
  off = 0;
  assert(Root_marshal(root_buf, root_sz, &off, &r) == BSTD_OK && off == root_sz);

  const size_t N = 50000;
  Flat fout = {0};
  reset_track(); g_track = 1;
  double t0 = now_ns();
  for (size_t i = 0; i < N; i++) sink += Flat_size(&f);
  double t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == 0);
  printf("c Flat.Size: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / N, g_alloc_calls / N, g_alloc_bytes / N);

  reset_track(); g_track = 1;
  t0 = now_ns();
  for (size_t i = 0; i < N; i++) { off = 0; Flat_marshal(flat_buf, flat_sz, &off, &f); sink += off; }
  t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == 0);
  printf("c Flat.Marshal: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / N, g_alloc_calls / N, g_alloc_bytes / N);

  reset_track(); g_track = 1;
  t0 = now_ns();
  for (size_t i = 0; i < N; i++) { off = 0; assert(Flat_unmarshal(flat_buf, flat_sz, &off, &fout) == BSTD_OK); sink += (size_t)fout.I64; }
  t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == 0);
  printf("c Flat.Unmarshal: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / N, g_alloc_calls / N, g_alloc_bytes / N);

  reset_track(); g_track = 1;
  t0 = now_ns();
  for (size_t i = 0; i < N; i++) sink += Root_size(&r);
  t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == 0);
  printf("c Root.Size: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / N, g_alloc_calls / N, g_alloc_bytes / N);

  reset_track(); g_track = 1;
  t0 = now_ns();
  for (size_t i = 0; i < N; i++) { off = 0; Root_marshal(root_buf, root_sz, &off, &r); sink += off; }
  t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == 0);
  printf("c Root.Marshal: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / N, g_alloc_calls / N, g_alloc_bytes / N);

  const size_t RN = 10000;
  reset_track(); g_track = 1;
  t0 = now_ns();
  for (size_t i = 0; i < RN; i++) {
    Root rout = {0};
    off = 0;
    assert(Root_unmarshal(root_buf, root_sz, &off, &rout) == BSTD_OK);
    sink += rout.Dict.item_count;
    Root_free(&rout);
  }
  t1 = now_ns();
  g_track = 0;
  assert(g_alloc_calls == g_free_calls);
  printf("c Root.Unmarshal: %.2f ns/op, %zu allocs/op, %zu B/op\n", (t1 - t0) / RN, g_alloc_calls / RN, g_alloc_bytes / RN);

  (void)sink;
  (void)bench_realloc;
  (free)(flat_buf);
  (free)(root_buf);
  return 0;
}
