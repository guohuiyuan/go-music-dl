//go:build ios && cgo

#import <UIKit/UIKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#import "webresume.h"

extern void DLProbeLocalServer(void);

// Gio attaches the WKWebView directly to the window's view controller.
// Keep recovery independent of Gio frames and the JS bridge: both may be idle.
@interface DLWebRecovery : NSObject <WKNavigationDelegate> {
    DLResume state;
}
@property(nonatomic, weak) UIViewController *controller;
@property(nonatomic, weak) WKWebView *web;
@property(nonatomic, strong) NSURL *home;
@property(nonatomic, strong) NSURL *lastPage;
@end

@implementation DLWebRecovery

- (void)attach {
    for (UIView *view in self.controller.viewIfLoaded.subviews) {
        if (![view isKindOfClass:WKWebView.class]) continue;
        WKWebView *web = (WKWebView *)view;
        if (web.navigationDelegate && web.navigationDelegate != self) continue;
        self.web = web;
        web.navigationDelegate = self;
        break;
    }
}

- (void)rememberPage {
    NSURL *url = self.web.URL;
    if ([url.absoluteString hasPrefix:self.home.absoluteString] &&
        ![url.path containsString:@"/api/"]) {
        self.lastPage = url;
    }
}

- (void)background:(NSNotification *)note {
    [self attach];
    [self rememberPage];
    DLBackground(&state);
}

- (void)active:(NSNotification *)note {
    DLProbeLocalServer();
    [self attach];
    [self performAction:DLActive(&state)];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    if (webView != self.web) return;
    [self rememberPage];
    if (UIApplication.sharedApplication.applicationState != UIApplicationStateActive)
        DLBackground(&state);
    [self performAction:DLTerminated(&state)];
}

- (void)performAction:(DLAction)action {
    WKWebView *web = self.web;
    if (!web || action == DLWait) return;
    if (action == DLExhausted) {
        NSLog(@"WebView recovery exhausted");
        NSString *page = [NSString stringWithFormat:
            @"<meta charset='utf-8'><meta name='viewport' content='width=device-width'>"
             "<p>页面恢复失败，请稍后重试。</p><a href='%@'>重新打开首页</a>", self.home.absoluteString];
        [web loadHTMLString:page baseURL:nil];
        return;
    }

    unsigned ticket = state.ticket;
    if (action == DLReload) {
        NSLog(@"Restoring local WebView (attempt %u)", state.reloads);
        NSURL *target = state.reloads == 1 && self.lastPage ? self.lastPage : self.home;
        [web loadRequest:[NSURLRequest requestWithURL:target]];
    }
    // Allow WebKit to thaw. A responding document (including live audio)
    // must stay intact. A killed process may never call the completion block.
    NSTimeInterval delay = action == DLReload ? 3.0 : 0.4;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        if (ticket != self->state.ticket || web != self.web) return;
        [web setNeedsLayout];
        [web setNeedsDisplay];
        NSString *probe = @"!!(document.body && document.body.childElementCount && "
                           "location.protocol !== 'about:' && location.protocol !== 'applewebdata:')";
        [web evaluateJavaScript:probe completionHandler:^(id value, NSError *error) {
            BOOL alive = !error && [value isKindOfClass:NSNumber.class] && [value boolValue];
            [self performAction:DLResult(&self->state, ticket, alive)];
        }];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [self performAction:DLResult(&self->state, ticket, false)];
        });
    });
}

@end

void DLWatchWebView(uintptr_t controller, const char *home) {
    static char associationKey;
    UIViewController *owner = (__bridge UIViewController *)(void *)controller;
    NSString *url = [NSString stringWithUTF8String:home];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (objc_getAssociatedObject(owner, &associationKey)) return;
        DLWebRecovery *observer = [DLWebRecovery new];
        observer.controller = owner;
        observer.home = [NSURL URLWithString:url];
        objc_setAssociatedObject(owner, &associationKey, observer, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
        NSNotificationCenter *center = NSNotificationCenter.defaultCenter;
        [center addObserver:observer selector:@selector(background:) name:UIApplicationDidEnterBackgroundNotification object:nil];
        [center addObserver:observer selector:@selector(active:) name:UIApplicationDidBecomeActiveNotification object:nil];
        [observer attach];
        // The plugin creates its view on the first layout, after UIKitViewEvent.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            if (!observer.web) [observer attach];
        });
    });
}
