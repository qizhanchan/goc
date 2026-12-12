// Minimal C-ABI JSON lexical helpers for compiler-generated per-type
// json.Marshal / json.Unmarshal.
#include "rt_internal.h"

#include <cerrno>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>

extern "C" {

typedef struct GocJsonBuf {
  uint8_t* data;
  goc_int len;
  goc_int cap;
  GocError err;  // first unsupported value met while encoding (Marshal's error)
} GocJsonBuf;

typedef struct GocJsonReader {
  const uint8_t* data;
  goc_int len;
  goc_int pos;
  GocError err;
} GocJsonReader;

static void jbuf_reserve(GocJsonBuf* b, int64_t extra) {
  int64_t need = 0;
  if (extra < 0 || __builtin_add_overflow(b->len, extra, &need)) {
    const char* m = "runtime error: json buffer size out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  if (need <= b->cap) return;
  int64_t ncap = b->cap == 0 ? 64 : b->cap;
  // Doubling stops at the first size that fits, or at `need` itself when
  // doubling would overflow (it used to loop or overflow).
  while (ncap < need) {
    if (__builtin_mul_overflow(ncap, int64_t{2}, &ncap)) {
      ncap = need;
      break;
    }
  }
  b->data = static_cast<uint8_t*>(goc_realloc(b->data, b->len, ncap, 1));
  b->cap = ncap;
}

void goc_json_buf_append(GocJsonBuf* b, const uint8_t* s, goc_int n) {
  if (n <= 0) return;
  jbuf_reserve(b, n);
  std::memcpy(b->data + b->len, s, static_cast<size_t>(n));
  b->len += n;
}

void goc_json_buf_byte(GocJsonBuf* b, uint8_t c) {
  jbuf_reserve(b, 1);
  b->data[b->len++] = c;
}

void goc_json_encode_str(GocJsonBuf* b, const GocString* s) {
  goc_json_buf_byte(b, '"');
  for (int64_t i = 0; i < s->len; ++i) {
    uint8_t c = s->data[i];
    switch (c) {
      case '"':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\\""), 2);
        break;
      case '\\':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\\\"), 2);
        break;
      case '\b':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\b"), 2);
        break;
      case '\f':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\f"), 2);
        break;
      case '\n':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\n"), 2);
        break;
      case '\r':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\r"), 2);
        break;
      case '\t':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\t"), 2);
        break;
      case '<':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\u003c"), 6);
        break;
      case '>':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\u003e"), 6);
        break;
      case '&':
        goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("\\u0026"), 6);
        break;
      default:
        if (c < 0x20) {
          char esc[8];
          int n = std::snprintf(esc, sizeof(esc), "\\u%04x", c);
          goc_json_buf_append(b, reinterpret_cast<const uint8_t*>(esc), n);
        } else {
          goc_json_buf_byte(b, c);
        }
    }
  }
  goc_json_buf_byte(b, '"');
}

void goc_json_encode_int(GocJsonBuf* b, int64_t v) {
  char buf[32];
  int n = std::snprintf(buf, sizeof(buf), "%lld", static_cast<long long>(v));
  goc_json_buf_append(b, reinterpret_cast<const uint8_t*>(buf), n);
}

// Go's encoding/json: shortest digits, exponent form outside
// [1e-6, 1e21) with a short exponent ("1e-07"), and an error for NaN/Inf.
void goc_json_encode_float(GocJsonBuf* b, double v) {
  if (std::isnan(v) || std::isinf(v)) {
    if (b->err == 0) {
      std::string m = "json: unsupported value: " + goc_rt::format_float(v, 'g', -1, 64);
      GocString gs;
      goc_str_from_bytes(reinterpret_cast<const uint8_t*>(m.data()),
                        static_cast<int64_t>(m.size()), &gs);
      b->err = goc_err_new_basic(&gs);
      goc_str_release(&gs);
    }
    goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("null"), 4);
    return;
  }
  double a = std::fabs(v);
  char verb = (a != 0 && (a < 1e-6 || a >= 1e21)) ? 'e' : 'f';
  std::string s = goc_rt::format_float(v, verb, -1, 64);
  if (verb == 'e') {
    // clean up e-09 to e-9
    size_t n = s.size();
    if (n >= 4 && s[n - 4] == 'e' && s[n - 3] == '-' && s[n - 2] == '0') {
      s.erase(n - 2, 1);
    }
  }
  goc_json_buf_append(b, reinterpret_cast<const uint8_t*>(s.data()),
                     static_cast<int64_t>(s.size()));
}

