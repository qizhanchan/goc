// The NEON kernels of std/encoding/json. gen.sh makes the package's
// simd_darwin_arm64.S and simd_linux_arm64.S from this file; run it after a
// change. jk_name is jkName in goc (simd_arm64.goc). fuzz.c tests the kernels
// with the sanitizers.
#include <arm_acle.h>
#include <arm_neon.h>
#include <stddef.h>
#include <stdint.h>

#ifndef TESTED
#define TESTED static inline
#endif

typedef struct {
  uint64_t inString;  // all ones inside a string
  uint64_t escaped;   // 1: the next byte is escaped
  uint64_t scalar;    // 1: the previous byte belongs to a scalar
  uint64_t wide;      // not 0: the previous 64 bytes were not all ASCII
} State;

static inline uint64_t mask64(uint8x16_t a, uint8x16_t b, uint8x16_t c, uint8x16_t d) {
  const uint8x16_t bit = {1, 2, 4, 8, 16, 32, 64, 128, 1, 2, 4, 8, 16, 32, 64, 128};
  uint8x16_t s0 = vpaddq_u8(vandq_u8(a, bit), vandq_u8(b, bit));
  uint8x16_t s1 = vpaddq_u8(vandq_u8(c, bit), vandq_u8(d, bit));
  s0 = vpaddq_u8(s0, s1);
  s0 = vpaddq_u8(s0, s0);
  return vgetq_lane_u64(vreinterpretq_u64_u8(s0), 0);
}

static inline uint64_t prefixXor(uint64_t x) {
  x ^= x << 1; x ^= x << 2; x ^= x << 4;
  x ^= x << 8; x ^= x << 16; x ^= x << 32;
  return x;
}

// The lookup of Keiser and Lemire ("Validating UTF-8 In Less Than One
// Instruction Per Byte"): non-zero where a pair of bytes is wrong. Without
// four, there are no sequences of 4 bytes (a first byte from F0 on).
__attribute__((always_inline)) static inline uint8x16_t utf8Errors(uint8x16_t in, uint8x16_t prev, int four) {
  const uint8x16_t t1h = {0x02, 0x02, 0x02, 0x02, 0x02, 0x02, 0x02, 0x02, 0x80, 0x80, 0x80, 0x80, 0x21, 0x01, 0x15, 0x49};
  const uint8x16_t t1l = {0xE7, 0xA3, 0x83, 0x83, 0x8B, 0xCB, 0xCB, 0xCB, 0xCB, 0xCB, 0xCB, 0xCB, 0xCB, 0xDB, 0xCB, 0xCB};
  const uint8x16_t t2h = {0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0x01, 0xE6, 0xAE, 0xBA, 0xBA, 0x01, 0x01, 0x01, 0x01};
  uint8x16_t p1 = vextq_u8(prev, in, 15);
  uint8x16_t sc = vandq_u8(vandq_u8(vqtbl1q_u8(t1h, vshrq_n_u8(p1, 4)), vqtbl1q_u8(t1l, vandq_u8(p1, vdupq_n_u8(15)))),
                           vqtbl1q_u8(t2h, vshrq_n_u8(in, 4)));
  uint8x16_t third = vqsubq_u8(vextq_u8(prev, in, 14), vdupq_n_u8(0xE0 - 0x80));
  if (four) third = vorrq_u8(third, vqsubq_u8(vextq_u8(prev, in, 13), vdupq_n_u8(0xF0 - 0x80)));
  uint8x16_t must = vandq_u8(third, vdupq_n_u8(0x80));
  return veorq_u8(must, sc);
}

// utf8Errors for 64 bytes that are not all ASCII, prev before them.
__attribute__((always_inline)) static inline uint8x16_t utf8Errors64(uint8x16_t a, uint8x16_t b, uint8x16_t c, uint8x16_t d,
                                                                     uint8x16_t prev, uint8_t max) {
  uint8_t before = vmaxvq_u8(prev);
  if (before > max) max = before;
  if (max < 0xE0) {
    // Sequences of 2 bytes at most: a first byte comes before each other one,
    // and nowhere else; C0 and C1 are none.
#define FIRST(v) vcgtq_u8(v, vdupq_n_u8(0xBF))
#define PAIRS(v, before) veorq_u8(vextq_u8(before, v##1, 15), vcltq_s8(vreinterpretq_s8_u8(v), vdupq_n_s8(-64)))
#define NONE(v) vcltq_u8(vsubq_u8(v, vdupq_n_u8(0xC0)), vdupq_n_u8(2))
    uint8x16_t a1 = FIRST(a), b1 = FIRST(b), c1 = FIRST(c), d1 = FIRST(d);
    return vorrq_u8(vorrq_u8(vorrq_u8(PAIRS(a, FIRST(prev)), PAIRS(b, a1)), vorrq_u8(PAIRS(c, b1), PAIRS(d, c1))),
                    vorrq_u8(vorrq_u8(NONE(a), NONE(b)), vorrq_u8(NONE(c), NONE(d))));
  }
  int four = max >= 0xF0;
  return vorrq_u8(vorrq_u8(utf8Errors(a, prev, four), utf8Errors(b, a, four)),
                  vorrq_u8(utf8Errors(c, b, four), utf8Errors(d, c, four)));
}

static inline uint32_t *flatten(uint32_t *out, uint32_t base, uint64_t bits) {
  if (!bits) return out;
  int n = __builtin_popcountll(bits);
  uint32_t *o = out;
  do {
    for (int i = 0; i < 8; i++) {
      o[i] = base + (uint32_t)__clzll(__rbitll(bits));  // (64 when there are no more)
      bits &= bits - 1;
    }
    o += 8;
  } while (bits);
  return out + n;
}

