import SwiftUI

@MainActor
final class Runtime: ObservableObject {
    @Published var playback: Playback?
    @Published var failure: String?
    private var starting = false

    func start() async {
        guard !starting else { return }
        starting = true
        defer { starting = false }
        failure = nil
        do {
            let (server, store, saved) = try await Task.detached(priority: .userInitiated) {
                let server = try LocalServer.start()
                let store = QueueStore(server.support)
                return (server, store, store.restore(server: server))
            }.value
            playback = Playback(server: server, store: store, restored: saved)
        } catch {
            failure = error.localizedDescription
        }
    }
}

@main
@MainActor
struct MusicDLApp: App {
    @StateObject private var runtime = Runtime()

    var body: some Scene {
        WindowGroup {
            Group {
                if let playback = runtime.playback {
                    WebContainer(playback: playback)
                } else if let failure = runtime.failure {
                    VStack(spacing: 16) {
                        Image(systemName: "exclamationmark.triangle").font(.largeTitle)
                        Text("MusicDL 启动失败").font(.headline)
                        Text(failure).font(.footnote).textSelection(.enabled)
                        Button("重新启动") { Task { await runtime.start() } }.buttonStyle(.borderedProminent)
                    }.padding()
                } else {
                    ProgressView("正在启动 MusicDL…")
                }
            }
            .task { if runtime.playback == nil { await runtime.start() } }
        }
    }
}

struct WebContainer: UIViewControllerRepresentable {
    let playback: Playback
    func makeUIViewController(context: Context) -> Browser { Browser(playback: playback) }
    func updateUIViewController(_ controller: Browser, context: Context) {}
}
