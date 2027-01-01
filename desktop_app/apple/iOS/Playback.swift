import AVFoundation
import MediaPlayer
import UIKit

private extension CMTime {
    var milliseconds: Int {
        let value = seconds
        return value.isFinite ? Int(min(1e10, max(0, value)) * 1000) : 0
    }
}

// One native transport per app, independent of the WKWebView document.
@MainActor
final class Playback: NSObject {
    let server: LocalServer
    var changed: (() -> Void)?
    private let player = AVPlayer()
    private let audio = AVAudioSession.sharedInstance()
    private let media = SystemMedia()
    private let store: QueueStore
    private var tracks: [Track] = []
    private var index = 0
    private var current: Track? { tracks.indices.contains(index) ? tracks[index] : nil }
    private var history: [Int] = []
    private var mode = 0
    private var speed: Float = 1
    private var wantsPlay = false
    private var resumeAfterInterruption = false
    private var showLyrics = false
    private var normalize = false
    private var mixTask: Task<Void, Never>?
    private var message = ""
    private var pendingSeek: Int?
    private var position: Int { pendingSeek ?? player.currentTime().milliseconds }
    private var lastCheckpoint = 0
    private var notifications: [NSObjectProtocol] = []
    private var timer: Any?
    private var rateObserver: NSKeyValueObservation?
    private var statusObserver: NSKeyValueObservation?

    init(server: LocalServer, store: QueueStore, restored: QueueStore.Snapshot?) {
        self.server = server
        self.store = store
        super.init()
        if let restored {
            tracks = restored.tracks
            index = restored.index
            pendingSeek = restored.position
        }
        media.install(on: player, server: server) { [weak self] command in
            guard let self else { return }
            switch command {
            case .play: self.setPlaying(true)
            case .pause: self.setPlaying(false)
            case .toggle: self.setPlaying(!self.wantsPlay)
            case .next: self.step(1)
            case .previous: self.step(-1)
            case .seek(let ms): self.seek(ms)
            }
            self.publish()
        }
        // Route changes and AVPlayerItem events may originate off the UI thread.
        observe(.AVPlayerItemDidPlayToEndTime) { $0.ended($1) }
        observe(.AVPlayerItemFailedToPlayToEndTime) { $0.failed($1) }
        observe(AVAudioSession.interruptionNotification, from: audio) { $0.interrupted($1) }
        observe(AVAudioSession.routeChangeNotification, from: audio) { $0.routeChanged($1) }
        observe(UIApplication.didEnterBackgroundNotification) { player, _ in player.checkpoint() }
        rateObserver = player.observe(\.timeControlStatus, options: [.new]) { [weak self] _, _ in
            DispatchQueue.main.async { self?.publish() }
        }
        timer = player.addPeriodicTimeObserver(forInterval: CMTime(value: 1, timescale: 2), queue: .main) { [weak self] _ in
            guard let self else { return }
            self.media.tick()
            if abs(self.position - self.lastCheckpoint) >= 5000 { self.checkpoint() }
            self.changed?()
        }
    }

    private func observe(_ name: Notification.Name, from object: AnyObject? = nil,
                         handle: @escaping (Playback, Notification) -> Void) {
        let token = NotificationCenter.default.addObserver(forName: name, object: object, queue: .main) { [weak self] note in
            if let self { handle(self, note) }
        }
        notifications.append(token)
    }

    deinit {
        notifications.forEach { NotificationCenter.default.removeObserver($0) }
        if let timer { player.removeTimeObserver(timer) }
    }

    func apply(_ delta: JSON) -> Bool {
        var next = tracks
        if let raw = delta["queue"] {
            guard let entries = raw as? [JSON] else { return false }
            next = entries.compactMap { Track($0, server: server) }
            guard next.count == entries.count else { return false }
        }
        var selected = delta["index"] as? Int ?? index
        guard next.isEmpty || next.indices.contains(selected) else { return false }
        let target = delta["position"] as? Int
        if let value = delta["normalize"] as? Bool, value != normalize {
            normalize = value
            if let item = player.currentItem { configureMix(item) }
        }
        if let value = delta["lyrics"] as? Bool { showLyrics = value }
        if let value = delta["mode"] as? Int, value != mode { mode = value; history.removeAll() }
        if let value = delta["volume"] as? NSNumber { player.volume = min(1, max(0, value.floatValue)) }
        if let value = delta["speed"] as? NSNumber { speed = min(3, max(0.5, value.floatValue)) }
        let previous = current?.stream
        if delta["queue"] != nil {
            // A paginated append can carry a stale page index after a Bluetooth skip.
            if target == nil, delta["play"] == nil, !tracks.isEmpty, next.count >= tracks.count,
               zip(tracks, next).allSatisfy({ $0.0.stream == $0.1.stream }) { selected = index }
            if next.count < tracks.count || !zip(tracks, next).allSatisfy({ $0.0.stream == $0.1.stream }) {
                history.removeAll()
            }
            tracks = next
            store.save(tracks)
        }
        if mode == 1, selected != index, !next.isEmpty, next.indices.contains(index), next[index].stream == previous {
            rememberIndex()
        }
        index = next.isEmpty ? 0 : selected
        let switched = current?.stream != previous
        let requested = delta["play"] as? Bool
        if switched {
            replaceItem()
            pendingSeek = nil
        }
        if let target { seek(target) }
        if requested != nil || switched || (wantsPlay && delta["speed"] != nil) {
            setPlaying(requested ?? wantsPlay)
        }
        publish()
        return true
    }

