import XCTest
@testable import ZenmarkTrial

final class EngineTests: XCTestCase {
    func testEveryDemoPageRenders() async throws {
        let info = try await Fixtures.openDemo()
        XCTAssertFalse(info.name.isEmpty)
        let pages = TreeNode.pages(try await Engine.shared.tree())
        XCTAssertFalse(pages.isEmpty)

        let start = CFAbsoluteTimeGetCurrent()
        for page in pages {
            let served = await Engine.shared.serve("/page/" + page.path)
            XCTAssertEqual(served.status, 200, page.path)
            XCTAssertFalse(served.data.isEmpty, page.path)
        }
        trial("demo_pages", pages.count)
        trial("demo_render_all_ms", milliseconds(since: start))
    }

    func testUnknownPageIsNotFound() async throws {
        _ = try await Fixtures.openDemo()
        let served = await Engine.shared.serve("/page/no-such-page.md")
        XCTAssertNotEqual(served.status, 200)
    }
}
