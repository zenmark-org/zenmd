import XCTest
@testable import ZenmarkKit

@MainActor
final class PageListTests: XCTestCase {
    private let nodes = [
        TreeNode(title: "Home", path: "README.md", kind: "page", children: nil),
        TreeNode(title: "Guides", path: "guides", kind: "folder", children: [
            TreeNode(title: "Install", path: "guides/install.md", kind: "page", children: nil),
        ]),
    ]

    func testMarkedRowFollowsPage() {
        let model = PageListModel()
        let section = model.visible(nodes)[1]
        model.toggle(section)
        XCTAssertEqual(model.visible(nodes).map { $0.node.title }, ["Home", "Guides"])
        // A link leads into the folded section: it opens, and the page's row is there to mark.
        model.reveal("guides/install.md", in: nodes)
        let rows = model.visible(nodes)
        XCTAssertEqual(rows.map { $0.node.title }, ["Home", "Guides", "Install"])
        XCTAssertEqual(model.row(of: "guides/install.md", in: nodes), rows[2].id)
        XCTAssertEqual(rows[2].depth, 1)
    }

    func testFoldsKeptPerWindow() {
        let first = PageListModel()
        let second = PageListModel()
        first.toggle(first.visible(nodes)[1])
        XCTAssertEqual(first.visible(nodes).count, 2)
        XCTAssertEqual(second.visible(nodes).count, 3)
        let again = PageListModel()
        again.restore(first.saved)
        XCTAssertEqual(again.visible(nodes).count, 2)
    }
}
