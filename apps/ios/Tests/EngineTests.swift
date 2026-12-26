import XCTest
@testable import ZenmarkKit

final class EngineTests: XCTestCase {
    func testInfoNamesTheApp() {
        XCTAssertTrue(["zenmark", "cookbook"].contains(Engine.info.app), Engine.info.app)
        XCTAssertTrue(Engine.info.features.contains("reader"))
    }

    func testEveryDemoPageRenders() async throws {
        let folder = try await Fixtures.openDemo()
        XCTAssertFalse(folder.name.isEmpty)
        let pages = TreeNode.pages(try await folder.tree())
        XCTAssertFalse(pages.isEmpty)

        let start = CFAbsoluteTimeGetCurrent()
        for page in pages {
            let served = await folder.serve("/page/" + PageScheme.encoded(page.path))
            XCTAssertEqual(served.status, 200, page.path)
            XCTAssertFalse(served.data.isEmpty, page.path)
        }
        trial("demo_pages", pages.count)
        trial("demo_render_all_ms", milliseconds(since: start))
    }

    func testUnknownPageIsNotFound() async throws {
        let folder = try await Fixtures.openDemo()
        let served = await folder.serve("/page/no-such-page.md")
        XCTAssertNotEqual(served.status, 200)
    }

    func testSearchFindsAPage() async throws {
        let folder = try await Fixtures.open(["README.md": "# Home\n", "heating.md": "# Heating\n\nBleed the radiator.\n"])
        let result = try await folder.search("radiator")
        XCTAssertEqual(result.pages.map { $0.path }, ["heating.md"])
        XCTAssertFalse(result.pages.first?.matches.isEmpty ?? true)
        let nothing = try await folder.search("zebra")
        XCTAssertTrue(nothing.pages.isEmpty)
    }

    func testTwoFoldersAndAClosedOne() async throws {
        let first = try await Fixtures.open(["a.md": "# A\n"])
        let second = try await Fixtures.open(["b.md": "# B\n"])
        XCTAssertNotEqual(first.session, second.session)

        let own = await first.serve("/page/a.md")
        XCTAssertEqual(own.status, 200)
        let other = await first.serve("/page/b.md")
        XCTAssertNotEqual(other.status, 200, "a folder must not serve another folder's page")

        first.close()
        first.close()
        let gone = await first.serve("/page/a.md")
        XCTAssertNotEqual(gone.status, 200)
        do {
            _ = try await first.tree()
            XCTFail("a call to a closed folder must fail")
        } catch {}

        let still = await second.serve("/page/b.md")
        XCTAssertEqual(still.status, 200)
    }
}
