import XCTest
@testable import ZenmarkKit

final class MirrorTests: XCTestCase {
    private func makeSource() throws -> URL {
        let source = try Fixtures.temporaryFolder("source")
        try Fixtures.write("# Home\n", to: "README.md", in: source)
        try Fixtures.write("# Deep\n", to: "a/b/deep.md", in: source)
        try Fixtures.write("title: x\n", to: ".zenmd.yml", in: source)
        try Fixtures.write("secret\n", to: ".secret", in: source)
        try Fixtures.write("secret\n", to: ".git/config", in: source)
        let outside = try Fixtures.temporaryFolder("outside")
        try Fixtures.write("outside\n", to: "outside.md", in: outside)
        try FileManager.default.createSymbolicLink(at: source.appendingPathComponent("link.md"),
                                                   withDestinationURL: outside.appendingPathComponent("outside.md"))
        try FileManager.default.createSymbolicLink(at: source.appendingPathComponent("linked"),
                                                   withDestinationURL: outside)
        return source
    }

    private func snapshot(_ folder: URL) throws -> [String: String] {
        var result: [String: String] = [:]
        for path in try FileManager.default.subpathsOfDirectory(atPath: folder.path) {
            let url = folder.appendingPathComponent(path)
            let attributes = try FileManager.default.attributesOfItem(atPath: url.path)
            let modified = (attributes[.modificationDate] as? Date)?.timeIntervalSince1970 ?? 0
            let type = attributes[.type] as? FileAttributeType
            let content = type == .typeRegular ? try String(contentsOf: url, encoding: .utf8) : ""
            result[path] = "\(modified) \(content)"
        }
        return result
    }

    private func exists(_ path: String, in folder: URL) -> Bool {
        FileManager.default.fileExists(atPath: folder.appendingPathComponent(path).path)
    }

    func testCopiesNestedFoldersAndSkipsHiddenAndLinks() throws {
        let source = try makeSource()
        let copy = try Fixtures.temporaryFolder("copy")
        let before = try snapshot(source)

        let report = try FolderMirror.sync(from: source, to: copy)

        XCTAssertEqual(report.copied, 3)
        XCTAssertTrue(report.failed.isEmpty, "\(report.failed)")
        XCTAssertTrue(exists("README.md", in: copy))
        XCTAssertTrue(exists("a/b/deep.md", in: copy))
        XCTAssertTrue(exists(".zenmd.yml", in: copy), "the folder's settings file is needed by the engine")
        XCTAssertFalse(exists(".secret", in: copy))
        XCTAssertFalse(exists(".git", in: copy))
        XCTAssertFalse(exists("link.md", in: copy))
        XCTAssertFalse(exists("linked", in: copy))
        XCTAssertEqual(try snapshot(source), before, "the picked folder must never change")
    }

    func testUpdatesAfterChange() throws {
        let source = try makeSource()
        let copy = try Fixtures.temporaryFolder("copy")
        _ = try FolderMirror.sync(from: source, to: copy)

        XCTAssertEqual(try FolderMirror.sync(from: source, to: copy).copied, 0)

        try Fixtures.write("# Home, changed\n", to: "README.md", in: source)
        try FileManager.default.removeItem(at: source.appendingPathComponent("a"))
        let report = try FolderMirror.sync(from: source, to: copy)

        XCTAssertEqual(report.copied, 1)
        XCTAssertEqual(try String(contentsOf: copy.appendingPathComponent("README.md"), encoding: .utf8), "# Home, changed\n")
        XCTAssertFalse(exists("a", in: copy))
    }

    func testBookmarkRoundTrip() throws {
        let defaults = try XCTUnwrap(UserDefaults(suiteName: "org.zenmark.ios.mirror.tests"))
        defaults.removePersistentDomain(forName: "org.zenmark.ios.mirror.tests")
        let store = BookmarkStore(defaults: defaults)
        XCTAssertTrue(store.load().folders.isEmpty)

        let folder = try makeSource()
        // The one folder an earlier build remembered is still there.
        defaults.set(try RecentFolder.bookmarkData(of: folder), forKey: "folderBookmark")
        let migrated = store.load()
        XCTAssertEqual(migrated.folders.map { $0.name }, ["source"])
        XCTAssertEqual(migrated.current, migrated.folders.first?.id)
        let found = try XCTUnwrap(RecentFolder.resolve(try XCTUnwrap(store.load().folders.first).bookmark))

        XCTAssertEqual(found.url.resolvingSymlinksInPath().path, folder.resolvingSymlinksInPath().path)
    }

