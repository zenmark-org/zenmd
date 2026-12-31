import Combine
import Foundation

/// The tree as one window shows it: which rows there are with its sections folded.
@MainActor
final class PageListModel: ObservableObject {
    struct Item: Identifiable {
        let id: String
        let node: TreeNode
        let depth: Int

        var hasChildren: Bool { !(node.children ?? []).isEmpty }
    }

    @Published private(set) var folded: Set<String> = []

    /// Every row is made open or not; a list builds only those on screen.
    private static func walk(_ nodes: [TreeNode], under parent: String, depth: Int,
                             folded: Set<String>, into items: inout [Item]) {
        var seen: [String: Int] = [:]
        for node in nodes {
            var name = node.path.isEmpty ? node.title : node.path
            let count = seen[name, default: 0]
            seen[name] = count + 1
            if count > 0 {
                name += "#\(count)"
            }
            let id = parent + "\u{1f}" + name
            items.append(Item(id: id, node: node, depth: depth))
            if !folded.contains(id) {
                walk(node.children ?? [], under: id, depth: depth + 1, folded: folded, into: &items)
            }
        }
    }

    func visible(_ nodes: [TreeNode]) -> [Item] {
        var items: [Item] = []
        PageListModel.walk(nodes, under: "", depth: 0, folded: folded, into: &items)
        return items
    }

    func toggle(_ item: Item) {
        if folded.remove(item.id) == nil {
            folded.insert(item.id)
        }
    }

    private func find(_ path: String, in nodes: [TreeNode]) -> (item: Item, above: [String])? {
        var all: [Item] = []
        PageListModel.walk(nodes, under: "", depth: 0, folded: [], into: &all)
        guard let item = all.first(where: { $0.node.isPage && $0.node.path == path }) else { return nil }
        var above: [String] = []
        var parts = item.id.components(separatedBy: "\u{1f}").dropLast()
        while parts.count > 1 {
            above.append(parts.joined(separator: "\u{1f}"))
            parts = parts.dropLast()
        }
        return (item, above)
    }

    /// Unfolds what is above the page's row.
    func reveal(_ path: String, in nodes: [TreeNode]) {
        if let found = find(path, in: nodes), !folded.isDisjoint(with: found.above) {
            folded.subtract(found.above)
        }
    }

    /// The id of the page's row.
    func row(of path: String, in nodes: [TreeNode]) -> String? {
        find(path, in: nodes)?.item.id
    }

    /// The folded sections as text, to keep with the window.
    var saved: String {
        let data = (try? JSONEncoder().encode(folded.sorted())) ?? Data()
        return String(decoding: data, as: UTF8.self)
    }

    func restore(_ text: String) {
        if let ids = try? JSONDecoder().decode([String].self, from: Data(text.utf8)) {
            folded = Set(ids)
        }
    }
}
