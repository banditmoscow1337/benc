#include "model_benc.h"
#include <assert.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int main(void) {
  Root v = {0}, copy = {0};
  char s[3] = {'A', 0, 'B'};
  v.S.data = s;
  v.S.data_len = 3;
  v.EmptyS.data = "";
  v.EmptyS.data_len = 0;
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
  v.Fixed.item[0] = 1;
  v.Fixed.item[1] = 2;
  v.Fixed.item[2] = 3;
  v.Numbers.item[0] = -2;
  v.Numbers.item[1] = 5;

  uint8_t fc1_scores[2] = {1, 2};
  v.FixedChildren.item[0].ID = 11;
  v.FixedChildren.item[0].Text.data = "fc1";
  v.FixedChildren.item[0].Text.data_len = 3;
  v.FixedChildren.item[0].Scores.item = fc1_scores;
  v.FixedChildren.item[0].Scores.item_count = 2;
  v.FixedChildren.item[1].ID = 12;
  v.FixedChildren.item[1].Text.data = "fc2";
  v.FixedChildren.item[1].Text.data_len = 3;

  uint8_t raw[2] = {0, 255};
  v.Raw.item = raw;
  v.Raw.item_count = 2;

  Child child = {0};
  child.ID = -9;
  child.Text.data = "x";
  child.Text.data_len = 1;
  uint8_t scores[2] = {4, 5};
  child.Scores.item = scores;
  child.Scores.item_count = 2;
  v.Children.item = &child;
  v.Children.item_count = 1;

  uint8_t group0[2] = {0, 1};
  v.Groups.item = calloc(1, sizeof(*v.Groups.item));
  if (!v.Groups.item) return 4;
  v.Groups.item[0].item = group0;
  v.Groups.item[0].item_count = 2;
  v.Groups.item_count = 1;

  int32_t m0[2] = {1, -2};
  int32_t m2[1] = {3};
  v.Matrix.item = calloc(3, sizeof(*v.Matrix.item));
  if (!v.Matrix.item) return 4;
  v.Matrix.item[0].item = m0;
  v.Matrix.item[0].item_count = 2;
  v.Matrix.item[2].item = m2;
  v.Matrix.item[2].item_count = 1;
  v.Matrix.item_count = 3;

  Child pointed = {0};
  pointed.ID = 3;
  pointed.Text.data = "p";
  pointed.Text.data_len = 1;
  uint8_t point_scores[1] = {6};
  pointed.Scores.item = point_scores;
  pointed.Scores.item_count = 1;
  v.P.item = &pointed;

  v.OptNums.item = calloc(1, sizeof(*v.OptNums.item));
  if (!v.OptNums.item) return 4;
  v.OptNums.item->item[0] = -10;
  v.OptNums.item->item[1] = 20;

  v.Dict.item_keys = calloc(1, sizeof(*v.Dict.item_keys));
  if (!v.Dict.item_keys) return 4;
  v.Dict.item_keys[0].data = "d";
  v.Dict.item_keys[0].data_len = 1;
  Child mapped = {0};
  mapped.ID = 4;
  mapped.Text.data = "z";
  mapped.Text.data_len = 1;
  uint8_t map_scores[1] = {7};
  mapped.Scores.item = map_scores;
  mapped.Scores.item_count = 1;
  v.Dict.item_values = &mapped;
  v.Dict.item_count = 1;

  v.MapSlices.item_keys = calloc(1, sizeof(*v.MapSlices.item_keys));
  v.MapSlices.item_values = calloc(1, sizeof(*v.MapSlices.item_values));
  if (!v.MapSlices.item_keys || !v.MapSlices.item_values) return 4;
  v.MapSlices.item_keys[0].data = "ms";
  v.MapSlices.item_keys[0].data_len = 2;
  int32_t ms_vals[2] = {-3, 7};
  v.MapSlices.item_values[0].item = ms_vals;
  v.MapSlices.item_values[0].item_count = 2;
  v.MapSlices.item_count = 1;

  uint64_t pm_keys[1] = {UINT64_MAX};
  Child pm_child = {0};
  pm_child.ID = 8;
  pm_child.Text.data = "pm";
  pm_child.Text.data_len = 2;
  uint8_t pm_scores[1] = {9};
  pm_child.Scores.item = pm_scores;
  pm_child.Scores.item_count = 1;
  v.PtrMap.item_keys = pm_keys;
  v.PtrMap.item_values = calloc(1, sizeof(*v.PtrMap.item_values));
  if (!v.PtrMap.item_values) return 4;
  v.PtrMap.item_values[0].item = &pm_child;
  v.PtrMap.item_count = 1;

  v.Named.benc_value.item_keys = calloc(1, sizeof(*v.Named.benc_value.item_keys));
  if (!v.Named.benc_value.item_keys) return 4;
  v.Named.benc_value.item_keys[0].data = "n";
  v.Named.benc_value.item_keys[0].data_len = 1;
  int32_t named_vals[1] = {-5};
  v.Named.benc_value.item_values = named_vals;
  v.Named.benc_value.item_count = 1;

  v.When.unix_nano = 123456789000000123LL;
  v.NegWhen.unix_nano = -1LL;

  size_t size = Root_size(&v), off = 0;
  uint8_t* buf = malloc(size ? size : 1);
  if (!buf) return 1;
  if (Root_marshal(buf, size, &off, &v) != BSTD_OK || off != size) {
    free(buf);
    return 2;
  }
  off = 0;
  if (Root_unmarshal(buf, size, &off, &copy) != BSTD_OK || off != size) {
    free(buf);
    return 3;
  }

  assert(copy.S.data_len == 3 && memcmp(copy.S.data, s, 3) == 0);
  assert(copy.EmptyS.data_len == 0);
  assert(copy.Flag == true);
  assert(copy.I == -7 && copy.U == 300 && copy.PtrVal == 9001);
  assert(copy.I8 == -42 && copy.I16 == -1234 && copy.I32 == -123456);
  assert(copy.I64Min == INT64_MIN && copy.I64Max == INT64_MAX);
  assert(copy.Count == 201 && copy.U16 == 65000 && copy.U32 == 4000000000U && copy.U64Max == UINT64_MAX);
  assert(copy.F32 == -12.5f && copy.F64 == 12345.625 && copy.R == 1071);
  assert(memcmp(copy.Fixed.item, v.Fixed.item, 3) == 0);
  assert(copy.Numbers.item[0] == -2 && copy.Numbers.item[1] == 5);
  assert(copy.FixedChildren.item[0].ID == 11 && copy.FixedChildren.item[1].ID == 12 && copy.FixedChildren.item[1].Scores.item_count == 0);
  assert(copy.EmptyRaw.item_count == 0 && copy.EmptyChildren.item_count == 0 && copy.EmptyDict.item_count == 0);
  assert(copy.Matrix.item_count == 3 && copy.Matrix.item[0].item_count == 2 && copy.Matrix.item[1].item_count == 0 && copy.Matrix.item[2].item[0] == 3);
  assert(copy.P.item != NULL && copy.P.item->ID == 3);
  assert(copy.NilP.item == NULL);
  assert(copy.OptNums.item != NULL && copy.OptNums.item->item[0] == -10 && copy.OptNums.item->item[1] == 20);
  assert(copy.MapSlices.item_count == 1 && copy.MapSlices.item_values[0].item_count == 2 && copy.MapSlices.item_values[0].item[0] == -3);
  assert(copy.PtrMap.item_count == 1 && copy.PtrMap.item_keys[0] == UINT64_MAX && copy.PtrMap.item_values[0].item != NULL && copy.PtrMap.item_values[0].item->ID == 8);
  assert(copy.When.unix_nano == 123456789000000123LL && copy.NegWhen.unix_nano == -1LL);

  size_t again_size = Root_size(&copy);
  if (again_size != size) {
    Root_free(&copy);
    free(buf);
    return 4;
  }
  uint8_t* again = malloc(again_size ? again_size : 1);
  if (!again) {
    Root_free(&copy);
    free(buf);
    return 5;
  }
  off = 0;
  if (Root_marshal(again, again_size, &off, &copy) != BSTD_OK || off != again_size || memcmp(buf, again, size) != 0) {
    free(again);
    Root_free(&copy);
    free(buf);
    return 6;
  }

  for (size_t i = 0; i < size; i++) {
    printf("%02x", buf[i]);
  }
  puts("");
  free(again);
  Root_free(&copy);
  free(buf);
  free(v.Groups.item);
  free(v.Matrix.item);
  free(v.OptNums.item);
  free(v.Dict.item_keys);
  free(v.MapSlices.item_keys);
  free(v.MapSlices.item_values);
  free(v.PtrMap.item_values);
  free(v.Named.benc_value.item_keys);
  return 0;
}
