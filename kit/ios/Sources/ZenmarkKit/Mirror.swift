import Foundation

/// The phone's own copy of a picked folder. The source is only ever read.
enum FolderMirror {
    /// The steps of a copy. The folder can be shown once the first is done.
    enum Phase: Int, Sendable {
        /// Listing the source's folders, before anything is copied.
        case listing = 0
        /// Pages, the data their blocks read and the folder's settings.
        case pages = 1
        /// The other files pages refer to.
        case referenced
        /// Pictures and documents.
        case pictures
    }

    struct Report: Sendable {
        var copied = 0
        var unchanged = 0
        var removed = 0
        /// Files that were not on the phone yet when the copy started.
        var downloaded = 0
        var failed: [String] = []
        var phase = Phase.pages
        /// Folders of the source listed so far.
        var folders = 0
        /// Pages seen to, copied or not.
        var pages = 0
        /// Pictures and documents still to be copied.
        var picturesLeft = 0
        /// Files that came after the pages could be shown and change how a page looks.
        var late = 0
        /// The picture or document copied since the last report.
        var arrived: String?
    }

    /// Hidden files are skipped, except the folder's settings, which the engine needs.
    private static let keptHidden: Set<String> = [".zenmd.yml", ".zen.yml", ".zen-templates.yml"]

    /// Two windows may open the same folder: one copy of it runs at a time. Each copy has its
    /// own lock, so that a server that hangs holds up no other folder.
    private static let locks = NSLock()
    private static var copying: [String: NSLock] = [:]
    /// Copies to be deleted; a sync asked for after that keeps its copy.
    private static var doomed: Set<String> = []

    private static func mark(_ destination: URL, doomed: Bool) {
        locks.lock()
        defer { locks.unlock() }
        let key = destination.standardizedFileURL.path
        if doomed {
            self.doomed.insert(key)
        } else {
            self.doomed.remove(key)
        }
    }

    private static func isDoomed(_ destination: URL) -> Bool {
        locks.lock()
        defer { locks.unlock() }
        return doomed.contains(destination.standardizedFileURL.path)
    }

    private static func lock(for destination: URL) -> NSLock {
        locks.lock()
        defer { locks.unlock() }
        let key = destination.standardizedFileURL.path
        if let lock = copying[key] { return lock }
        let lock = NSLock()
        copying[key] = lock
        return lock
    }

    /// Deletes a copy, after any sync of it has ended.
    static func remove(_ destination: URL) {
        mark(destination, doomed: true)
        DispatchQueue.global(qos: .utility).async {
            let lock = lock(for: destination)
            lock.lock()
            defer { lock.unlock() }
            guard isDoomed(destination) else { return }
            mark(destination, doomed: false)
            try? FileManager.default.removeItem(at: destination.deletingLastPathComponent())
        }
    }

    /// The files a reader needs by their extension (engine/readerfiles has the same rule). Others are
    /// copied only when a page refers to them.
    private static let pageExtensions: Set<String> = ["md", "markdown"]
    private static let dataExtensions: Set<String> = ["yml", "yaml", "csv", "tsv", "json", "lini", "mmd"]
    private static let pictureExtensions: Set<String> = ["png", "jpg", "jpeg", "gif", "webp", "svg", "avif", "heic", "pdf"]

    private static func wanted(_ name: String) -> Phase? {
        if keptHidden.contains(name) { return .pages }
        let ext = (name as NSString).pathExtension.lowercased()
        if pageExtensions.contains(ext) || dataExtensions.contains(ext) { return .pages }
        return pictureExtensions.contains(ext) ? .pictures : nil
    }

    /// Folders that are left out, with all in them.
    private static func skips(folder name: String, atRoot: Bool) -> Bool {
        name.hasPrefix(".") || name == "node_modules" || name == "vendor" || (atRoot && name == "exports")
    }

    /// A file of the source, as its folder's listing told it.
    private struct Entry {
        let path: String
        let url: URL
        /// An older iCloud placeholder stands for it.
        let placeholder: Bool
        let notDownloaded: Bool
        let size: Int?
        let modified: Date?

        var name: String { (path as NSString).lastPathComponent }
        var isPage: Bool { FolderMirror.pageExtensions.contains((name as NSString).pathExtension.lowercased()) }
        var phase: Phase? { FolderMirror.wanted(name) }
    }