// jk_index writes to out the offsets, from base on, of what a JSON reader has
// to look at in src[0:len]: the brackets, ':' and ',' outside strings, both
// quotes of each string, and the first byte of anything else. marks gets a bit
// per byte: a backslash in a string that is no escaped one. out needs room for
// len+8 offsets rounded up to 64, len is a multiple of 64 except at the end of
// the input. The input before src must be there too (base bytes of it). The
// result is the number of offsets, or -1 when the input is not valid UTF-8 or
// has a control in a string; an input that ends within a sequence is not
// noticed.
TESTED int64_t jk_index(const uint8_t *src, int64_t len, int64_t base, State *st, uint32_t *out, uint64_t *marks) {
  uint32_t *o = out;
  uint64_t inString = st->inString, escaped = st->escaped, scalar = st->scalar, wide = st->wide;
  uint8x16_t wrong = vdupq_n_u8(0);
  // Classes by nibbles (simdjson): 1,2,4: "{}[]:,"; 8,16: blanks.
  const uint8x16_t lo = {16, 0, 0, 0, 0, 0, 0, 0, 0, 8, 12, 1, 2, 9, 0, 0};
  const uint8x16_t hi = {8, 0, 18, 4, 0, 1, 0, 1, 0, 0, 0, 3, 2, 1, 0, 0};
  uint8_t tail[64];
  for (int64_t i = 0; i < len; i += 64) {
    if (inString & ~escaped & 1) {
      // Within a string, most often there is nothing but its text.
#define ENDS(v) vorrq_u8(vceqq_u8(v, vdupq_n_u8('"')), vceqq_u8(v, vdupq_n_u8('\\')))
      // Long text in ASCII, 128 bytes at a time.
      while (!wide && i + 128 <= len) {
        uint8x16x4_t v = vld1q_u8_x4(src + i), w = vld1q_u8_x4(src + i + 64);
        uint8x16_t x = vorrq_u8(vorrq_u8(ENDS(v.val[0]), ENDS(v.val[1])), vorrq_u8(ENDS(v.val[2]), ENDS(v.val[3])));
        uint8x16_t y = vorrq_u8(vorrq_u8(ENDS(w.val[0]), ENDS(w.val[1])), vorrq_u8(ENDS(w.val[2]), ENDS(w.val[3])));
#define LOW(v)                                                                          \
  vminq_s8(vminq_s8(vreinterpretq_s8_u8(v.val[0]), vreinterpretq_s8_u8(v.val[1])), \
           vminq_s8(vreinterpretq_s8_u8(v.val[2]), vreinterpretq_s8_u8(v.val[3])))
        // A control or not ASCII: below a blank, as a signed number.
        uint8x16_t low = vcltq_s8(vminq_s8(LOW(v), LOW(w)), vdupq_n_s8(0x20));
        if (vmaxvq_u8(vorrq_u8(vorrq_u8(x, y), low))) break;
        marks[i >> 6] = marks[(i >> 6) + 1] = 0;
        scalar = 0;
        i += 128;
      }
      for (; i + 64 <= len; i += 64) {
        uint8x16_t a = vld1q_u8(src + i), b = vld1q_u8(src + i + 16), c = vld1q_u8(src + i + 32), d = vld1q_u8(src + i + 48);
        uint8x16_t any = vorrq_u8(vorrq_u8(ENDS(a), ENDS(b)), vorrq_u8(ENDS(c), ENDS(d)));
        uint8x16_t min = vminq_u8(vminq_u8(a, b), vminq_u8(c, d));
        if (vmaxvq_u8(vorrq_u8(any, vcltq_u8(min, vdupq_n_u8(0x20))))) break;
        uint8_t max = vmaxvq_u8(vmaxq_u8(vmaxq_u8(a, b), vmaxq_u8(c, d)));
        if (wide | (max & 0x80)) {
          uint8x16_t prev = base + i ? vld1q_u8(src + i - 16) : vdupq_n_u8(0);
          wrong = vorrq_u8(wrong, utf8Errors64(a, b, c, d, prev, max));
          wide = max & 0x80;
        }
        marks[i >> 6] = 0;
        scalar = 0;
      }
      if (i >= len) break;
    }
    const uint8_t *p = src + i;
    if (len - i < 64) {
      for (int k = 0; k < 64; k++) tail[k] = ' ';
      int64_t r = len - i;
      for (int64_t k = 0; k < r; k++) { tail[k] = p[k]; __asm__("" ::: "memory"); }
      p = tail;
    }
    uint8x16_t a = vld1q_u8(p), b = vld1q_u8(p + 16), c = vld1q_u8(p + 32), d = vld1q_u8(p + 48);
    uint8_t max = vmaxvq_u8(vmaxq_u8(vmaxq_u8(a, b), vmaxq_u8(c, d)));
    uint64_t wideNow = max & 0x80;
    if (wide | wideNow) {
      uint8x16_t prev = base + i ? vld1q_u8(src + i - 16) : vdupq_n_u8(0);
      wrong = vorrq_u8(wrong, utf8Errors64(a, b, c, d, prev, max));
    }
    wide = wideNow;
#define EACH(F) mask64(F(a), F(b), F(c), F(d))
#define IS_BS(v) vceqq_u8(v, vdupq_n_u8('\\'))
#define IS_QT(v) vceqq_u8(v, vdupq_n_u8('"'))
#define IS_ODD(v) vcltq_u8(v, vdupq_n_u8(0x20))
    uint8x16_t ba = IS_BS(a), bb = IS_BS(b), bc = IS_BS(c), bd = IS_BS(d);
    uint64_t bs = 0, esc = escaped;
    if (vmaxvq_u8(vorrq_u8(vorrq_u8(ba, bb), vorrq_u8(bc, bd)))) {
      bs = mask64(ba, bb, bc, bd);
      // Which bytes a backslash escapes: the odd ones of each run.
      uint64_t start = bs & ~escaped;
      uint64_t follows = start << 1;
      const uint64_t odd = 0xAAAAAAAAAAAAAAAAULL;
      uint64_t seq = ((follows | odd) - start) ^ odd;
      esc = seq ^ (bs | escaped);
      escaped = (seq & bs) >> 63;
    } else {
      escaped = 0;
    }
    uint64_t qt = EACH(IS_QT) & ~esc;
    uint64_t in = prefixXor(qt) ^ inString;
    inString = (uint64_t)((int64_t)in >> 63);
#define CLS(v) vandq_u8(vqtbl1q_u8(lo, vandq_u8(v, vdupq_n_u8(15))), vqtbl1q_u8(hi, vshrq_n_u8(v, 4)))
    uint8x16_t ca = CLS(a), cb = CLS(b), cc = CLS(c), cd = CLS(d);
#define T7(v) vtstq_u8(v, vdupq_n_u8(7))
#define T24(v) vtstq_u8(v, vdupq_n_u8(24))
    uint64_t op = mask64(T7(ca), T7(cb), T7(cc), T7(cd));
    uint64_t ws = mask64(T24(ca), T24(cb), T24(cc), T24(cd));
    uint64_t sc = ~(op | ws | qt);
    uint64_t starts = sc & ~(sc << 1 | scalar);
    scalar = sc >> 63;
    uint8x16_t oa = IS_ODD(a), ob = IS_ODD(b), oc = IS_ODD(c), od = IS_ODD(d);
    if (vmaxvq_u8(vorrq_u8(vorrq_u8(oa, ob), vorrq_u8(oc, od))) && (mask64(oa, ob, oc, od) & in)) return -1;
    marks[i >> 6] = in & bs;
    o = flatten(o, (uint32_t)(base + i), ((op | starts) & ~in) | qt);
  }
  st->inString = inString;
  st->escaped = escaped;
  st->scalar = scalar;
  st->wide = wide;
  if (vmaxvq_u8(wrong)) return -1;
  return o - out;
}

// jk_text returns the index of the first byte of src[0:len] a JSON string
// does not hold as it is: '"', '\\', a control, or invalid UTF-8 (then
// possibly up to 3 bytes earlier, at the start of a sequence); else len.
static inline int64_t seqLen(const uint8_t *p, int64_t left) {
  uint8_t c = p[0];
  if (c < 0x80) return 1;
  if (c < 0xC2 || left < 2) return 0;
  uint8_t c1 = p[1];
  if (c < 0xE0) return (c1 & 0xC0) == 0x80 ? 2 : 0;
  if (left < 3 || (p[2] & 0xC0) != 0x80) return 0;
  if (c < 0xF0) {
    uint8_t l = c == 0xE0 ? 0xA0 : 0x80, h = c == 0xED ? 0x9F : 0xBF;
    return c1 >= l && c1 <= h ? 3 : 0;
  }
  if (left < 4 || c > 0xF4 || (p[3] & 0xC0) != 0x80) return 0;
  uint8_t l = c == 0xF0 ? 0x90 : 0x80, h = c == 0xF4 ? 0x8F : 0xBF;
  return c1 >= l && c1 <= h ? 4 : 0;
}

// lastStart moves i back to the start of the last sequence before it, which
// may not end there.
static inline int64_t lastStart(const uint8_t *src, int64_t i) {
  for (int k = 1; k <= 3 && k <= i; k++) {
    if (src[i - k] >= 0xC0) return i - k;
    if (src[i - k] < 0x80) break;
  }
  return i;
}

TESTED int64_t jk_text(const uint8_t *src, int64_t len) {
  int64_t i = 0;
  uint8x16_t prev = vdupq_n_u8(0);
  while (i + 16 <= len) {
    uint8x16_t v = vld1q_u8(src + i);
    uint8x16_t bad = vorrq_u8(vorrq_u8(vceqq_u8(v, vdupq_n_u8('"')), vceqq_u8(v, vdupq_n_u8('\\'))), vcltq_u8(v, vdupq_n_u8(0x20)));
    bad = vorrq_u8(bad, utf8Errors(v, prev, 1));
    if (vmaxvq_u8(bad)) break;
    prev = v;
    i += 16;
  }
  i = lastStart(src, i);
  while (i < len) {
    uint8_t c = src[i];
    if (c < 0x20 || c == '"' || c == '\\') return i;
    int64_t n = seqLen(src + i, len - i);
    if (!n) return i;
    i += n;
  }
  return len;
}

// hex4 is the value of 4 hex digits, or more than 0xFFFF.
__attribute__((always_inline)) static inline uint32_t hex4(const uint8_t *p) {
  uint32_t w;
  __builtin_memcpy(&w, p, 4);
  const uint32_t H = 0x80808080u;
  uint32_t l = w | 0x20202020u;
  uint32_t digit = ((w | H) - 0x30303030u) & ~((w & ~H) + 0x46464646u);
  uint32_t alpha = ((l | H) - 0x61616161u) & ~((l & ~H) + 0x19191919u);
  uint32_t ok = (digit | alpha) & ~w & H;
  uint32_t v = (w & 0x0F0F0F0Fu) + 9 * (w >> 6 & 0x01010101u);
  v = __builtin_bswap32(v);
  v = (v | v >> 4) & 0x00FF00FFu;
  v = (v | v >> 8) & 0xFFFFu;
  return ok == H ? v : 0x100000;
}

