import Foundation

/// A folder the user opened: the bookmark that keeps the right to read it, and where they were.
struct RecentFolder: Codable, Identifiable, Equatable, Sendable {
    let id: UUID
    var name: String
    /// The folder's path when it was picked. The copy's place comes from it.
    var path: String
    var bookmark: Data
    var place: Place?
    /// When a copy was last brought fully up to date; nil until there is one.
    var syncedAt: Date?

    /// The folder itself, or nil when it can't be reached. It may block on a server share.
    static func resolve(_ bookmark: Data) -> (url: URL, fresh: Data?)? {
        var stale = false
        guard let url = try? URL(resolvingBookmarkData: bookmark, options: [], relativeTo: nil,
                                 bookmarkDataIsStale: &stale) else { return nil }
        return (url, stale ? try? bookmarkData(of: url) : nil)
    }

    static func bookmarkData(of folder: URL) throws -> Data {
        let scoped = folder.startAccessingSecurityScopedResource()
        defer { if scoped { folder.stopAccessingSecurityScopedResource() } }
        // On iOS a bookmark of a picked URL carries its security scope; there is no option for it.
        return try folder.bookmarkData(options: [], includingResourceValuesForKeys: nil, relativeTo: nil)
    }
}

/// Remembers across restarts: the last five folders, newest first, and which of them is open.
struct BookmarkStore {
    static let limit = 5

    var defaults: UserDefaults = .standard

    func load() -> (folders: [RecentFolder], current: UUID?) {
        if let data = defaults.data(forKey: "recentFolders"),
           let folders = try? JSONDecoder().decode([RecentFolder].self, from: data) {
            return (folders, defaults.string(forKey: "currentFolder").flatMap(UUID.init))
        }
        // The one folder an earlier build remembered.
        guard let bookmark = defaults.data(forKey: "folderBookmark"),
              let found = RecentFolder.resolve(bookmark) else { return ([], nil) }
        let old = RecentFolder(id: UUID(), name: found.url.lastPathComponent, path: found.url.path,
                               bookmark: found.fresh ?? bookmark)
        save([old], current: old.id)
        defaults.removeObject(forKey: "folderBookmark")
        return ([old], old.id)
    }

    func save(_ folders: [RecentFolder], current: UUID?) {
        if let data = try? JSONEncoder().encode(folders) {
            defaults.set(data, forKey: "recentFolders")
        }
        defaults.set(current?.uuidString, forKey: "currentFolder")
    }
}
