#import <Foundation/Foundation.h>
#import <ffmpegkit/FFmpegKit.h>
#import <ffmpegkit/FFprobeKit.h>
#include <string.h>

// Linked by the app, so the Go archive needs no SwiftPM headers.
int musicDLRunMedia(int probe, const char *json, char **output) {
    @autoreleasepool {
        NSData *data = [NSData dataWithBytes:json length:strlen(json)];
        NSArray *args = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
        if (![args isKindOfClass:[NSArray class]]) return -1;
        id<Session> session;
        if (probe) {
            session = [FFprobeKit executeWithArguments:args];
        } else {
            session = [FFmpegKit executeWithArguments:args];
        }
        ReturnCode *rc = [session getReturnCode];
        NSString *logs = [session getAllLogsAsString] ?: @"";
        *output = strdup(logs.UTF8String);
        return rc ? [rc getValue] : -1;
    }
}
