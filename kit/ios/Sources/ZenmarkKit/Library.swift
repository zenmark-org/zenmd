import Combine
import Foundation

/// How the window's folder stands.
enum FolderState: Equatable {
    case none, opening, ready
    case updating(files: Int)
    case unreachable(copyFrom: Date?)
}

/// What one window has: the folder, its tree, the history and the web view that shows it.
///
/// A folder with a copy shows at once from the copy, and the copy is brought up to date behind it.
@MainActor
final class Library: ObservableObject {
    struct Row: Identifiable {
        let id: Int
        let node: TreeNode
        let depth: Int
    }

    typealias Sync = @Sendable (URL, URL, ((FolderMirror.Report) -> Void)?) throws -> FolderMirror.Report

    let services: AppServices
    let history = History()
    let pages: PageController

    @Published private(set) var folder: Folder?
    @Published private(set) var nodes: [TreeNode] = []
    @Published private(set) var rows: [Row] = []
    @Published var state: FolderState = .none
    @Published var recent: [RecentFolder] = []
    /// The folder's name, also while it is still being opened.
    @Published private(set) var name = ""
    @Published var error: String?
    /// A passing line: "That page is gone."
    @Published var notice: String?
    /// Pages read so far of a folder that has no copy yet.
    @Published private(set) var copied = 0
    /// What an opening folder is waiting for, in words for the foot of the list.
    @Published private(set) var stage = OpeningStage.finding
    /// Pictures and documents still on their way.
    @Published private(set) var picturesLeft = 0
    /// The page on screen is not the copy's any more.
    @Published private(set) var pageChanged = false

    private let store: BookmarkStore
    private let folders: DataFolders
    private let sync: Sync
    /// The open folder's entry in recent, nil for the demo and with nothing open.
    private var open: UUID?
    private var copy: URL?
    /// Counts the folders opened, so that a late answer for an old one is dropped.
    private var generation = 0
    private var background: Task<Void, Never>?
    private var restored = false
    /// The copy on screen is being brought up to date, not made: the foot counts its files.
    private var syncingCopy = false
    private var shownText: Data?
    private var forwarding: [AnyCancellable] = []

    init(services: AppServices, store: BookmarkStore = BookmarkStore(), folders: DataFolders = .current,
         pool: WebViewPool = .shared,
         sync: @escaping Sync = { try FolderMirror.sync(from: $0, to: $1, progress: $2) }) {
        self.services = services
        self.store = store
        self.folders = folders
        self.sync = sync
        pages = PageController(pool: pool)
        let saved = store.load()
        recent = saved.folders
        open = saved.current.flatMap { id in saved.folders.first { $0.id == id }?.id }
        if let entry = entry {
            // No flash of the start screen before the folder shows.
            state = .opening
            name = entry.name
        }
        forwarding = [history.objectWillChange.sink { [weak self] _ in self?.objectWillChange.send() }]
        pages.onLink = { [weak self] path, fragment in self?.open(path, fragment: fragment) }
        pages.onLoad = { [weak self] milliseconds, path in
            self?.services.results.setPageLoad(milliseconds: milliseconds, path: path)
        }
        pages.onScrolled = { [weak self] in self?.saveScroll() }
        pages.canGoBack = { [weak self] in self?.history.canGoBack ?? false }
        pages.goBack = { [weak self] in self?.back() }
    }

    private var entry: RecentFolder? { recent.first { $0.id == open } }

    /// The recent folders but the one on screen.
    var others: [RecentFolder] { recent.filter { $0.id != open } }

    /// The path of the page on screen, nil for none.
    var page: String? {
        get { history.current?.path }
        set {
            if let path = newValue {
                open(path)
            } else {
                history.clear()
            }
        }
    }

    /// The page's title as the page list has it, else the document's; never its path.
    var title: String {
        guard let path = page else { return "" }
        if let row = rows.first(where: { $0.node.path == path && $0.node.isPage }) {
            return row.node.title
        }
        let file = (path as NSString).lastPathComponent
        return (file as NSString).deletingPathExtension
    }

    func title(of path: String) -> String {
        rows.first { $0.node.path == path }?.node.title
            ?? ((path as NSString).lastPathComponent as NSString).deletingPathExtension
    }

