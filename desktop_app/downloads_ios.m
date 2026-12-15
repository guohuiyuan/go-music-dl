//go:build ios && cgo

#import <UIKit/UIKit.h>

// The local HTTP handler runs off the main thread. UIKit presentation and
// scene lookup must both happen on the main thread.
int DLShowDownloads(const char *path) {
    __block BOOL shown = NO;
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
                [owner presentViewController:browser animated:YES completion:nil];
                shown = owner.presentedViewController == browser;
                return;
            }
        }
    });
    return shown;
}