void goc_json_encode_bool(GocJsonBuf* b, bool v) {
  if (v) {
    goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("true"), 4);
  } else {
    goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("false"), 5);
  }
}

void goc_json_encode_null(GocJsonBuf* b) {
  goc_json_buf_append(b, reinterpret_cast<const uint8_t*>("null"), 4);
}

static void jrd_set_err(GocJsonReader* r, const char* msg) {
  if (r->err != 0) return;
  GocString gs;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(msg),
                    static_cast<int64_t>(std::strlen(msg)), &gs);
  r->err = goc_err_new_basic(&gs);
  goc_str_release(&gs);
}

void goc_json_skip_ws(GocJsonReader* r) {
  while (r->pos < r->len) {
    uint8_t c = r->data[r->pos];
    if (c == ' ' || c == '\t' || c == '\n' || c == '\r') {
      r->pos++;
    } else {
      break;
    }
  }
}

int32_t goc_json_peek(GocJsonReader* r) {
  goc_json_skip_ws(r);
  if (r->pos >= r->len) return -1;
  return static_cast<int32_t>(r->data[r->pos]);
}

bool goc_json_consume_byte(GocJsonReader* r, uint8_t want) {
  goc_json_skip_ws(r);
  if (r->pos < r->len && r->data[r->pos] == want) {
    r->pos++;
    return true;
  }
  return false;
}

bool goc_json_consume_null(GocJsonReader* r) {
  goc_json_skip_ws(r);
  if (r->pos + 4 <= r->len &&
      std::memcmp(r->data + r->pos, "null", 4) == 0) {
    r->pos += 4;
    return true;
  }
  return false;
}

// Reads four hex digits; -1 if they are not.
static int32_t jrd_hex4(GocJsonReader* r) {
  if (r->pos + 4 > r->len) return -1;
  int32_t v = 0;
  for (int i = 0; i < 4; ++i) {
    uint8_t c = r->data[r->pos + i];
    int d;
    if (c >= '0' && c <= '9') d = c - '0';
    else if (c >= 'a' && c <= 'f') d = c - 'a' + 10;
    else if (c >= 'A' && c <= 'F') d = c - 'A' + 10;
    else return -1;
    v = v * 16 + d;
  }
  r->pos += 4;
  return v;
}

static void jrd_put_utf8(std::string& s, int32_t cp) {
  if (cp < 0x80) {
    s.push_back(static_cast<char>(cp));
  } else if (cp < 0x800) {
    s.push_back(static_cast<char>(0xc0 | (cp >> 6)));
    s.push_back(static_cast<char>(0x80 | (cp & 0x3f)));
  } else if (cp < 0x10000) {
    s.push_back(static_cast<char>(0xe0 | (cp >> 12)));
    s.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3f)));
    s.push_back(static_cast<char>(0x80 | (cp & 0x3f)));
  } else {
    s.push_back(static_cast<char>(0xf0 | (cp >> 18)));
    s.push_back(static_cast<char>(0x80 | ((cp >> 12) & 0x3f)));
    s.push_back(static_cast<char>(0x80 | ((cp >> 6) & 0x3f)));
    s.push_back(static_cast<char>(0x80 | (cp & 0x3f)));
  }
}

