import UIKit
import WebKit

// WKUserContentController owns its handlers strongly.
@MainActor
private final class MessageProxy: NSObject, WKScriptMessageHandler {
    weak var browser: Browser?
    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        browser?.receive(message)
    }
}

final class Browser: UIViewController, WKNavigationDelegate, WKUIDelegate {
    let playback: Playback
    private var server: LocalServer { playback.server }
    private let spinner = UIActivityIndicatorView(style: .large)
    private var web: WKWebView!
    private var page: String?
    private var sequence = 0
    private var visible = true
    private var lastPage: URL?
    private var recovery: Task<Void, Never>?
    var destinations: [ObjectIdentifier: URL] = [:]

    init(playback: Playback) {
        self.playback = playback
        super.init(nibName: nil, bundle: nil)
    }
    required init?(coder: NSCoder) { fatalError("Use init(playback:)") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .systemBackground
        let config = WKWebViewConfiguration()
        config.allowsInlineMediaPlayback = true
        let proxy = MessageProxy()
        proxy.browser = self
        config.userContentController.add(proxy, name: "musicdl")
        do {
            guard let url = Bundle.main.url(forResource: "ios-bridge", withExtension: "js") else {
                throw StartupFailure(message: "缺少资源：ios-bridge.js")
            }
            let script = try String(contentsOf: url, encoding: .utf8)
            let source = "if (location.origin === '\(server.origin)' && location.pathname.startsWith('/music/')) {\n" + script + "\n}"
            config.userContentController.addUserScript(WKUserScript(source: source, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        } catch {
            let label = UILabel(frame: view.bounds)
            label.text = error.localizedDescription
            label.textAlignment = .center
            view.addSubview(label)
            return
        }
        web = WKWebView(frame: view.bounds, configuration: config)
        web.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        web.allowsBackForwardNavigationGestures = true
        web.navigationDelegate = self
        web.uiDelegate = self
        view.addSubview(web)
        spinner.center = view.center
        spinner.autoresizingMask = [.flexibleLeftMargin, .flexibleRightMargin, .flexibleTopMargin, .flexibleBottomMargin]
        view.addSubview(spinner)
        playback.changed = { [weak self] in self?.sendState() }
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(background), name: UIApplication.didEnterBackgroundNotification, object: nil)
        center.addObserver(self, selector: #selector(foreground), name: UIApplication.didBecomeActiveNotification, object: nil)
        Task { await load(server.home) }
    }

    private func load(_ url: URL) async {
        await web.configuration.websiteDataStore.httpCookieStore.setCookie(server.cookie)
        guard !Task.isCancelled else { return }
        page = nil
        spinner.startAnimating()
        web.load(server.request(url))
    }

    @objc private func background() {
        visible = false
        recovery?.cancel()
        recovery = nil
    }

    @objc private func foreground() {
        guard !visible else { return }
        visible = true
        recover()
    }

    private func recover() {
        guard visible, recovery == nil else { return }
        recovery = Task { [weak self] in
            guard let self else { return }
            let online = await server.resume()
            guard !Task.isCancelled else { return }
            guard online else {
                recovery = nil
                showFailure("无法连接本地服务")
                return
            }
            for attempt in 0...2 {
                if attempt > 0 {
                    await load(attempt == 1 ? (lastPage ?? server.home) : server.home)
                }
                // A hung WebContent process may never call the JS completion.
                for _ in 0..<30 {
                    try? await Task.sleep(for: .milliseconds(200))
                    guard !Task.isCancelled else { return }
                    if !web.isLoading { break }
                }
                if await pageResponds() {
                    guard !Task.isCancelled else { return }
                    recovery = nil
                    spinner.stopAnimating()
                    sendState(includeQueue: true)
                    return
                }
                guard !Task.isCancelled else { return }
            }
            recovery = nil
            showFailure("页面恢复失败")
        }
    }

    private func pageResponds() async -> Bool {
        guard let url = web.url, server.contains(url), !web.isLoading else { return false }
        var alive: Bool?
        web.evaluateJavaScript("!!document.body?.childElementCount") { value, _ in
            alive = value as? Bool ?? false
        }
        for _ in 0..<10 {
            if let alive { return alive }
            if Task.isCancelled { break }
            try? await Task.sleep(for: .milliseconds(150))
        }
        return false
    }

    func videoSaved(_ download: WKDownload, error: String = "") {
        guard let url = download.originalRequest?.url, server.contains(url),
              url.path.hasPrefix("/music/videos/") else { return }
        web.callAsyncJavaScript("window.VideoQueue?.saved(name, error)",
            arguments: ["name": url.lastPathComponent, "error": error], in: nil, in: .page, completionHandler: nil)
    }

    fileprivate func receive(_ message: WKScriptMessage) {
        let origin = message.frameInfo.securityOrigin
        guard message.webView === web, message.frameInfo.isMainFrame, origin.protocol == "http",
              origin.host == "127.0.0.1", origin.port == server.home.port,
              let url = web.url, server.contains(url),
              let envelope = message.body as? JSON, let id = envelope["id"] as? String else { return }
        if let raw = envelope["external"] as? String,
           let target = URL(string: raw), target.scheme == "https", target.host != nil,
           target.user == nil, target.password == nil {
            UIApplication.shared.open(target)
            return
        }
        guard let text = envelope["text"] as? String, text.utf8.count <= 8 * 1024 * 1024,
              let delta = try? JSONSerialization.jsonObject(with: Data(text.utf8)) as? JSON else { return }
        if delta["ready"] as? Bool == true {
            page = id
            sequence = 0
            sendState(includeQueue: true)
        } else if page == id, let seq = delta["seq"] as? Int, seq > sequence {
            sequence = seq
            if !playback.apply(delta) { send(["rejected": true, "seq": sequence]) }
        }
    }

    private func sendState(includeQueue: Bool = false) {
        guard page != nil, visible || includeQueue else { return }
        send(playback.state(sequence: sequence, includeQueue: includeQueue))
    }

    private func send(_ state: JSON) {
        guard let page else { return }
        web.callAsyncJavaScript("window.MusicDLNative?.(page, state)",
            arguments: ["page": page, "state": state], in: nil, in: .page, completionHandler: nil)
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping @MainActor @Sendable (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { decisionHandler(.cancel); return }
        if server.contains(url) {
            if ["/music/download", "/music/download_cover", "/music/download_lrc"].contains(url.path) || action.shouldPerformDownload || url.path.hasPrefix("/music/videos/") {
                decisionHandler(.download)
            } else if action.targetFrame == nil {
                decisionHandler(.cancel)
                webView.load(action.request)
            } else { decisionHandler(.allow) }
            return
        }
        if url.absoluteString == "about:blank", action.targetFrame?.isMainFrame == false { decisionHandler(.allow); return }
        decisionHandler(.cancel)
        if action.navigationType == .linkActivated, ["https", "http"].contains(url.scheme ?? ""), url.host != "127.0.0.1" {
            UIApplication.shared.open(url)
        }
    }

    func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse,
                 decisionHandler: @escaping @MainActor @Sendable (WKNavigationResponsePolicy) -> Void) {
        if response.isForMainFrame, let http = response.response as? HTTPURLResponse, http.statusCode >= 400 {
            decisionHandler(.cancel)
            showFailure("本地服务返回 HTTP \(http.statusCode)")
        } else {
            decisionHandler(.allow)
        }
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) { page = nil }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        spinner.stopAnimating()
        if let url = web.url, server.contains(url), !url.path.contains("/api/") {
            lastPage = url
        }
    }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        page = nil
        recover()
    }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        webViewFailed(error)
    }
    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        webViewFailed(error)
    }
    private func webViewFailed(_ error: Error) {
        if (error as NSError).code != NSURLErrorCancelled { showFailure(error.localizedDescription) }
    }
    private func showFailure(_ message: String) {
        guard visible, recovery == nil else { return }
        spinner.stopAnimating()
        guard presentedViewController == nil else { return }
        let alert = UIAlertController(title: "页面加载失败", message: message, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "重试", style: .default) { [weak self] _ in self?.recover() })
        present(alert, animated: true)
    }
}
