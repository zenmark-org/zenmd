import XCTest
@testable import ZenmarkTrial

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

    private func open(_ files: [String: String]) async throws {
        let folder = try Fixtures.temporaryFolder("pages")
        for (path, text) in files {
            try Fixtures.write(text, to: path, in: folder)
        }
        _ = try await Engine.shared.open(folder: folder, dataFolder: Fixtures.temporaryFolder("data"))
    }

    func testFiftyKilobytePageLoadTime() async throws {
        let page = PageLoadTests.mixedPage()
        try await open(["long.md": page])
        var finish: [Int] = []
        var paint: [Int] = []
        for _ in 0..<5 {
            let harness = WebHarness()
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
        try await open(["figure.md": "# Figure\n\n```\(name)\n\(block)\n```\n"])
        let harness = WebHarness()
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
        try await assertFigure(block: "|box#a| \"Open\"\n|box#b| \"Read\"\na -> b", selector: ".zen-lini .zen-lini-svg svg", name: "lini")
    }

    func testMermaidFigureDraws() async throws {
        try await assertFigure(block: "graph LR; Page --> Layout --> Reader", selector: ".zen-diagram .zen-diagram-svg svg", name: "mermaid")
    }
}
