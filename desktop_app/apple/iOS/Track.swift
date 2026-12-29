import Foundation

typealias JSON = [String: Any]

struct Track {
    let entry: JSON
    let stream: URL
    let lyric: URL
    let cover: URL?
    var name: String { entry["name"] as? String ?? "MusicDL" }
    var artist: String { entry["artist"] as? String ?? "" }
    var album: String { entry["album"] as? String ?? "" }

    init?(_ entry: JSON, server: LocalServer) {
        // Never let page data turn AVPlayer into a file or remote URL loader.
        func endpoint(_ key: String, _ path: String) -> URL? {
            guard let raw = entry[key] as? String,
                  raw.hasPrefix("/music/") || raw.hasPrefix(server.origin + "/music/"),
                  let url = URL(string: raw, relativeTo: server.home)?.absoluteURL,
                  server.contains(url), url.path == "/music/" + path, url.query != nil,
                  url.fragment == nil else { return nil }
            return url
        }
        guard let stream = endpoint("url", "download"),
              var parts = URLComponents(url: stream, resolvingAgainstBaseURL: false),
              parts.queryItems?.first(where: { $0.name == "stream" })?.value == "1" else { return nil }
        self.entry = entry
        self.stream = stream
        // APlayer omits the lyric URL when in-page lyrics are disabled. The
        // lock screen setting is independent and always requests line LRC.
        if let lrc = endpoint("lrc", "lyric"), let other = URLComponents(url: lrc, resolvingAgainstBaseURL: false) {
            parts = other
        }
        parts.path = "/music/lyric"
        var query = (parts.queryItems ?? []).filter { !["stream", "format"].contains($0.name) }
        if !query.contains(where: { $0.name == "duration" }), let length = entry["duration"] as? NSNumber {
            query.append(URLQueryItem(name: "duration", value: length.stringValue))
        }
        query.append(URLQueryItem(name: "format", value: "line"))
        parts.queryItems = query
        guard let lyric = parts.url else { return nil }
        self.lyric = lyric
        if let local = endpoint("cover", "local_music/cover") ?? endpoint("cover", "cover_proxy") {
            cover = local
        } else if let raw = entry["cover"] as? String, let url = URL(string: raw),
                  url.scheme == "https" || url.scheme == "http" {
            parts.path = "/music/cover_proxy"
            parts.queryItems = [URLQueryItem(name: "url", value: raw),
                                URLQueryItem(name: "source", value: entry["source"] as? String)]
            cover = parts.url
        } else {
            cover = nil
        }
    }
}
