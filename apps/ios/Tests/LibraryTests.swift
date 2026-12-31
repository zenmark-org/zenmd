import XCTest
@testable import ZenmarkKit

@MainActor
final class LibraryTests: XCTestCase {
    private func titles(_ library: Library) -> [String] { library.rows.map { $0.node.title } }

    func testRestoresLastPlace() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n", "b.md": Fixtures.long("Bee")])
        let first = device.library()
        let screen = Screen(first.pages.host)
        defer { screen.close() }
        await first.pick(source)
        await first.settle()
        first.open("b.md")
        await first.pages.settle()
        first.pages.webView.scrollView.contentOffset.y += 300
        first.saveScroll()
        XCTAssertEqual(first.lastPlace(for: try XCTUnwrap(first.folder))?.path, "b.md")

        let second = device.library()
        let next = Screen(second.pages.host)
        defer { next.close() }
        await second.restore()
        XCTAssertEqual(second.page, "b.md")
        XCTAssertEqual(second.history.current?.scroll ?? 0, 300, accuracy: 2)
        await second.pages.settle()
        let restored = await eventually { abs(second.pages.scroll - 300) < 2 }
        XCTAssertTrue(restored, "scrolled to \(second.pages.scroll)")
    }

    func testRecentFoldersAtMostFive() async throws {
        let device = Device()
        let library = device.library()
        for number in 1...6 {
            await library.pick(try Fixtures.source(["README.md": "# \(number)\n"], name: "folder\(number)"))
            await library.settle()
        }
        XCTAssertEqual(library.recent.map { $0.name },
                       ["folder6", "folder5", "folder4", "folder3", "folder2"])
        await library.openRecent(library.recent[3])
        await library.settle()
        XCTAssertEqual(library.recent.map { $0.name }.first, "folder3")
        XCTAssertEqual(library.folder?.name, "folder3")
        XCTAssertEqual(device.library().recent.count, 5)
    }

    func testCloseForgets() async throws {
        let device = Device()
        let library = device.library()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        await library.pick(source)
        await library.settle()
        let copy = try device.folders.mirror(for: source)
        XCTAssertTrue(FileManager.default.fileExists(atPath: copy.path))
        library.close()
        XCTAssertEqual(library.state, .none)
        XCTAssertNil(library.folder)
        XCTAssertNil(library.page)
        XCTAssertTrue(library.recent.isEmpty)
        let gone = await eventually { !FileManager.default.fileExists(atPath: copy.path) }
        XCTAssertTrue(gone, "the copy is deleted")
        let next = device.library()
        await next.restore()
        XCTAssertEqual(next.state, .none)
        XCTAssertTrue(next.recent.isEmpty)
    }

    func testOpensCopyBeforeSync() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n\n[Bee](b.md)\n", "b.md": "# Bee\n"])
        let first = device.library()
        await first.pick(source)
        await first.settle()
        first.open("b.md")

        device.gate.close()
        let second = device.library()
        await second.restore()
        XCTAssertEqual(second.page, "b.md")
        XCTAssertTrue(titles(second).contains("Bee"), "\(titles(second))")
        guard case .updating = second.state else {
            device.gate.release()
            return XCTFail("state \(second.state)")
        }
        device.gate.release()
        await second.settle()
        XCTAssertEqual(second.state, .ready)
    }

    func testTreeRefreshedAfterSync() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        let first = device.library()
        await first.pick(source)
        await first.settle()
        try Fixtures.write("# Added\n", to: "added.md", in: source)
        try Fixtures.write("# Home\n\n[Added](added.md)\n", to: "README.md", in: source)

        device.gate.close()
        let second = device.library()
        await second.restore()
        XCTAssertFalse(titles(second).contains("Added"))
        device.gate.release()
        await second.settle()
        XCTAssertTrue(titles(second).contains("Added"), "\(titles(second))")
    }

    func testChangedPageShowsPill() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n\nOld words.\n", "b.md": "# Bee\n"])
        let library = device.library()
        let screen = Screen(library.pages.host)
        defer { screen.close() }
        await library.pick(source)
        await library.settle()
        await library.pages.settle()
        XCTAssertFalse(library.pageChanged)

        try Fixtures.write("# Home\n\nNew words.\n", to: "README.md", in: source)
        let loads = library.pages.loads
        await library.refresh()
        await library.settle()
        XCTAssertTrue(library.pageChanged)
        XCTAssertEqual(library.pages.loads, loads, "the page does not reload by itself")
        library.showChanged()
        await library.pages.settle()
        XCTAssertFalse(library.pageChanged)
        let text = try await library.pages.webView.evaluateJavaScript("document.body.innerText") as? String
        XCTAssertTrue(text?.contains("New words.") == true, text ?? "")
    }

    func testDeletedPageIsGone() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n", "b.md": "# Bee\n", "c.md": "# Sea\n"])
        let library = device.library()
        await library.pick(source)
        await library.settle()
        library.open("b.md")
        library.open("c.md")
        try FileManager.default.removeItem(at: source.appendingPathComponent("b.md"))
        await library.refresh()
        await library.settle()
        library.back()
        XCTAssertEqual(library.page, "README.md")
        XCTAssertEqual(library.notice, "That page is gone.")
    }

    func testUnreachableOpensCopy() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        let first = device.library()
        await first.pick(source)
        await first.settle()
        try FileManager.default.removeItem(at: source)

        let second = device.library()
        await second.restore()
        await second.settle()
        XCTAssertEqual(second.page, "README.md")
        XCTAssertFalse(second.rows.isEmpty)
        guard case .unreachable(let date) = second.state else { return XCTFail("state \(second.state)") }
        XCTAssertNotNil(date)
        let message = try XCTUnwrap(second.unreachableMessage)
        XCTAssertTrue(message.hasPrefix("Showing the copy from "), message)
        XCTAssertTrue(message.hasSuffix("The folder can't be reached."), message)

        try Fixtures.write("# Home\n", to: "README.md", in: source)
        await second.tryAgain()
        await second.settle()
        XCTAssertEqual(second.state, .ready)
    }

    func testUnreachableWithoutCopy() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        try FileManager.default.removeItem(at: source)
        let library = device.library()
        await library.pick(source)
        await library.settle()
        XCTAssertNil(library.folder)
        XCTAssertEqual(library.state, .unreachable(copyFrom: nil))
        XCTAssertEqual(library.unreachableMessage, "The folder can't be reached.")
    }

    func testReopenAfterCloseKeepsCopy() async throws {
        let device = Device()
        let library = device.library()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        await library.pick(source)
        await library.settle()
        library.close()
        await library.pick(source)
        await library.settle()
        try await Task.sleep(nanoseconds: 500_000_000)
        let copy = try device.folders.mirror(for: source)
        XCTAssertTrue(FileManager.default.fileExists(atPath: copy.appendingPathComponent("README.md").path),
                      "the deletion asked for by Close must not take the new copy")
    }

    func testTryAgainKeepsHistory() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n\n[Bee](b.md)\n", "b.md": "# Bee\n"])
        let library = device.library()
        await library.pick(source)
        await library.settle()
        library.open("b.md")
        try FileManager.default.removeItem(at: source)
        await library.refresh()
        await library.settle()
        guard case .unreachable = library.state else { return XCTFail("state \(library.state)") }
        await library.tryAgain()
        await library.settle()
        XCTAssertEqual(library.page, "b.md")
        XCTAssertTrue(library.history.canGoBack)
    }

    func testFolderShownAfterPages() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n\n![p](p.png) [c](main.py)\n", "b.md": "# Bee\n",
                                          "main.py": "print(1)\n", "p.png": "a picture"])
        let held = DispatchSemaphore(value: 0)
        device.gate.hold = { phase in
            if phase == .referenced { held.wait() }
        }
        let library = device.library()
        let picking = Task { await library.pick(source) }

        let shown = await eventually { library.folder != nil }
        XCTAssertTrue(shown, "the folder shows after the pages")
        XCTAssertTrue(library.rows.contains { $0.node.path == "b.md" }, "\(titles(library))")
        XCTAssertEqual(library.page, "README.md")
        XCTAssertNotEqual(library.state, .ready)
        let copy = try device.folders.mirror(for: source)
        XCTAssertFalse(FileManager.default.fileExists(atPath: copy.appendingPathComponent("main.py").path))

        held.signal()
        await picking.value
        await library.settle()
        XCTAssertEqual(library.state, .ready)
        XCTAssertEqual(library.picturesLeft, 0)
        XCTAssertTrue(FileManager.default.fileExists(atPath: copy.appendingPathComponent("main.py").path))
    }

    func testStagesShown() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n", "a/b.md": "# Bee\n", "a/c/d.md": "# Dee\n"])
        let listing = DispatchSemaphore(value: 0), pages = DispatchSemaphore(value: 0)
        device.gate.hold = { phase in
            if phase == .listing { listing.wait() }
            if phase == .pages { pages.wait() }
        }
        let library = device.library()
        XCTAssertEqual(OpeningStage.finding.text, "Finding the folder…")
        let picking = Task { await library.pick(source) }
        let reading = await eventually { if case .reading = library.stage { return true } else { return false } }
        XCTAssertTrue(reading, "stage \(library.stage)")
        listing.signal()
        let counted = await eventually { library.stage == .copying(pages: 0) || library.stage == .reading(folders: 3) }
        XCTAssertTrue(counted, "stage \(library.stage)")
        pages.signal()
        await picking.value
        await library.settle()
        XCTAssertEqual(library.state, .ready)
        XCTAssertEqual(OpeningStage.reading(folders: 3).text, "Reading the folder… 3 folders")
        XCTAssertEqual(OpeningStage.copying(pages: 2).text, "Copying… 2 pages")
    }

    func testSilentFolderTimesOut() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n"])
        let stuck = DispatchSemaphore(value: 0)
        device.gate.hold = { phase in
            if phase == .listing { stuck.wait() }
        }
        let saved = Library.patience
        Library.patience = 1
        defer { Library.patience = saved; stuck.signal() }
        let library = device.library()
        let started = Date()
        await library.pick(source)
        let out = await eventually(6) { library.state == .unreachable(copyFrom: nil) }
        XCTAssertTrue(out, "state \(library.state)")
        XCTAssertLessThan(Date().timeIntervalSince(started), 6)
        XCTAssertEqual(library.unreachableMessage, "The folder can't be reached.")
    }

    func testSlowFolderAfterAnswerKeepsGoing() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n", "a/b.md": "# Bee\n"])
        let slow = DispatchSemaphore(value: 0)
        device.gate.hold = { phase in
            if phase == .pages { slow.wait() }
        }
        let saved = Library.patience
        Library.patience = 1
        defer { Library.patience = saved }
        let library = device.library()
        let picking = Task { await library.pick(source) }
        try await Task.sleep(nanoseconds: 2_500_000_000)
        XCTAssertNotEqual(library.state, .unreachable(copyFrom: nil), "a share that answered is not out of reach after 2 s")
        slow.signal()
        await picking.value
        await library.settle()
        XCTAssertEqual(library.state, .ready)
    }
}