    private struct Listing {
        var files: [String: Entry] = [:]
        /// Folders that could not be listed: what the copy has of them stays.
        var unread: [String] = []
    }

    /// Brings destination up to date with source, in steps: pages first, then what they refer to, then
    /// pictures. It blocks while files come from a server or iCloud, so it must not run on the main thread.
    /// The source is walked once; a file of it is only read to be copied.
    static func sync(from source: URL, to destination: URL, dataFolder: URL? = nil,
                     progress: ((Report) -> Void)? = nil) throws -> Report {
        mark(destination, doomed: false)
        let lock = lock(for: destination)
        // A copy that hangs on a server must not hold up the next try for ever.
        guard lock.lock(before: Date(timeIntervalSinceNow: 30)) else { throw Busy() }
        defer { lock.unlock() }
        let scoped = source.startAccessingSecurityScopedResource()
        defer { if scoped { source.stopAccessingSecurityScopedResource() } }

        let engineData = try dataFolder ?? DataFolders.current.engine()
        var report = Report()
        var coordinationError: NSError?
        var failure: Error?
        // One coordinator for all reads: its own reads never block each other.
        let coordinator = NSFileCoordinator()
        coordinator.coordinate(readingItemAt: source, options: [], error: &coordinationError) { folder in
            do {
                var run = Run(destination: destination, coordinator: coordinator, progress: progress)
                defer { report = run.report }
                try run.copy(folder: folder, engineData: engineData)
            } catch {
                failure = error
            }
        }
        if let error = coordinationError { throw error }
        if let error = failure { throw error }
        return report
    }

    /// A copy of the same folder is still waiting on the server.
    struct Busy: LocalizedError {
        var errorDescription: String? { "The folder is still busy from the last try." }
    }