// jk_unescape writes the text of the string contents src[0:len] to dst (with
// room for len+16 bytes) and returns its length, or -1 when an escape or a
// control is not valid. src must be valid UTF-8.
TESTED int64_t jk_unescape(uint8_t *dst, const uint8_t *src, int64_t len) {
  uint8_t *d = dst;
  int64_t i = 0;
  while (i < len) {
    uint8_t c = src[i];
    if (c == '\\') {
      if (i + 1 >= len) return -1;
      c = src[i + 1];
      if (c != 'u') {
        switch (c) {
        case '"': case '\\': case '/': break;
        case 'b': c = '\b'; break;
        case 'f': c = '\f'; break;
        case 'n': c = '\n'; break;
        case 'r': c = '\r'; break;
        case 't': c = '\t'; break;
        default: return -1;
        }
        *d++ = c;
        i += 2;
        continue;
      }
      // Text in some scripts is all escapes: 4 at a time.
      int64_t before = i;
      while (i + 32 <= len) {
        uint8x16x2_t v = vld1q_u8_x2(src + i);
        const uint8x8_t at = {0, 6, 12, 18, 1, 7, 13, 19};
        const uint8x8_t want = {'\\', '\\', '\\', '\\', 'u', 'u', 'u', 'u'};
        const uint8x16_t hexAt = {2, 3, 4, 5, 8, 9, 10, 11, 14, 15, 16, 17, 20, 21, 22, 23};
        uint8x16_t h = vqtbl2q_u8(v, hexAt);
        uint8x16_t digit = vsubq_u8(h, vdupq_n_u8('0'));
        uint8x16_t letter = vsubq_u8(vorrq_u8(h, vdupq_n_u8(0x20)), vdupq_n_u8('a'));
        uint8x16_t isDigit = vcltq_u8(digit, vdupq_n_u8(10)), isLetter = vcltq_u8(letter, vdupq_n_u8(6));
        uint8x16_t bad = vmvnq_u8(vorrq_u8(isDigit, isLetter));
        uint8x8_t odd = veor_u8(vqtbl2_u8(v, at), want);
        if (vmaxvq_u8(vorrq_u8(bad, vcombine_u8(odd, odd)))) break;
        uint16x8_t n = vreinterpretq_u16_u8(vbslq_u8(isDigit, digit, vaddq_u8(letter, vdupq_n_u8(10))));
        uint8x8_t pairs = vmovn_u16(vorrq_u16(vshlq_n_u16(n, 4), vshrq_n_u16(n, 8)));
        uint16x4_t r = vreinterpret_u16_u8(vrev16_u8(pairs));
        uint16x4_t last = vorr_u16(vand_u16(r, vdup_n_u16(0x3F)), vdup_n_u16(0x80));
        if (vmaxv_u16(vsub_u16(r, vdup_n_u16(0x80))) < 0x780) {
          uint16x4_t lead = vorr_u16(vshr_n_u16(r, 6), vdup_n_u16(0xC0));
          vst1_u8(d, vreinterpret_u8_u16(vorr_u16(lead, vshl_n_u16(last, 8))));
          d += 8;
        } else if (vminv_u16(r) >= 0x800 && vminv_u16(veor_u16(vand_u16(r, vdup_n_u16(0xF800)), vdup_n_u16(0xD800)))) {
          uint16x4_t lead = vorr_u16(vshr_n_u16(r, 12), vdup_n_u16(0xE0));
          uint16x4_t mid = vorr_u16(vand_u16(vshr_n_u16(r, 6), vdup_n_u16(0x3F)), vdup_n_u16(0x80));
          uint8x16_t b = vreinterpretq_u8_u16(vcombine_u16(vorr_u16(lead, vshl_n_u16(mid, 8)), last));
          const uint8x16_t order = {0, 1, 8, 2, 3, 10, 4, 5, 12, 6, 7, 14, 255, 255, 255, 255};
          vst1q_u8(d, vqtbl1q_u8(b, order));
          d += 12;
        } else {
          break;
        }
        i += 24;
      }
      if (i != before) continue;
      if (i + 6 > len) return -1;
      uint32_t r = hex4(src + i + 2);
      i += 6;
      if (r >= 0x800) {
        if (r > 0xFFFF) return -1;
        if ((r & 0xF800) == 0xD800) {
          if (r >= 0xDC00 || i + 6 > len || src[i] != '\\' || src[i + 1] != 'u') return -1;
          uint32_t r2 = hex4(src + i + 2);
          if ((r2 & ~0x3FFu) != 0xDC00) return -1;
          i += 6;
          r = 0x10000 + ((r & 0x3FF) << 10) + (r2 & 0x3FF);
          d[0] = 0xF0 | r >> 18;
          d[1] = 0x80 | (r >> 12 & 0x3F);
          d[2] = 0x80 | (r >> 6 & 0x3F);
          d[3] = 0x80 | (r & 0x3F);
          d += 4;
          continue;
        }
        d[0] = 0xE0 | r >> 12;
        d[1] = 0x80 | (r >> 6 & 0x3F);
        d[2] = 0x80 | (r & 0x3F);
        d += 3;
      } else if (r >= 0x80) {
        d[0] = 0xC0 | r >> 6;
        d[1] = 0x80 | (r & 0x3F);
        d += 2;
      } else {
        *d++ = r;
      }
      continue;
    }
    // A run up to the next backslash.
    if (i + 16 <= len) {
      uint8x16_t v = vld1q_u8(src + i);
      uint8x16_t bad = vorrq_u8(vceqq_u8(v, vdupq_n_u8('\\')), vcltq_u8(v, vdupq_n_u8(0x20)));
      uint64_t m = vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(bad), 4)), 0);
      vst1q_u8(d, v);
      int k = m ? __builtin_ctzll(m) >> 2 : 16;
      if (k) {
        d += k;
        i += k;
        continue;
      }
    }
    if (c < 0x20) return -1;
    *d++ = c;
    i++;
  }
  return d - dst;
}

// The headers of the runtime (rt_core.cpp, rt_internal.h).
typedef struct {
  uint8_t *data;
  int64_t len;
  int64_t cap;
} Vec;

typedef struct {
  void *owner;
  const uint8_t *data;
  int64_t len;
} String;

extern void goc_vec_grow(Vec *v, int64_t size, int64_t align, int64_t minCap);
extern void *goc_alloc(int64_t size, int64_t align);
extern void goc_free(void *p);
extern int64_t goc_map_from_slots(void **out, uint8_t *slots, int64_t n, int64_t valSize);

// What a String's owner points to.
typedef struct {
  int64_t refs;
  int64_t len;
  uint8_t bytes[];
} Owner;

// Tape mirrors the first fields of the struct tape in tape.goc.
typedef struct {
  const uint8_t *src;
  int64_t size;
  int64_t at;
  uint8_t ch;
  int64_t next;
  int64_t mark;  // apart: a load of next with count would wait for next's store
  int64_t count;
  uint32_t *offs;
  uint64_t *marks;
  int64_t base;
  int64_t end;
  int64_t depth;
  State state;
  const uint64_t (*pow10)[2];
  String block;  // a copy of src[blockAt:blockEnd], which strings share
  int64_t blockAt;
  int64_t blockEnd;
  String arena;  // text without its escapes: arenaUsed bytes are written
  int64_t arenaUsed;
  Vec stack;     // see jk_tree
  Vec replaced;
  Vec pairs;     // see jk_pairs
} Tape;

enum { WINDOW = 8192, MAX_DEPTH = 64 };

// jk_refill makes the first token after the window current, and indexes the
// windows up to it.
int64_t jk_refill(Tape *t) {
  while (t->end < t->size) {
    int64_t n = t->size - t->end;
    if (n > WINDOW) n = WINDOW;
    t->base = t->end;
    int64_t count = jk_index(t->src + t->base, n, t->base, &t->state, t->offs, t->marks);
    if (count < 0) {
      // No token is a 1.
      t->count = t->next = 0;
      t->at = t->end = t->size;
      t->ch = 1;
      t->state.inString = 1;
      return 0;
    }
    t->end += n;
    t->mark = t->base - 1;
    t->count = count;
    t->next = 0;
    if (count) {
      t->at = t->offs[0];
      t->ch = t->src[t->at];
      t->next = 1;
      return 1;
    }
  }
  t->count = t->next = 0;
  t->at = t->size;
  t->ch = 0;
  return 0;
}

// seekMark is the first mark from start on, or the end of the window.
static inline int64_t seekMark(const Tape *t, int64_t start) {
  int64_t w = (start - t->base) >> 6, last = (t->end - 1 - t->base) >> 6;
  uint64_t m = t->marks[w] & (~0ULL << ((start - t->base) & 63));
  while (!m) {
    if (++w > last) return t->end;
    m = t->marks[w];
  }
  return t->base + (w << 6) + __builtin_ctzll(m);
}

// escapesOK checks the escapes of src[i:end], which is the rest of a string.
static __attribute__((noinline)) int escapesOK(const uint8_t *src, int64_t i, int64_t end) {
  while (i < end) {
    if (i + 16 <= end) {
      uint8x16_t bad = vceqq_u8(vld1q_u8(src + i), vdupq_n_u8('\\'));
      uint64_t m = vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(bad), 4)), 0);
      if (!m) {
        i += 16;
        continue;
      }
      i += __builtin_ctzll(m) >> 2;
    } else if (src[i] != '\\') {
      i++;
      continue;
    }
    if (i + 1 >= end) return 0;
    switch (src[i + 1]) {
    case '"': case '\\': case '/': case 'b': case 'f': case 'n': case 'r': case 't':
      i += 2;
      continue;
    case 'u':
      break;
    default:
      return 0;
    }
    if (i + 6 > end) return 0;
    uint32_t r = hex4(src + i + 2);
    i += 6;
    if (r > 0xFFFF) return 0;
    if ((r & 0xF800) == 0xD800) {
      if (r >= 0xDC00 || i + 6 > end || src[i] != '\\' || src[i + 1] != 'u') return 0;
      if ((hex4(src + i + 2) & ~0x3FFu) != 0xDC00) return 0;
      i += 6;
    }
  }
  return 1;
}

static inline uint64_t load8(const uint8_t *p) {
  uint64_t v;
  __builtin_memcpy(&v, p, 8);
  return v;
}

// Whether a number or literal may end before c.
static inline int ends(uint8_t c) {
  return c == ',' || c == '}' || c == ']' || c == '\n' || c == ' ' || c == '\r' || c == '\t';
}

static const uint64_t pow10s[17] = {1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000, 1000000000,
                                    10000000000, 100000000000, 1000000000000, 10000000000000, 100000000000000,
                                    1000000000000000, 10000000000000000};

// digits reads the decimal digits at p, before end (after which there is
// none), adding them to *v (which may overflow).
__attribute__((always_inline)) static inline const uint8_t *digits(const uint8_t *p, const uint8_t *end, uint64_t *v) {
  while (p + 8 <= end) {
    uint64_t x = load8(p);
    uint64_t y = x ^ 0x3030303030303030ULL;
    // High bits where the byte is no digit; right up to the first one.
    uint64_t m = (y | (y + 0x7676767676767676ULL)) & 0x8080808080808080ULL;
    int n = m ? __builtin_ctzll(m) >> 3 : 8;
    if (n == 0) return p;
    y <<= 64 - 8 * n;
    y = y * 10 + (y >> 8);
    y = ((y & 0x000000FF000000FFULL) * 0x000F424000000064ULL +
         ((y >> 16) & 0x000000FF000000FFULL) * 0x0000271000000001ULL) >> 32;
    *v = *v * pow10s[n] + y;
    p += n;
    if (n < 8) return p;
  }
  while (p < end && (uint8_t)(*p - '0') < 10) *v = *v * 10 + (*p++ - '0');
  return p;
}

