import CryptoKit
import Foundation
import MusicDLCore

struct StartupFailure: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

struct LocalServer {
    let home: URL
    let cookie: HTTPCookie
    let support: URL
    var origin: String { "http://127.0.0.1:\(home.port!)" }

    private struct Response: Decodable {
        let url: String
        let token: String
        let error: String?
    }

    // MusicDLStart waits for the Go health check. Never call it on the UI thread.
    static func start() throws -> LocalServer {
        let files = FileManager.default
        func directory(_ kind: FileManager.SearchPathDirectory) throws -> URL {
            try files.url(for: kind, in: .userDomainMask, appropriateFor: nil, create: true)
        }
        let support = try directory(.applicationSupportDirectory)
        let cache = try directory(.cachesDirectory).appendingPathComponent("MusicDL")
        let documents = try directory(.documentDirectory)
        guard let raw = MusicDLStart(support.path, cache.path, documents.path) else {
            throw StartupFailure(message: "无法启动 MusicDL 服务")
        }
        defer { MusicDLFree(raw) }
        let result = try JSONDecoder().decode(Response.self, from: Data(String(cString: raw).utf8))
        if let error = result.error { throw StartupFailure(message: error) }
        guard let home = URL(string: result.url), home.scheme == "http", home.host == "127.0.0.1",
              let port = home.port, result.url == "http://127.0.0.1:\(port)/music/", result.token.count == 64,
              let cookie = HTTPCookie.cookies(withResponseHeaderFields: [
                "Set-Cookie": "MusicDLSession=\(result.token); Path=/music/; HttpOnly; SameSite=Strict"
              ], for: home).first else {
            throw StartupFailure(message: "本地服务返回了无效的会话")
        }
        return LocalServer(home: home, cookie: cookie, support: support)
    }

    // Check the original server before sending a cookie to a recovered port.
    func resume() async -> Bool {
        MusicDLProbe()
        let expected = SHA256.hash(data: Data(cookie.value.utf8)).map { String(format: "%02x", $0) }.joined()
        var probe = URLRequest(url: home.appendingPathComponent("healthz"),
                               cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 1)
        probe.httpShouldHandleCookies = false
        for _ in 0..<6 {
            if Task.isCancelled { return false }
            if let (_, response) = try? await URLSession.shared.data(for: probe),
               let http = response as? HTTPURLResponse, http.statusCode == 200,
               http.value(forHTTPHeaderField: "X-MusicDL-Instance") == expected { return true }
            try? await Task.sleep(for: .milliseconds(500))
        }
        return false
    }

    func contains(_ url: URL) -> Bool {
        url.scheme == home.scheme && url.host == home.host && url.port == home.port &&
        url.user == nil && url.password == nil && (url.path == "/music" || url.path.hasPrefix("/music/"))
    }

    func request(_ url: URL) -> URLRequest {
        var request = URLRequest(url: url, timeoutInterval: 20)
        request.httpShouldHandleCookies = false
        request.allHTTPHeaderFields = HTTPCookie.requestHeaderFields(with: [cookie])
        return request
    }
}
