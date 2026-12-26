import CryptoKit
import Foundation

/// Remembers the picked folder across restarts.
struct BookmarkStore {
    var defaults: UserDefaults = .standard
    var key = "folderBookmark"

    func save(_ folder: URL) throws {
        let scoped = folder.startAccessingSecurityScopedResource()
        defer { if scoped { folder.stopAccessingSecurityScopedResource() } }
        // On iOS a bookmark of a picked URL carries its security scope; there is no option for it.
        let data = try folder.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil)
        defaults.set(data, forKey: key)
    }

    /// The saved folder, nil when none was saved.
    func restore() throws -> URL? {
        guard let data = defaults.data(forKey: key) else { return nil }
        var stale = false
        let url = try URL(resolvingBookmarkData: data, options: [], relativeTo: nil, bookmarkDataIsStale: &stale)
        if stale {
            try? save(url)
        }
        return url
    }
}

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

    /// Where the copy of a folder lives. The last component keeps the folder's name.
    static func destination(for source: URL) throws -> URL {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let digest = SHA256.hash(data: Data(source.standardizedFileURL.path.utf8))
        let id = digest.prefix(8).map { String(format: "%02x", $0) }.joined()
        return support.appendingPathComponent("Mirrors", isDirectory: true)
            .appendingPathComponent(id, isDirectory: true)
            .appendingPathComponent(source.lastPathComponent, isDirectory: true)
    }

    /// Brings destination up to date with source. It blocks while iCloud downloads,
    /// so it must not run on the main thread.
    static func sync(from source: URL, to destination: URL,
                     progress: ((Report) -> Void)? = nil) throws -> Report {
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
                if files.fileExists(atPath: target.path) {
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
