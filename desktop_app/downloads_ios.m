//go:build ios && cgo

#import <UIKit/UIKit.h>

// The local HTTP handler runs off the main thread. UIKit presentation and
// scene lookup must both happen on the main thread.
int DLShowDownloads(const char *path) {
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
                    initWithDocumentTypes:@[@"public.item"] inMode:UIDocumentPickerModeOpen];
                browser.directoryURL = dir;
                // UIKit can wrap the picker and complete presentation on a
                // later run-loop pass. Wait on the HTTP thread only.
                requested = YES;
                [owner presentViewController:browser animated:YES completion:^{
                    dispatch_semaphore_signal(presented);
                }];
                return;
            }
        }
    });
    return requested && dispatch_semaphore_wait(presented,
        dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC)) == 0;
}
