import Foundation
import ZMBridge

/// What the app's build is made of (engine/session: BuildInfo).
struct BuildInfo: Decodable, Sendable {
    let app: String
    let features: [String]
    let plugins: [String]
    let layouts: [String]

    private enum Keys: String, CodingKey {
        case app, features, plugins, layouts
    }

    init(from decoder: any Decoder) throws {
        let values = try decoder.container(keyedBy: Keys.self)
        app = try values.decode(String.self, forKey: .app)
        // An empty list may arrive as null.
        features = try values.decodeIfPresent([String].self, forKey: .features) ?? []
        plugins = try values.decodeIfPresent([String].self, forKey: .plugins) ?? []
        layouts = try values.decodeIfPresent([String].self, forKey: .layouts) ?? []
    }
}

struct TreeNode: Decodable, Sendable {
    let title: String
    let path: String
    let kind: String
    let children: [TreeNode]?

    var isPage: Bool { kind == "page" }

    /// Every page of the tree, in sidebar order.
    static func pages(_ nodes: [TreeNode]) -> [TreeNode] {
        flatten(nodes).map { $0.node }.filter { $0.isPage }
    }

    static func flatten(_ nodes: [TreeNode], depth: Int = 0) -> [(node: TreeNode, depth: Int)] {
        var result: [(node: TreeNode, depth: Int)] = []
        for node in nodes {
            result.append((node: node, depth: depth))
            result.append(contentsOf: flatten(node.children ?? [], depth: depth + 1))
        }
        return result
    }
}

struct Served: Sendable {
    let status: Int
    let mime: String
    let data: Data
}

struct EngineError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

/// The answer to a search (engine/session/search.go).
struct SearchResult: Decodable, Sendable {
    let pages: [SearchPage]
    let truncated: Bool
}

struct SearchPage: Decodable, Sendable {
    let path: String
    let title: String
    let matches: [SearchMatch]
}

struct SearchMatch: Decodable, Sendable {
    let line: Int
    let text: String
}

/// The answer of "readerFiles" (kit/ios/bridge/readerfiles.go).
struct ReaderFiles: Decodable, Sendable {
    let referenced: [String]
    let excluded: [String]
}

/// The Go engine behind the C bridge. Every call that reads a folder runs off the
/// main thread, and every pointer the bridge returns is freed with ZMFree.
enum Engine {
    /// The app's assembly, from the archive the app links.
    static let info: BuildInfo = {
        let data = Engine.take(ZMInfo())
        guard let info = try? JSONDecoder().decode(BuildInfo.self, from: data) else {
            // An archive that cannot say what it is was built wrong.
            fatalError("the engine gave no build information")
        }
        return info
    }()

    private static let queue = DispatchQueue(label: "org.zenmark.engine", qos: .userInitiated,
                                             attributes: .concurrent)

    static func run<T: Sendable>(_ work: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            queue.async {
                continuation.resume(returning: work())
            }
        }
    }

    /// Opens a folder in a session of its own.
    static func open(folder: URL, dataFolder: URL) async throws -> Folder {
        let answer = await run { () -> Result<Folder, Error> in
            Result { try openNow(folder: folder, dataFolder: dataFolder) }
        }
        return try answer.get()
    }

    /// The same on the calling thread, which must not be the main one.
    static func openNow(folder: URL, dataFolder: URL) throws -> Folder {
        let dir = strdup(folder.path)
        let dataDir = strdup(dataFolder.path)
        defer {
            free(dir)
            free(dataDir)
        }
        let data = Engine.take(ZMOpen(dir, dataDir))
        try check(data)
        struct Answer: Decodable {
            let session: Int64
            let name: String?
            let home: String?
        }
        let answer = try JSONDecoder().decode(Answer.self, from: data)
        return Folder(session: answer.session, name: answer.name ?? folder.lastPathComponent,
                      home: answer.home ?? "")
    }

    /// Copies a returned C string and frees it.
    static func take(_ pointer: UnsafeMutablePointer<CChar>?) -> Data {
        guard let pointer = pointer else { return Data() }
        defer { ZMFree(pointer) }
        return Data(bytes: pointer, count: strlen(pointer))
    }

    static func check(_ data: Data) throws {
        if data.isEmpty {
            throw EngineError(message: "the engine gave no answer")
        }
        if let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let message = object["error"] as? String, !message.isEmpty {
            throw EngineError(message: message)
        }
    }
}

/// An open folder: one session of the engine. It is closed when the last user lets
/// go of it, or by close(). Calls after that fail; they never reach another folder.
final class Folder: @unchecked Sendable {
    let session: Int64
    let name: String
    let home: String

    private let lock = NSLock()
    private var closed = false

    init(session: Int64, name: String, home: String) {
        self.session = session
        self.name = name
        self.home = home
    }

    deinit {
        close()
    }

    func close() {
        lock.lock()
        defer { lock.unlock() }
        if closed { return }
        closed = true
        ZMClose(session)
    }

    // Each closure below holds self, so the folder stays open until the call ends.

    func call(_ method: String, _ arguments: [String: String] = [:]) async throws -> Data {
        let json = try JSONEncoder().encode(arguments)
        let answer = await Engine.run { () -> Result<Data, Error> in
            Result { try self.callNow(method, json) }
        }
        return try answer.get()
    }

    private func callNow(_ method: String, _ arguments: Data) throws -> Data {
        let name = strdup(method)
        let body = strdup(String(decoding: arguments, as: UTF8.self))
        defer {
            free(name)
            free(body)
        }
        let data = Engine.take(ZMCall(session, name, body))
        try Engine.check(data)
        return data
    }

    /// With no paths: what the pages of the copy this folder is refer to. With the source's paths:
    /// only which of them export.exclude leaves out. It blocks: not for the main thread.
    func readerFilesNow(paths: [String]) throws -> ReaderFiles {
        let data = try callNow("readerFiles", JSONEncoder().encode(["paths": paths]))
        return try JSONDecoder().decode(ReaderFiles.self, from: data)
    }

    func tree() async throws -> [TreeNode] {
        let data = try await call("tree")
        struct Wrapped: Decodable { let tree: [TreeNode] }
        if let nodes = try? JSONDecoder().decode([TreeNode].self, from: data) {
            return nodes
        }
        return try JSONDecoder().decode(Wrapped.self, from: data).tree
    }

    func search(_ query: String) async throws -> SearchResult {
        let data = try await call("search", ["query": query])
        return try JSONDecoder().decode(SearchResult.self, from: data)
    }

    /// Serves a URL path such as "/page/notes/a%20b.md", percent-encoded as in the URL.
    func serve(_ path: String) async -> Served {
        await Engine.run { () -> Served in
            let cPath = strdup(path)
            defer { free(cPath) }
            var status: Int32 = 0
            var mime: UnsafeMutablePointer<CChar>? = nil
            var length: Int64 = 0
            let bytes = ZMServe(self.session, cPath, &status, &mime, &length)
            var type = "application/octet-stream"
            if let mime = mime {
                type = String(cString: mime)
                ZMFree(mime)
            }
            var data = Data()
            if let bytes = bytes {
                if length > 0 {
                    data = Data(bytes: bytes, count: Int(length))
                }
                ZMFree(bytes)
            }
            return Served(status: Int(status), mime: type, data: data)
        }
    }
}
