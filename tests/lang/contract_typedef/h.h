#pragma once
#include <stdlib.h>
typedef struct thing_s thing;
struct thing_s { int n; };
static inline thing* thing_new(void) { return (thing*)calloc(1, sizeof(thing)); }
static inline void thing_free(thing* t) { free(t); }
static inline size_t sz(size_t n) { return n; }
static inline size_t thing_fill(thing* t, size_t* pos) { *pos = 7; return (size_t)t->n; }
