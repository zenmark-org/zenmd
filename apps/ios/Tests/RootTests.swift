import XCTest
@testable import ZenmarkKit

@MainActor
final class RootTests: XCTestCase {
    func testCompactIsStack() {
        XCTAssertEqual(RootView.columns(compact: true, width: 390), .stack)
        XCTAssertEqual(RootView.columns(compact: true, width: 1200), .stack)
        XCTAssertEqual(RootView.columns(compact: false, width: 834), .over)
        XCTAssertEqual(RootView.columns(compact: false, width: 999), .over)
        XCTAssertEqual(RootView.columns(compact: false, width: 1000), .beside)
        XCTAssertEqual(RootView.columns(compact: false, width: 1194), .beside)
    }
}
