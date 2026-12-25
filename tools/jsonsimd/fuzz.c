// Random and broken inputs for the kernels, under the sanitizers, with stand-ins
// for what they use of the runtime:
//   clang -g -O1 -fsanitize=address,undefined -fno-sanitize=alignment fuzz.c -o fuzz
//   ./fuzz pow10.bin rounds file.json|lines.txt...
// pow10.bin is strconv's pow10Tab as little-endian 64-bit words. A .txt file has
// a document on each line; other files are cut into random pieces.
#include "simd.c"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
void goc_vec_grow(Vec *v, int64_t size, int64_t align, int64_t n) {
  if (v->cap >= n) return;
  int64_t c = v->cap * 2 < n ? n : v->cap * 2;
  uint8_t *d = malloc(c * size); if (v->len) memcpy(d, v->data, v->len * size); free(v->data); v->data = d; v->cap = c;
}
void *goc_alloc(int64_t n, int64_t a) { return malloc(n); }
void goc_free(void *p) { free(p); }
int64_t goc_map_from_slots(void **out, uint8_t *slots, int64_t n, int64_t vs) {
  Map *m = calloc(1, sizeof *m); int64_t st = 24 + vs, cap = n + 3, r = 0; uint32_t *tags = calloc(cap, 4); uint8_t *to = malloc(cap * st);
  for (int64_t i = 0; i < n; i++) { String *k = (String *)(slots + i * st); int64_t j;
    for (j = 0; j < m->len; j++) { String *o = (String *)(to + j * st); if (o->len == k->len && !memcmp(o->data, k->data, k->len)) break; }
    if (j < m->len) { char tmp[56]; memcpy(tmp, to + j * st, st); memcpy(to + j * st, slots + i * st, st); memcpy(slots + r++ * st, tmp, st); }
    else { memcpy(to + j * st, slots + i * st, st); tags[j] = 0x80000000u; m->len++; } }
  m->cap = cap; m->valOffset = 24; m->stride = st; m->tags = tags; m->slots = to; *out = m; return r;
}
static void drop(uint8_t *v);
static void unrefs(String s) { unref(&s); }
static void drop(uint8_t *v) {
  if (*v == 3) unrefs(*(String *)(v + 8));
  if (*v == 4) { Vec *a = (Vec *)(v + 8); for (int64_t i = 0; i < a->len; i++) drop(a->data + 32 * i); free(a->data); }
  if (*v == 5) { Map *m = *(Map **)(v + 8); if (m) { for (int64_t i = 0; i < m->len; i++) { unrefs(*(String *)(m->slots + 56 * i)); drop((uint8_t *)m->slots + 56 * i + 24); } free((void *)m->tags); free((void *)m->slots); free(m); } }
}
static uint64_t x = 88172645463325252ull;
static uint64_t rnd(void) { x ^= x << 13; x ^= x >> 7; x ^= x << 17; return x >> 9; }
static const char PICK[] = "\"\\,:{}[]0-.eEuDd8\x80" "\xE2" "\xF0" "\n\x01 tfn";
int main(int c, char **a) {
  uint64_t(*pow10)[2] = calloc(700, 16);
  FILE *f = fopen(a[1], "rb"); fread(pow10, 16, 696, f); fclose(f);
  long ok = 0, bad = 0, same = 0, pairs = 0; int reps = atoi(a[2]);
  for (int k = 3; k < c; k++) {
    f = fopen(a[k], "rb"); uint8_t *all = malloc(64 << 20); long n = fread(all, 1, 64 << 20, f); fclose(f);
    int lines = strstr(a[k], ".txt") != 0; long line = 0;
    for (int r = 0; r < reps; r++) {
      if (lines && line >= n) break;
      long len = r == 0 && !lines ? n : 0; uint8_t *s;
      if (lines) {
        while (line + len < n && all[line + len] != '\n') len++;
        s = malloc(len); memcpy(s, all + line, len); line += len + 1;
        for (int m = r % 2 ? rnd() % 3 : 0; m > 0; m--) s[1 + rnd() % (len - 2)] = PICK[rnd() % (sizeof PICK - 1)];
      } else if (r == 0) { s = malloc(n); memcpy(s, all, n); }
      else {
        // "[" part "]" with some bytes changed
        long at = rnd() % n; len = rnd() % (rnd() % 8 ? 300 : 20000); if (at + len > n) len = n - at;
        s = malloc(len + 3); s[0] = '['; memcpy(s + 1, all + at, len); int q = rnd() % 2; if (q) s[1 + len] = '"'; s[1 + len + q] = ']'; len += 2 + q;
        s = realloc(s, len);
        for (int m = rnd() % 4; m > 0; m--) s[1 + rnd() % (len - 1)] = PICK[rnd() % (sizeof PICK - 1)];
        s[len - 1] = ']';
      }
      int64_t w = (len + 63 & ~63) < WINDOW ? (len + 63 & ~63) : WINDOW;
      Tape t = {0}; t.src = s; t.size = len; t.pow10 = (void *)(pow10 + 348); t.marks = malloc(w / 8); t.offs = malloc(4 * (w + 72));
      jk_refill(&t); uint8_t v[32] = {0};
      int good = jk_tree(&t, v) && t.at == t.size && !t.ch && !t.state.inString;
      Tape u = {0}; u.src = s; u.size = len; u.marks = t.marks; u.offs = t.offs; jk_refill(&u);
      int valid = jk_skip(&u) >= 0 && u.at == u.size && !u.ch && !u.state.inString;
      if (good && !valid) { printf("tree ok, skip not: %d %d\n", k, r); return 1; }
      if (good) {
        ok++;
        Desc str = {STRING, 24}, d = {VALUE, 32, 0, 0, 0, &str}; Vec o = {0}, o2 = {0};
        if (!jk_marshal(&o, &d, v, (void *)(pow10 + 348))) { printf("marshal\n"); return 1; }
        // Read back, and written again, it is the same.
        uint8_t *s2 = malloc(o.len); memcpy(s2, o.data, o.len); w = (o.len + 63 & ~63) < WINDOW ? (o.len + 63 & ~63) : WINDOW;
        Tape z = {0}; z.src = s2; z.size = o.len; z.pow10 = t.pow10; z.marks = malloc(w / 8); z.offs = malloc(4 * (w + 72)); jk_refill(&z); uint8_t v2[32] = {0};
        if (!jk_tree(&z, v2) || !jk_marshal(&o2, &d, v2, z.pow10) || o2.len != o.len || memcmp(o2.data, o.data, o.len)) { long q = 0; while (q < o.len && q < o2.len && o.data[q] == o2.data[q]) q++; printf("not the same: %d %d at %ld of %ld %ld, z at %ld ch %d\n%.*s\n%.*s\n", k, r, q, (long)o.len, (long)o2.len, (long)z.at, z.ch, 80, o.data + (q > 40 ? q - 40 : 0), 80, o2.data ? o2.data + (q > 40 ? q - 40 : 0) : 0); return 1; }
        same++; drop(v2); unref(&z.block); unref(&z.arena); free(z.stack.data); free(z.replaced.data); free(z.marks); free(z.offs); free(s2); free(o.data); free(o2.data);
      } else bad++;
      // "[{...}": a map of strings, as jk_pairs reads it.
      Tape p = {0}; p.src = s; p.size = len; p.marks = t.marks; p.offs = t.offs; jk_refill(&p); advance(&p);
      if (p.ch == '{') {
        void *m = NULL;
        if (jk_pairs(&p, &m)) pairs++;
        Map *q = m; for (int64_t i = 0; q && i < q->len; i++) { unrefs(((String *)(q->slots + 48 * i))[0]); unrefs(((String *)(q->slots + 48 * i))[1]); }
        if (q) { free((void *)q->tags); free((void *)q->slots); free(q); }
        for (int64_t i = 0; i < 2 * p.pairs.len; i++) unrefs(((String *)p.pairs.data)[i]);
      }
      unref(&p.block); unref(&p.arena); free(p.pairs.data);
      drop(v); for (int64_t i = 0; i < t.stack.len; i++) { Slot *e = (Slot *)t.stack.data + i; unref(&e->name); drop((uint8_t *)&e->tag); }
      for (int64_t i = 0; i < t.replaced.len; i++) { Slot *e = (Slot *)t.replaced.data + i; unref(&e->name); drop((uint8_t *)&e->tag); }
      unref(&t.block); unref(&t.arena); free(t.stack.data); free(t.replaced.data); free(t.marks); free(t.offs); free(s);
    }
    free(all);
  }
  printf("ok %ld bad %ld same %ld pairs %ld\n", ok, bad, same, pairs);
}
