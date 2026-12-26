import Foundation
import ZMBridge

struct FolderInfo: Sendable {
    let name: String
    let home: String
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

/// The Go engine behind the C bridge. Every call runs off the main thread, and
/// every pointer the bridge returns is freed with ZMFree.
final class Engine: Sendable {
    static let shared = Engine()

    /// Opening is a barrier: no page is served while the folder changes.
    private let queue = DispatchQueue(label: "org.zenmark.engine", qos: .userInitiated, attributes: .concurrent)

    private func run<T: Sendable>(barrier: Bool = false, _ work: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            queue.async(flags: barrier ? .barrier : []) {
                continuation.resume(returning: work())
            }
        }
    }

    func open(folder: URL, dataFolder: URL) async throws -> FolderInfo {
        let folderPath = folder.path
        let dataPath = dataFolder.path
        let data = await run(barrier: true) { () -> Data in
            let dir = strdup(folderPath)
            let dataDir = strdup(dataPath)
            defer {
                free(dir)
                free(dataDir)
            }
            return Engine.take(ZMOpen(dir, dataDir))
        }
        try Engine.check(data)
        struct Answer: Decodable {
            let name: String?
            let home: String?
        }
        let answer = try JSONDecoder().decode(Answer.self, from: data)
        return FolderInfo(name: answer.name ?? folder.lastPathComponent, home: answer.home ?? "")
    }

    func call(_ method: String, _ arguments: [String: String] = [:]) async throws -> Data {
        let json = String(decoding: try JSONEncoder().encode(arguments), as: UTF8.self)
        let data = await run { () -> Data in
            let name = strdup(method)
            let body = strdup(json)
            defer {
                free(name)
                free(body)
            }
            return Engine.take(ZMCall(name, body))
        }
        try Engine.check(data)
        return data
    }

    func tree() async throws -> [TreeNode] {
        let data = try await call("tree")
        struct Wrapped: Decodable { let tree: [TreeNode] }
        if let nodes = try? JSONDecoder().decode([TreeNode].self, from: data) {
            return nodes
        }
        return try JSONDecoder().decode(Wrapped.self, from: data).tree
    }

    /// Serves a URL path such as "/page/notes/a%20b.md", percent-encoded as in the URL.
    func serve(_ path: String) async -> Served {
        await run { () -> Served in
            let cPath = strdup(path)
            defer { free(cPath) }
            var status: Int32 = 0
            var mime: UnsafeMutablePointer<CChar>? = nil
            var length: Int64 = 0
            let bytes = ZMServe(cPath, &status, &mime, &length)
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

    /// Copies a returned C string and frees it.
    private static func take(_ pointer: UnsafeMutablePointer<CChar>?) -> Data {
        guard let pointer = pointer else { return Data() }
        defer { ZMFree(pointer) }
        return Data(bytes: pointer, count: strlen(pointer))
    }

    private static func check(_ data: Data) throws {
        if data.isEmpty {
            throw EngineError(message: "the engine gave no answer")
        }
        if let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let message = object["error"] as? String, !message.isEmpty {
            throw EngineError(message: message)
        }
    }
}
