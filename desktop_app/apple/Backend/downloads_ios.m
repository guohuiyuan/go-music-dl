//go:build ios && cgo

#import <UIKit/UIKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

// The local HTTP handler runs off the main thread. UIKit presentation and
// scene lookup must both happen on the main thread.
int DLShowDownloads(const char *path) {
    if ([NSThread isMainThread]) return 0;
    dispatch_semaphore_t presented = dispatch_semaphore_create(0);
    __block BOOL requested = NO;
    dispatch_sync(dispatch_get_main_queue(), ^{
        for (UIScene *scene in UIApplication.sharedApplication.connectedScenes) {
            if (scene.activationState != UISceneActivationStateForegroundActive ||
                ![scene isKindOfClass:UIWindowScene.class]) continue;
            for (UIWindow *window in ((UIWindowScene *)scene).windows) {
                UIViewController *owner = window.rootViewController;
                if (!window.isKeyWindow || !owner || owner.presentedViewController) continue;
                NSURL *dir = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path] isDirectory:YES];
                UIDocumentPickerViewController *browser = [[UIDocumentPickerViewController alloc]
                    initForOpeningContentTypes:@[UTTypeItem]];
                browser.directoryURL = dir;
                // UIKit can wrap the picker and complete presentation on a
                // later run-loop pass. Wait on the HTTP thread only.
                requested = YES;
                [owner presentViewController:browser animated:YES completion:^{
                    dispatch_semaphore_signal(presented);
                }];
#if !__has_feature(objc_arc)
                [browser release];
#endif
                return;
            }
        }
    });
    BOOL opened = requested && dispatch_semaphore_wait(presented,
        dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC)) == 0;
#if !__has_feature(objc_arc)
    dispatch_release(presented);
#endif
    return opened;
}
