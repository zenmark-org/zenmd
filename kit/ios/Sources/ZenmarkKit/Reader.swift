import AVFoundation
import Combine
import MediaPlayer
import UIKit

/// Listen, for the trial: the sentences are written to audio files ahead of
/// time and played by our own player, so that sound goes on with the phone locked.
@MainActor
final class Reader: NSObject, ObservableObject, AVAudioPlayerDelegate {
    @Published private(set) var isPlaying = false
    /// True from start until stop.
    @Published private(set) var isLoaded = false
    @Published private(set) var index = 0
    @Published private(set) var count = 0
    @Published private(set) var message: String?
    /// Repeats the page, so that a short page can be listened to for 30 minutes.
    @Published var repeats = true

    private let results: TrialResults
    private var sentences: [String] = []
    private var title = ""
    private var files: [Int: URL] = [:]
    private var failed: Set<Int> = []
    private var player: AVAudioPlayer?
    private var producer: Task<Void, Never>?
    private var folder: URL?
    /// The user wants sound, even while the next file is still being written.
    private var wantsSound = false

    init(results: TrialResults) {
        self.results = results
        super.init()
        setUpRemoteCommands()
        let center = NotificationCenter.default
        center.addObserver(self, selector: #selector(interrupted(_:)),
                           name: AVAudioSession.interruptionNotification, object: nil)
        center.addObserver(self, selector: #selector(routeChanged(_:)),
                           name: AVAudioSession.routeChangeNotification, object: nil)
    }

    func start(_ sentences: [String], language: String, title: String) {
        stop()
        guard !sentences.isEmpty else {
            message = "This page has no text to read."
            return
        }
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.playback, mode: .spokenAudio)
            try session.setActive(true)
            let folder = FileManager.default.temporaryDirectory
                .appendingPathComponent("listen-" + UUID().uuidString, isDirectory: true)
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            self.folder = folder
        } catch {
            message = error.localizedDescription
            return
        }
        self.sentences = sentences
        self.title = title
        count = sentences.count
        isLoaded = true
        wantsSound = true
        isPlaying = true
        produce(language: language)
    }

    private func produce(language: String) {
        guard let folder = folder else { return }
        let sentences = self.sentences
        producer = Task { @MainActor [weak self] in
            let writer = SpeechWriter()
            for (number, sentence) in sentences.enumerated() {
                if Task.isCancelled { return }
                let url = folder.appendingPathComponent("\(number).caf")
                var failure: Error?
                do {
                    try await writer.write([sentence], language: language, to: url)
                } catch {
                    failure = error
                }
                guard let self = self, !Task.isCancelled else { return }
                if let failure = failure {
                    self.failed.insert(number)
                    // Without a voice no sentence will ever work.
                    if let speech = failure as? SpeechWriterError, case .noVoice = speech {
                        self.message = failure.localizedDescription
                        self.stop()
                        return
                    }
                } else {
                    self.files[number] = url
                }
                if self.wantsSound && self.player == nil && number == self.index {
                    self.playCurrent()
                }
            }
        }
    }

    private func playCurrent() {
        guard wantsSound, index < sentences.count else { return }
        if failed.contains(index) {
            if failed.count >= sentences.count {
                message = "No sentence of this page could be spoken."
                stop()
            } else {
                advance()
            }
            return
        }
        // Not written yet: the producer calls again when it is.
        guard let url = files[index] else { return }
        do {
            let next = try AVAudioPlayer(contentsOf: url)
            next.delegate = self
            player = next
            next.play()
            updateNowPlaying()
        } catch {
            failed.insert(index)
            playCurrent()
        }
    }

    private func advance() {
        player = nil
        if index + 1 < sentences.count {
            index += 1
        } else if repeats {
            index = 0
        } else {
            stop()
            return
        }
        playCurrent()
    }

    func play() {
        guard isLoaded else { return }
        // A recording in between changes the category.
        let session = AVAudioSession.sharedInstance()
        try? session.setCategory(.playback, mode: .spokenAudio)
        try? session.setActive(true)
        wantsSound = true
        isPlaying = true
        if let player = player {
            player.play()
            updateNowPlaying()
        } else {
            playCurrent()
        }
    }

    func pause() {
        guard isLoaded else { return }
        wantsSound = false
        isPlaying = false
        player?.pause()
        updateNowPlaying()
    }

    func toggle() {
        if isPlaying {
            pause()
        } else {
            play()
        }
    }

    func stop() {
        producer?.cancel()
        producer = nil
        player?.stop()
        player = nil
        wantsSound = false
        isPlaying = false
        isLoaded = false
        index = 0
        count = 0
        sentences = []
        files = [:]
        failed = []
        if let folder = folder {
            try? FileManager.default.removeItem(at: folder)
        }
        folder = nil
        MPNowPlayingInfoCenter.default().nowPlayingInfo = nil
    }

    nonisolated func audioPlayerDidFinishPlaying(_ finished: AVAudioPlayer, successfully flag: Bool) {
        let duration = finished.duration
        let id = ObjectIdentifier(finished)
        Task { @MainActor in
            guard let player = self.player, ObjectIdentifier(player) == id else { return }
            // Counted from audio that really played, so a suspended app counts nothing.
            if UIApplication.shared.applicationState == .background {
                self.results.addLocked(seconds: duration)
            }
            self.advance()
        }
    }

    private func setUpRemoteCommands() {
        let commands = MPRemoteCommandCenter.shared()
        commands.playCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.play() }
            return .success
        }
        commands.pauseCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.pause() }
            return .success
        }
        commands.togglePlayPauseCommand.addTarget { [weak self] _ in
            Task { @MainActor in self?.toggle() }
            return .success
        }
    }

    private func updateNowPlaying() {
        var info: [String: Any] = [
            MPMediaItemPropertyTitle: title,
            MPMediaItemPropertyArtist: "Sentence \(index + 1) of \(count)",
            MPNowPlayingInfoPropertyPlaybackRate: isPlaying ? 1.0 : 0.0,
        ]
        if let player = player {
            info[MPMediaItemPropertyPlaybackDuration] = player.duration
            info[MPNowPlayingInfoPropertyElapsedPlaybackTime] = player.currentTime
        }
        MPNowPlayingInfoCenter.default().nowPlayingInfo = info
    }

    @objc nonisolated private func interrupted(_ notification: Notification) {
        guard let raw = notification.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt,
              let type = AVAudioSession.InterruptionType(rawValue: raw) else { return }
        let optionsRaw = notification.userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt ?? 0
        let resume = AVAudioSession.InterruptionOptions(rawValue: optionsRaw).contains(.shouldResume)
        Task { @MainActor in
            if type == .began {
                if self.isPlaying {
                    self.results.addInterruption()
                    self.pause()
                }
            } else if resume {
                self.play()
            }
        }
    }

    /// Headphones pulled out: don't go on through the speaker.
    @objc nonisolated private func routeChanged(_ notification: Notification) {
        guard let raw = notification.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt,
              AVAudioSession.RouteChangeReason(rawValue: raw) == .oldDeviceUnavailable else { return }
        Task { @MainActor in self.pause() }
    }
}