    var unreachableMessage: String? {
        guard case .unreachable(let date) = state else { return nil }
        guard let date = date else { return "The folder can't be reached." }
        let time = date.formatted(date: Calendar.current.isDateInToday(date) ? .omitted : .abbreviated,
                                  time: .shortened)
        return "Showing the copy from \(time). The folder can't be reached."
    }

    /// Another window may have changed the folders: every change starts from what is stored.
    private func change(_ edit: (inout [RecentFolder]) -> Void) {
        var folders = store.load().folders
        edit(&folders)
        recent = folders
        store.save(folders, current: open)
    }

    func lastPlace(for folder: Folder) -> Place? {
        folder === self.folder ? entry?.place : nil
    }

    // MARK: Opening folders

    /// Opens the folder of the last run, once.
    func restore() async {
        guard !restored else { return }
        restored = true
        if let entry = entry {
            await show(entry)
        }
    }

    func pick(_ source: URL) async {
        restored = true
        let bookmark: Data
        do {
            bookmark = try RecentFolder.bookmarkData(of: source)
        } catch {
            // A folder that is not there can't be bookmarked.
            if FileManager.default.fileExists(atPath: source.path) {
                self.error = "The folder cannot be remembered: \(error.localizedDescription)"
            } else if folder == nil {
                state = .unreachable(copyFrom: nil)
            }
            return
        }
        let path = source.standardizedFileURL.path
        var entry = recent.first { $0.path == path }
            ?? RecentFolder(id: UUID(), name: source.lastPathComponent, path: path, bookmark: bookmark)
        entry.bookmark = bookmark
        await show(entry, source: source)
    }

    func openRecent(_ entry: RecentFolder) async {
        await show(recent.first { $0.id == entry.id } ?? entry)
    }

    /// Reads the folder again, after it could not be reached.
    func tryAgain() async {
        guard let entry = entry else { return }
        if folder != nil {
            // The copy is on screen: only the reading is tried again, and the history stays.
            await refresh()
        } else {
            await show(entry)
        }
    }

    /// Brings the copy up to date while the folder stays on screen.
    func refresh() async {
        guard let entry = entry, folder != nil, let copy = copy else { return }
        if case .updating = state { return }
        if state == .opening { return }
        update(entry, source: nil, copy: copy, generation: generation)
    }

    /// Returns when the background update is over.
    func settle() async {
        await background?.value
    }

    func openDemo() async {
        guard let source = Bundle.main.url(forResource: "demo", withExtension: nil) else {
            error = "The demo folder is not in the app."
            return
        }
        leave()
        name = "demo"
        state = .opening
        let generation = self.generation
        do {
            let destination = try folders.demo()
            _ = try await mirror(from: source, to: destination, generation: generation)
            try await read(destination, place: nil, generation: generation)
            if generation == self.generation {
                state = .ready
            }
        } catch {
            fail(error, generation: generation)
        }
    }

    /// Back to the start screen, forgetting the folder.
    func close() {
        let entry = self.entry
        leave()
        state = .none
        name = ""
        open = nil
        if let entry = entry {
            remove(entry)
        } else {
            change { _ in }
        }
    }

    /// Forgets a folder: its bookmark and its copy.
    func remove(_ entry: RecentFolder) {
        if entry.id == open {
            close()
            return
        }
        change { $0.removeAll { $0.id == entry.id } }
        deleteCopy(of: entry)
    }

    private func copyPlace(of entry: RecentFolder) throws -> URL {
        try folders.mirror(for: URL(fileURLWithPath: entry.path, isDirectory: true))
    }

    private func deleteCopy(of entry: RecentFolder) {
        guard !recent.contains(where: { $0.path == entry.path }), let copy = try? copyPlace(of: entry) else { return }
        FolderMirror.remove(copy)
    }

    /// Lets go of the folder on screen.
    private func leave() {
        saveScroll()
        generation += 1
        background = nil
        syncingCopy = false
        folder = nil
        copy = nil
        nodes = []
        rows = []
        error = nil
        notice = nil
        copied = 0
        picturesLeft = 0
        pageChanged = false
        shownText = nil
        history.clear()
        pages.close()
    }

