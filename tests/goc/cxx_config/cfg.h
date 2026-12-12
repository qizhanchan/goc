// 32 2.16: a header whose layout a macro could change.
struct Cfg { int a; };
static inline int cfg_a(void) { return 1; }
