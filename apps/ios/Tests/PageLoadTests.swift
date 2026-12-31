import XCTest
@testable import ZenmarkKit

@MainActor
final class PageLoadTests: XCTestCase {
    /// A page of about 50 KB that mixes what real pages mix.
    static func mixedPage() -> String {
        var text = "# A long page\n\n"
        var section = 0
        while text.utf8.count < 50 * 1024 {
            section += 1
            text += """
            ## Section \(section)

            Bleed the radiator with the key, then check the pressure on the gauge. A **bold** word, an *italic* one,
            `inline code`, a [link](https://example.com) and a little maths $a^2 + b^2 = c^2$.

            - first item of section \(section)
            - second item with more words to wrap over two lines on a narrow screen
            - [ ] a task

            | Room | Valve | Turns |
            |---|---|---|
            | Hall | left | 2 |
            | Back bedroom | right | 3 |

            ```go
            func main() { fmt.Println("section \(section)") }
            ```

            > A quotation that runs for a sentence or two. It ends here.


            """
        }
        return text
    }

    func testFiftyKilobytePageLoadTime() async throws {
        let page = PageLoadTests.mixedPage()
        let folder = try await Fixtures.open(["long.md": page])
        var finish: [Int] = []
        var paint: [Int] = []
        for _ in 0..<5 {
            let harness = WebHarness(folder: folder)
            let start = CFAbsoluteTimeGetCurrent()
            finish.append(try await harness.load(page: "long.md"))
            let end = Date().addingTimeInterval(10)
            while harness.paintedAt == 0 && Date() < end {
                try await Task.sleep(nanoseconds: 20_000_000)
            }
            XCTAssertGreaterThan(harness.paintedAt, 0, "the page never painted")
            if harness.paintedAt > 0 {
                paint.append(Int((harness.paintedAt - start) * 1000))
            }
            let shown = await harness.wait(for: "document.body.innerText.indexOf('Section 2') >= 0", seconds: 5)
            XCTAssertTrue(shown)
            if !harness.scriptErrors.isEmpty {
                trial("page_script_errors", harness.scriptErrors.joined(separator: " | "))
            }
            harness.close()
        }
        trial("page_bytes", page.utf8.count)
        trial("page_didfinish_ms_median", finish.sorted()[finish.count / 2])
        if !paint.isEmpty {
            trial("page_paint_ms_median", paint.sorted()[paint.count / 2])
        }
    }

    private func assertFigure(block: String, selector: String, name: String) async throws {
        let folder = try await Fixtures.open(["figure.md": "# Figure\n\n```\(name)\n\(block)\n```\n"])
        let harness = WebHarness(folder: folder)
        defer { harness.close() }
        _ = try await harness.load(page: "figure.md")
        let start = CFAbsoluteTimeGetCurrent()
        let drawn = await harness.wait(for: "document.querySelector('\(selector)')", seconds: 20)
        let errors = harness.scriptErrors.joined(separator: " | ")
        let shown = try? await harness.webView.evaluateJavaScript(
            "Array.from(document.querySelectorAll('.zen-plugin-error'), function (e) { return e.textContent; }).join(' | ')") as? String
        trial("\(name)_drawn", drawn)
        if drawn { trial("\(name)_draw_ms", milliseconds(since: start)) }
        if !errors.isEmpty { trial("\(name)_script_errors", errors) }
        XCTAssertTrue(drawn, "no svg; page errors: \(shown ?? ""); script errors: \(errors)")
    }

    func testLiniFigureDraws() async throws {
        try XCTSkipUnless(Engine.info.plugins.contains("lini"), "this app has no lini plugin")
        try await assertFigure(block: "|box#a| \"Open\"\n|box#b| \"Read\"\na -> b", selector: ".zen-lini .zen-lini-svg svg", name: "lini")
    }

