#include "model_benc.h"
#include <assert.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int hex_val(char c) {
  if (c >= '0' && c <= '9') return c - '0';
  if (c >= 'a' && c <= 'f') return c - 'a' + 10;
  if (c >= 'A' && c <= 'F') return c - 'A' + 10;
  return -1;
}

static int find_dict(const benc_generated_t29* m, const char* key) {
  size_t klen = strlen(key);
  for (size_t i = 0; i < m->item_count; i++) {
    if (m->item_keys[i].data_len == klen && memcmp(m->item_keys[i].data, key, klen) == 0) {
      return (int)i;
    }
  }
  return -1;
}

static int find_map_slice(const benc_generated_t30* m, const char* key) {
  size_t klen = strlen(key);
  for (size_t i = 0; i < m->item_count; i++) {
    if (m->item_keys[i].data_len == klen && memcmp(m->item_keys[i].data, key, klen) == 0) {
      return (int)i;
    }
  }
  return -1;
}

static int find_ptr_map(const benc_generated_t31* m, uint64_t key) {
  for (size_t i = 0; i < m->item_count; i++) {
    if (m->item_keys[i] == key) return (int)i;
  }
  return -1;
}

static int find_named(const benc_generated_t4* m, const char* key) {
  size_t klen = strlen(key);
  for (size_t i = 0; i < m->item_count; i++) {
    if (m->item_keys[i].data_len == klen && memcmp(m->item_keys[i].data, key, klen) == 0) {
      return (int)i;
    }
  }
  return -1;
}

static void check_child_eq(const Child* c, int64_t id, const char* text, size_t tlen, const uint8_t* scores, size_t slen) {
  assert(c->ID == id);
  assert(c->Text.data_len == tlen);
  if (tlen > 0) assert(memcmp(c->Text.data, text, tlen) == 0);
  assert(c->Scores.item_count == slen);
  if (slen > 0) assert(memcmp(c->Scores.item, scores, slen) == 0);
}

static void verify_root(const Root* r) {
  const char s_exp[3] = {'A', 0, 'B'};
  assert(r->S.data_len == 3 && memcmp(r->S.data, s_exp, 3) == 0);
  assert(r->EmptyS.data_len == 0 && r->Flag == true);
  assert(r->I == -7 && r->U == 300 && r->PtrVal == 9001);
  assert(r->I8 == -42 && r->I16 == -1234 && r->I32 == -123456);
  assert(r->I64Min == INT64_MIN && r->I64Max == INT64_MAX);
  assert(r->Count == 201 && r->U16 == 65000 && r->U32 == 4000000000U && r->U64Max == UINT64_MAX);
  assert(r->F32 == -12.5f && r->F64 == 12345.625 && r->R == 1071);
  assert(r->Fixed.item[0] == 1 && r->Fixed.item[1] == 2 && r->Fixed.item[2] == 3);
  assert(r->Numbers.item[0] == -2 && r->Numbers.item[1] == 5);
  uint8_t fc1_s[2] = {1, 2};
  check_child_eq(&r->FixedChildren.item[0], 11, "fc1", 3, fc1_s, 2);
  check_child_eq(&r->FixedChildren.item[1], 12, "fc2", 3, NULL, 0);
  assert(r->Raw.item_count == 2 && r->Raw.item[0] == 0 && r->Raw.item[1] == 255);
  assert(r->EmptyRaw.item_count == 0);
  uint8_t ch_s[2] = {4, 5};
  assert(r->Children.item_count == 1);
  check_child_eq(&r->Children.item[0], -9, "x", 1, ch_s, 2);
  assert(r->EmptyChildren.item_count == 0);
  assert(r->Groups.item_count == 1 && r->Groups.item[0].item_count == 2 && r->Groups.item[0].item[0] == 0 && r->Groups.item[0].item[1] == 1);
  assert(r->Matrix.item_count == 3 && r->Matrix.item[0].item_count == 2 && r->Matrix.item[0].item[0] == 1 && r->Matrix.item[0].item[1] == -2 && r->Matrix.item[1].item_count == 0 && r->Matrix.item[2].item_count == 1 && r->Matrix.item[2].item[0] == 3);
  uint8_t p_s[1] = {6};
  assert(r->P.item != NULL);
  check_child_eq(r->P.item, 3, "p", 1, p_s, 1);
  assert(r->NilP.item == NULL);
  assert(r->OptNums.item != NULL && r->OptNums.item->item[0] == -10 && r->OptNums.item->item[1] == 20);

  assert(r->Dict.item_count == 3);
  int ia = find_dict(&r->Dict, "alpha");
  int ib = find_dict(&r->Dict, "beta");
  int ig = find_dict(&r->Dict, "gamma");
  assert(ia >= 0 && ib >= 0 && ig >= 0);
  uint8_t a_s[2] = {1, 2};
  uint8_t g_s[1] = {255};
  check_child_eq(&r->Dict.item_values[ia], 101, "a\0" "1", 3, a_s, 2);
  check_child_eq(&r->Dict.item_values[ib], -202, "", 0, NULL, 0);
  check_child_eq(&r->Dict.item_values[ig], 303, "\xd0\xbf\xd1\x80\xd0\xb8\xd0\xb2\xd0\xb5\xd1\x82", 12, g_s, 1);
  assert(r->EmptyDict.item_count == 0);

  assert(r->MapSlices.item_count == 2);
  int ik1 = find_map_slice(&r->MapSlices, "k1");
  int ik2 = find_map_slice(&r->MapSlices, "k2");
  assert(ik1 >= 0 && ik2 >= 0);
  assert(r->MapSlices.item_values[ik1].item_count == 3 && r->MapSlices.item_values[ik1].item[0] == -3 && r->MapSlices.item_values[ik1].item[1] == 0 && r->MapSlices.item_values[ik1].item[2] == 7);
  assert(r->MapSlices.item_values[ik2].item_count == 0);

  assert(r->PtrMap.item_count == 2);
  int ip0 = find_ptr_map(&r->PtrMap, 0);
  int ipm = find_ptr_map(&r->PtrMap, UINT64_MAX);
  assert(ip0 >= 0 && ipm >= 0);
  assert(r->PtrMap.item_values[ip0].item == NULL);
  uint8_t pm_s[1] = {9};
  assert(r->PtrMap.item_values[ipm].item != NULL);
  check_child_eq(r->PtrMap.item_values[ipm].item, 8, "pm", 2, pm_s, 1);

  assert(r->Named.benc_value.item_count == 2);
  int in1 = find_named(&r->Named.benc_value, "n1");
  int in2 = find_named(&r->Named.benc_value, "n2");
  assert(in1 >= 0 && in2 >= 0 && r->Named.benc_value.item_values[in1] == -5 && r->Named.benc_value.item_values[in2] == 42);
  assert(r->When.unix_nano == 123456789000000123LL && r->NegWhen.unix_nano == -1LL);
}

