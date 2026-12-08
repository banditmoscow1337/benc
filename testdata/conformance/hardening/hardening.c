#include "model_benc.h"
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

static void check_rejected_padded(const wire_case* wc, bstd_status want_exact, bool check_exact) {
  const size_t init_off = 5;
  size_t total = init_off + wc->len;
  uint8_t* padded = malloc(total);
  assert(padded != NULL);
  memset(padded, 0xAA, init_off);
  if (wc->len > 0) memcpy(padded + init_off, wc->data, wc->len);

  Root sentinel;
  memset(&sentinel, 0xA5, sizeof(sentinel));
  Root out = sentinel;
  size_t off = init_off;
  bstd_status st = Root_unmarshal(padded, total, &off, &out);
  assert(st != BSTD_OK);
  if (check_exact) {
    assert(st == want_exact);
  }
  assert(off == init_off);
  assert(memcmp(&out, &sentinel, sizeof(out)) == 0);
  free(padded);
}

int main(void) {
  wire_case cases[16];
  size_t count = load_wires(cases, 16);
  const wire_case* valid = find_wire(cases, count, "valid");

#ifdef TEST_DEPTH_ONE
  check_rejected_padded(valid, BSTD_ERR_DECODE_LIMIT, true);
#else
  {
    const size_t init_off = 5;
    size_t total = init_off + valid->len;
    uint8_t* padded = malloc(total);
    assert(padded != NULL);
    memset(padded, 0xAA, init_off);
    memcpy(padded + init_off, valid->data, valid->len);

    Root out = {0};
    size_t off = init_off;
    assert(Root_unmarshal(padded, total, &off, &out) == BSTD_OK);
    assert(off == total);
    Root_free(&out);
    free(padded);
  }

  check_rejected_padded(find_wire(cases, count, "bad_utf8"), BSTD_ERR_INVALID_UTF8, true);
  check_rejected_padded(find_wire(cases, count, "bad_term"), BSTD_ERR_INVALID_TERMINATOR, true);
  check_rejected_padded(find_wire(cases, count, "trunc_end"), BSTD_ERR_BUF_TOO_SMALL, true);
  check_rejected_padded(find_wire(cases, count, "trunc_fixed"), BSTD_ERR_BUF_TOO_SMALL, true);
  check_rejected_padded(find_wire(cases, count, "trunc_numbers"), BSTD_ERR_BUF_TOO_SMALL, true);
  check_rejected_padded(find_wire(cases, count, "mid_err"), BSTD_ERR_INVALID_UTF8, true);
#endif

  for (size_t i = 0; i < count; i++) {
    free(cases[i].data);
  }
  return 0;
}