// digits16 is digits for a run that is often longer than 8.
__attribute__((always_inline)) static inline const uint8_t *digits16(const uint8_t *p, const uint8_t *end, uint64_t *v) {
  if (p + 16 > end) return digits(p, end, v);
  uint8x16_t x = vsubq_u8(vld1q_u8(p), vdupq_n_u8('0'));
  uint64_t m = vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(vcgtq_u8(x, vdupq_n_u8(9))), 4)), 0);
  int n = m ? __builtin_ctzll(m) >> 2 : 16;
  // Right-aligned, with zeros before.
  const uint8x16_t id = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15};
  x = vqtbl1q_u8(x, vsubq_u8(id, vdupq_n_u8(16 - n)));
  const uint8x16_t t1 = {10, 1, 10, 1, 10, 1, 10, 1, 10, 1, 10, 1, 10, 1, 10, 1};
  const uint16x8_t t2 = {100, 1, 100, 1, 100, 1, 100, 1};
  const uint32x4_t t4 = {10000, 1, 10000, 1};
  uint16x8_t a = vpaddlq_u8(vmulq_u8(x, t1));
  uint32x4_t b = vpaddlq_u16(vmulq_u16(a, t2));
  uint64x2_t c = vpaddlq_u32(vmulq_u32(b, t4));
  uint64_t y = vgetq_lane_u64(c, 0) * 100000000 + vgetq_lane_u64(c, 1);
  *v = *v * pow10s[n] + y;
  p += n;
  return n == 16 ? digits(p, end, v) : p;
}

typedef struct {
  uint64_t mantissa;
  int64_t exp;
  int64_t digits; // of the mantissa, with leading zeros
  int64_t neg;
  int64_t whole;  // no fraction or exponent
  int64_t exact;  // jk_number: value is the number, rounded
  double value;
} Number;

// number parses the number at p, and returns its end, or null. The mantissa is
// right with up to 19 digits, the exponent with up to 5.
__attribute__((always_inline)) static inline const uint8_t *number(const uint8_t *p, const uint8_t *end, Number *n) {
  n->neg = *p == '-';
  p += n->neg;
  uint64_t v = 0;
  const uint8_t *s = p;
  n->whole = 1;
  p = digits(p, end, &v);
  int64_t count = p - s, exp = 0;
  if (!count || (count > 1 && *s == '0')) return NULL;
  if (*p == '.') {
    n->whole = 0;
    s = ++p;
    p = digits16(p, end, &v);
    exp = s - p;
    if (!exp) return NULL;
    count -= exp;
  }
  if ((*p | 0x20) == 'e') {
    n->whole = 0;
    p++;
    int neg = *p == '-';
    p += neg || *p == '+';
    uint64_t e = 0;
    s = p;
    p = digits(p, end, &e);
    if (p == s) return NULL;
    if (p - s > 5) count = 99;
    exp += neg ? -(int64_t)e : (int64_t)e;
  }
  n->mantissa = v;
  n->exp = exp;
  n->digits = count;
  return ends(*p) ? p : NULL;
}

// decimal rounds m * 10**p to a double: parseFloatBits of strconv/uscale.goc
// (which see) for results in the normal range. A conversion with a division
// would do for up to 15 digits, but where numbers have about that many, the
// branch between the two is mispredicted.
static inline double decimal(uint64_t m, int64_t p, int64_t neg, const uint64_t (*pow10)[2]) {
  int z = __builtin_clzll(m | 1);
  int64_t e = z - 11 - ((p * 108853) >> 15);
  uint64_t x = m << z;
  unsigned __int128 a = (unsigned __int128)x * pow10[p][0];
  uint64_t hi = (uint64_t)(a >> 64), u;
  if (hi & 255) {
    u = hi >> 8 | 1;
  } else {
    uint64_t mid = (uint64_t)a, mid2 = (uint64_t)(((unsigned __int128)x * pow10[p][1]) >> 64);
    hi -= mid < mid2;
    u = hi >> 8 | (mid - mid2 > 1);
  }
  int64_t over = u >= (1ULL << 55) - 2;
  u = u >> over | (u & over);
  e -= over;
  u = (u + 1 + (u >> 2 & 1)) >> 2;
  uint64_t bits = (u & ~(1ULL << 52)) | (uint64_t)(1075 - e) << 52;
  bits = (m ? bits : 0) | (uint64_t)neg << 63;
  double d;
  __builtin_memcpy(&d, &bits, 8);
  return d;
}

// longNumber rounds the number at p, whose mantissa has more than 19 digits: it
// lies between two with 19, which most often round to the same. 0: they do not.
static __attribute__((noinline)) int longNumber(const uint8_t *p, Number *n, const uint64_t (*pow10)[2]) {
  uint64_t m = 0;
  int64_t digits = 0, exp = 0;
  int fraction = 0, more = 0;
  p += *p == '-';
  for (;; p++) {
    if (*p == '.') {
      fraction = 1;
      continue;
    }
    uint8_t c = *p - '0';
    if (c > 9) break;
    if (digits < 19) {
      m = m * 10 + c;
      digits += m != 0;
      exp -= fraction;
    } else {
      more |= c;
      exp += !fraction;
    }
  }
  if ((*p | 0x20) == 'e') {
    p++;
    int neg = *p == '-';
    p += neg || *p == '+';
    int64_t e = 0;
    for (; (uint8_t)(*p - '0') < 10; p++) {
      if (e < 100000) e = e * 10 + (*p - '0');
    }
    exp += neg ? -e : e;
  }
  if (exp < -280 || exp > 280) return 0;
  n->value = decimal(m, exp, n->neg, pow10);
  return !more || decimal(m + 1, exp, n->neg, pow10) == n->value;
}

// takeNumber parses the current token, a number, and goes to the next; 0: it is
// something else. t->pow10[p] is strconv's 128 bits (the
// high ones first) of 10**p.
__attribute__((always_inline)) static inline int takeNumber(Tape *t, Number *n) {
  if (!number(t->src + t->at, t->src + t->size, n)) return 0;
  n->exact = 1;
  if (__builtin_expect(n->digits > 19, 0)) {
    n->exact = longNumber(t->src + t->at, n, t->pow10);
  } else if (n->whole) {
    double d = (double)n->mantissa;
    n->value = n->neg ? -d : d;
  } else if (n->exp >= -280 && n->exp <= 280) {
    n->value = decimal(n->mantissa, n->exp, n->neg, t->pow10);
  } else {
    n->exact = 0;
  }
  if (t->next == t->count) {
    jk_refill(t);
  } else {
    t->at = t->offs[t->next++];
    t->ch = t->src[t->at];
  }
  return 1;
}

int64_t jk_number(Tape *t, Number *n) { return takeNumber(t, n); }

// jk_skip checks and passes the current value, and returns its end, or -1.
// (The size of the input ends in a bracket, so what reads on from within a
// value stops.)
int64_t jk_skip(Tape *t) {
  const uint8_t *src = t->src;
  const uint32_t *offs = t->offs;
  int64_t next = t->next, count = t->count, at = t->at, mark = t->mark, base = t->base;
  uint8_t ch = t->ch;
  int64_t start, end;
  uint64_t open = 0;  // the open composites from the innermost: 1 for an object
  int64_t outer = t->depth, depth = outer;
  Number num;
#define ADVANCE()                                    \
  if (next == count) {                               \
    jk_refill(t);                                    \
    next = t->next, count = t->count, at = t->at;    \
    ch = t->ch, mark = t->mark, base = t->base;      \
  } else {                                           \
    at = offs[next++];                               \
    ch = src[at];                                    \
  }
#define STRING()                                     \
  start = at + 1;                                    \
  ADVANCE()                                          \
  if (ch != '"') return -1;                          \
  if (start < base) {                                \
    if (!escapesOK(src, start, at)) return -1;       \
  } else {                                           \
    if (mark < start) mark = seekMark(t, start);     \
    if (mark < at && !escapesOK(src, mark, at)) return -1; \
  }                                                  \
  end = at + 1;                                      \
  ADVANCE()

value:
  switch (ch) {
  case '"':
    STRING()
    goto after;
  case '{':
    if (depth == MAX_DEPTH) return -1;
    depth++;
    open = open << 1 | 1;
    ADVANCE()
    if (ch == '}') goto close;
    goto name;
  case '[':
    if (depth == MAX_DEPTH) return -1;
    depth++;
    open <<= 1;
    ADVANCE()
    if (ch == ']') goto close;
    goto value;
  case 't': case 'n': case 'f': {
    end = at + (ch == 'f' ? 5 : 4);
    if (end >= t->size) return -1;
    uint32_t w, want = ch == 't' ? 0x65757274 : ch == 'n' ? 0x6C6C756E : 0x65736C61;
    __builtin_memcpy(&w, src + end - 4, 4);
    if (w != want || !ends(src[end])) return -1;
    ADVANCE()
    goto after;
  }
  case '-': case '0': case '1': case '2': case '3': case '4':
  case '5': case '6': case '7': case '8': case '9': {
    const uint8_t *p = number(src + at, src + t->size, &num);
    if (!p) return -1;
    end = p - src;
    ADVANCE()
    goto after;
  }
  }
  return -1;
name:
  if (ch != '"') return -1;
  STRING()
  if (ch != ':') return -1;
  ADVANCE()
  goto value;
close:
  end = at + 1;
  open >>= 1;
  depth--;
  ADVANCE()
after:
  if (depth == outer) {
    t->next = next, t->at = at, t->ch = ch, t->mark = mark;
    return end;
  }
  if (open & 1) {
    if (ch == ',') {
      ADVANCE()
      goto name;
    }
    if (ch == '}') goto close;
    return -1;
  }
  if (ch == ',') {
    ADVANCE()
    goto value;
  }
  if (ch == ']') goto close;
  return -1;
}