void goc_json_read_str(GocJsonReader* r, GocString* out) {
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  if (!goc_json_consume_byte(r, '"')) {
    jrd_set_err(r, "json: expected string");
    return;
  }
  std::string s;
  while (r->pos < r->len) {
    uint8_t c = r->data[r->pos++];
    if (c == '"') {
      goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()),
                        static_cast<int64_t>(s.size()), out);
      return;
    }
    if (c < 0x20) {
      // RFC 8259: control characters must be escaped (Go rejects them).
      jrd_set_err(r, "json: invalid character in string literal");
      return;
    }
    if (c == '\\' && r->pos < r->len) {
      uint8_t esc = r->data[r->pos++];
      switch (esc) {
        case '"': s.push_back('"'); break;
        case '\\': s.push_back('\\'); break;
        case '/': s.push_back('/'); break;
        case 'b': s.push_back('\b'); break;
        case 'f': s.push_back('\f'); break;
        case 'n': s.push_back('\n'); break;
        case 'r': s.push_back('\r'); break;
        case 't': s.push_back('\t'); break;
        case 'u': {
          // \uXXXX, a UTF-16 surrogate pair as one code point; a lone
          // surrogate becomes U+FFFD (Go).
          int32_t cp = jrd_hex4(r);
          if (cp < 0) {
            jrd_set_err(r, "json: invalid \\u escape");
            return;
          }
          if (cp >= 0xD800 && cp < 0xDC00) {
            int32_t lo = -1;
            if (r->pos + 6 <= r->len && r->data[r->pos] == '\\' &&
                r->data[r->pos + 1] == 'u') {
              int64_t save = r->pos;
              r->pos += 2;
              lo = jrd_hex4(r);
              if (lo < 0xDC00 || lo > 0xDFFF) {
                r->pos = save;
                lo = -1;
              }
            }
            cp = lo < 0 ? 0xFFFD : 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00);
          } else if (cp >= 0xDC00 && cp <= 0xDFFF) {
            cp = 0xFFFD;
          }
          jrd_put_utf8(s, cp);
          break;
        }
        default:
          // \x, \a, \' ...: not JSON escapes (Go: "invalid character").
          jrd_set_err(r, "json: invalid escape in string literal");
          return;
      }
    } else {
      s.push_back(static_cast<char>(c));
    }
  }
  jrd_set_err(r, "json: unterminated string");
}

int64_t goc_json_read_int(GocJsonReader* r) {
  goc_json_skip_ws(r);
  int64_t start = r->pos;
  if (r->pos < r->len && r->data[r->pos] == '-') {
    r->pos++;
  }
  int64_t digits = r->pos;
  while (r->pos < r->len && r->data[r->pos] >= '0' && r->data[r->pos] <= '9') {
    r->pos++;
  }
  if (r->pos == digits) {
    jrd_set_err(r, "json: expected integer");
    return 0;
  }
  if (r->pos - digits > 1 && r->data[digits] == '0') {
    jrd_set_err(r, "json: invalid number (leading zero)");
    return 0;
  }
  if (r->pos < r->len && (r->data[r->pos] == '.' || r->data[r->pos] == 'e' ||
                          r->data[r->pos] == 'E')) {
    jrd_set_err(r, "json: cannot unmarshal number with a fraction or exponent into an integer");
    return 0;
  }
  std::string s(reinterpret_cast<const char*>(r->data + start),
                static_cast<size_t>(r->pos - start));
  errno = 0;
  long long v = std::strtoll(s.c_str(), nullptr, 10);
  if (errno == ERANGE) {
    jrd_set_err(r, "json: cannot unmarshal number: out of range");
    return 0;
  }
  return v;
}

// Length of the RFC 8259 number at d[0:n), 0 if there is none:
// -?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?
static int64_t json_number_len(const uint8_t* d, int64_t n) {
  int64_t i = 0;
  auto digit = [&](int64_t k) { return k < n && d[k] >= '0' && d[k] <= '9'; };
  if (i < n && d[i] == '-') i++;
  if (!digit(i)) return 0;
  if (d[i] == '0') {
    i++;
  } else {
    while (digit(i)) i++;
  }
  if (i < n && d[i] == '.') {
    if (!digit(i + 1)) return 0;
    i++;
    while (digit(i)) i++;
  }
  if (i < n && (d[i] == 'e' || d[i] == 'E')) {
    int64_t k = i + 1;
    if (k < n && (d[k] == '+' || d[k] == '-')) k++;
    if (!digit(k)) return 0;
    i = k;
    while (digit(i)) i++;
  }
  return i;
}

double goc_json_read_float(GocJsonReader* r) {
  goc_json_skip_ws(r);
  int64_t start = r->pos;
  int64_t n = json_number_len(r->data + start, r->len - start);
  if (n == 0) {
    jrd_set_err(r, "json: expected number");
    return 0.0;
  }
  r->pos += n;
  std::string s(reinterpret_cast<const char*>(r->data + start),
                static_cast<size_t>(r->pos - start));
  char* end = nullptr;
  errno = 0;
  double v = std::strtod(s.c_str(), &end);
  if (end != s.c_str() + s.size() || (errno == ERANGE && std::isinf(v))) {
    jrd_set_err(r, "json: invalid number");
    return 0.0;
  }
  return v;
}

