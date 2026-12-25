// The NEON kernels of std/internal/bytealg. gen.sh makes the package's
// simd_darwin_arm64.S and simd_linux_arm64.S from this file; run it after a
// change. bk_name is bkName in goc (simd_arm64.goc). fuzz.c tests the kernels
// with the sanitizers.
//
// The ones that convert (base64, base32, hex) do whole blocks and return how
// many bytes of src they took: 0 to n. They stop before a block with a byte
// that is not in the alphabet. What they write is as long as what they took
// makes; the caller does the rest.
#include <arm_neon.h>
#include <stddef.h>
#include <stdint.h>

static inline uint64_t nibbles(uint8x16_t v) {
  return vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(v), 4)), 0);
}

static inline uint64_t mask64(uint8x16_t a, uint8x16_t b, uint8x16_t c, uint8x16_t d) {
  const uint8x16_t bit = {1, 2, 4, 8, 16, 32, 64, 128, 1, 2, 4, 8, 16, 32, 64, 128};
  uint8x16_t s0 = vpaddq_u8(vandq_u8(a, bit), vandq_u8(b, bit));
  uint8x16_t s1 = vpaddq_u8(vandq_u8(c, bit), vandq_u8(d, bit));
  s0 = vpaddq_u8(s0, s1);
  s0 = vpaddq_u8(s0, s0);
  return vgetq_lane_u64(vreinterpretq_u64_u8(s0), 0);
}

// The index of the first c in src[0:n], or -1.
int64_t bk_indexByte(const uint8_t *src, int64_t n, uint32_t c) {
  uint8x16_t w = vdupq_n_u8((uint8_t)c);
  int64_t i = 0;
  for (; i + 64 <= n; i += 64) {
    uint8x16x4_t v = vld1q_u8_x4(src + i);
    uint8x16_t x = vorrq_u8(vorrq_u8(vceqq_u8(v.val[0], w), vceqq_u8(v.val[1], w)),
                            vorrq_u8(vceqq_u8(v.val[2], w), vceqq_u8(v.val[3], w)));
    if (nibbles(x)) break;
  }
  for (; i + 16 <= n; i += 16) {
    uint64_t m = nibbles(vceqq_u8(vld1q_u8(src + i), w));
    if (m) return i + (__builtin_ctzll(m) >> 2);
  }
  for (; i < n; i++)
    if (src[i] == (uint8_t)c) return i;
  return -1;
}

// The index of the first byte of src[0:n] in a class (flip 0) or outside it
// (flip 255), or n. A byte is in the class when t[its low nibble] and
// t[16 + its high nibble] have a bit in common.
int64_t bk_indexClass(const uint8_t *src, int64_t n, const uint8_t *t, uint32_t flip) {
  uint8x16_t lo = vld1q_u8(t), hi = vld1q_u8(t + 16), f = vdupq_n_u8((uint8_t)flip);
  int64_t i = 0;
  for (; i + 16 <= n; i += 16) {
    uint8x16_t v = vld1q_u8(src + i);
    uint8x16_t in = vtstq_u8(vqtbl1q_u8(lo, vandq_u8(v, vdupq_n_u8(15))), vqtbl1q_u8(hi, vshrq_n_u8(v, 4)));
    uint64_t m = nibbles(veorq_u8(in, f));
    if (m) return i + (__builtin_ctzll(m) >> 2);
  }
  for (; i < n; i++)
    if (((t[src[i] & 15] & t[16 + (src[i] >> 4)]) != 0) != (flip != 0)) return i;
  return n;
}