    private static func list(_ folder: URL, prefix: String, into listing: inout Listing,
                             listed: () -> Void) throws {
        let keys: Set<URLResourceKey> = [.isDirectoryKey, .isSymbolicLinkKey, .fileSizeKey,
                                         .contentModificationDateKey, .ubiquitousItemDownloadingStatusKey]
        let items = try FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: Array(keys),
                                                                options: [])
        listed()
        for item in items {
            var name = item.lastPathComponent
            var placeholder = false
            // An older iCloud placeholder for "a.md" is ".a.md.icloud".
            if name.hasPrefix("."), name.hasSuffix(".icloud"), name.count > 8 {
                name = String(name.dropFirst().dropLast(7))
                placeholder = true
            }
            let path = prefix + name
            // The listing fetched these: no further call to the source.
            let values = try? item.resourceValues(forKeys: keys)
            if !placeholder {
                if values?.isSymbolicLink == true { continue }
                if values?.isDirectory == true {
                    if skips(folder: name, atRoot: prefix.isEmpty) { continue }
                    do {
                        try list(item, prefix: path + "/", into: &listing, listed: listed)
                    } catch {
                        listing.unread.append(path + "/")
                    }
                    continue
                }
            }
            if name.hasPrefix(".") && !keptHidden.contains(name) { continue }
            listing.files[path] = Entry(
                path: path, url: placeholder ? folder.appendingPathComponent(name) : item, placeholder: placeholder,
                notDownloaded: placeholder || values?.ubiquitousItemDownloadingStatus == URLUbiquitousItemDownloadingStatus.notDownloaded,
                size: placeholder ? nil : values?.fileSize,
                modified: placeholder ? nil : values?.contentModificationDate)
        }
    }

    /// One copy of a folder.
    private struct Run {
        let destination: URL
        let coordinator: NSFileCoordinator
        let progress: ((Report) -> Void)?
        var report = Report()
        /// Files already brought up to date.
        private var done: Set<String> = []

        init(destination: URL, coordinator: NSFileCoordinator, progress: ((Report) -> Void)?) {
            self.destination = destination
            self.coordinator = coordinator
            self.progress = progress
        }

        mutating func copy(folder: URL, engineData: URL) throws {
            try FileManager.default.createDirectory(at: destination, withIntermediateDirectories: true,
                                                    attributes: [.protectionKey: FileProtectionType.complete])
            var listing = Listing()
            report.phase = .listing
            tell()
            let progress = self.progress
            var listed = report
            try FolderMirror.list(folder, prefix: "", into: &listing) {
                listed.folders += 1
                progress?(listed)
            }
            report.folders = listed.folders
            report.failed += listing.unread.map { "\($0): the folder cannot be listed" }
            let files = listing.files.values.sorted { $0.path < $1.path }

            // What is gone from the source goes first, so that it refers to nothing any more.
            try prune(keeping: Set(listing.files.keys), unread: listing.unread)

            // The settings before anything else: they say what is left out.
            for entry in files where FolderMirror.keptHidden.contains(entry.name) {
                bring(entry)
            }
            // The engine reads the copy, never the source.
            var engine: Folder?
            var excluded: Set<String> = []
            do {
                let opened = try Engine.openNow(folder: destination, dataFolder: engineData)
                excluded = Set(try opened.readerFilesNow(paths: files.map { $0.path }).excluded)
                engine = opened
            } catch {
                report.failed.append("the list of files: \(error.localizedDescription)")
            }
            defer { engine?.close() }

            report.phase = .pages
            tell()
            for entry in files where entry.phase == .pages && !excluded.contains(entry.path) {
                try stopIfDeleted()
                bring(entry)
                if entry.isPage { report.pages += 1 }
                tell()
            }
            // An empty file holds the place of each picture, so that a page shows a box for it.
            for entry in files where entry.phase == .pictures && !excluded.contains(entry.path) {
                hold(entry)
            }

            report.phase = .referenced
            tell()
            var referred: Set<String> = []
            var known = engine != nil
            // A page that is copied because it is referred to may refer to more.
            for _ in 0..<10 {
                guard let opened = engine else { break }
                var more = false
                do {
                    for path in try opened.readerFilesNow(paths: []).referenced {
                        // Swift compares names as the file system may have spelled them.
                        guard let entry = listing.files[path] else { continue }
                        referred.insert(entry.path)
                        if done.contains(entry.path) || entry.phase == .pictures { continue }
                        try stopIfDeleted()
                        bring(entry)
                        report.late += 1
                        more = more || entry.isPage
                        tell()
                    }
                } catch is CancellationError {
                    throw CancellationError()
                } catch {
                    report.failed.append("the list of files: \(error.localizedDescription)")
                    known = false
                    break
                }
                if !more { break }
            }

            let pictures = files.filter {
                $0.phase == .pictures && (!excluded.contains($0.path) || referred.contains($0.path))
            }
            for entry in pictures where excluded.contains(entry.path) {
                if hold(entry) { report.late += 1 }
            }
            let waiting = pictures.filter { !isCurrent($0) }
            report.unchanged += pictures.count - waiting.count
            report.picturesLeft = waiting.count
            report.phase = .pictures
            tell()
            for entry in waiting {
                try stopIfDeleted()
                let arrived = bring(entry)
                report.picturesLeft -= 1
                report.arrived = arrived ? entry.path : nil
                tell()
                report.arrived = nil
            }

            // Without the engine's list, nothing is known to be unneeded.
            if known {
                var needed = referred
                for entry in files where entry.phase != nil && !excluded.contains(entry.path) {
                    needed.insert(entry.path)
                }
                needed.formUnion(files.filter { FolderMirror.keptHidden.contains($0.name) }.map { $0.path })
                try prune(keeping: needed, unread: listing.unread)
            }
        }

        private func tell() {
            progress?(report)
        }

        private func stopIfDeleted() throws {
            if FolderMirror.isDoomed(destination) { throw CancellationError() }
        }

        private func target(_ entry: Entry) -> URL {
            destination.appendingPathComponent(entry.path)
        }

        private func isCurrent(_ entry: Entry) -> Bool {
            if entry.notDownloaded { return false }
            let target = target(entry)
            guard let modified = entry.modified, let copied = FolderMirror.modificationDate(target) else { return false }
            return abs(modified.timeIntervalSince(copied)) < 0.01 && entry.size == FolderMirror.size(target)
        }

        /// Makes the folders down to the file; a file that stands where a folder must be goes.
        private func makeParents(of path: String) throws {
            let files = FileManager.default
            var folder = destination
            for part in path.split(separator: "/").dropLast() {
                folder = folder.appendingPathComponent(String(part), isDirectory: true)
                var isDirectory: ObjCBool = false
                if files.fileExists(atPath: folder.path, isDirectory: &isDirectory) {
                    if isDirectory.boolValue { continue }
                    try files.removeItem(at: folder)
                }
                try files.createDirectory(at: folder, withIntermediateDirectories: false,
                                          attributes: [.protectionKey: FileProtectionType.complete])
            }
        }

        /// Creates the empty file of a picture the copy does not have yet. True when it did.
        @discardableResult
        private func hold(_ entry: Entry) -> Bool {
            let target = target(entry)
            var isDirectory: ObjCBool = false
            let exists = FileManager.default.fileExists(atPath: target.path, isDirectory: &isDirectory)
            if exists && !isDirectory.boolValue { return false }
            do {
                try makeParents(of: entry.path)
                if exists { try FileManager.default.removeItem(at: target) }
                try Data().write(to: target, options: [.completeFileProtection])
                return true
            } catch {
                // The copy of the file will say what is wrong.
                return false
            }
        }

        /// Copies a file unless the copy is current. False when it could not be.
        @discardableResult
        private mutating func bring(_ entry: Entry) -> Bool {
            if !done.insert(entry.path).inserted { return true }
            do {
                if isCurrent(entry) {
                    report.unchanged += 1
                    return true
                }
                try makeParents(of: entry.path)
                try read(entry)
                report.copied += 1
                if entry.notDownloaded { report.downloaded += 1 }
                return true
            } catch {
                report.failed.append("\(entry.path): \(error.localizedDescription)")
                return false
            }
        }

        private func read(_ entry: Entry) throws {
            let files = FileManager.default
            let target = target(entry)
            if entry.notDownloaded {
                // Other providers don't support this call; the coordinated read below downloads too.
                try? files.startDownloadingUbiquitousItem(at: entry.url)
            }
            var coordinationError: NSError?
            var failure: Error?
            coordinator.coordinate(readingItemAt: entry.url, options: [], error: &coordinationError) { url in
                do {
                    let data = try Data(contentsOf: url)
                    // Over the old file in one step: a page may be read while the copy is brought up to date.
                    var isDirectory: ObjCBool = false
                    if files.fileExists(atPath: target.path, isDirectory: &isDirectory), isDirectory.boolValue {
                        try files.removeItem(at: target)
                    }
                    try data.write(to: target, options: [.atomic, .completeFileProtection])
                    // The listing's date: should the file change meanwhile, the next copy sees it.
                    if let modified = entry.modified ?? FolderMirror.modificationDate(url) {
                        try files.setAttributes([.modificationDate: modified], ofItemAtPath: target.path)
                    }
                } catch {
                    failure = error
                }
            }
            if let error = coordinationError { throw error }
            if let error = failure { throw error }
        }

        /// Removes the copy's files that are not in keeping, and the folders left empty.
        private mutating func prune(keeping: Set<String>, unread: [String]) throws {
            report.removed += try FolderMirror.prune(destination, prefix: "", keeping: keeping, unread: unread)
        }
    }

    private static func prune(_ folder: URL, prefix: String, keeping: Set<String>, unread: [String]) throws -> Int {
        let files = FileManager.default
        var removed = 0
        for name in try files.contentsOfDirectory(atPath: folder.path) {
            let path = prefix + name
            let item = folder.appendingPathComponent(name)
            var isDirectory: ObjCBool = false
            guard files.fileExists(atPath: item.path, isDirectory: &isDirectory) else { continue }
            if isDirectory.boolValue {
                if unread.contains(path + "/") { continue }
                removed += try prune(item, prefix: path + "/", keeping: keeping, unread: unread)
                if try files.contentsOfDirectory(atPath: item.path).isEmpty {
                    try files.removeItem(at: item)
                }
            } else if !keeping.contains(path) {
                try files.removeItem(at: item)
                removed += 1
            }
        }
        return removed
    }

    private static func modificationDate(_ url: URL) -> Date? {
        (try? FileManager.default.attributesOfItem(atPath: url.path))?[.modificationDate] as? Date
    }

    private static func size(_ url: URL) -> Int? {
        ((try? FileManager.default.attributesOfItem(atPath: url.path))?[.size] as? NSNumber)?.intValue
    }
}
