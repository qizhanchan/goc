// The non-Objective-C half of tests/modules/csources: UTF-16 units of a
// UTF-8 string, as NSString's length counts them on darwin.
#include "bridge.h"

int32_t objc_string_length(const char *s) {
	int32_t n = 0;
	for (const unsigned char *p = (const unsigned char *)s; *p; p++) {
		if ((*p & 0xC0) != 0x80) {
			n += (*p >= 0xF0) ? 2 : 1;
		}
	}
	return n;
}
