import XCTest
@testable import ZenmarkKit

@MainActor
final class HistoryTests: XCTestCase {
    private func place(_ path: String, _ fragment: String? = nil, _ scroll: Double = 0) -> Place {
        Place(path: path, fragment: fragment, scroll: scroll)
    }

    func testBackForward() {
        let history = History()
        XCTAssertNil(history.current)
        XCTAssertFalse(history.canGoBack)
        XCTAssertNil(history.back())
        history.visit(place("a.md"))
        XCTAssertFalse(history.canGoBack)
        history.visit(place("b.md"))
        history.visit(place("b.md", "part"))
        XCTAssertTrue(history.canGoBack)
        XCTAssertFalse(history.canGoForward)
        XCTAssertEqual(history.back(), place("b.md"))
        XCTAssertEqual(history.back(), place("a.md"))
        XCTAssertFalse(history.canGoBack)
        XCTAssertNil(history.back())
        XCTAssertEqual(history.current, place("a.md"))
        XCTAssertEqual(history.forward(), place("b.md"))
        XCTAssertEqual(history.forward(), place("b.md", "part"))
        XCTAssertNil(history.forward())
    }

    func testVisitDropsForward() {
        let history = History()
        history.visit(place("a.md"))
        history.visit(place("b.md"))
        _ = history.back()
        XCTAssertTrue(history.canGoForward)
        history.visit(place("a.md"))
        XCTAssertTrue(history.canGoForward, "the page already shown is not a new visit")
        history.visit(place("c.md"))
        XCTAssertFalse(history.canGoForward)
        XCTAssertEqual(history.back(), place("a.md"))
    }

    func testBackRestoresScroll() {
        let history = History()
        history.visit(place("a.md"))
        history.updateScroll(420)
        history.visit(place("b.md"))
        history.updateScroll(90)
        XCTAssertEqual(history.back(), place("a.md", nil, 420))
        XCTAssertEqual(history.forward(), place("b.md", nil, 90))
    }

    func testGonePagesAreSkipped() {
        let history = History()
        for path in ["a.md", "gone.md", "c.md"] {
            history.visit(place(path))
        }
        XCTAssertTrue(history.prune(back: true) { $0.path == "gone.md" })
        XCTAssertEqual(history.back(), place("a.md"))
        XCTAssertFalse(history.prune(back: false) { $0.path == "gone.md" })
        XCTAssertEqual(history.forward(), place("c.md"))
    }
}
