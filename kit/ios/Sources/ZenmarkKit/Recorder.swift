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
    case noFormat

    var errorDescription: String? {
        switch self {
        case .unsupported:
            return "this device supports neither SpeechTranscriber nor DictationTranscriber for English"
        case .noFormat:
            return "the recording cannot be converted for the speech model"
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

    /// Writes a copy of the audio in the format the speech model takes: the analyzer never converts by itself.
    static func convert(_ source: URL, to format: AVAudioFormat, at target: URL) throws {
        let input = try AVAudioFile(forReading: source)
        // Released at the end of this function, which finishes the file on disk.
        let output = try AVAudioFile(forWriting: target, settings: format.settings,
                                     commonFormat: format.commonFormat, interleaved: format.isInterleaved)
        guard let converter = AVAudioConverter(from: input.processingFormat, to: format) else {
            throw TranscriberError.noFormat
        }
        var readError: Error?
        while true {
            guard let chunk = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: 16_384) else {
                throw TranscriberError.noFormat
            }
            var conversionError: NSError?
            let status = converter.convert(to: chunk, error: &conversionError) { wanted, inputStatus in
                guard input.framePosition < input.length,
                      let buffer = AVAudioPCMBuffer(pcmFormat: input.processingFormat, frameCapacity: wanted) else {
                    inputStatus.pointee = .endOfStream
                    return nil
                }
                do {
                    try input.read(into: buffer, frameCount: wanted)
                } catch {
                    readError = error
                    inputStatus.pointee = .endOfStream
                    return nil
                }
                inputStatus.pointee = .haveData
                return buffer
            }
            if let error = readError { throw error }
            if let error = conversionError { throw error }
            if chunk.frameLength > 0 {
                try output.write(from: chunk)
            }
            if status == .endOfStream || status == .error || chunk.frameLength == 0 { return }
        }
    }

    private static func analyze(_ url: URL, with module: any SpeechModule, stopping: () -> Void) async throws {
        let prepared = FileManager.default.temporaryDirectory
            .appendingPathComponent("transcribe-" + UUID().uuidString + ".caf")
        defer { try? FileManager.default.removeItem(at: prepared) }
        do {
            guard let format = await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) else {
                throw TranscriberError.noFormat
            }
            try convert(url, to: format, at: prepared)
            let file = try AVAudioFile(forReading: prepared, commonFormat: format.commonFormat,
                                       interleaved: format.isInterleaved)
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
    private let folders: DataFolders
    private var recorder: AVAudioRecorder?

    init(results: TrialResults, folders: DataFolders) {
        self.results = results
        self.folders = folders
        if let folder = try? folders.recordings() {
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
            let url = try folders.recordings().appendingPathComponent("note-\(Int(Date().timeIntervalSince1970)).caf")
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