    func testProtection() throws {
        let source = try makeSource()
        let copy = try Fixtures.temporaryFolder("copy")
        _ = try FolderMirror.sync(from: source, to: copy)
        let attributes = try FileManager.default.attributesOfItem(atPath: copy.appendingPathComponent("README.md").path)
        guard let protection = attributes[.protectionKey] as? FileProtectionType else {
            throw XCTSkip("this system reports no file protection (the simulator doesn't have it)")
        }
        XCTAssertEqual(protection, .complete)
    }

    /// A folder with a little of everything: pages, data, pictures, code and what is left out.
    private func makeProject() throws -> URL {
        try Fixtures.source([
            ".zenmd.yml": "version: 1\nexport:\n  exclude: [\"private/**\"]\n",
            "README.md": "# Home\n\n![p](img/p.png) [code](src/main.py) [n](private/linked.md)\n",
            "data/parts.yml": "parts: []\n",
            "img/p.png": "a picture",
            "doc.pdf": "a document",
            "src/main.py": "print(1)\n",
            "src/other.c": "int x;\n",
            "private/linked.md": "# Linked\n\n[s](tool.sh) ![q](q.png)\n",
            "private/tool.sh": "true\n",
            "private/q.png": "q",
            "private/unused.md": "# Unused\n",
            "private/unused.png": "u",
            "node_modules/m/README.md": "# No\n",
            "exports/html/a.md": "# No\n",
        ])
    }

    private func files(in folder: URL) throws -> [String] {
        try FileManager.default.subpathsOfDirectory(atPath: folder.path).filter {
            var isDirectory: ObjCBool = false
            FileManager.default.fileExists(atPath: folder.appendingPathComponent($0).path, isDirectory: &isDirectory)
            return !isDirectory.boolValue
        }.sorted()
    }

    private func size(_ path: String, in folder: URL) -> Int? {
        let attributes = try? FileManager.default.attributesOfItem(atPath: folder.appendingPathComponent(path).path)
        return (attributes?[.size] as? NSNumber)?.intValue
    }

    func testStepsInOrder() throws {
        let source = try makeProject()
        let copy = try Fixtures.temporaryFolder("copy")
        let before = try snapshot(source)
        var phases: [FolderMirror.Phase] = []
        var atPages: [String] = []
        var emptyAtPages: Int?
        var atPictures: [String] = []

        let report = try FolderMirror.sync(from: source, to: copy) { report in
            guard phases.last != report.phase else { return }
            phases.append(report.phase)
            if report.phase == .referenced {
                atPages = (try? self.files(in: copy)) ?? []
                emptyAtPages = self.size("img/p.png", in: copy)
            }
            if report.phase == .pictures {
                atPictures = (try? self.files(in: copy)) ?? []
            }
        }

        XCTAssertTrue(report.failed.isEmpty, "\(report.failed)")
        XCTAssertEqual(phases, [.listing, .pages, .referenced, .pictures])
        // The pages, their data and the settings; the pictures only as empty places for them.
        XCTAssertEqual(atPages, [".zenmd.yml", "README.md", "data/parts.yml", "doc.pdf", "img/p.png"])
        XCTAssertEqual(emptyAtPages, 0)
        XCTAssertTrue(atPictures.contains("src/main.py"), "\(atPictures)")
        XCTAssertTrue(atPictures.contains("private/tool.sh"), "a referred page is read too: \(atPictures)")
        XCTAssertEqual(try files(in: copy), [".zenmd.yml", "README.md", "data/parts.yml", "doc.pdf", "img/p.png",
                                              "private/linked.md", "private/q.png", "private/tool.sh", "src/main.py"])
        XCTAssertEqual(size("img/p.png", in: copy), 9)
        XCTAssertEqual(size("private/q.png", in: copy), 1)
        XCTAssertEqual(try snapshot(source), before, "the picked folder must never change")
    }

    func testUpdateRemovesUnneeded() throws {
        let source = try makeProject()
        let copy = try Fixtures.temporaryFolder("copy")
        _ = try FolderMirror.sync(from: source, to: copy)
        XCTAssertEqual(try FolderMirror.sync(from: source, to: copy).copied, 0, "nothing changed")

        try Fixtures.write("# Home\n\n![p](img/p.png)\n", to: "README.md", in: source)
        try FileManager.default.removeItem(at: source.appendingPathComponent("data"))
        try Fixtures.write("version: 1\nexport:\n  exclude: [\"private/**\", \"doc.pdf\"]\n", to: ".zenmd.yml", in: source)
        let report = try FolderMirror.sync(from: source, to: copy)

        XCTAssertEqual(try files(in: copy), [".zenmd.yml", "README.md", "img/p.png"])
        XCTAssertFalse(exists("src", in: copy))
        XCTAssertFalse(exists("private", in: copy))
        XCTAssertGreaterThan(report.removed, 0)
        XCTAssertEqual(report.copied, 2, "only what changed")
    }
}
