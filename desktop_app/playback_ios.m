//go:build ios && cgo

#import <AVFoundation/AVFoundation.h>

void musicDLConfigurePlayback(void) {
    @autoreleasepool {
        NSError *error = nil;
        AVAudioSession *session = [AVAudioSession sharedInstance];
        if (![session setCategory:AVAudioSessionCategoryPlayback error:&error]) {
            NSLog(@"MusicDL could not configure background audio: %@", error);
        }
    }
}