int main(void) {
  const char* mode = getenv("BENC_CROSS_MODE");
  assert(mode != NULL);
  if (strcmp(mode, "encode") == 0) {
    Root v = {0};
    char s[3] = {'A', 0, 'B'};
    v.S.data = s; v.S.data_len = 3;
    v.EmptyS.data = ""; v.EmptyS.data_len = 0;
    v.Flag = true; v.I = -7; v.U = 300; v.PtrVal = 9001;
    v.I8 = -42; v.I16 = -1234; v.I32 = -123456;
    v.I64Min = INT64_MIN; v.I64Max = INT64_MAX;
    v.Count = 201; v.U16 = 65000; v.U32 = 4000000000U; v.U64Max = UINT64_MAX;
    v.F32 = -12.5f; v.F64 = 12345.625; v.R = 1071;
    v.Fixed.item[0] = 1; v.Fixed.item[1] = 2; v.Fixed.item[2] = 3;
    v.Numbers.item[0] = -2; v.Numbers.item[1] = 5;
    uint8_t fc1_s[2] = {1, 2};
    v.FixedChildren.item[0].ID = 11; v.FixedChildren.item[0].Text.data = "fc1"; v.FixedChildren.item[0].Text.data_len = 3; v.FixedChildren.item[0].Scores.item = fc1_s; v.FixedChildren.item[0].Scores.item_count = 2;
    v.FixedChildren.item[1].ID = 12; v.FixedChildren.item[1].Text.data = "fc2"; v.FixedChildren.item[1].Text.data_len = 3;
    uint8_t raw[2] = {0, 255};
    v.Raw.item = raw; v.Raw.item_count = 2;
    Child ch = {0}; ch.ID = -9; ch.Text.data = "x"; ch.Text.data_len = 1; uint8_t ch_s[2] = {4, 5}; ch.Scores.item = ch_s; ch.Scores.item_count = 2;
    v.Children.item = &ch; v.Children.item_count = 1;
    uint8_t grp0[2] = {0, 1};
    benc_generated_t22 groups_arr[1] = {{grp0, 2}};
    v.Groups.item = groups_arr; v.Groups.item_count = 1;
    int32_t m0[2] = {1, -2}; int32_t m2[1] = {3};
    benc_generated_t25 matrix_rows[3] = {{m0, 2}, {NULL, 0}, {m2, 1}};
    v.Matrix.item = matrix_rows; v.Matrix.item_count = 3;
    Child pointed = {0}; pointed.ID = 3; pointed.Text.data = "p"; pointed.Text.data_len = 1; uint8_t ps[1] = {6}; pointed.Scores.item = ps; pointed.Scores.item_count = 1;
    v.P.item = &pointed;
    benc_generated_t19 opt_nums = {{-10, 20}};
    v.OptNums.item = &opt_nums;

    char a_text[3] = {'a', 0, '1'};
    uint8_t a_s[2] = {1, 2}, g_s[1] = {255};
    benc_generated_t1 dict_keys[3] = {{"alpha", 5}, {"beta", 4}, {"gamma", 5}};
    Child dict_vals[3] = {{0}, {0}, {0}};
    dict_vals[0].ID = 101; dict_vals[0].Text.data = a_text; dict_vals[0].Text.data_len = 3; dict_vals[0].Scores.item = a_s; dict_vals[0].Scores.item_count = 2;
    dict_vals[1].ID = -202;
    dict_vals[2].ID = 303; dict_vals[2].Text.data = "\xd0\xbf\xd1\x80\xd0\xb8\xd0\xb2\xd0\xb5\xd1\x82"; dict_vals[2].Text.data_len = 12; dict_vals[2].Scores.item = g_s; dict_vals[2].Scores.item_count = 1;
    v.Dict.item_keys = dict_keys; v.Dict.item_values = dict_vals; v.Dict.item_count = 3;

    benc_generated_t1 ms_keys[2] = {{"k1", 2}, {"k2", 2}};
    int32_t ms0[3] = {-3, 0, 7};
    benc_generated_t25 ms_vals[2] = {{ms0, 3}, {NULL, 0}};
    v.MapSlices.item_keys = ms_keys; v.MapSlices.item_values = ms_vals; v.MapSlices.item_count = 2;

    uint64_t pm_keys[2] = {0, UINT64_MAX};
    Child pm_child = {0}; pm_child.ID = 8; pm_child.Text.data = "pm"; pm_child.Text.data_len = 2; uint8_t pms[1] = {9}; pm_child.Scores.item = pms; pm_child.Scores.item_count = 1;
    benc_generated_t27 pm_vals[2] = {{NULL}, {&pm_child}};
    v.PtrMap.item_keys = pm_keys; v.PtrMap.item_values = pm_vals; v.PtrMap.item_count = 2;

    benc_generated_t1 named_keys[2] = {{"n1", 2}, {"n2", 2}};
    int32_t named_vals[2] = {-5, 42};
    v.Named.benc_value.item_keys = named_keys; v.Named.benc_value.item_values = named_vals; v.Named.benc_value.item_count = 2;
    v.When.unix_nano = 123456789000000123LL; v.NegWhen.unix_nano = -1LL;

    size_t sz = Root_size(&v), off = 0;
    uint8_t* buf = malloc(sz ? sz : 1);
    assert(buf != NULL);
    assert(Root_marshal(buf, sz, &off, &v) == BSTD_OK && off == sz);
    printf("WIRE=");
    for (size_t i = 0; i < sz; i++) printf("%02x", buf[i]);
    puts("");
    free(buf);
    return 0;
  }

  assert(strcmp(mode, "decode") == 0);
  FILE* f = fopen("wires.txt", "rb");
  assert(f != NULL);
  char line[65536];
  while (fgets(line, sizeof(line), f)) {
    char* eq = strchr(line, '=');
    if (!eq) continue;
    char* hex = eq + 1;
    size_t hlen = strlen(hex);
    while (hlen > 0 && (hex[hlen - 1] == '\n' || hex[hlen - 1] == '\r' || hex[hlen - 1] == ' ')) hex[--hlen] = '\0';
    size_t blen = hlen / 2;
    uint8_t* buf = malloc(blen ? blen : 1);
    assert(buf != NULL);
    for (size_t i = 0; i < blen; i++) {
      buf[i] = (uint8_t)((hex_val(hex[i * 2]) << 4) | hex_val(hex[i * 2 + 1]));
    }
    Root got = {0};
    size_t off = 0;
    assert(Root_unmarshal(buf, blen, &off, &got) == BSTD_OK && off == blen);
    verify_root(&got);
    Root_free(&got);
    free(buf);
  }
  fclose(f);
  return 0;
}
