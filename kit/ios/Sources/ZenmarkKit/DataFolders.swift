import CryptoKit
import Foundation

/// Where an app keeps its own files: all of them under Application Support/<app id>/,
/// so that two apps never share a copy, engine data or a recording.
struct DataFolders: Sendable {
    let app: String

    static var current: DataFolders { DataFolders(app: Engine.info.app) }

    /// Where the copy of a picked folder lives. The last component keeps the folder's name.
    /// The copy itself creates it.
    func mirror(for source: URL) throws -> URL {
        let digest = SHA256.hash(data: Data(source.standardizedFileURL.path.utf8))
        let id = digest.prefix(8).map { String(format: "%02x", $0) }.joined()
        return try root().appendingPathComponent("Mirrors", isDirectory: true)
            .appendingPathComponent(id, isDirectory: true)
            .appendingPathComponent(source.lastPathComponent, isDirectory: true)
    }

    /// The data of plugins and layouts.
    func engine() throws -> URL {
        try make("Engine", protection: .complete)
    }

    /// The demo's path changes with every install, so its copy has a fixed place.
    func demo() throws -> URL {
        try make("Demo/demo", protection: .complete)
    }

    /// "Unless open" lets a recording go on writing when the phone locks.
    func recordings() throws -> URL {
        try make("Recordings", protection: .completeUnlessOpen)
    }

    private func root() throws -> URL {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let root = support.appendingPathComponent(app, isDirectory: true)
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        return root
    }

    private func make(_ path: String, protection: FileProtectionType) throws -> URL {
        let folder = try root().appendingPathComponent(path, isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true,
                                                attributes: [.protectionKey: protection])
        return folder
    }
}