    private func show(_ entry: RecentFolder, source: URL? = nil) async {
        leave()
        let generation = self.generation
        open = entry.id
        name = entry.name
        stage = .finding
        state = .opening
        var dropped: [RecentFolder] = []
        change { folders in
            folders.removeAll { $0.id == entry.id }
            folders.insert(entry, at: 0)
            dropped = Array(folders.dropFirst(BookmarkStore.limit))
            folders = Array(folders.prefix(BookmarkStore.limit))
        }
        dropped.forEach(deleteCopy)
        do {
            let destination = try copyPlace(of: entry)
            if entry.syncedAt != nil && FileManager.default.fileExists(atPath: destination.path) {
                try await read(destination, place: entry.place, generation: generation)
                guard generation == self.generation else { return }
                update(entry, source: source, copy: destination, generation: generation)
                return
            }
            // No copy yet: there is nothing to show before the folder has been read.
            guard let found = await reach(entry, source: source) else {
                if generation == self.generation {
                    state = .unreachable(copyFrom: nil)
                }
                return
            }
            try await first(from: found, to: destination, place: entry.place,
                            restored: source == nil, generation: generation)
        } catch {
            fail(error, generation: generation)
        }
    }

    /// The first copy of a folder: it shows as soon as its pages are there.
    private func first(from source: URL, to destination: URL, place: Place?, restored: Bool,
                       generation: Int) async throws {
        var shown = false
        /// The document of the page on screen as it was when the folder was shown.
        var before: Data?
        var late = 0
        let report = try await mirror(from: source, to: destination, generation: generation) { [weak self] report in
            guard let self = self, generation == self.generation else { return }
            if !shown && (report.phase == .referenced || report.phase == .pictures) {
                shown = true
                try await self.read(destination, place: place, generation: generation)
                guard generation == self.generation else { return }
                self.state = .updating(files: 0)
                self.synced()
                before = await self.document()
            }
            if shown && report.phase == .pictures && report.late > late {
                late = report.late
                try await self.reread(destination, unlessSame: before, generation: generation)
            }
        }
        guard generation == self.generation else { return }
        if !shown {
            try await read(destination, place: place, generation: generation)
        }
        finish(report, restored: restored, generation: generation)
    }

    /// The document the engine gives for the page on screen, without the versions in its addresses.
    private func document() async -> Data? {
        guard let folder = folder, let path = page, !path.hasPrefix("/") else { return nil }
        let served = await folder.serve("/page/" + PageScheme.encoded(path))
        let text = String(decoding: served.data, as: UTF8.self)
        return Data(text.replacingOccurrences(of: "\\?v=[^\"]*", with: "", options: .regularExpression).utf8)
    }

    /// Opens the copy again, after files came that pages refer to.
    private func reread(_ destination: URL, unlessSame before: Data?, generation: Int) async throws {
        let opened = try await Engine.open(folder: destination, dataFolder: folders.engine())
        let tree = try await opened.tree()
        guard generation == self.generation else { return }
        pages.update(opened)
        setTree(tree)
        folder = opened
        let now = await document()
        guard generation == self.generation, now != before else { return }
        saveScroll()
        if let place = history.current {
            pages.reload(place)
        }
    }

    private func fail(_ error: Error, generation: Int) {
        guard generation == self.generation else { return }
        self.error = error.localizedDescription
        picturesLeft = 0
        state = .unreachable(copyFrom: folder == nil ? nil : entry?.syncedAt)
    }

    /// The folder itself: the one just picked, or the bookmark's.
    private func reach(_ entry: RecentFolder, source: URL?) async -> URL? {
        if let source = source { return source }
        let bookmark = entry.bookmark
        // A share that dropped can keep this waiting for minutes: after a while it counts as out of reach.
        guard let resolved = await Library.away(within: Library.patience, { RecentFolder.resolve(bookmark) }),
              let found = resolved else { return nil }
        if let fresh = found.fresh {
            change { folders in
                if let index = folders.firstIndex(where: { $0.id == entry.id }) {
                    folders[index].bookmark = fresh
                }
            }
        }
        return found.url
    }

