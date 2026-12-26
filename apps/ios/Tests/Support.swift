import XCTest
import UIKit
import WebKit
@testable import ZenmarkKit

/// One line per measurement, so that CI can grep the log.
func trial(_ name: String, _ value: Any) {
    print("TRIAL \(name)=\(value)")
}

func milliseconds(since start: CFAbsoluteTime) -> Int {
    Int((CFAbsoluteTimeGetCurrent() - start) * 1000)
}

enum Fixtures {
    static func temporaryFolder(_ name: String) throws -> URL {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent(UUID().uuidString, isDirectory: true)
            .appendingPathComponent(name, isDirectory: true)
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: true)
        return url
    }

    static func write(_ text: String, to path: String, in folder: URL) throws {
        let url = folder.appendingPathComponent(path)
        try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data(text.utf8).write(to: url)
    }

    /// The bundled demo, copied the way the app copies it, and opened.
    static func openDemo() async throws -> Folder {
        let demo = try XCTUnwrap(Bundle.main.url(forResource: "demo", withExtension: nil),
                                 "the demo folder is not in the app bundle")
        let copy = try temporaryFolder("demo")
        _ = try FolderMirror.sync(from: demo, to: copy)
        return try await Engine.open(folder: copy, dataFolder: temporaryFolder("data"))
    }

    /// A folder made of the given files (path to text), opened.
    static func open(_ files: [String: String]) async throws -> Folder {
        let folder = try temporaryFolder("pages")
        for (path, text) in files {
            try write(text, to: path, in: folder)
        }
        return try await Engine.open(folder: folder, dataFolder: temporaryFolder("data"))
    }
}

/// A web view set up like the app's, in a real window, with probes for load, paint and script errors.
@MainActor
final class WebHarness: NSObject, WKNavigationDelegate, WKScriptMessageHandler {
    let webView: WKWebView
    private let window: UIWindow
    private var finished: CheckedContinuation<Void, Error>?
    private(set) var finishedAt: CFAbsoluteTime = 0
    private(set) var paintedAt: CFAbsoluteTime = 0
    private(set) var scriptErrors: [String] = []

    private static let probe = """
    (function () {
      function post(kind, text) { window.webkit.messageHandlers.probe.postMessage({kind: kind, text: String(text)}); }
      window.addEventListener('error', function (e) {
        var t = e.target;
        post('error', e.message || ('could not load ' + (t && (t.src || t.href))));
      }, true);
      window.addEventListener('unhandledrejection', function (e) { post('error', e.reason); });
      document.addEventListener('securitypolicyviolation', function (e) {
        post('error', 'blocked by content policy: ' + e.violatedDirective + ' ' + e.blockedURI);
      });
      var original = console.error;
      console.error = function () { post('error', Array.prototype.join.call(arguments, ' ')); original.apply(console, arguments); };
      document.addEventListener('DOMContentLoaded', function () {
        requestAnimationFrame(function () { requestAnimationFrame(function () { post('painted', ''); }); });
      });
    })();
    """

    init(folder: Folder) {
        let configuration = PageScheme.configuration(folder: folder)
        configuration.userContentController.addUserScript(
            WKUserScript(source: WebHarness.probe, injectionTime: .atDocumentStart, forMainFrameOnly: true))
        webView = WKWebView(frame: CGRect(x: 0, y: 0, width: 390, height: 800), configuration: configuration)
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        if let scene = scene {
            window = UIWindow(windowScene: scene)
        } else {
            window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: 800))
        }
        super.init()
        webView.configuration.userContentController.add(self, name: "probe")
        webView.navigationDelegate = self
        let controller = UIViewController()
        controller.view.addSubview(webView)
        window.rootViewController = controller
        window.windowLevel = .alert
        window.makeKeyAndVisible()
    }

    func close() {
        webView.configuration.userContentController.removeScriptMessageHandler(forName: "probe")
        webView.stopLoading()
        window.isHidden = true
    }

    /// Loads a page; returns the milliseconds to didFinish.
    func load(page path: String) async throws -> Int {
        paintedAt = 0
        let start = CFAbsoluteTimeGetCurrent()
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            finished = continuation
            webView.load(URLRequest(url: PageScheme.url(page: path)))
        }
        return Int((finishedAt - start) * 1000)
    }

    /// Polls a JavaScript condition until it is true.
    func wait(for condition: String, seconds: Double) async -> Bool {
        let end = Date().addingTimeInterval(seconds)
        repeat {
            if let value = try? await webView.evaluateJavaScript("!!(\(condition))") as? Bool, value == true {
                return true
            }
            try? await Task.sleep(nanoseconds: 100_000_000)
        } while Date() < end
        return false
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        finishedAt = CFAbsoluteTimeGetCurrent()
        finished?.resume()
        finished = nil
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        finished?.resume(throwing: error)
        finished = nil
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        finished?.resume(throwing: error)
        finished = nil
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let body = message.body as? [String: Any], let kind = body["kind"] as? String else { return }
        if kind == "painted" {
            paintedAt = CFAbsoluteTimeGetCurrent()
        } else {
            scriptErrors.append(body["text"] as? String ?? "?")
        }
    }
}