// ---- Strings and json.Value

enum { SHARE = 4096 };  // strings share copies of this much

static void unref(String *s) {
  Owner *w = s->owner;
  if (w && --w->refs == 0) goc_free(w);
}

// newOwner makes *s a string of n bytes, to be written, with room for 16 more.
static uint8_t *newOwner(String *s, int64_t n) {
  Owner *w = goc_alloc(sizeof(Owner) + n + 16, 8);
  w->refs = 1;
  w->len = n;
  s->owner = w;
  s->data = w->bytes;
  s->len = n;
  return w->bytes;
}

static __attribute__((noinline)) void nextBlock(Tape *t, int64_t start) {
  unref(&t->block);
  int64_t n = t->size - start < SHARE ? t->size - start : SHARE;
  __builtin_memcpy(newOwner(&t->block, n), t->src + start, n);
  t->blockAt = start;
  t->blockEnd = start + n;
}

// oddText makes the string of src[start:end], which has escapes.
static __attribute__((noinline)) int oddText(Tape *t, int64_t start, int64_t end, String *out) {
  int64_t n = end - start;
  if (n > SHARE / 4) {
    String s;
    uint8_t *d = newOwner(&s, n);
    s.len = jk_unescape(d, t->src + start, n);
    if (s.len < 0) {
      goc_free(s.owner);
      return 0;
    }
    ((Owner *)s.owner)->len = s.len;
    *out = s;
    return 1;
  }
  if (t->arenaUsed + n > t->arena.len) {
    // No more text without escapes is left than there is input.
    unref(&t->arena);
    newOwner(&t->arena, t->size - start < SHARE ? t->size - start : SHARE);
    t->arenaUsed = 0;
  }
  uint8_t *d = (uint8_t *)t->arena.data + t->arenaUsed;
  n = jk_unescape(d, t->src + start, n);
  if (n < 0) return 0;
  Owner *w = t->arena.owner;
  w->refs++;
  out->owner = w;
  out->data = d;
  out->len = n;
  t->arenaUsed += n;
  return 1;
}

// takeString makes the string of the current token and goes to the next; 0: it
// is none. Strings are parts of blocks that only this thread has so far, so
// their owners are counted without atomic operations. A string that is kept
// keeps at most SHARE bytes.
__attribute__((always_inline)) static inline int takeString(Tape *t, String *out) {
  if (t->ch != '"') return 0;
  int64_t start = t->at + 1;
  // The end is the next token.
  if (t->next == t->count) jk_refill(t);
  else {
    t->at = t->offs[t->next++];
    t->ch = t->src[t->at];
  }
  if (t->ch != '"') return 0;
  int64_t end = t->at, n = end - start;
  int odd;
  if (start < t->base) {
    odd = __builtin_memchr(t->src + start, '\\', n) != NULL;
  } else {
    if (t->mark < start) t->mark = seekMark(t, start);
    odd = t->mark < end;
  }
  if (odd) {
    if (!oddText(t, start, end, out)) return 0;
  } else if (n == 0) {
    out->owner = NULL;
    out->data = (const uint8_t *)"";
    out->len = 0;
  } else if (n > SHARE / 4 && end > t->blockEnd) {
    __builtin_memcpy(newOwner(out, n), t->src + start, n);
  } else {
    if (end > t->blockEnd || start < t->blockAt) nextBlock(t, start);
    Owner *w = t->block.owner;
    w->refs++;
    out->owner = w;
    out->data = t->block.data + (start - t->blockAt);
    out->len = n;
  }
  if (t->next == t->count) jk_refill(t);
  else {
    t->at = t->offs[t->next++];
    t->ch = t->src[t->at];
  }
  return 1;
}

int64_t jk_string(Tape *t, String *out) { return takeString(t, out); }

static inline void advance(Tape *t) {
  if (t->next == t->count) {
    jk_refill(t);
  } else {
    t->at = t->offs[t->next++];
    t->ch = t->src[t->at];
  }
}

// A json.Value, and with it the name it has in an object (else ""): the struct
// treeSlot in tape.goc, and a slot of a map[string]json.Value.
typedef struct {
  String name;
  uint64_t tag;  // 0 Null, 1 Bool, 2 Number, 3 String, 4 Array, 5 Object
  union {
    uint64_t truth;
    double number;
    String text;
    Vec array;
    void *object;
  } u;
} Slot;

enum { VALUE_SIZE = 32 };

static __attribute__((noinline)) void push(Vec *stack) { goc_vec_grow(stack, sizeof(Slot), 8, stack->len ? stack->len + 1 : 64); }

static void closeArray(Vec *stack, int64_t at) {
  Slot *s = (Slot *)stack->data + at;
  int64_t n = stack->len - at - 1;
  uint8_t *data = NULL;
  if (n) {
    data = goc_alloc(n * VALUE_SIZE, 8);
    for (int64_t i = 0; i < n; i++) {
      uint8x16x2_t v = vld1q_u8_x2((const uint8_t *)&s[i + 1].tag);
      vst1q_u8_x2(data + i * VALUE_SIZE, v);
    }
  }
  s->u.array.data = data;
  s->u.array.len = s->u.array.cap = n;
  s->tag = 4;
  stack->len = at + 1;
}

static void closeObject(Tape *t, int64_t at) {
  Vec *stack = &t->stack;
  Slot *s = (Slot *)stack->data + at;
  int64_t n = stack->len - at - 1;
  void *m = NULL;
  int64_t again = n ? goc_map_from_slots(&m, (uint8_t *)&s[1], n, VALUE_SIZE) : 0;
  s->u.object = m;
  s->tag = 5;
  stack->len = at + 1;
  if (again) {
    // Dropped with the tape.
    Vec *r = &t->replaced;
    goc_vec_grow(r, sizeof(Slot), 8, r->len + again);
    __builtin_memcpy((Slot *)r->data + r->len, &s[1], again * sizeof(Slot));
    r->len += again;
  }
}

static int word(Tape *t, uint32_t want, int64_t n) {
  int64_t end = t->at + n;
  uint32_t w;
  if (end >= t->size) return 0;
  __builtin_memcpy(&w, t->src + end - 4, 4);
  if (w != want || !ends(t->src[end])) return 0;
  advance(t);
  return 1;
}

// jk_tree makes *out, a Null, the value that is current, and passes it; 0: it
// did not. Values not finished yet are on t->stack, each composite before what
// is in it so far, so that whatever happens the stack holds only good values.
int64_t jk_tree(Tape *t, uint8_t *out) {
  Vec *stack = &t->stack;
  int64_t at[MAX_DEPTH + 1];  // the open composites
  uint64_t objects = 0;       // the innermost lowest
  int64_t depth = 0, limit = MAX_DEPTH - t->depth;
  Slot *s;
#define PUSH()                                               \
  if (stack->len == stack->cap) push(stack);                 \
  s = (Slot *)stack->data + stack->len;                      \
  s->tag = 0;
  PUSH()
  s->name.owner = NULL, s->name.data = (const uint8_t *)"", s->name.len = 0;
  stack->len++;
value:
  switch (t->ch) {
  case '"': {
    if (!takeString(t, &s->u.text)) return 0;
    s->tag = 3;
    goto after;
  }
  case '{':
    if (depth == limit) return 0;
    at[depth++] = stack->len - 1;
    objects = objects << 1 | 1;
    advance(t);
    if (t->ch == '}') goto close;
    goto name;
  case '[':
    if (depth == limit) return 0;
    at[depth++] = stack->len - 1;
    objects <<= 1;
    advance(t);
    if (t->ch == ']') goto close;
    goto element;
  case 't':
    if (!word(t, 0x65757274, 4)) return 0;
    s->u.truth = 1, s->tag = 1;
    goto after;
  case 'f':
    if (!word(t, 0x65736C61, 5)) return 0;
    s->u.truth = 0, s->tag = 1;
    goto after;
  case 'n':
    if (!word(t, 0x6C6C756E, 4)) return 0;
    goto after;
  case '-': case '0': case '1': case '2': case '3': case '4':
  case '5': case '6': case '7': case '8': case '9': {
    Number n;
    if (!takeNumber(t, &n) || !n.exact) return 0;
    s->u.number = n.value, s->tag = 2;
    goto after;
  }
  }
  return 0;
element:
  PUSH()
  s->name.owner = NULL, s->name.data = (const uint8_t *)"", s->name.len = 0;
  stack->len++;
  goto value;
name:
  PUSH()
  if (!takeString(t, &s->name)) return 0;
  stack->len++;
  if (t->ch != ':') return 0;
  advance(t);
  goto value;
close:
  depth--;
  if (objects & 1) closeObject(t, at[depth]); else closeArray(stack, at[depth]);
  objects >>= 1;
  advance(t);
after:
  if (depth == 0) {
    s = (Slot *)stack->data + stack->len - 1;
    vst1q_u8_x2(out, vld1q_u8_x2((const uint8_t *)&s->tag));
    stack->len--;
    return 1;
  }
  if (t->ch == ',') {
    advance(t);
    if (objects & 1) goto name;
    goto element;
  }
  if (t->ch == (objects & 1 ? '}' : ']')) goto close;
  return 0;
}