// table: the 64 characters of the alphabet.
int64_t bk_base64Encode(uint8_t *dst, const uint8_t *src, int64_t n, const uint8_t *table) {
  uint8x16x4_t t = vld1q_u8_x4(table);
  const uint8_t *s = src;
  const uint8x16_t low6 = vdupq_n_u8(63);
  for (; n >= 48; n -= 48, s += 48, dst += 64) {
    uint8x16x3_t v = vld3q_u8(s);
    uint8x16x4_t o;
    o.val[0] = vshrq_n_u8(v.val[0], 2);
    o.val[1] = vandq_u8(vsliq_n_u8(vshrq_n_u8(v.val[1], 4), v.val[0], 4), low6);
    o.val[2] = vandq_u8(vsliq_n_u8(vshrq_n_u8(v.val[2], 6), v.val[1], 2), low6);
    o.val[3] = vandq_u8(v.val[2], low6);
    for (int k = 0; k < 4; k++) o.val[k] = vqtbl4q_u8(t, o.val[k]);
    vst4q_u8(dst, o);
  }
  // 12 bytes at a time, from 16 that are there.
  const uint8x16_t shuffle = {1, 0, 2, 1, 4, 3, 5, 4, 7, 6, 8, 7, 10, 9, 11, 10};
  const int16x8_t shift1 = {-10, -6, -10, -6, -10, -6, -10, -6};
  const int16x8_t shift2 = {-4, 0, -4, 0, -4, 0, -4, 0};
  for (; n >= 16; n -= 12, s += 12, dst += 16) {
    // Each pair of 16-bit lanes: b0b1 (aaaaaabb bbbbcccc), b1b2 (bbbbcccc ccdddddd).
    uint16x8_t v = vreinterpretq_u16_u8(vqtbl1q_u8(vld1q_u8(s), shuffle));
    uint16x8_t a = vandq_u16(vshlq_u16(v, shift1), vdupq_n_u16(63));  // a; c
    uint16x8_t b = vandq_u16(vshlq_u16(v, shift2), vdupq_n_u16(63));  // b; d
    uint8x16_t x = vreinterpretq_u8_u16(vsliq_n_u16(a, b, 8));
    vst1q_u8(dst, vqtbl4q_u8(t, x));
  }
  return s - src;
}

// map: the values of the first 128 characters, 64 and more for none.
int64_t bk_base64Decode(uint8_t *dst, const uint8_t *src, int64_t n, const uint8_t *map) {
  uint8x16x4_t t0 = vld1q_u8_x4(map), t1 = vld1q_u8_x4(map + 64);
  const uint8_t *s = src;
  const uint8x16_t flip = vdupq_n_u8(64);
#define VALUE(v) vqtbx4q_u8(vqtbl4q_u8(t0, v), t1, veorq_u8(v, flip))
  for (; n >= 64; n -= 64, s += 64, dst += 48) {
    uint8x16x4_t v = vld4q_u8(s);
    uint8x16_t a = VALUE(v.val[0]), b = VALUE(v.val[1]), c = VALUE(v.val[2]), d = VALUE(v.val[3]);
    uint8x16_t values = vorrq_u8(vorrq_u8(a, b), vorrq_u8(c, d));
    uint8x16_t chars = vorrq_u8(vorrq_u8(v.val[0], v.val[1]), vorrq_u8(v.val[2], v.val[3]));
    if (vmaxvq_u8(vorrq_u8(vandq_u8(values, vdupq_n_u8(0xC0)), vandq_u8(chars, vdupq_n_u8(0x80))))) break;
    uint8x16x3_t o;
    o.val[0] = vorrq_u8(vshlq_n_u8(a, 2), vshrq_n_u8(b, 4));
    o.val[1] = vorrq_u8(vshlq_n_u8(b, 4), vshrq_n_u8(c, 2));
    o.val[2] = vorrq_u8(vshlq_n_u8(c, 6), d);
    vst3q_u8(dst, o);
  }
  const uint8x16_t shuffle = {2, 1, 0, 6, 5, 4, 10, 9, 8, 14, 13, 12, 255, 255, 255, 255};
  for (; n >= 16; n -= 16, s += 16, dst += 12) {
    uint8x16_t v = vld1q_u8(s);
    uint8x16_t a = VALUE(v);
    if (vmaxvq_u8(vorrq_u8(vandq_u8(a, vdupq_n_u8(0xC0)), vandq_u8(v, vdupq_n_u8(0x80))))) break;
    // Each 32-bit lane: a | b<<8 | c<<16 | d<<24 to a<<18 | b<<12 | c<<6 | d.
    uint32x4_t w = vreinterpretq_u32_u8(a);
    uint32x4_t x = vorrq_u32(
        vorrq_u32(vshlq_n_u32(vandq_u32(w, vdupq_n_u32(63)), 18), vshlq_n_u32(vandq_u32(w, vdupq_n_u32(63 << 8)), 4)),
        vorrq_u32(vshrq_n_u32(vandq_u32(w, vdupq_n_u32(63 << 16)), 10), vshrq_n_u32(w, 24)));
    uint8x16_t o = vqtbl1q_u8(vreinterpretq_u8_u32(x), shuffle);
    vst1_u8(dst, vget_low_u8(o));
    vst1q_lane_u32((uint32_t *)(dst + 8), vreinterpretq_u32_u8(o), 2);
  }
  return s - src;
}

