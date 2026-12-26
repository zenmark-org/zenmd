import XCTest
@testable import ZenmarkKit

@MainActor
final class MemoryTests: XCTestCase {
    /// phys_footprint of the app process only: SwiftUI, the Go engine and what the app holds. WebKit draws
    /// pages in other processes, which iOS counts apart, so they are not in this number.
    func testAppFootprintAfterAllDemoPages() async throws {
        let folder = try await Fixtures.openDemo()
        let pages = TreeNode.pages(try await folder.tree())
        let harness = WebHarness(folder: folder)
        defer { harness.close() }
        for page in pages {
            _ = try await harness.load(page: page.path)
        }
        let memory = try XCTUnwrap(MemoryUse.current())
        XCTAssertGreaterThan(memory.footprint, 0)
        trial("app_process_footprint_mb", memory.footprint / 1_048_576)
        trial("app_process_footprint_peak_mb", memory.peak / 1_048_576)
    }
}
