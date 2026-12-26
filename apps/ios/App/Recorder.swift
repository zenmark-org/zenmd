import AVFoundation
import Combine
import Speech
import UIKit

struct Transcript: Sendable {
    let text: String
    /// Which module heard it: SpeechTranscriber or DictationTranscriber.
    let module: String
}

enum TranscriberError: LocalizedError {
    case unsupported
    case notInstalled(String)

    var errorDescription: String? {
        switch self {
        case .unsupported:
            return "this device supports neither SpeechTranscriber nor DictationTranscriber for English"
        case .notInstalled(let status):
            return "the speech model is not installed (status: \(status))"
        }
    }
}

/// Speech to text on the device only. There is no server fallback; the one
/// download is the system's speech model.
enum Transcriber {
    static func transcribe(_ url: URL) async throws -> Transcript {
        let english = Locale(identifier: "en-US")
        if SpeechTranscriber.isAvailable,
           let locale = await SpeechTranscriber.supportedLocale(equivalentTo: english) {
            let module = SpeechTranscriber(locale: locale, preset: .transcription)
            try await install(module)
            let results = Task { () throws -> String in
                var text = ""
                for try await result in module.results where result.isFinal {
                    text += String(result.text.characters)
                }
                return text
            }
            try await analyze(url, with: module, stopping: { results.cancel() })
            return Transcript(text: clean(try await results.value), module: "SpeechTranscriber")
        }
        if let locale = await DictationTranscriber.supportedLocale(equivalentTo: english) {
            let module = DictationTranscriber(locale: locale, preset: .longDictation)
            try await install(module)
            let results = Task { () throws -> String in
                var text = ""
                for try await result in module.results where result.isFinal {
                    text += String(result.text.characters)
                }
                return text
            }
            try await analyze(url, with: module, stopping: { results.cancel() })
            return Transcript(text: clean(try await results.value), module: "DictationTranscriber")
        }
        throw TranscriberError.unsupported
    }

    private static func clean(_ text: String) -> String {
        text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private static func install(_ module: any SpeechModule) async throws {
        if let request = try await AssetInventory.assetInstallationRequest(supporting: [module]) {
            try await request.downloadAndInstall()
        }
        let status = await AssetInventory.status(forModules: [module])
        if status != .installed {
            throw TranscriberError.notInstalled(String(describing: status))
        }
    }

    private static func analyze(_ url: URL, with module: any SpeechModule, stopping: () -> Void) async throws {
        do {
            let file = try AVAudioFile(forReading: url)
            let analyzer = SpeechAnalyzer(modules: [module])
            if let last = try await analyzer.analyzeSequence(from: file) {
                try await analyzer.finalizeAndFinish(through: last)
            } else {
                await analyzer.cancelAndFinishNow()
            }
        } catch {
            stopping()
            throw error
        }
    }
}

/// Records one note, keeps the audio until its text is on screen, and shows the
/// text in the app only.
@MainActor
final class Recorder: ObservableObject {
    enum State: Equatable {
        case idle
        case recording(since: Date)
        case transcribing
        case done(String)
        case failed(String)
        case denied
    }

    @Published private(set) var state: State = .idle
    /// A recording on disk whose text has not been shown yet.
    @Published private(set) var kept: URL?

    private let results: TrialResults
    private var recorder: AVAudioRecorder?

    init(results: TrialResults) {
        self.results = results
        if let folder = try? Recorder.folder() {
            let left = try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil)
            kept = left?.first
        }
        NotificationCenter.default.addObserver(
            forName: AVAudioSession.interruptionNotification, object: nil, queue: .main
        ) { [weak self] notification in
            let raw = notification.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
            guard raw == AVAudioSession.InterruptionType.began.rawValue else { return }
            // A call or an alarm: keep what there is and transcribe it.
            Task { @MainActor in await self?.stop() }
        }
    }

    private static func folder() throws -> URL {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let folder = support.appendingPathComponent("Recordings", isDirectory: true)
        // "Unless open" lets a recording go on writing when the phone locks.
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true,
                                                attributes: [.protectionKey: FileProtectionType.completeUnlessOpen])
        return folder
    }

    /// Only ever called from a tap.
    func start() async {
        guard recorder == nil, state != .transcribing else { return }
        guard await AVAudioApplication.requestRecordPermission() else {
            state = .denied
            return
        }
        do {
            let session = AVAudioSession.sharedInstance()
            try session.setCategory(.record, mode: .default)
            try? session.setAllowHapticsAndSystemSoundsDuringRecording(true)
            try session.setActive(true)
            let url = try Recorder.folder().appendingPathComponent("note-\(Int(Date().timeIntervalSince1970)).caf")
            let settings: [String: Any] = [
                AVFormatIDKey: Int(kAudioFormatLinearPCM),
                AVSampleRateKey: 16_000.0,
                AVNumberOfChannelsKey: 1,
                AVLinearPCMBitDepthKey: 16,
                AVLinearPCMIsFloatKey: false,
                AVLinearPCMIsBigEndianKey: false,
            ]
            let new = try AVAudioRecorder(url: url, settings: settings)
            guard new.record() else {
                state = .failed("Recording did not start.")
                return
            }
            recorder = new
            kept = url
            state = .recording(since: Date())
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        } catch {
            state = .failed(error.localizedDescription)
        }
    }

    func stop() async {
        guard let current = recorder else { return }
        recorder = nil
        current.stop()
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        await transcribe()
    }

    /// Also "Try Again" after a failure.
    func transcribe() async {
        guard let url = kept, recorder == nil, state != .transcribing else { return }
        state = .transcribing
        let start = CFAbsoluteTimeGetCurrent()
        do {
            let transcript = try await Transcriber.transcribe(url)
            var audio = 0.0
            if let file = try? AVAudioFile(forReading: url) {
                audio = Double(file.length) / file.processingFormat.sampleRate
            }
            results.setTranscription(seconds: CFAbsoluteTimeGetCurrent() - start, audioSeconds: audio,
                                     module: transcript.module)
            if transcript.text.isEmpty {
                state = .failed("No words were heard. The recording is kept.")
            } else {
                state = .done(transcript.text)
            }
        } catch {
            state = .failed(error.localizedDescription)
        }
    }

    /// The text is on screen: the audio is no longer needed.
    func textShown() {
        guard case .done = state, let url = kept else { return }
        try? FileManager.default.removeItem(at: url)
        kept = nil
    }
}
