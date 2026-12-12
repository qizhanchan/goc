// 32 2.12: a string passed to `const char*`.
#include <string.h>
static inline int clen(const char* s) { return (int)strlen(s); }