int64_t bk_hexEncode(uint8_t *dst, const uint8_t *src, int64_t n) {
  const uint8x16_t digits = {'0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'};
  int64_t i = 0;
  for (; i + 16 <= n; i += 16, dst += 32) {
    uint8x16_t v = vld1q_u8(src + i);
    uint8x16x2_t o = {{vqtbl1q_u8(digits, vshrq_n_u8(v, 4)), vqtbl1q_u8(digits, vandq_u8(v, vdupq_n_u8(15)))}};
    vst2q_u8(dst, o);
  }
  if (i + 8 <= n) {
    uint8x16_t v = vcombine_u8(vld1_u8(src + i), vdup_n_u8(0));
    vst1q_u8(dst, vzip1q_u8(vqtbl1q_u8(digits, vshrq_n_u8(v, 4)), vqtbl1q_u8(digits, vandq_u8(v, vdupq_n_u8(15)))));
    i += 8;
  }
  return i;
}

// The values of hexadecimal digits; 255 for others.
static inline uint8x16_t hexValue(uint8x16_t v) {
  uint8x16_t d = vsubq_u8(v, vdupq_n_u8('0'));
  uint8x16_t l = vsubq_u8(vorrq_u8(v, vdupq_n_u8(0x20)), vdupq_n_u8('a'));
  uint8x16_t isD = vcltq_u8(d, vdupq_n_u8(10)), isL = vcltq_u8(l, vdupq_n_u8(6));
  return vbslq_u8(isD, d, vbslq_u8(isL, vaddq_u8(l, vdupq_n_u8(10)), vdupq_n_u8(255)));
}

int64_t bk_hexDecode(uint8_t *dst, const uint8_t *src, int64_t n) {
  int64_t i = 0;
  for (; i + 32 <= n; i += 32, dst += 16) {
    uint8x16x2_t v = vld2q_u8(src + i);
    uint8x16_t h = hexValue(v.val[0]), l = hexValue(v.val[1]);
    if (vmaxvq_u8(vorrq_u8(h, l)) > 15) return i;
    vst1q_u8(dst, vorrq_u8(vshlq_n_u8(h, 4), l));
  }
  if (i + 16 <= n) {
    uint8x16_t v = hexValue(vld1q_u8(src + i));
    if (vmaxvq_u8(v) > 15) return i;
    uint16x8_t w = vreinterpretq_u16_u8(v);
    vst1_u8(dst, vmovn_u16(vorrq_u16(vshlq_n_u16(w, 4), vshrq_n_u16(w, 8))));
    i += 16;
  }
  return i;
}

// table: the 32 characters of the alphabet.
int64_t bk_base32Encode(uint8_t *dst, const uint8_t *src, int64_t n, const uint8_t *table) {
  uint8x16x2_t t = vld1q_u8_x2(table);
  // Character k of 8 is bits 5k to 5k+4 of 40, the highest first: in the two
  // bytes from 5k/8 on it ends 11 - 5k%8 bits from the right.
  const uint8x16_t shuffle = {1, 0, 1, 0, 2, 1, 2, 1, 3, 2, 4, 3, 4, 3, 5, 4};
  const uint8x16_t next = vdupq_n_u8(5);
  const int16x8_t shift = {-11, -6, -9, -4, -7, -10, -5, -8};
  int64_t i = 0;
  for (; i + 16 <= n; i += 10, dst += 16) {
    uint8x16_t v = vld1q_u8(src + i);
    uint16x8_t a = vandq_u16(vshlq_u16(vreinterpretq_u16_u8(vqtbl1q_u8(v, shuffle)), shift), vdupq_n_u16(31));
    uint16x8_t b = vandq_u16(vshlq_u16(vreinterpretq_u16_u8(vqtbl1q_u8(v, vaddq_u8(shuffle, next))), shift), vdupq_n_u16(31));
    vst1q_u8(dst, vqtbl2q_u8(t, vcombine_u8(vmovn_u16(a), vmovn_u16(b))));
  }
  return i;
}

