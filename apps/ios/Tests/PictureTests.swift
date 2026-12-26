import XCTest
@testable import ZenmarkKit

/// Keeps pictures of a few demo pages with the test results, to look at without a phone.
@MainActor
final class PictureTests: XCTestCase {
    func testPicturesOfDemoPages() async throws {
        let folder = try await Fixtures.openDemo()
        let paths = TreeNode.pages(try await folder.tree()).map { $0.path }
        let wanted = [folder.home] + ["lini", "callout", "table"].compactMap { word in
            paths.first { $0.contains(word) }
        }
        for path in wanted where !path.isEmpty {
            let harness = WebHarness(folder: folder)
            defer { harness.close() }
            _ = try await harness.load(page: path)
            // Figures are drawn after the page is shown.
            try await Task.sleep(nanoseconds: 3_000_000_000)
            let image = try await harness.webView.takeSnapshot(configuration: nil)
            let picture = XCTAttachment(image: image)
            picture.name = "page-" + path.replacingOccurrences(of: "/", with: "-")
            picture.lifetime = .keepAlways
            add(picture)
        }
    }
}
