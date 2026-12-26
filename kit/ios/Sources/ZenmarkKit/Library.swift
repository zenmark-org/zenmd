import Foundation

/// What one window has: the picked folder (or the demo), its tree and the page shown.
@MainActor
final class Library: ObservableObject {
    struct Row: Identifiable {
        let id: Int
        let node: TreeNode
        let depth: Int
    }

    let services: AppServices

    @Published private(set) var folder: Folder?
    @Published private(set) var rows: [Row] = []
    @Published private(set) var busy: String?
    @Published var error: String?
    /// The path of the page on screen, nil for none.
    @Published var page: String?

    private let bookmarks = BookmarkStore()
    private var restored = false

    init(services: AppServices) {
        self.services = services
    }

    /// Opens the folder of the last run, once.
    func restore() async {
        guard !restored else { return }
        restored = true
        do {
            guard let source = try bookmarks.restore() else { return }
            await open(source, demo: false, restoring: true)
        } catch {
            self.error = "The saved folder could not be opened: \(error.localizedDescription)"
        }
    }

    func pick(_ source: URL) async {
        do {
            try bookmarks.save(source)
        } catch {
            self.error = "The folder cannot be remembered: \(error.localizedDescription)"
        }
        await open(source, demo: false, restoring: false)
    }

    func openDemo() async {
        guard let demo = Bundle.main.url(forResource: "demo", withExtension: nil) else {
            error = "The demo folder is not in the app."
            return
        }
        await open(demo, demo: true, restoring: false)
    }

    private func open(_ source: URL, demo: Bool, restoring: Bool) async {
        guard busy == nil else { return }
        busy = "Copying…"
        error = nil
        defer { busy = nil }
        do {
            let folders = DataFolders.current
            let destination = try demo ? folders.demo() : folders.mirror(for: source)
            let report = try await Task.detached(priority: .userInitiated) { () throws -> FolderMirror.Report in
                try FolderMirror.sync(from: source, to: destination) { soFar in
                    let done = soFar.copied + soFar.unchanged
                    Task { @MainActor [weak self] in
                        if self?.busy != nil { self?.busy = "Copying… \(done) files" }
                    }
                }
            }.value
            busy = "Opening…"
            let opened = try await Engine.open(folder: destination, dataFolder: folders.engine())
            let nodes = try await opened.tree()
            page = nil
            folder = opened
            rows = TreeNode.flatten(nodes).enumerated().map {
                Row(id: $0.offset, node: $0.element.node, depth: $0.element.depth)
            }
            // Without a page list the home page is all there is to choose.
            if !services.features.nav && !opened.home.isEmpty {
                page = opened.home
            }
            if !demo {
                services.results.setFolder(report, restored: restoring)
            }
            if !report.failed.isEmpty {
                error = "\(report.failed.count) files were not copied, first: \(report.failed[0])"
            }
        } catch {
            self.error = error.localizedDescription
        }
    }
}