// A member of a map[string]string: the struct tapePair in tape.goc, and a slot
// of the map.
typedef struct {
  String name;
  String value;
} Pair;

// jk_pairs makes *out, a map[string]string, the object that is current, and
// passes it; 0: it did not. What it had read is on t->pairs then.
int64_t jk_pairs(Tape *t, void **out) {
  Vec *pairs = &t->pairs;
  int64_t at = pairs->len;
  if (t->ch != '{' || t->depth == MAX_DEPTH) return 0;
  advance(t);
  if (t->ch != '}') {
    for (;;) {
      if (pairs->len == pairs->cap) goc_vec_grow(pairs, sizeof(Pair), 8, pairs->len ? pairs->len + 1 : 32);
      Pair *p = (Pair *)pairs->data + pairs->len;
      if (!takeString(t, &p->name)) return 0;
      p->value.owner = NULL, p->value.data = (const uint8_t *)"", p->value.len = 0;
      pairs->len++;
      if (t->ch != ':') return 0;
      advance(t);
      if (t->ch == 'n') {
        if (!word(t, 0x6C6C756E, 4)) return 0;
      } else if (!takeString(t, &p->value)) {
        return 0;
      }
      if (t->ch != ',') break;
      advance(t);
    }
    if (t->ch != '}') return 0;
  }
  int64_t n = pairs->len - at;
  // Those replaced stay, to be dropped with the tape.
  if (n) pairs->len = at + goc_map_from_slots(out, (uint8_t *)((Pair *)pairs->data + at), n, sizeof(String));
  advance(t);
  return 1;
}

// ---- Marshal

typedef struct {
  int64_t len;
  int64_t used;
  int64_t cap;
  int64_t valOffset;
  int64_t stride;
  const uint32_t *tags;  // the high bit: in use
  const uint8_t *slots;
} Map;

// Desc describes how values of a type are written: struct desc in emit.goc.
enum {
  STRING = 1, INT, UINT, FLOAT, BOOL, STRUCT, SLICE, ARRAY, MAP, OPT, PTR, ENUM, VALUE, BYTES,
};
enum { OMIT_EMPTY = 1, OMIT_ZERO = 2, QUOTED = 4 };

typedef struct Desc Desc;

typedef struct {
  const uint8_t *text;  // ,"name": and room to read whole 16 bytes (ENUM: the value)
  int64_t n;
  int64_t off;
  const Desc *type;
  int64_t flags;
} Field;

struct Desc {
  int64_t kind;
  int64_t size;   // of a value
  int64_t count;  // of fields, or elements of an ARRAY; OPT: where the value is
  const Desc *elem;
  const Field *fields;
  const Desc *key;
};

typedef struct {
  uint8_t *p;
  uint8_t *end;
  Vec *v;
  const uint64_t (*pow10)[2];
  int64_t depth;
} Out;

static __attribute__((noinline)) void grow(Out *o, int64_t n) {
  Vec *v = o->v;
  v->len = o->p - v->data;
  goc_vec_grow(v, 1, 1, v->len + n);
  o->p = v->data + v->len;
  o->end = v->data + v->cap;
}

// room makes room for n more bytes.
static inline void room(Out *o, int64_t n) {
  if (__builtin_expect(o->end - o->p < n, 0)) grow(o, n);
}

static inline void copy16(uint8_t *dst, const uint8_t *src) { vst1q_u8(dst, vld1q_u8(src)); }

static inline uint8_t *escape(uint8_t *d, uint8_t c) {
  static const char hex[] = "0123456789abcdef";
  *d++ = '\\';
  switch (c) {
  case '"': case '\\': break;
  case '\b': c = 'b'; break;
  case '\f': c = 'f'; break;
  case '\n': c = 'n'; break;
  case '\r': c = 'r'; break;
  case '\t': c = 't'; break;
  default:
    d[0] = 'u', d[1] = '0', d[2] = '0', d[3] = hex[c >> 4], d[4] = hex[c & 15];
    return d + 5;
  }
  *d++ = c;
  return d;
}

static inline int isSpecial(uint8_t c) {
  return c < 0x20 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&';
}

// slowText writes the sequences that begin in s[i:stop], of s[0:len], one by
// one: escapes, U+2028 and U+2029, and U+FFFD for each byte that is not
// UTF-8. It returns the index after them.
static __attribute__((noinline)) int64_t slowText(Out *o, const uint8_t *s, int64_t i, int64_t stop, int64_t len) {
  uint8_t *d = o->p;
  while (i < stop) {
    uint8_t c = s[i];
    if (c < 0x80) {
      i++;
      if (isSpecial(c)) d = escape(d, c); else *d++ = c;
      continue;
    }
    int64_t n = seqLen(s + i, len - i);
    if (!n) {
      d[0] = 0xEF, d[1] = 0xBF, d[2] = 0xBD;
      d += 3;
      i++;
    } else if (n == 3 && c == 0xE2 && s[i + 1] == 0x80 && (s[i + 2] | 1) == 0xA9) {
      __builtin_memcpy(d, "\\u202", 5);
      d[5] = '0' + (s[i + 2] & 15);
      d += 6;
      i += 3;
    } else {
      for (int64_t k = 0; k < n; k++) *d++ = s[i + k];
      i += n;
    }
  }
  o->p = d;
  return i;
}

// quote writes s[0:len] as a JSON string, as v1's Marshal escapes it.
static void quote(Out *o, const uint8_t *s, int64_t len) {
  // What slowText writes for a block, and a block more.
  enum { SLACK = 6 * 20 + 24 };
  room(o, len + SLACK);
  *o->p++ = '"';
  uint8_t *d = o->p;
  const uint8x16_t lo = {1, 1, 3, 1, 1, 1, 3, 1, 1, 1, 1, 1, 13, 1, 5, 1};
  const uint8x16_t hi = {1, 1, 2, 4, 0, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0};
  static const uint8_t index[16] = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15};
  const uint8x16_t blanks = vdupq_n_u8(' ');
  int64_t i = 0;
  uint8x16_t prev = blanks;
  int wide = 0;
  // After text that is not ASCII a block follows, though it may be empty: the
  // last sequence may be cut.
  while (i < len || wide) {
    int64_t n = len - i;
    uint8x16_t v;
    if (n >= 16) {
      n = 16;
      v = vld1q_u8(s + i);
    } else {
      // Reading on is fine within a page.
      if (n == 0) {
        v = blanks;
      } else if (((uintptr_t)(s + i) & 4095) <= 4096 - 16) {
        v = vld1q_u8(s + i);
      } else {
        uint8_t tmp[16];
        for (int64_t k = 0; k < n; k++) {
          tmp[k] = s[i + k];
          __asm__("" ::: "memory");
        }
        v = vld1q_u8(tmp);
      }
      v = vbslq_u8(vcltq_u8(vld1q_u8(index), vdupq_n_u8(n)), v, blanks);
    }
    vst1q_u8(d, v);
    uint8x16_t bad = vtstq_u8(vqtbl1q_u8(lo, vandq_u8(v, vdupq_n_u8(15))), vqtbl1q_u8(hi, vshrq_n_u8(v, 4)));
    if (vmaxvq_u8(vorrq_u8(v, bad)) >= 0x80 || wide) {
      uint8x16_t p1 = vextq_u8(prev, v, 15), p2 = vextq_u8(prev, v, 14);
      uint8x16_t odd = vandq_u8(vandq_u8(vceqq_u8(p2, vdupq_n_u8(0xE2)), vceqq_u8(p1, vdupq_n_u8(0x80))),
                                vceqq_u8(vorrq_u8(v, vdupq_n_u8(1)), vdupq_n_u8(0xA9)));
      odd = vorrq_u8(odd, utf8Errors(v, prev, 1));
      if (vmaxvq_u8(odd)) {
        // A sequence begun in the block before, if that was copied as it is.
        int64_t back = wide ? i - lastStart(s, i) : 0;
        o->p = d - back;
        i = slowText(o, s, i - back, i + n, len);
        room(o, len - i + SLACK);
        d = o->p;
        prev = blanks;
        wide = 0;
        continue;
      }
      uint64_t m = vget_lane_u64(vreinterpret_u64_u8(vshrn_n_u16(vreinterpretq_u16_u8(bad), 4)), 0);
      if (m) {
        int k = __builtin_ctzll(m) >> 2;
        d = escape(d + k, s[i + k]);
        i += k + 1;
        o->p = d;
        room(o, len - i + SLACK);
        d = o->p;
        prev = blanks;
        wide = 0;
        continue;
      }
      wide = vmaxvq_u8(v) >= 0x80;
    }
    prev = v;
    i += n;
    d += n;
  }
  *d++ = '"';
  o->p = d;
}

// The 8 digits of x < 10**8 as bytes 0 to 9, the first one lowest.
static inline uint64_t digits8(uint32_t x) {
  uint64_t v = x / 10000 | (uint64_t)(x % 10000) << 32;
  uint64_t q = ((v * 10486) >> 20) & 0x0000007F0000007FULL;
  v = q | (v - q * 100) << 16;
  q = ((v * 103) >> 10) & 0x000F000F000F000FULL;
  return q | (v - q * 10) << 8;
}