    /// Runs work that may block on a server off the threads Swift's tasks share.
    private static func away<T: Sendable>(_ work: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            DispatchQueue.global(qos: .userInitiated).async {
                continuation.resume(returning: work())
            }
        }
    }

    /// How long a folder may give no sign before it counts as out of reach.
    nonisolated(unsafe) static var patience: TimeInterval = 15

    /// The same, but gives up after seconds; the work itself goes on and its result is dropped.
    private static func away<T: Sendable>(within seconds: TimeInterval,
                                          _ work: @escaping @Sendable () -> T) async -> T? {
        let once = Once()
        return await withCheckedContinuation { (continuation: CheckedContinuation<T?, Never>) in
            DispatchQueue.global(qos: .userInitiated).async {
                let value = work()
                if once.claim() { continuation.resume(returning: value) }
            }
            DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + seconds) {
                if once.claim() { continuation.resume(returning: nil) }
            }
        }
    }

    private enum SyncEvent: Sendable {
        case progress(FolderMirror.Report)
        case done(Result<FolderMirror.Report, Error>)
    }

    /// Copies a folder off the main thread. The reports are taken here one by one, in their order, and
    /// given to each; the copying goes on meanwhile.
    private func mirror(from source: URL, to destination: URL, generation: Int,
                        each: ((FolderMirror.Report) async throws -> Void)? = nil) async throws -> FolderMirror.Report {
        let sync = self.sync
        let (events, continuation) = AsyncStream.makeStream(of: SyncEvent.self)
        let heard = Heard()
        DispatchQueue.global(qos: .userInitiated).async {
            let result = Result { try sync(source, destination) { heard.now($0); continuation.yield(.progress($0)) } }
            continuation.yield(.done(result))
            continuation.finish()
        }
        // A server that stops answering leaves the copy waiting: after a while without a report it ends
        // as out of reach, and the copy's own late reports are dropped. The short wait is only for a share
        // that never answered: once it has, a folder of thousands of files or a big picture may take a while.
        let patience = Library.patience
        let watch = Task.detached {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                if heard.silence > (heard.answered ? patience * 8 : patience) {
                    continuation.yield(.done(.failure(EngineError(message: "The folder can't be reached."))))
                    continuation.finish()
                    return
                }
            }
        }
        defer { watch.cancel() }
        for await event in events {
            switch event {
            case .progress(let report):
                progress(report, generation: generation)
                try await each?(report)
            case .done(let result):
                return try result.get()
            }
        }
        throw CancellationError()
    }

    private func progress(_ report: FolderMirror.Report, generation: Int) {
        guard generation == self.generation else { return }
        picturesLeft = report.picturesLeft
        if let path = report.arrived {
            pages.arrived(path)
        }
        if state == .opening {
            copied = report.pages
            stage = report.phase == .listing ? .reading(folders: report.folders) : .copying(pages: report.pages)
        } else if case .updating = state {
            let done = report.copied + report.unchanged
            if done % 10 == 0 && syncingCopy {
                state = .updating(files: done)
            }
        }
    }

    /// Opens the copy and shows its list and last page.
    private func read(_ destination: URL, place: Place?, generation: Int) async throws {
        let opened = try await Engine.open(folder: destination, dataFolder: folders.engine())
        let tree = try await opened.tree()
        guard generation == self.generation else { return }
        copy = destination
        pages.open(opened)
        setTree(tree)
        folder = opened
        name = opened.name
        let first = services.features.nav ? (opened.home.isEmpty ? TreeNode.pages(tree).first?.path : opened.home)
            : opened.home
        if let place = place, exists(place) {
            history.visit(place)
        } else if let first = first, !first.isEmpty {
            history.visit(Place(path: first, fragment: nil, scroll: 0))
        }
        showCurrent()
    }

    private func setTree(_ tree: [TreeNode]) {
        nodes = tree
        rows = TreeNode.flatten(tree).enumerated().map {
            Row(id: $0.offset, node: $0.element.node, depth: $0.element.depth)
        }
    }

    private func update(_ entry: RecentFolder, source: URL?, copy destination: URL, generation: Int) {
        syncingCopy = true
        state = .updating(files: 0)
        background = Task { @MainActor [weak self] in
            guard let self = self else { return }
            do {
                guard let found = await self.reach(entry, source: source) else {
                    throw EngineError(message: "The folder can't be reached.")
                }
                let report = try await self.mirror(from: found, to: destination, generation: generation)
                guard generation == self.generation else { return }
                if report.copied > 0 || report.removed > 0 {
                    let opened = try await Engine.open(folder: destination, dataFolder: self.folders.engine())
                    let tree = try await opened.tree()
                    guard generation == self.generation else { return }
                    self.pages.update(opened)
                    self.setTree(tree)
                    self.folder = opened
                    if let path = self.page, self.shownText != self.text(of: path) {
                        self.pageChanged = self.text(of: path) != nil
                    }
                }
                self.finish(report, restored: source == nil, generation: generation)
            } catch {
                guard generation == self.generation else { return }
                self.picturesLeft = 0
                self.syncingCopy = false
                self.state = .unreachable(copyFrom: self.entry?.syncedAt)
            }
        }
    }

    private func finish(_ report: FolderMirror.Report, restored: Bool, generation: Int) {
        guard generation == self.generation else { return }
        state = .ready
        picturesLeft = 0
        syncingCopy = false
        synced()
        services.results.setFolder(report, restored: restored)
        error = report.failed.isEmpty ? nil
            : "\(report.failed.count) files were not copied, first: \(report.failed[0])"
    }

    /// The copy is one to show at the next start.
    private func synced() {
        change { folders in
            if let index = folders.firstIndex(where: { $0.id == open }) {
                folders[index].syncedAt = Date()
            }
        }
    }

    // MARK: Moving around

    /// Goes to a page, or to a heading of it.
    func open(_ path: String, fragment: String? = nil) {
        saveScroll()
        if folder != nil && !exists(Place(path: path, fragment: nil, scroll: 0)) {
            notice = "That page is gone."
            return
        }
        notice = nil
        history.visit(Place(path: path, fragment: fragment, scroll: 0))
        showCurrent(jumping: fragment != nil && pages.shownPath == path)
    }

    func back() {
        move(back: true)
    }

    func forward() {
        move(back: false)
    }

    private func move(back: Bool) {
        saveScroll()
        let skipped = history.prune(back: back) { !exists($0) }
        notice = skipped ? "That page is gone." : nil
        if (back ? history.back() : history.forward()) != nil {
            showCurrent()
        }
    }

    private func exists(_ place: Place) -> Bool {
        guard let copy = copy, !place.path.hasPrefix("/") else { return true }
        return FileManager.default.fileExists(atPath: copy.appendingPathComponent(place.path).path)
    }

    private func text(of path: String) -> Data? {
        copy.flatMap { try? Data(contentsOf: $0.appendingPathComponent(path)) }
    }

    private func showCurrent(jumping: Bool = false) {
        guard folder != nil, let place = history.current else { return }
        if place.path != pages.shownPath {
            shownText = text(of: place.path)
            pageChanged = false
        }
        pages.show(place, jumping: jumping)
        remember(place)
    }

    /// Loads the changed page, at the same place.
    func showChanged() {
        saveScroll()
        guard let place = history.current else { return }
        shownText = text(of: place.path)
        pageChanged = false
        pages.reload(place)
    }

    /// Keeps the place on the page, for back and for the next start.
    func saveScroll() {
        guard let current = history.current, current.path == pages.shownPath, let scroll = pages.place else { return }
        history.updateScroll(scroll)
        if let place = history.current {
            remember(place)
        }
    }

    private func remember(_ place: Place) {
        guard open != nil, entry?.place != place else { return }
        change { folders in
            if let index = folders.firstIndex(where: { $0.id == open }) {
                folders[index].place = place
            }
        }
    }
}

