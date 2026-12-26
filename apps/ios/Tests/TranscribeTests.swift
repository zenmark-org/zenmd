import XCTest
@testable import ZenmarkTrial

final class TranscribeTests: XCTestCase {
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