// map: the values of the first 128 characters, 32 and more for none.
int64_t bk_base32Decode(uint8_t *dst, const uint8_t *src, int64_t n, const uint8_t *map) {
  uint8x16x4_t t0 = vld1q_u8_x4(map), t1 = vld1q_u8_x4(map + 64);
  const uint8x16_t flip = vdupq_n_u8(64);
  const uint8x16_t shuffle = {4, 3, 2, 1, 0, 12, 11, 10, 9, 8, 255, 255, 255, 255, 255, 255};
  int64_t i = 0;
  for (; i + 16 <= n; i += 16, dst += 10) {
    uint8x16_t v = vld1q_u8(src + i);
    uint8x16_t a = VALUE(v);
    if (vmaxvq_u8(vorrq_u8(vandq_u8(a, vdupq_n_u8(0xE0)), vandq_u8(v, vdupq_n_u8(0x80))))) break;
    // Pairs of 5 bits, then of 10, then of 20.
    uint16x8_t w = vreinterpretq_u16_u8(a);
    w = vorrq_u16(vshlq_n_u16(vandq_u16(w, vdupq_n_u16(31)), 5), vshrq_n_u16(w, 8));
    uint32x4_t x = vreinterpretq_u32_u16(w);
    x = vorrq_u32(vshlq_n_u32(vandq_u32(x, vdupq_n_u32(1023)), 10), vshrq_n_u32(x, 16));
    uint64x2_t y = vreinterpretq_u64_u32(x);
    y = vorrq_u64(vshlq_n_u64(vandq_u64(y, vdupq_n_u64(0xFFFFF)), 20), vshrq_n_u64(y, 32));
    uint8x16_t o = vqtbl1q_u8(vreinterpretq_u8_u64(y), shuffle);
    vst1_u8(dst, vget_low_u8(o));
    vst1q_lane_u16((uint16_t *)(dst + 8), vreinterpretq_u16_u8(o), 4);
  }
  return i;
}

// The first record of the CSV text src[0:n], quotes taken as they toggle: out
// gets, for each field, where the comma or newline that ends it is and how
// many quotes there are before that. The result is the number of fields, -1
// when no newline ends the record, or -2 when it has more than max fields.
// info gets the number of '\r' and the number of '\n' in it.
int64_t bk_csvRecord(const uint8_t *src, int64_t n, uint32_t comma, uint32_t *out, int64_t max, int64_t *info) {
  uint8x16_t c = vdupq_n_u8((uint8_t)comma), q = vdupq_n_u8('"'), l = vdupq_n_u8('\n'), r = vdupq_n_u8('\r');
  uint64_t inside = 0;
  int64_t fields = 0, quotes = 0, crs = 0, lines = 0;
  uint8_t tail[64];
  for (int64_t i = 0; i < n; i += 64) {
    const uint8_t *p = src + i;
    if (n - i < 64) {
      for (int k = 0; k < 64; k += 16) vst1q_u8(tail + k, vdupq_n_u8(0));
      for (int64_t k = 0; k < n - i; k++) tail[k] = p[k];
      p = tail;
    }
    uint8x16x4_t v = vld1q_u8_x4(p);
#define EACH(w) vceqq_u8(v.val[0], w), vceqq_u8(v.val[1], w), vceqq_u8(v.val[2], w), vceqq_u8(v.val[3], w)
    uint64_t C = mask64(EACH(c)), Q = mask64(EACH(q)), L = mask64(EACH(l)), R = mask64(EACH(r));
    uint64_t in = inside;
    if (Q) {
      uint64_t x = Q;
      x ^= x << 1; x ^= x << 2; x ^= x << 4; x ^= x << 8; x ^= x << 16; x ^= x << 32;
      in ^= x;
      inside = (uint64_t)((int64_t)in >> 63);
    }
    uint64_t ends = L & ~in, seps = (C | L) & ~in;
    if (ends) {
      uint64_t upto = ends ^ (ends - 1);  // through the first
      seps &= upto;
      R &= upto;
      L &= upto;
    }
    int k = __builtin_popcountll(seps);
    if (fields + k > max) return -2;
    if (Q | quotes) {
      for (; seps; seps &= seps - 1) {
        int at = __builtin_ctzll(seps);
        out[2 * fields] = (uint32_t)(i + at);
        out[2 * fields + 1] = (uint32_t)(quotes + __builtin_popcountll(Q & ((1ull << at) - 1)));
        fields++;
      }
      quotes += __builtin_popcountll(Q);
    } else {
      for (; seps; seps &= seps - 1) {
        out[2 * fields] = (uint32_t)(i + __builtin_ctzll(seps));
        out[2 * fields + 1] = 0;
        fields++;
      }
    }
    crs += __builtin_popcountll(R);
    lines += __builtin_popcountll(L);
    if (ends) {
      info[0] = crs;
      info[1] = lines;
      return fields;
    }
  }
  return -1;
}

// A new string of n > 0 bytes with nothing in them yet; out is a GocString.
extern void goc_str_from_bytes(const uint8_t *data, int64_t n, void *out);
void bk_newString(int64_t n, void *out) { goc_str_from_bytes(NULL, n, out); }