/// What an opening folder is waiting for.
enum OpeningStage: Equatable {
    case finding
    case reading(folders: Int)
    case copying(pages: Int)

    var text: String {
        switch self {
        case .finding: return "Finding the folder…"
        case .reading(let folders): return folders > 0 ? "Reading the folder… \(folders) folders" : "Reading the folder…"
        case .copying(let pages): return pages > 0 ? "Copying… \(pages) pages" : "Copying…"
        }
    }
}

/// Lets only the first of two racing answers through.
private final class Once: @unchecked Sendable {
    private let lock = NSLock()
    private var done = false

    func claim() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        if done { return false }
        done = true
        return true
    }
}

/// When a copy last reported.
private final class Heard: @unchecked Sendable {
    private let lock = NSLock()
    private var last = Date()
    private var heardBack = false

    func now(_ report: FolderMirror.Report) {
        lock.lock()
        last = Date()
        if report.folders > 0 || report.phase != .listing { heardBack = true }
        lock.unlock()
    }

    /// The share has answered: it listed a folder.
    var answered: Bool {
        lock.lock()
        defer { lock.unlock() }
        return heardBack
    }

    var silence: TimeInterval {
        lock.lock()
        defer { lock.unlock() }
        return Date().timeIntervalSince(last)
    }
}
