// Compares the kernels with plain loops, on buffers of exactly the size they
// may touch, under the sanitizers:
//
//	clang -O1 -g -fsanitize=address,undefined fuzz.c -o fuzz && ./fuzz [rounds]
#include "simd.c"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

void goc_str_from_bytes(const uint8_t *data, int64_t n, void *out) { (void)data, (void)n, (void)out; }

static uint64_t seed = 1;
static uint32_t rnd(uint32_t n) {
  seed = seed * 6364136223846793005ull + 1442695040888963407ull;
  return (uint32_t)(seed >> 33) % n;
}
#define CHECK(c) \
  if (!(c)) { printf("failed: %s (line %d, n %lld)\n", #c, __LINE__, (long long)n); exit(1); }

static uint8_t *copyOf(const uint8_t *p, int64_t n) {
  uint8_t *q = malloc(n ? n : 1);
  memcpy(q, p, n);
  return q;
}

// Decodes groups of 8*in/bits characters of `bits` bits until one is bad.
static int64_t decode(uint8_t *dst, const uint8_t *src, int64_t n, const uint8_t *map, int bits, int chars) {
  int64_t i = 0;
  for (; i + chars <= n; i += chars) {
    uint64_t v = 0;
    for (int k = 0; k < chars; k++) {
      if (src[i + k] >= 128 || map[src[i + k]] == 255) return i;
      v = v << bits | map[src[i + k]];
    }
    for (int k = bits * chars / 8 - 1; k >= 0; k--) *dst++ = (uint8_t)(v >> (8 * k));
  }
  return i;
}

static void encoding(const uint8_t *raw, int64_t n, int bits) {
  const char *all = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  int chars = bits == 6 ? 4 : 8, bytes = bits == 6 ? 3 : 5, size = 1 << bits;
  uint8_t table[64], map[256];
  memset(map, 255, 256);
  for (int i = 0; i < size; i++) table[i] = (uint8_t)all[bits == 6 ? i : 63 - i], map[table[i]] = (uint8_t)i;
  uint8_t *t = copyOf(table, size), *m = copyOf(map, 128);
  uint8_t *src = copyOf(raw, n);
  int64_t room = n / bytes * chars;
  uint8_t *dst = malloc(room + 1), *back = malloc(n + 1);
  int64_t did = bits == 6 ? bk_base64Encode(dst, src, n, t) : bk_base32Encode(dst, src, n, t);
  CHECK(did >= 0 && did <= n && did % bytes == 0 && n - did < 16);
  int64_t len = did / bytes * chars;
  CHECK(decode(back, dst, len, map, bits, chars) == len && !memcmp(back, raw, did));
  // The other way, now and then with something that is no character.
  uint8_t *text = copyOf(dst, len);
  for (int k = rnd(3); k > 0 && len > 0; k--) text[rnd((uint32_t)len)] = (uint8_t)rnd(256);
  uint8_t *out = malloc(len / chars * bytes + 1), *want = malloc(len / chars * bytes + 1);
  int64_t good = decode(want, text, len, map, bits, chars);
  int64_t got = bits == 6 ? bk_base64Decode(out, text, len, m) : bk_base32Decode(out, text, len, m);
  CHECK(got <= good && got % chars == 0 && (good - got < 16 || (bits == 6 && good - got < 64)));
  CHECK(!memcmp(out, want, got / chars * bytes));
  free(t), free(m), free(src), free(dst), free(back), free(text), free(out), free(want);
}

static int hexv(uint8_t c) {
  return c >= '0' && c <= '9' ? c - '0' : (c | 32) >= 'a' && (c | 32) <= 'f' ? (c | 32) - 'a' + 10 : -1;
}

static void hex(const uint8_t *raw, int64_t n) {
  uint8_t *src = copyOf(raw, n), *dst = malloc(2 * n + 1);
  int64_t did = bk_hexEncode(dst, src, n);
  CHECK(did <= n && n - did < 8);
  for (int64_t i = 0; i < did; i++) CHECK(dst[2 * i] == "0123456789abcdef"[raw[i] >> 4] && dst[2 * i + 1] == "0123456789abcdef"[raw[i] & 15]);
  uint8_t *text = copyOf(dst, 2 * did), *out = malloc(did + 1);
  for (int k = rnd(3); k > 0 && did > 0; k--) text[rnd((uint32_t)(2 * did))] = (uint8_t)(rnd(2) ? rnd(256) : "AbCdEfgG"[rnd(8)]);
  int64_t got = bk_hexDecode(out, text, 2 * did);
  CHECK(got <= 2 * did && got % 2 == 0);
  for (int64_t i = 0; i < got; i++) CHECK(hexv(text[i]) >= 0 && (i % 2 ? out[i / 2] & 15 : out[i / 2] >> 4) == hexv(text[i]));
  if (2 * did - got >= 32) {
    int bad = 0;
    for (int k = 0; k < 32; k++) bad |= hexv(text[got + k]) < 0;
    CHECK(bad);
  }
  free(src), free(dst), free(text), free(out);
}

static void search(const uint8_t *raw, int64_t n) {
  uint8_t *src = copyOf(raw, n);
  uint8_t c = (uint8_t)rnd(256);
  int64_t want = -1;
  for (int64_t i = 0; i < n && want < 0; i++) if (src[i] == c) want = i;
  CHECK(bk_indexByte(src, n, c) == want);
  uint8_t t[32];
  for (int i = 0; i < 32; i++) t[i] = (uint8_t)(1 << rnd(8) | (rnd(4) ? 0 : 1 << rnd(8)));
  uint8_t *q = copyOf(t, 32);
  for (int flip = 0; flip < 256; flip += 255) {
    int64_t at = 0;
    while (at < n && ((t[src[at] & 15] & t[16 + (src[at] >> 4)]) != 0) == (flip != 0)) at++;
    CHECK(bk_indexClass(src, n, q, (uint32_t)flip) == at);
  }
  free(q), free(src);
}

static void csv(int64_t n) {
  uint8_t *src = malloc(n + 1);
  int dense = rnd(3);
  for (int64_t i = 0; i < n; i++) src[i] = rnd(dense ? 4 : 30) ? 'a' : (uint8_t)",\"\n\r;"[rnd(5)];
  src = realloc(src, n ? n : 1);
  int64_t max = 1 + rnd(40), fields = 0, quotes = 0, crs = 0, lines = 0, result = -1;
  uint32_t *want = malloc(8 * (n + 1)), *out = malloc(8 * max);
  for (int64_t i = 0; i < n; i++) {
    uint8_t c = src[i];
    if (c == '"') quotes++;
    if (c == '\r') crs++;
    if (c == '\n') lines++;
    if ((c != ',' && c != '\n') || quotes % 2) continue;
    want[2 * fields] = (uint32_t)i;
    want[2 * fields++ + 1] = (uint32_t)quotes;
    if (c == '\n') { result = fields; break; }
  }
  int64_t info[2] = {0, 0};
  int64_t got = bk_csvRecord(src, n, ',', out, max, info);
  if (got == -2) {
    CHECK(fields > max);
  } else {
    CHECK(got == result);
    if (got > 0) CHECK(info[0] == crs && info[1] == lines && !memcmp(out, want, 8 * got));
  }
  free(src), free(want), free(out);
}

int main(int argc, char **argv) {
  int rounds = argc > 1 ? atoi(argv[1]) : 300000;
  uint8_t raw[400];
  for (int r = 0; r < rounds; r++) {
    int64_t n = rnd(rnd(4) ? 80 : 400);
    for (int64_t i = 0; i < n; i++) raw[i] = (uint8_t)rnd(256);
    encoding(raw, n, 6);
    encoding(raw, n, 5);
    hex(raw, n);
    search(raw, n);
    csv(n);
  }
  printf("ok, %d rounds\n", rounds);
}
