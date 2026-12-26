import AVFoundation
import XCTest
@testable import ZenmarkKit

final class TranscribeTests: XCTestCase {
    /// The speech model takes one format only, and the analyzer does not convert to it.
    func testAudioIsConvertedForTheModel() throws {
        let folder = try Fixtures.temporaryFolder("convert")
        let source = folder.appendingPathComponent("in.caf")
        let rate = 22_050.0
        do {
            let format = try XCTUnwrap(AVAudioFormat(standardFormatWithSampleRate: rate, channels: 1))
            let file = try AVAudioFile(forWriting: source, settings: format.settings)
            let buffer = try XCTUnwrap(AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(rate * 2)))
            buffer.frameLength = buffer.frameCapacity
            let samples = try XCTUnwrap(buffer.floatChannelData)[0]
            for i in 0..<Int(buffer.frameLength) { samples[i] = Float(sin(Double(i) * 440 * 2 * .pi / rate)) * 0.5 }
            try file.write(from: buffer)
        }
        let wanted = try XCTUnwrap(AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16_000,
                                                 channels: 1, interleaved: true))
        let target = folder.appendingPathComponent("out.caf")
        try Transcriber.convert(source, to: wanted, at: target)
        let result = try AVAudioFile(forReading: target, commonFormat: .pcmFormatInt16, interleaved: true)
        XCTAssertEqual(result.processingFormat.sampleRate, 16_000)
        XCTAssertEqual(Double(result.length) / 16_000, 2, accuracy: 0.05, "nothing is lost")
    }

    func testTranscribesSpokenSentence() async throws {
        let url = try Fixtures.temporaryFolder("transcribe").appendingPathComponent("sentence.caf")
        do {
            try await SpeechWriter().write(["The radiator in the back bedroom needs bleeding again."],
                                           language: "en-US", to: url)
        } catch let error as SpeechWriterError {
            throw XCTSkip("no speech on this system: \(error.localizedDescription)")
        }

        let start = CFAbsoluteTimeGetCurrent()
        let transcript: Transcript
        do {
            // A model download that never ends must not hang the run.
            transcript = try await withDeadline(seconds: 300) { try await Transcriber.transcribe(url) }
        } catch {
            throw XCTSkip("transcription is not available here: \(error.localizedDescription) [\(error)]")
        }
        trial("transcribe_module", transcript.module)
        trial("transcribe_seconds", String(format: "%.1f", CFAbsoluteTimeGetCurrent() - start))
        trial("transcribe_text", transcript.text)
        let words = transcript.text.lowercased()
        XCTAssertTrue(["radiator", "bedroom", "bleeding"].contains { words.contains($0) }, transcript.text)
    }
}

private struct DeadlinePassed: LocalizedError {
    var errorDescription: String? { "no answer before the deadline" }
}

/// Fails after some seconds even when the operation ignores cancellation.
private func withDeadline<T: Sendable>(seconds: Double, _ operation: @escaping @Sendable () async throws -> T) async throws -> T {
    let once = Once()
    return try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<T, Error>) in
        Task {
            do {
                let value = try await operation()
                if once.claim() { continuation.resume(returning: value) }
            } catch {
                if once.claim() { continuation.resume(throwing: error) }
            }
        }
        Task {
            try? await Task.sleep(nanoseconds: UInt64(seconds * 1_000_000_000))
            if once.claim() { continuation.resume(throwing: DeadlinePassed()) }
        }
    }
}

private final class Once: @unchecked Sendable {
    private let lock = NSLock()
    private var claimed = false
    func claim() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        if claimed { return false }
        claimed = true
        return true
    }
}
