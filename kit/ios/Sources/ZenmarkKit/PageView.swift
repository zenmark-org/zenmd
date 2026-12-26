import SwiftUI
import UIKit
import WebKit

/// The web view's state that the screen around it uses.
@MainActor
final class PageModel: ObservableObject {
    @Published var outsideLink: URL?
    weak var webView: WKWebView?

    /// The sentences of the page's article, without code, tables, drawings and maths.
    func sentences() async -> (sentences: [String], language: String) {
        guard let webView = webView,
              let value = try? await webView.evaluateJavaScript(PageModel.textScript),
              let result = value as? [String: Any] else {
            return ([], "en-US")
        }
        let blocks = result["blocks"] as? [String] ?? []
        let language = result["lang"] as? String ?? ""
        return (blocks.flatMap { Sentences.split($0) }, language.isEmpty ? "en-US" : language)
    }

    private static let textScript = """
    (function () {
      var root = document.querySelector('article') || document.querySelector('main') || document.body;
      var skip = 'pre, table, svg, math, script, style, nav, button, details.zen-lini-source, .katex, .zen-math, .zen-lini, .zen-diagram';
      var block = /^(ADDRESS|ARTICLE|ASIDE|BLOCKQUOTE|BR|DD|DIV|DL|DT|FIGCAPTION|FIGURE|FOOTER|H[1-6]|HEADER|HR|LI|MAIN|OL|P|SECTION|SUMMARY|UL)$/;
      var blocks = [], current = '';
      function flush() {
        var t = current.replace(/\\s+/g, ' ').trim();
        if (t) { blocks.push(t); }
        current = '';
      }
      function walk(node) {
        if (node.nodeType === 3) { current += node.nodeValue; return; }
        if (node.nodeType !== 1 || node.matches(skip)) { return; }
        var breaks = block.test(node.tagName);
        if (breaks) { flush(); }
        for (var c = node.firstChild; c; c = c.nextSibling) { walk(c); }
        if (breaks) { flush(); }
      }
      walk(root);
      flush();
      return { blocks: blocks, lang: document.documentElement.lang || '' };
    })();
    """
}

struct PageView: UIViewRepresentable {
    let folder: Folder
    let path: String
    @ObservedObject var model: PageModel
    /// Milliseconds from load() to didFinish.
    var onLoad: (Int) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(model: model, onLoad: onLoad)
    }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = PageScheme.configuration(folder: folder)
        let webView = WKWebView(frame: .zero, configuration: configuration)
        webView.navigationDelegate = context.coordinator
        webView.uiDelegate = context.coordinator
        webView.allowsBackForwardNavigationGestures = true
        context.coordinator.webView = webView
        model.webView = webView
        context.coordinator.load(path)
        return webView
    }

    func updateUIView(_ webView: WKWebView, context: Context) {
        context.coordinator.onLoad = onLoad
    }

    @MainActor
    final class Coordinator: NSObject, WKNavigationDelegate, WKUIDelegate {
        private let model: PageModel
        var onLoad: (Int) -> Void
        weak var webView: WKWebView?
        private var started: CFAbsoluteTime?

        init(model: PageModel, onLoad: @escaping (Int) -> Void) {
            self.model = model
            self.onLoad = onLoad
        }

        func load(_ path: String) {
            started = CFAbsoluteTimeGetCurrent()
            webView?.load(URLRequest(url: PageScheme.url(page: path)))
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            guard let started = started else { return }
            self.started = nil
            onLoad(Int((CFAbsoluteTimeGetCurrent() - started) * 1000))
        }

        func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                     decisionHandler: @escaping @MainActor @Sendable (WKNavigationActionPolicy) -> Void) {
            guard let url = navigationAction.request.url, let scheme = url.scheme?.lowercased() else {
                decisionHandler(.cancel)
                return
            }
            let mainFrame = navigationAction.targetFrame?.isMainFrame ?? true
            // Links between pages are real zenmark://app/page/… addresses (apps/ios/bridge/serve.go).
            if scheme == PageScheme.scheme || (scheme == "about" && !mainFrame) {
                // A link to another page starts its load time here; a jump within the page loads nothing.
                if mainFrame && url.path != webView.url?.path && started == nil {
                    started = CFAbsoluteTimeGetCurrent()
                }
                decisionHandler(.allow)
                return
            }
            // Only these may ever leave the app, and only after asking.
            if mainFrame && ["http", "https", "mailto"].contains(scheme) {
                model.outsideLink = url
            }
            decisionHandler(.cancel)
        }

        /// Links that ask for a new window.
        func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                     for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
            if let url = navigationAction.request.url, let scheme = url.scheme?.lowercased() {
                if scheme == PageScheme.scheme {
                    webView.load(navigationAction.request)
                } else if ["http", "https", "mailto"].contains(scheme) {
                    model.outsideLink = url
                }
            }
            return nil
        }
    }
}