static inline void store8(uint8_t *p, uint64_t v) { __builtin_memcpy(p, &v, 8); }

static inline uint8_t *put8(uint8_t *d, uint32_t x) {
  store8(d, digits8(x) | 0x3030303030303030ULL);
  return d + 8;
}

// decimalInt writes x; d has room for 24 bytes.
static inline uint8_t *decimalInt(uint8_t *d, uint64_t x) {
  uint32_t low = 0, mid = 0;
  int more = 0;
  if (x >= 100000000) {
    low = x % 100000000, x /= 100000000, more = 1;
    if (x >= 100000000) mid = x % 100000000, x /= 100000000, more = 2;
  }
  uint64_t v = digits8((uint32_t)x);
  int zeros = v ? __builtin_ctzll(v) >> 3 : 7;
  store8(d, (v | 0x3030303030303030ULL) >> 8 * zeros);
  d += 8 - zeros;
  if (more == 2) d = put8(d, mid);
  if (more) d = put8(d, low);
  return d;
}

static inline uint8_t *signedInt(uint8_t *d, int64_t x) {
  *d = '-';
  d += x < 0;
  return decimalInt(d, x < 0 ? -(uint64_t)x : (uint64_t)x);
}

// uscale of strconv/uscale.goc: x * 2**e * 10**p, unrounded.
static inline uint64_t uscale(uint64_t x, const uint64_t pm[2], int s) {
  unsigned __int128 a = (unsigned __int128)x * pm[0];
  uint64_t hi = (uint64_t)(a >> 64);
  if (hi & ((1ULL << s) - 1)) return hi >> s | 1;
  uint64_t mid = (uint64_t)a, mid2 = (uint64_t)(((unsigned __int128)x * pm[1]) >> 64);
  hi -= mid < mid2;
  return hi >> s | (mid - mid2 > 1);
}

// decimalFloat writes the magnitude mant * 2**(exp-mantBits), not 0, with the
// fewest digits that read back as it (shortFloat of strconv/uscale.goc), as
// Marshal does: with an exponent below 1e-6 and from 1e21 on (small, large).
static uint8_t *decimalFloat(uint8_t *d, uint64_t mant, int e, int mantBits, int minExp, int sci,
                             const uint64_t (*pow10)[2]) {
  int shift = __builtin_clzll(mant);
  uint64_t m = mant << shift;
  e -= shift;
  int z = 63 - mantBits, p;
  uint64_t min, max;
  if (m == 1ULL << 63 && e > minExp) {
    p = -(((e + z) * 631305 - 261663) >> 21);
    min = m - (1ULL << (z - 2));
    max = m + (1ULL << (z - 1));
  } else {
    if (e < minExp) z += minExp - e;
    p = -(((e + z) * 78913) >> 18);
    min = m - (1ULL << (z - 1));
    max = m + (1ULL << (z - 1));
  }
  int odd = m >> z & 1;
  int s = -(e + ((p * 108853) >> 15) + 3);
  const uint64_t *pm = pow10[p];
  uint64_t dmin = (uscale(min, pm, s) + odd + 3) >> 2, dmax = (uscale(max, pm, s) - odd) >> 2;
  uint64_t x = dmax / 10;
  if (x * 10 >= dmin) {
    p--;
  } else {
    x = dmin;
    if (x < dmax) {
      uint64_t u = uscale(m, pm, s);
      x = (u + 1 + (u >> 2 & 1)) >> 2;
    }
  }
  p = -p;
  // x * 10**p.
  uint8_t text[56];
  uint64_t top = x / 100000000;
  uint64_t v2 = digits8(top / 100000000), v1 = digits8(top % 100000000), v0 = digits8(x % 100000000);
  store8(text, v2 | 0x3030303030303030ULL);
  store8(text + 8, v1 | 0x3030303030303030ULL);
  store8(text + 16, v0 | 0x3030303030303030ULL);
  int start = v2 ? __builtin_ctzll(v2) >> 3 : v1 ? 8 + (__builtin_ctzll(v1) >> 3) : 16 + (__builtin_ctzll(v0) >> 3);
  int stop = v0 ? 24 - (__builtin_clzll(v0) >> 3) : v1 ? 16 - (__builtin_clzll(v1) >> 3) : 8 - (__builtin_clzll(v2) >> 3);
  const uint8_t *digits = text + start;
  int point = 24 - start + p;  // digits before the point
  int nd = stop - start;
  if (sci) {
    *d++ = digits[0];
    if (nd > 1) {
      *d++ = '.';
      vst1q_u8(d, vld1q_u8(digits + 1));
      d[16] = digits[17];
      d += nd - 1;
    }
    int exp = point - 1;
    *d++ = 'e';
    *d++ = exp < 0 ? '-' : '+';
    return decimalInt(d, exp < 0 ? -exp : exp);
  }
  if (point <= 0) {
    // At most 5 zeros after the point.
    store8(d, 0x3030303030302E30ULL);
    d += 2 - point;
    vst1q_u8(d, vld1q_u8(digits));
    store8(d + 16, load8(digits + 16));
    return d + nd;
  }
  vst1q_u8(d, vld1q_u8(digits));
  store8(d + 16, load8(digits + 16));
  if (point >= nd) {
    for (int i = nd; i < point; i++) d[i] = '0';
    return d + point;
  }
  d[point] = '.';
  vst1q_u8(d + point + 1, vld1q_u8(digits + point));
  store8(d + point + 17, load8(digits + point + 16));
  return d + nd + 1;
}

// putFloat writes f; 0: it is no JSON number. There is room for 64 bytes.
static inline int putFloat(Out *o, double f) {
  uint64_t bits;
  __builtin_memcpy(&bits, &f, 8);
  uint8_t *d = o->p;
  *d = '-';
  d += bits >> 63;
  bits &= ~(1ULL << 63);
  double a = __builtin_fabs(f);
  if (a < 9007199254740992.0 && (double)(uint64_t)a == a) {
    o->p = decimalInt(d, (uint64_t)a);
    return 1;
  }
  int e = bits >> 52;
  if (e == 0x7FF) return 0;
  uint64_t mant = bits & ((1ULL << 52) - 1);
  if (e) mant |= 1ULL << 52; else e = 1;
  o->p = decimalFloat(d, mant, e - 1075, 52, -1085, a < 1e-6 || a >= 1e21, o->pow10);
  return 1;
}

static int putFloat32(Out *o, float f) {
  uint32_t bits;
  __builtin_memcpy(&bits, &f, 4);
  uint8_t *d = o->p;
  *d = '-';
  d += bits >> 31;
  bits &= ~(1u << 31);
  if (!bits) {
    *d = '0';
    o->p = d + 1;
    return 1;
  }
  int e = bits >> 23;
  if (e == 0xFF) return 0;
  uint64_t mant = bits & ((1u << 23) - 1);
  if (e) mant |= 1u << 23; else e = 1;
  float a = __builtin_fabsf(f);
  o->p = decimalFloat(d, mant, e - 150, 23, -189, a < 1e-6f || a >= 1e21f, o->pow10);
  return 1;
}

static inline int64_t loadInt(const uint8_t *v, int64_t size) {
  switch (size) {
  case 1: return *(const int8_t *)v;
  case 2: return *(const int16_t *)v;
  case 4: return *(const int32_t *)v;
  }
  return *(const int64_t *)v;
}

static inline uint64_t loadUint(const uint8_t *v, int64_t size) {
  switch (size) {
  case 1: return *v;
  case 2: return *(const uint16_t *)v;
  case 4: return *(const uint32_t *)v;
  }
  return *(const uint64_t *)v;
}

static inline double loadFloat(const Desc *t, const uint8_t *v) {
  return t->size == 4 ? *(const float *)v : *(const double *)v;
}

// Whether a field is left out for omitempty (a value that is false, 0, null
// or of length 0) or omitzero (which -0.0 is not).
static int omitted(const Desc *t, const uint8_t *v, int64_t flags) {
  switch (t->kind) {
  case BOOL: return *v == 0;
  case INT: case UINT: return loadUint(v, t->size) == 0;
  case FLOAT: {
    double f = loadFloat(t, v);
    return f == 0 && ((flags & OMIT_EMPTY) || !__builtin_signbit(f));
  }
  case STRING: return ((const String *)v)->len == 0;
  case SLICE: case BYTES: return ((const Vec *)v)->len == 0;
  case ARRAY: return t->count == 0;
  case MAP: {
    const Map *m = *(const Map *const *)v;
    return !m || m->len == 0;
  }
  case OPT: return *v == 0;
  case PTR: return *(const void *const *)v == NULL;
  case VALUE:
    switch (*v) {
    case 0: return 1;
    case 3: return ((const String *)(v + 8))->len == 0;
    case 4: return ((const Vec *)(v + 8))->len == 0;
    case 5: {
      const Map *m = *(const Map *const *)(v + 8);
      return !m || m->len == 0;
    }
    }
  }
  return 0;
}

