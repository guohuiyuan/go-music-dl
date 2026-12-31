import AVFoundation
import MediaPlayer
import UIKit

@MainActor
final class SystemMedia {
    enum Command { case play, pause, toggle, next, previous, seek(Int) }

    private var player: AVPlayer!
    private var server: LocalServer!
    private var track: Track?
    private var lyrics = Lyrics()
    private var lyricURL: URL?
    private var lastLine = ""
    private var boundary: Any?
    private var artwork: MPMediaItemArtwork?
    private var coverJob: URLSessionDataTask?
    private var lyricJob: URLSessionDataTask?
    private let session = URLSession(configuration: .ephemeral)
    private let info = MPNowPlayingInfoCenter.default()
    private let remote = MPRemoteCommandCenter.shared()
    private var controls: [MPRemoteCommand] {
        [remote.playCommand, remote.pauseCommand, remote.togglePlayPauseCommand,
         remote.nextTrackCommand, remote.previousTrackCommand, remote.changePlaybackPositionCommand]
    }

    func install(on player: AVPlayer, server: LocalServer, handle: @escaping (Command) -> Void) {
        self.player = player
        self.server = server
        func bind(_ control: MPRemoteCommand, _ action: Command) {
            control.addTarget { _ in
                DispatchQueue.main.async { handle(action) }
                return .success
            }
        }
        bind(remote.playCommand, .play)
        bind(remote.pauseCommand, .pause)
        bind(remote.togglePlayPauseCommand, .toggle)
        bind(remote.nextTrackCommand, .next)
        bind(remote.previousTrackCommand, .previous)
        remote.changePlaybackPositionCommand.addTarget { event in
            guard let event = event as? MPChangePlaybackPositionCommandEvent,
                  event.positionTime.isFinite else { return .commandFailed }
            let ms = Int(min(604800, max(0, event.positionTime)) * 1000)
            DispatchQueue.main.async { handle(.seek(ms)) }
            return .success
        }
        controls.forEach { $0.isEnabled = false }
    }

    func update(track next: Track?, lyrics enabled: Bool, position: Int) {
        let switched = track?.stream != next?.stream
        track = next
        if switched {
            controls.forEach { $0.isEnabled = next != nil }
            artwork = nil
            coverJob?.cancel()
            if let url = next?.cover {
                coverJob = fetch(url) { [weak self] data in
                    guard let self, self.track?.cover == url, let image = UIImage(data: data) else { return }
                    self.artwork = MPMediaItemArtwork(boundsSize: image.size) { _ in image }
                    self.render()
                }
            }
        }
        let url = enabled ? next?.lyric : nil
        if url != lyricURL || switched {
            lyricURL = url
            lyricJob?.cancel()
            if let boundary { player.removeTimeObserver(boundary); self.boundary = nil }
            lyrics = Lyrics()
            if let url {
                lyricJob = fetch(url) { [weak self] data in
                    guard let self, self.lyricURL == url, let source = String(data: data, encoding: .utf8) else { return }
                    self.lyrics = Lyrics(source)
                    let times = self.lyrics.times.filter { $0 > 0 }.map { NSValue(time: CMTime(value: Int64($0), timescale: 1000)) }
                    if !times.isEmpty {
                        self.boundary = self.player.addBoundaryTimeObserver(forTimes: times, queue: .main) { [weak self] in
                            self?.tick()
                        }
                    }
                    self.render()
                }
            }
        }
        render(position: position)
    }

    private func fetch(_ url: URL, completion: @escaping (Data) -> Void) -> URLSessionDataTask {
        let job = session.dataTask(with: server.request(url)) { data, response, error in
            guard error == nil, (response as? HTTPURLResponse)?.statusCode == 200,
                  let data, data.count <= 8 * 1024 * 1024 else { return }
            DispatchQueue.main.async { completion(data) }
        }
        job.resume()
        return job
    }

    private var position: Int {
        let time = player.currentTime().seconds
        return time.isFinite ? Int(max(0, time) * 1000) : 0
    }

    // Boundary callbacks drive lyric changes; periodic ticks also catch seeks
    // and missed boundaries. The system extrapolates time between updates.
    func tick() {
        if lyrics.line(at: position) != lastLine { render() }
    }

    private func render(position supplied: Int? = nil) {
        guard let track else { lastLine = ""; info.nowPlayingInfo = nil; return }
        let elapsed = supplied ?? position
        lastLine = lyrics.line(at: elapsed)
        let subtitle = [track.name, track.artist].filter { !$0.isEmpty }.joined(separator: " - ")
        var values: JSON = [
            MPMediaItemPropertyTitle: lastLine.isEmpty ? track.name : lastLine,
            MPMediaItemPropertyArtist: lastLine.isEmpty ? track.artist : subtitle,
            MPMediaItemPropertyAlbumTitle: track.album,
            MPNowPlayingInfoPropertyElapsedPlaybackTime: Double(elapsed) / 1000,
            MPNowPlayingInfoPropertyPlaybackRate: player.timeControlStatus == .playing ? player.rate : 0
        ]
        if let duration = player.currentItem?.duration.seconds, duration.isFinite, duration > 0 {
            values[MPMediaItemPropertyPlaybackDuration] = duration
        }
        if let artwork { values[MPMediaItemPropertyArtwork] = artwork }
        info.nowPlayingInfo = values
    }
}
