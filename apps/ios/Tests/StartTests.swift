import XCTest
@testable import ZenmarkKit

@MainActor
final class StartTests: XCTestCase {
    func testStartShowsOneButton() async {
        XCTAssertEqual(StartView.actions(features: Features(["reader", "nav", "find"])), [.open])
        XCTAssertEqual(StartView.actions(features: Features(["reader", "nav", "find", "trial"])),
                       [.open, .demo, .results])
        let library = Device().library()
        await library.restore()
        XCTAssertEqual(library.state, .none)
        XCTAssertNil(library.folder)
        XCTAssertNil(library.page)
    }
}
