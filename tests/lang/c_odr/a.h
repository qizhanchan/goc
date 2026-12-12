/* 32 2.16: one definition of Pt. */
struct Pt { int x; int y; };
static inline int pt_x(const struct Pt* p) { return p->x; }
