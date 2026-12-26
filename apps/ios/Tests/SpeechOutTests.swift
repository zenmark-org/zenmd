import AVFoundation
import XCTest
@testable import ZenmarkTrial

final class SpeechOutTests: XCTestCase {
    func testThreeSentencesAreWrittenToAudio() async throws {
        let url = try Fixtures.temporaryFolder("speech").appendingPathComponent("three.caf")
        let start = CFAbsoluteTimeGetCurrent()
        do {
            try await SpeechWriter().write(
                ["This is the first sentence.", "Here is the second one.", "And this is the third."],
                language: "en-US", to: url)
        } catch let error as SpeechWriterError {
            throw XCTSkip("no speech on this system: \(error.localizedDescription)")
        }
        let file = try AVAudioFile(forReading: url)
        let seconds = Double(file.length) / file.processingFormat.sampleRate
        XCTAssertGreaterThan(seconds, 0)
        trial("speech_audio_seconds", String(format: "%.1f", seconds))
        trial("speech_write_ms", milliseconds(since: start))
    }

    func testSentencesAreSplit() {
        XCTAssertEqual(Sentences.split("One. Two? Three!\n\nFour"), ["One.", "Two?", "Three!", "Four"])
    }
}
