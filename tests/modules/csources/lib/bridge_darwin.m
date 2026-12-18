// An Objective-C file of the package (darwin only, by its file name).
#import <Foundation/Foundation.h>
#include "bridge.h"

int32_t objc_string_length(const char *s) {
	@autoreleasepool {
		NSString *str = [NSString stringWithUTF8String:s];
		return (int32_t)[str length]; // UTF-16 units
	}
}
