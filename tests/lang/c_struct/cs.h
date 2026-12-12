/* 32 2.8, 2.10: a C struct and union imported with their members. */
struct Pt { int x; int y; };
union Val { int i; float f; };
struct Dev { volatile int status; const char* name; };
static inline int pt_sum(const struct Pt* p) { return p->x + p->y; }
static inline struct Pt pt_make(int x, int y) { struct Pt p = {x, y}; return p; }
