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
        loadHome()
    }

    private func loadHome() {
        page = nil
        spinner.startAnimating()
        web.configuration.websiteDataStore.httpCookieStore.setCookie(server.cookie) { [weak self] in
            guard let self else { return }
            self.web.load(self.server.request(self.server.home))
        }
    }

    @objc private func background() { visible = false }
    @objc private func foreground() {
        visible = true
        let health = server.home.appendingPathComponent("healthz")
        URLSession.shared.dataTask(with: health) { [weak self] _, response, _ in
            DispatchQueue.main.async {
                guard let self else { return }
                if (response as? HTTPURLResponse)?.statusCode == 200 { self.sendState() }
                else { self.showFailure("无法连接本地服务") }
            }
        }.resume()
    }

    fileprivate func receive(_ message: WKScriptMessage) {
        let origin = message.frameInfo.securityOrigin
        guard message.webView === web, message.frameInfo.isMainFrame, origin.protocol == "http",
              origin.host == "127.0.0.1", origin.port == server.home.port,
              let url = web.url, server.contains(url),
              let envelope = message.body as? [String: String], let id = envelope["id"],
              let text = envelope["text"], text.utf8.count <= 8 * 1024 * 1024,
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
            if ["/music/download", "/music/download_cover", "/music/download_lrc"].contains(url.path) || action.shouldPerformDownload {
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
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) { spinner.stopAnimating() }
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { loadHome() }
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
        spinner.stopAnimating()
        guard presentedViewController == nil else { return }
        let alert = UIAlertController(title: "页面加载失败", message: message, preferredStyle: .alert)
        alert.addAction(UIAlertAction(title: "重试", style: .default) { [weak self] _ in self?.loadHome() })
        present(alert, animated: true)
    }
}