    func state(sequence: Int, includeQueue: Bool) -> JSON {
        var result: JSON = ["seq": sequence, "index": index, "position": position, "speed": speed,
            "duration": player.currentItem?.duration.milliseconds ?? 0,
            "buffered": player.currentItem?.loadedTimeRanges.last?.timeRangeValue.end.milliseconds ?? 0,
            "play": wantsPlay, "playing": player.timeControlStatus == .playing, "error": message]
        if includeQueue { result["queue"] = tracks.map(\.entry) }
        return result
    }

    private func replaceItem() {
        mixTask?.cancel()
        statusObserver = nil
        player.replaceCurrentItem(with: nil)
        message = ""
    }

    private func prepare(_ track: Track) {
        let asset = AVURLAsset(url: track.stream, options: [AVURLAssetHTTPCookiesKey: [server.cookie]])
        let item = AVPlayerItem(asset: asset)
        statusObserver = item.observe(\.status, options: [.new]) { [weak self] item, _ in
            DispatchQueue.main.async {
                guard let self, item === self.player.currentItem else { return }
                if item.status == .failed { self.failPlayback() }
                else if item.status == .readyToPlay {
                    if let pending = self.pendingSeek { self.seek(pending) }
                    self.publish()
                }
            }
        }
        player.replaceCurrentItem(with: item)
        configureMix(item)
    }

    // A late track lookup must never change a new song or restart playback.
    private func configureMix(_ item: AVPlayerItem) {
        mixTask?.cancel()
        guard normalize, let url = current?.stream else {
            item.audioMix = nil
            return
        }
        mixTask = Task { [weak self, weak item] in
            guard let asset = item?.asset,
                  let track = try? await asset.loadTracks(withMediaType: .audio).first,
                  !Task.isCancelled, let item, item === self?.player.currentItem else { return }
            item.audioMix = MusicDLVolumeMix(track, url.absoluteString)
        }
    }

    private func setPlaying(_ play: Bool) {
        resumeAfterInterruption = false
        guard play, let track = current else {
            player.pause()
            if wantsPlay { try? audio.setActive(false, options: .notifyOthersOnDeactivation) }
            wantsPlay = false
            return
        }
        do {
            if !wantsPlay {
                try audio.setCategory(.playback, mode: .default)
                try audio.setActive(true)
            }
            if !message.isEmpty { replaceItem() }
            if player.currentItem == nil { prepare(track) }
            wantsPlay = true
            player.rate = speed
        } catch {
            message = error.localizedDescription
            wantsPlay = false
        }
    }

    private func seek(_ milliseconds: Int) {
        let ms = min(604800000, max(0, milliseconds))
        pendingSeek = ms
        guard let item = player.currentItem, item.status == .readyToPlay else { return }
        let time = CMTime(value: Int64(ms), timescale: 1000)
        let tolerance = CMTime(value: 1, timescale: 10)
        player.seek(to: time, toleranceBefore: tolerance, toleranceAfter: tolerance) { [weak self, weak item] done in
            DispatchQueue.main.async {
                guard done, let self, let item, item === self.player.currentItem, self.pendingSeek == ms else { return }
                self.pendingSeek = nil
                self.publish()
            }
        }
    }

    private func rememberIndex() {
        history.append(index)
        if history.count > 500 { history.removeFirst() }
    }

    private func step(_ direction: Int, automatic: Bool = false) {
        guard !tracks.isEmpty else { return }
        if !(automatic && mode == 2) {
            if mode == 1 && tracks.count > 1 {
                if direction < 0 {
                    index = history.popLast() ?? (index + tracks.count - 1) % tracks.count
                } else {
                    rememberIndex()
                    index = (index + Int.random(in: 1..<tracks.count)) % tracks.count
                }
            } else {
                index = (index + direction + tracks.count) % tracks.count
            }
        }
        pendingSeek = nil
        replaceItem()
        setPlaying(true)
    }

    private func checkpoint() {
        lastCheckpoint = position
        store.bookmark(index: index, position: lastCheckpoint)
    }

    private func publish() {
        checkpoint()
        media.update(track: player.currentItem == nil ? nil : current, lyrics: showLyrics, position: position)
        changed?()
    }

    private func failPlayback() {
        message = player.currentItem?.error?.localizedDescription ?? "音频流中断或格式不支持"
        setPlaying(false)
        publish()
    }

    private func ended(_ note: Notification) {
        guard let item = note.object as? AVPlayerItem, item === player.currentItem, wantsPlay else { return }
        step(1, automatic: true)
        publish()
    }

    private func failed(_ note: Notification) {
        guard let item = note.object as? AVPlayerItem, item === player.currentItem else { return }
        failPlayback()
    }

    private func interrupted(_ note: Notification) {
        guard let raw = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
              let type = AVAudioSession.InterruptionType(rawValue: raw) else { return }
        if type == .began {
            resumeAfterInterruption = wantsPlay
            wantsPlay = false
            player.pause()
        } else {
            let flags = note.userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt ?? 0
            if resumeAfterInterruption && AVAudioSession.InterruptionOptions(rawValue: flags).contains(.shouldResume) {
                setPlaying(true)
            }
            resumeAfterInterruption = false
        }
        publish()
    }

    private func routeChanged(_ note: Notification) {
        if let reason = note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt,
           reason == AVAudioSession.RouteChangeReason.oldDeviceUnavailable.rawValue {
            setPlaying(false)
            publish()
        }
    }
}