static void putBytes(Out *o, const uint8_t *s, int64_t len) {
  static const char set[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
  room(o, (len + 2) / 3 * 4 + 2);
  uint8_t *d = o->p;
  *d++ = '"';
  int64_t i = 0;
  for (; i + 3 <= len; i += 3, d += 4) {
    uint32_t x = s[i] << 16 | s[i + 1] << 8 | s[i + 2];
    d[0] = set[x >> 18], d[1] = set[x >> 12 & 63], d[2] = set[x >> 6 & 63], d[3] = set[x & 63];
  }
  if (i < len) {
    uint32_t x = s[i] << 16 | (i + 1 < len ? s[i + 1] << 8 : 0);
    d[0] = set[x >> 18], d[1] = set[x >> 12 & 63], d[2] = i + 1 < len ? set[x >> 6 & 63] : '=', d[3] = '=';
    d += 4;
  }
  *d++ = '"';
  o->p = d;
}

// An entry of a map, to be sorted by name.
typedef struct {
  uint64_t head;  // the first 8 bytes of the name, as a big-endian number
  const uint8_t *name;
  int64_t n;
  const uint8_t *value;
} Entry;

static inline int before(const Entry *a, const Entry *b) {
  if (a->head != b->head) return a->head < b->head;
  int64_t n = a->n < b->n ? a->n : b->n;
  for (int64_t i = 0; i < n; i++) {
    if (a->name[i] != b->name[i]) return a->name[i] < b->name[i];
  }
  return a->n < b->n;
}

// sortEntries sorts e[0:n], with room for as many more at tmp (n > 12), and
// returns where they are.
static Entry *sortEntries(Entry *e, Entry *tmp, int64_t n) {
  enum { RUN = 12 };
  for (int64_t lo = 0; lo < n; lo += RUN) {
    int64_t hi = lo + RUN < n ? lo + RUN : n;
    for (int64_t i = lo + 1; i < hi; i++) {
      Entry x = e[i];
      int64_t k = i;
      while (k > lo && before(&x, &e[k - 1])) {
        e[k] = e[k - 1];
        k--;
      }
      e[k] = x;
    }
  }
  for (int64_t w = RUN; w < n; w *= 2) {
    for (int64_t lo = 0; lo < n; lo += 2 * w) {
      int64_t mid = lo + w < n ? lo + w : n, hi = lo + 2 * w < n ? lo + 2 * w : n;
      int64_t a = lo, b = mid;
      for (int64_t k = lo; k < hi; k++) tmp[k] = b == hi || (a < mid && !before(&e[b], &e[a])) ? e[a++] : e[b++];
    }
    Entry *t = e;
    e = tmp;
    tmp = t;
  }
  return e;
}

static int put(Out *o, const Desc *t, const uint8_t *v);

static int putElems(Out *o, const Desc *t, const uint8_t *v, int64_t n) {
  if (o->depth == MAX_DEPTH) return 0;
  o->depth++;
  room(o, 2);
  *o->p++ = '[';
  for (int64_t i = 0; i < n; i++, v += t->size) {
    if (i) {
      room(o, 1);
      *o->p++ = ',';
    }
    if (!put(o, t, v)) return 0;
  }
  room(o, 1);
  *o->p++ = ']';
  o->depth--;
  return 1;
}

static int putMap(Out *o, const Desc *key, const Desc *t, const Map *m) {
  if (o->depth == MAX_DEPTH) return 0;
  room(o, 2);
  if (!m || m->len == 0) {
    *o->p++ = '{';
    *o->p++ = '}';
    return 1;
  }
  enum { FEW = 16, DIGITS = 24 };
  Entry few[2 * FEW];
  uint8_t fewDigits[FEW * DIGITS];
  int64_t n = m->len;
  Entry *all = few;
  uint8_t *text = fewDigits;
  if (n > FEW) {
    // (n is what is in memory: no overflow.)
    all = goc_alloc(n * (2 * sizeof(Entry) + (key->kind == STRING ? 0 : DIGITS)), 16);
    text = (uint8_t *)(all + 2 * n);
  }
  int64_t k = 0;
  const uint8_t *slot = m->slots;
  for (int64_t i = 0; k < n; i++, slot += m->stride) {
    if (!(m->tags[i] >> 31)) continue;
    Entry *e = &all[k];
    if (key->kind == STRING) {
      e->name = ((const String *)slot)->data;
      e->n = ((const String *)slot)->len;
    } else {
      uint8_t *d = text + k * DIGITS;
      e->name = d;
      e->n = (key->kind == INT ? signedInt(d, loadInt(slot, key->size)) : decimalInt(d, loadUint(slot, key->size))) - d;
    }
    uint64_t head = 0;
    if (e->n >= 8) {
      head = __builtin_bswap64(load8(e->name));
    } else {
      for (int64_t b = 0; b < e->n; b++) head |= (uint64_t)e->name[b] << (56 - 8 * b);
    }
    e->head = head;
    e->value = slot + m->valOffset;
    k++;
  }
  Entry *e = sortEntries(all, all + n, n);
  o->depth++;
  uint8_t open = '{';
  int ok = 1;
  for (int64_t i = 0; i < n && ok; i++) {
    room(o, 1);
    *o->p++ = open;
    open = ',';
    quote(o, e[i].name, e[i].n);
    *o->p++ = ':';  // (quote leaves room.)
    ok = put(o, t, e[i].value);
  }
  o->depth--;
  if (all != few) goc_free(all);
  room(o, 1);
  *o->p++ = '}';
  return ok;
}

static int putStruct(Out *o, const Desc *t, const uint8_t *v) {
  if (o->depth == MAX_DEPTH) return 0;
  o->depth++;
  room(o, 2);
  *o->p++ = '{';
  int64_t skip = 1;  // the ',' of the first member
  for (const Field *f = t->fields, *last = f + t->count; f < last; f++) {
    const uint8_t *x = v + f->off;
    const Desc *ft = f->type;
    if (f->flags) {
      if (f->flags & (OMIT_EMPTY | OMIT_ZERO) && omitted(ft, x, f->flags)) continue;
    }
    const uint8_t *text = f->text + skip;
    int64_t n = f->n - skip;
    skip = 0;
    room(o, n + 96);
    uint8_t *d = o->p;
    copy16(d, text);
    for (int64_t k = 16; k < n; k += 16) copy16(d + k, text + k);
    d += n;
    if (f->flags & QUOTED) {
      *d++ = '"';
      d = ft->kind == INT ? signedInt(d, loadInt(x, ft->size)) : decimalInt(d, loadUint(x, ft->size));
      *d++ = '"';
      o->p = d;
      continue;
    }
    o->p = d;
    if (!put(o, ft, x)) return 0;
  }
  room(o, 1);
  *o->p++ = '}';
  o->depth--;
  return 1;
}

static inline void putText(Out *o, const char *s, int n) {
  __builtin_memcpy(o->p, s, 8);
  o->p += n;
}

static int put(Out *o, const Desc *t, const uint8_t *v) {
  for (;;) {
    switch (t->kind) {
    case STRING:
      quote(o, ((const String *)v)->data, ((const String *)v)->len);
      return 1;
    case INT:
      room(o, 32);
      o->p = signedInt(o->p, loadInt(v, t->size));
      return 1;
    case UINT:
      room(o, 32);
      o->p = decimalInt(o->p, loadUint(v, t->size));
      return 1;
    case FLOAT:
      room(o, 64);
      return t->size == 4 ? putFloat32(o, *(const float *)v) : putFloat(o, *(const double *)v);
    case BOOL:
      room(o, 8);
      if (*v) putText(o, "true\0\0\0", 4); else putText(o, "false\0\0", 5);
      return 1;
    case STRUCT:
      return putStruct(o, t, v);
    case SLICE:
      return putElems(o, t->elem, ((const Vec *)v)->data, ((const Vec *)v)->len);
    case ARRAY:
      return putElems(o, t->elem, v, t->count);
    case MAP:
      return putMap(o, t->key, t->elem, *(const Map *const *)v);
    case BYTES:
      putBytes(o, ((const Vec *)v)->data, ((const Vec *)v)->len);
      return 1;
    case OPT:
      if (!*v) goto null;
      v += t->count;
      t = t->elem;
      continue;
    case PTR:
      v = *(const uint8_t *const *)v;
      if (!v) goto null;
      t = t->elem;
      continue;
    case ENUM: {
      const Field *f = &t->fields[*v];
      room(o, f->n + 16);
      for (int64_t k = 0; k < f->n; k += 16) copy16(o->p + k, f->text + k);
      o->p += f->n;
      return 1;
    }
    case VALUE:
      // json.Value: Null, Bool, Number, String, Array and Object.
      switch (*v) {
      case 0: goto null;
      case 1:
        room(o, 8);
        if (v[8]) putText(o, "true\0\0\0", 4); else putText(o, "false\0\0", 5);
        return 1;
      case 2:
        room(o, 64);
        return putFloat(o, *(const double *)(v + 8));
      case 3:
        quote(o, ((const String *)(v + 8))->data, ((const String *)(v + 8))->len);
        return 1;
      case 4:
        return putElems(o, t, ((const Vec *)(v + 8))->data, ((const Vec *)(v + 8))->len);
      case 5:
        return putMap(o, t->key, t, *(const Map *const *)(v + 8));
      }
    }
    return 0;
  }
null:
  room(o, 8);
  putText(o, "null\0\0\0", 4);
  return 1;
}

// jk_marshal appends *v, of the type t, to out, as Marshal writes it; 0: it
// holds something that is no JSON, or is nested too deeply.
int64_t jk_marshal(Vec *out, const Desc *t, const uint8_t *v, const uint64_t (*pow10)[2]) {
  Out o = {out->data + out->len, out->data + out->cap, out, pow10, 0};
  int ok = put(&o, t, v);
  out->len = o.p - out->data;
  return ok;
}
