import AVFoundation

enum Sentences {
    static func split(_ text: String) -> [String] {
        var result: [String] = []
        text.enumerateSubstrings(in: text.startIndex..<text.endIndex, options: .bySentences) { sentence, _, _, _ in
            let trimmed = sentence?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !trimmed.isEmpty {
                result.append(trimmed)
            }
        }
        return result
    }
}

enum SpeechWriterError: LocalizedError {
    case noVoice(String)
    case noAudio
    case timedOut

    var errorDescription: String? {
        switch self {
        case .noVoice(let language): return "no voice is installed for \(language)"
        case .noAudio: return "the voice gave no audio"
        case .timedOut: return "the voice stopped answering"
        }
    }
}

/// Speaks sentences into an audio file with AVSpeechSynthesizer.write; nothing is played.
final class SpeechWriter: @unchecked Sendable {
    static func voice(for language: String) throws -> AVSpeechSynthesisVoice {
        if let voice = AVSpeechSynthesisVoice(language: language) {
            return voice
        }
        let prefix = String(language.prefix(2)).lowercased()
        if let voice = AVSpeechSynthesisVoice.speechVoices().first(where: { $0.language.lowercased().hasPrefix(prefix) }) {
            return voice
        }
        throw SpeechWriterError.noVoice(language)
    }

    /// Writes all sentences, in order, to one file (use a .caf name).
    @MainActor
    func write(_ sentences: [String], language: String, to url: URL) async throws {
        let voice = try SpeechWriter.voice(for: language)
        let sink = AudioSink(url: url)
        defer { sink.close() }
        for sentence in sentences {
            let utterance = AVSpeechUtterance(string: sentence)
            utterance.voice = voice
            let synthesizer = AVSpeechSynthesizer()
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
                sink.begin(continuation)
                synthesizer.write(utterance, toBufferCallback: { buffer in
                    sink.receive(buffer)
                })
            }
            // The synthesizer must live until its last buffer has arrived.
            withExtendedLifetime(synthesizer) {}
        }
        if sink.frames == 0 {
            throw SpeechWriterError.noAudio
        }
    }
}

/// Collects the buffers, which arrive on a thread of the synthesizer's choice.
private final class AudioSink: @unchecked Sendable {
    private let url: URL
    private let lock = NSLock()
    private var file: AVAudioFile?
    private var waiting: CheckedContinuation<Void, Error>?
    private var utterance = 0
    private var lastBuffer = Date()
    private var written: AVAudioFramePosition = 0
    /// Longest silence of the synthesizer before it counts as stuck.
    private let patience: TimeInterval = 20

    init(url: URL) {
        self.url = url
    }

    var frames: AVAudioFramePosition {
        lock.lock()
        defer { lock.unlock() }
        return written
    }

    func begin(_ continuation: CheckedContinuation<Void, Error>) {
        lock.lock()
        waiting = continuation
        utterance += 1
        let current = utterance
        lastBuffer = Date()
        lock.unlock()
        watch(current)
    }

    /// An empty buffer marks the end of an utterance.
    func receive(_ buffer: AVAudioBuffer) {
        guard let pcm = buffer as? AVAudioPCMBuffer else { return }
        lock.lock()
        defer { lock.unlock() }
        guard waiting != nil else { return }
        lastBuffer = Date()
        if pcm.frameLength == 0 {
            finishLocked(nil)
            return
        }
        do {
            if file == nil {
                file = try AVAudioFile(forWriting: url, settings: pcm.format.settings,
                                       commonFormat: pcm.format.commonFormat,
                                       interleaved: pcm.format.isInterleaved)
            }
            try file?.write(from: pcm)
            written += AVAudioFramePosition(pcm.frameLength)
        } catch {
            finishLocked(error)
        }
    }

    /// Releasing the file finishes it on disk.
    func close() {
        lock.lock()
        file = nil
        lock.unlock()
    }

    private func watch(_ number: Int) {
        DispatchQueue.global().asyncAfter(deadline: .now() + 1) { [weak self] in
            guard let self = self else { return }
            self.lock.lock()
            let pending = self.utterance == number && self.waiting != nil
            let stuck = pending && Date().timeIntervalSince(self.lastBuffer) > self.patience
            if stuck {
                self.finishLocked(SpeechWriterError.timedOut)
            }
            self.lock.unlock()
            if pending && !stuck {
                self.watch(number)
            }
        }
    }

    private func finishLocked(_ error: Error?) {
        let continuation = waiting
        waiting = nil
        if let error = error {
            continuation?.resume(throwing: error)
        } else {
            continuation?.resume()
        }
    }
}
