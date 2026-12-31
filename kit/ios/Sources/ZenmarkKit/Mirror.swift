import Foundation

/// The phone's own copy of a picked folder. The source is only ever read.
enum FolderMirror {
    struct Report: Sendable {
        var copied = 0
        var unchanged = 0
        var removed = 0
        /// Files that were not on the phone yet when the copy started.
        var downloaded = 0
        var failed: [String] = []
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

    /// Brings destination up to date with source. It blocks while iCloud downloads,
    /// so it must not run on the main thread.
    static func sync(from source: URL, to destination: URL,
                     progress: ((Report) -> Void)? = nil) throws -> Report {
        mark(destination, doomed: false)
        let lock = lock(for: destination)
        lock.lock()
        defer { lock.unlock() }
        let scoped = source.startAccessingSecurityScopedResource()
        defer { if scoped { source.stopAccessingSecurityScopedResource() } }

        var report = Report()
        var coordinationError: NSError?
        var failure: Error?
        // One coordinator for all reads: its own reads never block each other.
        let coordinator = NSFileCoordinator()
        coordinator.coordinate(readingItemAt: source, options: [], error: &coordinationError) { folder in
            do {
                try copy(folder: folder, to: destination, coordinator: coordinator, report: &report, progress: progress)
            } catch {
                failure = error
            }
        }
        if let error = coordinationError { throw error }
        if let error = failure { throw error }
        return report
    }

    private static func copy(folder: URL, to destination: URL, coordinator: NSFileCoordinator,
                             report: inout Report, progress: ((Report) -> Void)?) throws {
        let files = FileManager.default
        try files.createDirectory(at: destination, withIntermediateDirectories: true,
                                  attributes: [.protectionKey: FileProtectionType.complete])
        let keys: [URLResourceKey] = [.isDirectoryKey, .isSymbolicLinkKey]
        let items = try files.contentsOfDirectory(at: folder, includingPropertiesForKeys: keys, options: [])
        var present: Set<String> = []

        for item in items {
            var name = item.lastPathComponent
            var placeholder = false
            // An older iCloud placeholder for "a.md" is ".a.md.icloud".
            if name.hasPrefix("."), name.hasSuffix(".icloud"), name.count > 8 {
                name = String(name.dropFirst().dropLast(7))
                placeholder = true
            }
            let hidden = name.hasPrefix(".")
            let real = placeholder ? folder.appendingPathComponent(name) : item
            let target = destination.appendingPathComponent(name)

            var isDirectory = false
            if !placeholder {
                let values = try item.resourceValues(forKeys: Set(keys))
                if values.isSymbolicLink == true { continue }
                isDirectory = values.isDirectory == true
            }
            if isDirectory {
                if hidden { continue }
                present.insert(name)
                var existing: ObjCBool = false
                if files.fileExists(atPath: target.path, isDirectory: &existing), !existing.boolValue {
                    try files.removeItem(at: target)
                }
                do {
                    try copy(folder: item, to: target, coordinator: coordinator,
                             report: &report, progress: progress)
                } catch {
                    report.failed.append("\(name): \(error.localizedDescription)")
                }
                continue
            }
            if hidden && !keptHidden.contains(name) { continue }
            present.insert(name)
            do {
                try copy(file: real, to: target, placeholder: placeholder,
                         coordinator: coordinator, report: &report)
            } catch {
                report.failed.append("\(name): \(error.localizedDescription)")
            }
            progress?(report)
        }

        for old in try files.contentsOfDirectory(atPath: destination.path) where !present.contains(old) {
            try files.removeItem(at: destination.appendingPathComponent(old))
            report.removed += 1
        }
    }

    private static func copy(file source: URL, to target: URL, placeholder: Bool,
                             coordinator: NSFileCoordinator, report: inout Report) throws {
        let files = FileManager.default
        // Resource values are cached on a URL: ask a fresh one.
        let fresh = URL(fileURLWithPath: source.path)
        let status = try? fresh.resourceValues(forKeys: [.ubiquitousItemDownloadingStatusKey])
        let notHere = placeholder || status?.ubiquitousItemDownloadingStatus == URLUbiquitousItemDownloadingStatus.notDownloaded
        if notHere {
            // Other providers don't support this call; the coordinated read below downloads too.
            try? files.startDownloadingUbiquitousItem(at: source)
        } else if let modified = modificationDate(source), let copied = modificationDate(target),
                  abs(modified.timeIntervalSince(copied)) < 0.01, size(source) == size(target) {
            report.unchanged += 1
            return
        }

        var coordinationError: NSError?
        var failure: Error?
        coordinator.coordinate(readingItemAt: source, options: [], error: &coordinationError) { url in
            do {
                let data = try Data(contentsOf: url)
                // Over the old file in one step: a page may be read while the copy is brought up to date.
                var isDirectory: ObjCBool = false
                if files.fileExists(atPath: target.path, isDirectory: &isDirectory), isDirectory.boolValue {
                    try files.removeItem(at: target)
                }
                try data.write(to: target, options: [.atomic, .completeFileProtection])
                if let modified = modificationDate(url) {
                    try files.setAttributes([.modificationDate: modified], ofItemAtPath: target.path)
                }
            } catch {
                failure = error
            }
        }
        if let error = coordinationError { throw error }
        if let error = failure { throw error }
        report.copied += 1
        if notHere { report.downloaded += 1 }
    }

    private static func modificationDate(_ url: URL) -> Date? {
        (try? FileManager.default.attributesOfItem(atPath: url.path))?[.modificationDate] as? Date
    }

    private static func size(_ url: URL) -> Int? {
        ((try? FileManager.default.attributesOfItem(atPath: url.path))?[.size] as? NSNumber)?.intValue
    }
}