    func testMermaidFigureDraws() async throws {
        try XCTSkipUnless(Engine.info.plugins.contains("diagram"), "this app has no diagram plugin")
        try await assertFigure(block: "graph LR; Page --> Layout --> Reader", selector: ".zen-diagram .zen-diagram-svg svg", name: "mermaid")
    }

    // The window's own web view (app/ipad-reader).

    private func window(_ files: [String: String]) async throws -> (Device, Library, Screen) {
        let device = Device()
        let library = device.library()
        let screen = Screen(library.pages.host)
        await library.pick(try Fixtures.source(files))
        await library.settle()
        await library.pages.settle()
        return (device, library, screen)
    }

    private func click(_ selector: String, in library: Library) async throws {
        _ = try await library.pages.webView.evaluateJavaScript("document.querySelector('\(selector)').click()")
    }

    func testOneWebViewPerWindow() async throws {
        let (_, library, screen) = try await window(["README.md": "# Home\n", "b.md": "# Bee\n"])
        defer { screen.close() }
        let webView = library.pages.webView
        library.open("b.md")
        await library.pages.settle()
        library.back()
        await library.pages.settle()
        XCTAssertTrue(library.pages.webView === webView)
        XCTAssertEqual(webView.url?.path, "/page/README.md")
        XCTAssertTrue(Device().library().pages.webView !== webView)
    }

    func testLinkAddsToHistory() async throws {
        let (_, library, screen) = try await window([
            "README.md": "# Home\n\n[Bee](b.md)\n\n[Down](#down)\n\n" + Fixtures.long("Filler") + "## Down\n",
            "b.md": "# Bee\n",
        ])
        defer { screen.close() }
        try await click("a[href$=\"#down\"]", in: library)
        var ok = await eventually { library.history.current?.fragment == "down" }
        XCTAssertTrue(ok, "a jump within the page is history: \(String(describing: library.history.current))")
        ok = await eventually { library.pages.scroll > 100 }
        XCTAssertTrue(ok, "it scrolled: \(library.pages.scroll)")
        library.back()
        ok = await eventually { library.pages.scroll < 2 }
        XCTAssertTrue(ok, "back returns to the place left: \(library.pages.scroll)")
        try await click("a[href*=\"b.md\"]", in: library)
        ok = await eventually { library.page == "b.md" }
        XCTAssertTrue(ok)
        await library.pages.settle()
        XCTAssertEqual(library.pages.webView.url?.path, "/page/b.md")
        XCTAssertEqual(library.title, "Bee")
        XCTAssertTrue(library.history.canGoBack)
        XCTAssertFalse(library.history.canGoForward)
    }

    func testOutsideLinkAsks() async throws {
        let (_, library, screen) = try await window(["README.md": "# Home\n\n[Out](https://example.com/x)\n"])
        defer { screen.close() }
        try await click("a[href^=\"https:\"]", in: library)
        let asked = await eventually { library.pages.outsideLink != nil }
        XCTAssertTrue(asked)
        XCTAssertEqual(library.pages.outsideLink?.absoluteString, "https://example.com/x")
        XCTAssertEqual(library.pages.webView.url?.path, "/page/README.md")
        XCTAssertFalse(library.history.canGoBack)
        library.pages.outsideLink = nil
        _ = try await library.pages.webView.evaluateJavaScript("location.href = 'tel:123'")
        try await Task.sleep(nanoseconds: 300_000_000)
        XCTAssertNil(library.pages.outsideLink, "other schemes are dropped")
    }

    func testLinkToAFileOfTheFolder() async throws {
        let (_, library, screen) = try await window(["README.md": "# Home\n\n[Notes](notes.txt)\n",
                                                     "notes.txt": "plain words\n"])
        defer { screen.close() }
        try await click("article a", in: library)
        let went = await eventually { library.history.canGoBack }
        XCTAssertTrue(went, "the file shows, with a way back: \(String(describing: library.page))")
        await library.pages.settle()
        library.back()
        await library.pages.settle()
        XCTAssertEqual(library.page, "README.md")
    }