bool goc_json_read_bool(GocJsonReader* r) {
  goc_json_skip_ws(r);
  if (r->pos + 4 <= r->len &&
      std::memcmp(r->data + r->pos, "true", 4) == 0) {
    r->pos += 4;
    return true;
  }
  if (r->pos + 5 <= r->len &&
      std::memcmp(r->data + r->pos, "false", 5) == 0) {
    r->pos += 5;
    return false;
  }
  jrd_set_err(r, "json: expected bool");
  return false;
}

// Skips one value without recursing (task stacks are small), refusing
// nesting deeper than Go's limit of 10000. Brackets must match ([1} is an
// error), and a bare word must be true, false, null or an RFC 8259 number.
void goc_json_skip_value(GocJsonReader* r) {
  constexpr int kMaxDepth = 10000;
  int depth = 0;
  std::string open;  // the brackets opened, innermost last
  int32_t c = goc_json_peek(r);
  if (c < 0) return;
  for (;;) {
    if (r->err != 0) return;
    c = goc_json_peek(r);
    if (c < 0) {
      if (depth > 0) jrd_set_err(r, "json: unexpected end of input");
      return;
    }
    if (c == '"') {
      GocString tmp;
      goc_json_read_str(r, &tmp);
      goc_str_release(&tmp);
    } else if (c == '{' || c == '[') {
      if (++depth > kMaxDepth) {
        jrd_set_err(r, "json: exceeded max depth");
        return;
      }
      open.push_back(static_cast<char>(c));
      r->pos++;
      continue;
    } else if (c == '}' || c == ']') {
      if (depth == 0) return;
      if (open.back() != (c == '}' ? '{' : '[')) {
        jrd_set_err(r, "json: mismatched bracket");
        return;
      }
      open.pop_back();
      r->pos++;
      --depth;
    } else if (c == ',' || c == ':') {
      if (depth == 0) return;
      r->pos++;
      continue;
    } else {
      int64_t start = r->pos;
      while (r->pos < r->len) {
        uint8_t ch = r->data[r->pos];
        if (ch == ',' || ch == '}' || ch == ']' || ch == ':' || ch == ' ' ||
            ch == '\t' || ch == '\n' || ch == '\r' || ch == '"' ||
            ch == '{' || ch == '[') {
          break;
        }
        r->pos++;
      }
      int64_t n = r->pos - start;
      const uint8_t* w = r->data + start;
      bool ok = (n == 4 && (std::memcmp(w, "true", 4) == 0 || std::memcmp(w, "null", 4) == 0)) ||
                (n == 5 && std::memcmp(w, "false", 5) == 0) ||
                (n > 0 && json_number_len(w, n) == n);
      if (!ok) {
        jrd_set_err(r, "json: invalid character");
        return;
      }
    }
    if (depth == 0) return;
  }
}

// Reads one complete JSON value as its original bytes, for `json.Raw` and
// deferred parsing of a dynamic field.
void goc_json_read_raw(GocJsonReader* r, GocString* out) {
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  goc_json_skip_ws(r);
  int64_t start = r->pos;
  goc_json_skip_value(r);
  if (r->err != 0) return;
  goc_str_from_bytes(r->data + start, r->pos - start, out);
}

// fmt's %q of a string (strconv.Quote's escapes for ASCII).
void goc_fmt_quote(const GocString* s, GocString* out) {
  std::string buf;
  buf.push_back('"');
  for (int64_t i = 0; i < s->len; ++i) {
    uint8_t c = s->data[i];
    switch (c) {
      case '"': buf += "\\\""; break;
      case '\\': buf += "\\\\"; break;
      case '\n': buf += "\\n"; break;
      case '\r': buf += "\\r"; break;
      case '\t': buf += "\\t"; break;
      // Other control characters as strconv.Quote writes them (they were
      // copied raw).
      case '\a': buf += "\\a"; break;
      case '\b': buf += "\\b"; break;
      case '\f': buf += "\\f"; break;
      case '\v': buf += "\\v"; break;
      default:
        if (c < 0x20 || c == 0x7f) {
          char hex[8];
          std::snprintf(hex, sizeof(hex), "\\x%02x", c);
          buf += hex;
        } else {
          buf.push_back(static_cast<char>(c));
        }
        break;
    }
  }
  buf.push_back('"');
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf.data()),
                    static_cast<int64_t>(buf.size()), out);
}

}  // extern "C"
