import Foundation

struct Lyrics {
    private static let stamp = try! NSRegularExpression(pattern: #"\[(\d{1,4}):([0-5]?\d)(?:[.:](\d{1,3}))?\]"#)
    private static let offset = try! NSRegularExpression(pattern: #"(?i)\[offset:\s*([+-]?\d{1,9})\]"#)
    private let lines: [(key: Int, value: String)]
    var times: [Int] { lines.map(\.key) }

    init(_ source: String = "") {
        let text = source as NSString
        let match = Self.offset.firstMatch(in: source, range: NSRange(location: 0, length: text.length))
        let shift = match.flatMap { Int(text.substring(with: $0.range(at: 1))) } ?? 0
        var result: [Int: String] = [:]
        source.enumerateLines { line, _ in
            let raw = line as NSString
            let matches = Self.stamp.matches(in: line, range: NSRange(location: 0, length: raw.length))
            guard let last = matches.last else { return }
            let title = String(raw.substring(from: NSMaxRange(last.range)).trimmingCharacters(in: .whitespaces).prefix(160))
            guard title != "纯音乐 / 无歌词" else { return }
            for tag in matches {
                func field(_ i: Int) -> String {
                    let range = tag.range(at: i)
                    return range.location == NSNotFound ? "" : raw.substring(with: range)
                }
                let fraction = Int((field(3) + "000").prefix(3)) ?? 0
                let ms = (Int(field(1)) ?? 0) * 60000 + (Int(field(2)) ?? 0) * 1000 + fraction - shift
                if result[ms]?.isEmpty != false { result[ms] = title }
            }
        }
        lines = result.sorted { $0.key < $1.key }
    }

    func line(at milliseconds: Int) -> String {
        var low = 0, high = lines.count
        while low < high {
            let mid = (low + high) / 2
            if lines[mid].key <= milliseconds { low = mid + 1 } else { high = mid }
        }
        return low == 0 ? "" : lines[low - 1].value
    }
}
