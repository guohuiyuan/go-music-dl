import Foundation

// IndexedDB is scoped to a port, and WebKit can be suspended during playback.
// Keep a native queue plus a small cursor, without persisting session cookies.
struct QueueStore {
    struct Snapshot {
        let tracks: [Track]
        let index: Int
        let position: Int
    }

    private let queueFile: URL
    private let cursorFile: URL
    private let writer = DispatchQueue(label: "MusicDL.queue", qos: .utility)

    init(_ directory: URL) {
        queueFile = directory.appendingPathComponent("queue.json")
        cursorFile = directory.appendingPathComponent("cursor.json")
    }

    func save(_ tracks: [Track]) {
        writer.async {
            let entries = tracks.map { track -> JSON in
                var entry = track.entry
                for key in ["url", "lrc", "cover"] {
                    if let value = entry[key] as? String, value.hasPrefix("http://127.0.0.1:"),
                       let path = value.range(of: "/music/") {
                        entry[key] = String(value[path.lowerBound...])
                    }
                }
                return entry
            }
            try? JSONSerialization.data(withJSONObject: entries).write(to: queueFile, options: .atomic)
        }
    }

    func bookmark(index: Int, position: Int) {
        writer.async {
            try? JSONEncoder().encode([index, position]).write(to: cursorFile, options: .atomic)
        }
    }

    func restore(server: LocalServer) -> Snapshot? {
        guard let data = try? Data(contentsOf: queueFile),
              let entries = try? JSONSerialization.jsonObject(with: data) as? [JSON], !entries.isEmpty else { return nil }
        let tracks = entries.compactMap { Track($0, server: server) }
        guard tracks.count == entries.count else { return nil }
        if let cursor = try? JSONDecoder().decode([Int].self, from: Data(contentsOf: cursorFile)),
           cursor.count == 2, tracks.indices.contains(cursor[0]) {
            return Snapshot(tracks: tracks, index: cursor[0], position: cursor[1])
        }
        return Snapshot(tracks: tracks, index: 0, position: 0)
    }
}