    private func value(_ script: String, in library: Library) async -> Int {
        (try? await library.pages.webView.evaluateJavaScript(script) as? Int) ?? -1
    }

    func testPictureArrivesWithoutReload() async throws {
        let device = Device()
        let source = try Fixtures.source(["README.md": "# Home\n\n![A blue box](p%20q.png)\n\nAfter it.\n"])
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let png = UIGraphicsImageRenderer(size: CGSize(width: 40, height: 30), format: format).pngData { context in
            UIColor.blue.setFill()
            context.fill(CGRect(x: 0, y: 0, width: 40, height: 30))
        }
        try png.write(to: source.appendingPathComponent("p q.png"))
        let held = DispatchSemaphore(value: 0)
        device.gate.hold = { phase in
            if phase == .pictures { held.wait() }
        }
        let library = device.library()
        let screen = Screen(library.pages.host)
        defer { screen.close() }
        let picking = Task { await library.pick(source) }

        _ = await eventually { library.folder != nil }
        await library.pages.settle()
        XCTAssertEqual(library.picturesLeft, 1)
        var boxed = 0
        for _ in 0..<100 where boxed != 1 {
            boxed = await value("document.querySelectorAll('img[data-zen-coming]').length", in: library)
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        XCTAssertEqual(boxed, 1, "a picture on its way is a box with its alt text")
        _ = try await library.pages.webView.evaluateJavaScript("window.stillHere = 1")
        let loads = library.pages.loads

        held.signal()
        await picking.value
        var width = 0
        for _ in 0..<250 where width != 40 {
            width = await value("document.querySelector('img').naturalWidth", in: library)
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        XCTAssertEqual(width, 40, "the picture is in the page")
        boxed = await value("document.querySelectorAll('img[data-zen-coming]').length", in: library)
        XCTAssertEqual(boxed, 0)
        let same = await value("window.stillHere", in: library)
        XCTAssertEqual(same, 1, "the page was not loaded again")
        XCTAssertEqual(library.pages.loads, loads)
    }

    /// The simulator's limits are twice the iPad's targets.
    func testPageUnder300ms() async throws {
        let (_, library, screen) = try await window(["README.md": "# Home\n", "long.md": PageLoadTests.mixedPage()])
        defer { screen.close() }
        var times: [Int] = []
        for _ in 0..<5 {
            library.open("long.md")
            await library.pages.settle()
            times.append(library.pages.lastMilliseconds)
            library.open("README.md")
            await library.pages.settle()
        }
        let median = times.sorted()[times.count / 2]
        trial("reader_page_ms_median", median)
        XCTAssertLessThan(median, 600, "\(times)")
    }

    func testBackUnder150ms() async throws {
        let (_, library, screen) = try await window(["README.md": PageLoadTests.mixedPage(), "b.md": "# Bee\n"])
        defer { screen.close() }
        var times: [Int] = []
        for _ in 0..<5 {
            library.open("b.md")
            await library.pages.settle()
            library.back()
            await library.pages.settle()
            times.append(library.pages.lastMilliseconds)
        }
        let median = times.sorted()[times.count / 2]
        trial("reader_back_ms_median", median)
        XCTAssertLessThan(median, 300, "\(times)")
    }

    /// From a new window with a copy to the last page shown.
    func testColdStartUnder1500ms() async throws {
        let (device, first, screen) = try await window(["README.md": PageLoadTests.mixedPage()])
        screen.close()
        first.saveScroll()
        var times: [Int] = []
        for _ in 0..<5 {
            let start = CFAbsoluteTimeGetCurrent()
            let library = device.library()
            let next = Screen(library.pages.host)
            await library.restore()
            await library.pages.settle()
            times.append(milliseconds(since: start))
            await library.settle()
            next.close()
        }
        let median = times.sorted()[times.count / 2]
        trial("reader_start_with_copy_ms_median", median)
        trial("reader_start_each", times)
        XCTAssertLessThan(median, 3000, "\(times)")
    }
}
