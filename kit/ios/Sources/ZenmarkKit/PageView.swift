import SwiftUI
import UIKit
import WebKit

/// The one web view of a window: it shows each page asked for, says which links were tapped,
/// and keeps the place on the page. What is read, and in what order, is the Library's.
@MainActor
final class PageController: NSObject, ObservableObject {
    /// Set when a link wants to leave the app; the screen asks first.
    @Published var outsideLink: URL?
    /// A page is being loaded.
    @Published private(set) var isLoading = false

    /// A tapped link between pages, or a jump within one.
    var onLink: ((String, String?) -> Void)?
    /// A page was shown: the milliseconds since it was asked for.
    var onLoad: ((Int, String) -> Void)?
    /// The reader stopped scrolling.
    var onScrolled: (() -> Void)?
    var canGoBack: () -> Bool = { false }
    var goBack: (() -> Void)?

    /// Pages loaded since the window opened.
    private(set) var loads = 0
    private(set) var lastMilliseconds = 0

    /// Holds the web view on screen: another folder gets another web view inside it.
    let host = UIView()

    private let pool: WebViewPool
    private var ready: WebViewPool.Ready?
    private var folder: Folder?
    /// The path of the document in the web view.
    private(set) var shownPath: String?
    private var navigation: WKNavigation?
    /// The paths this controller asked for and has not seen shown: their navigation is its own,
    /// also when a later one has taken their place.
    private var asked: Set<String> = []
    private var started: CFAbsoluteTime = 0
    /// Where to scroll to once the page is long enough.
    private var wanted: Double?
    private var observations: [NSKeyValueObservation] = []
    private var settling: Task<Void, Never>?
    /// Pictures of the open folder that came since it was opened, and those not yet given to the page.
    private var arrivedPaths: Set<String> = []
    private var justArrived: [String] = []

    init(pool: WebViewPool = .shared) {
        self.pool = pool
        super.init()
    }

    var webView: WKWebView { current().webView }

    private func current() -> WebViewPool.Ready {
        if let ready = ready { return ready }
        let made = pool.take()
        ready = made
        attach(made.webView)
        return made
    }

    private func attach(_ webView: WKWebView) {
        webView.stopLoading()
        webView.navigationDelegate = self
        webView.uiDelegate = self
        webView.allowsBackForwardNavigationGestures = false
        webView.configuration.userContentController.addUserScript(
            WKUserScript(source: PageController.comingScript, injectionTime: .atDocumentStart,
                         forMainFrameOnly: true, in: .defaultClient))
        webView.frame = host.bounds
        webView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        host.addSubview(webView)

        let swipe = UIPanGestureRecognizer(target: self, action: #selector(swiped(_:)))
        swipe.delegate = self
        webView.addGestureRecognizer(swipe)

        observations = [
            webView.scrollView.observe(\.contentOffset) { [weak self] _, _ in
                MainActor.assumeIsolated { self?.scrolled() }
            },
        ]
    }

    /// Shows pages of another folder, in a web view of its own.
    func open(_ folder: Folder) {
        close()
        self.folder = folder
        current().scheme.folder = folder
    }

    /// A newer session of the same copy: the page on screen stays.
    func update(_ folder: Folder) {
        self.folder = folder
        current().scheme.folder = folder
    }

    func close() {
        settling?.cancel()
        if let old = ready, shownPath != nil || folder != nil {
            observations = []
            old.webView.stopLoading()
            old.webView.navigationDelegate = nil
            old.webView.uiDelegate = nil
            old.webView.removeFromSuperview()
            ready = nil
        }
        folder = nil
        shownPath = nil
        navigation = nil
        asked = []
        wanted = nil
        arrivedPaths = []
        justArrived = []
        isLoading = false
        outsideLink = nil
    }

    /// Shows a place: a jump when its page is on screen, else a load.
    func show(_ place: Place, jumping: Bool = false) {
        if place.path == shownPath {
            if jumping, let fragment = place.fragment {
                jump(to: fragment)
            } else if isLoading {
                wanted = place.scroll
            } else {
                wanted = place.scroll
                restoreScroll()
            }
            return
        }
        load(place)
    }

    /// Loads the page on screen again, at the same place.
    func reload(_ place: Place) {
        // Without the fragment: the same address with one would only jump.
        load(Place(path: place.path, fragment: nil, scroll: place.scroll))
    }

    private func load(_ place: Place) {
        started = CFAbsoluteTimeGetCurrent()
        loads += 1
        isLoading = true
        shownPath = place.path
        // A kept place wins over the heading it was reached by.
        wanted = place.scroll > 0 ? place.scroll : nil
        // Not to show the top first and then jump.
        webView.alpha = wanted == nil ? 1 : 0
        let fragment = place.scroll > 0 ? nil : place.fragment
        asked.insert(place.path)
        navigation = webView.load(URLRequest(url: PageScheme.url(page: place.path, anchor: fragment)))
    }

    // MARK: Pictures on their way

    /// A picture that is not here yet is an empty file in the copy: it fails to load, and shows as a
    /// light box of its size, when the page gives one, with its alternative text.
    private static let comingScript = """
    function ours(img) { return img && img.tagName === 'IMG' && img.src.indexOf('zenmark://app/_ws/') === 0; }
    document.addEventListener('error', function (e) {
      var img = e.target;
      if (!ours(img) || img.dataset.zenComing !== undefined) { return; }
      img.dataset.zenComing = img.style.cssText;
      var s = img.style;
      s.display = 'inline-block';
      s.boxSizing = 'border-box';
      s.background = 'var(--bg-subtle)';
      s.border = '1px solid var(--rule)';
      s.borderRadius = 'var(--radius)';
      s.color = 'var(--fg-muted)';
      s.font = '13px var(--font-ui)';
      s.padding = '8px';
      if (!img.hasAttribute('width')) { s.minWidth = 'min(12em, 100%)'; }
      if (!img.hasAttribute('height')) { s.minHeight = '6em'; }
    }, true);
    document.addEventListener('load', function (e) {
      var img = e.target;
      if (!ours(img) || img.dataset.zenComing === undefined) { return; }
      img.style.cssText = img.dataset.zenComing;
      delete img.dataset.zenComing;
    }, true);
    """

    /// Loads again the pictures of the page that are among paths, without moving what is read.
    private static let swapScript = """
    var here = new Set(paths.map(function (p) { return p.normalize('NFC'); }));
    Array.from(document.images).forEach(function (img) {
      if (img.src.indexOf('zenmark://app/_ws/') !== 0) { return; }
      if (boxesOnly && img.dataset.zenComing === undefined) { return; }
      var url = new URL(img.src);
      var path = url.pathname.slice('/_ws/'.length);
      try { path = decodeURIComponent(path); } catch (e) {}
      if (!here.has(path.normalize('NFC'))) { return; }
      var before = img.getBoundingClientRect();
      img.addEventListener('load', function () {
        var grew = img.getBoundingClientRect().height - before.height;
        if (grew && before.bottom <= 0) { scrollBy(0, grew); }
      }, { once: true });
      url.searchParams.set('arrived', String(Date.now()));
      img.src = url.href;
    });
    """

    /// A picture of the folder has been copied.
    func arrived(_ path: String) {
        arrivedPaths.insert(path)
        justArrived.append(path)
        guard justArrived.count == 1 else { return }
        // Those that come close together go to the page at once.
        Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 100_000_000)
            guard let self = self else { return }
            let paths = self.justArrived
            self.justArrived = []
            self.swap(paths, boxesOnly: false)
        }
    }

    private func swap(_ paths: [String], boxesOnly: Bool) {
        guard !paths.isEmpty, let webView = ready?.webView else { return }
        webView.callAsyncJavaScript(PageController.swapScript, arguments: ["paths": paths, "boxesOnly": boxesOnly],
                                    in: nil, in: .defaultClient, completionHandler: nil)
    }

    private func jump(to fragment: String) {
        wanted = nil
        // A heading that is gone leaves the page where it is.
        webView.callAsyncJavaScript("""
            var target = document.getElementById(fragment);
            if (location.hash !== '#' + fragment) { location.hash = fragment; }
            if (target) { target.scrollIntoView(); }
            """, arguments: ["fragment": fragment], in: nil, in: .page, completionHandler: nil)
    }

    /// How far down the page is, from its top.
    var scroll: Double {
        guard let scrollView = ready?.webView.scrollView else { return 0 }
        return max(0, Double(scrollView.contentOffset.y + scrollView.adjustedContentInset.top))
    }

    /// The place to keep: what is wanted while the page is not there yet.
    var place: Double? {
        if let wanted = wanted { return wanted }
        return isLoading || shownPath == nil ? nil : scroll
    }

    /// Scrolls from inside the page: WebKit puts a new page at its top when it first paints, which
    /// is after didFinish. Diagrams and pictures make a page longer later, so it tries for a while.
    private static let restoreScript = """
    var touched = false;
    addEventListener('touchstart', function () { touched = true; }, { once: true, passive: true });
    function pause() { return new Promise(function (done) { setTimeout(done, 30); }); }
    await new Promise(function (done) {
      requestAnimationFrame(function () { requestAnimationFrame(done); });
      setTimeout(done, 200);
    });
    var end = Date.now() + 2000;
    while (!touched) {
      scrollTo(0, y);
      if (Math.abs(scrollY - y) < 2 || Date.now() > end) { break; }
      await pause();
    }
    """

    private func restoreScroll() {
        guard let target = wanted, !isLoading, let webView = ready?.webView else { return }
        let load = loads
        webView.callAsyncJavaScript(PageController.restoreScript, arguments: ["y": target], in: nil,
                                    in: .defaultClient) { [weak self] _ in
            guard let self = self, load == self.loads, self.wanted == target else { return }
            self.wanted = nil
            self.ready?.webView.alpha = 1
        }
    }

    private func scrolled() {
        guard !isLoading else { return }
        if let webView = ready?.webView, webView.scrollView.isTracking {
            wanted = nil
            webView.alpha = 1
        }
        settling?.cancel()
        settling = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 300_000_000)
            if !Task.isCancelled {
                self?.onScrolled?()
            }
        }
    }

    /// Returns once the page asked for is shown.
    func settle() async {
        let end = Date().addingTimeInterval(10)
        while isLoading && Date() < end {
            try? await Task.sleep(nanoseconds: 5_000_000)
        }
    }

    @objc private func swiped(_ gesture: UIPanGestureRecognizer) {
        guard gesture.state == .ended else { return }
        let moved = gesture.translation(in: gesture.view)
        if moved.x > 80 && abs(moved.y) < moved.x {
            goBack?()
        }
    }

    private func shown() {
        isLoading = false
        navigation = nil
        asked = []
        lastMilliseconds = Int((CFAbsoluteTimeGetCurrent() - started) * 1000)
        if let path = shownPath {
            onLoad?(lastMilliseconds, path)
        }
        restoreScroll()
        // Those that came while the page was loading.
        swap(Array(arrivedPaths), boxesOnly: true)
        // So that the arrows and the space bar of a keyboard scroll the page.
        if ready?.webView.window != nil {
            ready?.webView.becomeFirstResponder()
        }
    }

    /// The sentences of the page's article, without code, tables, drawings and maths.
    func sentences() async -> (sentences: [String], language: String) {
        guard let value = try? await webView.evaluateJavaScript(PageController.textScript),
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

    /// The path in the history of an address of the app: a page's, or a file's of the folder
    /// with its leading slash. Nil for anything else.
    private static func page(of url: URL) -> String? {
        guard url.host == "app" else { return nil }
        if url.path.hasPrefix("/_ws/") { return url.path }
        guard url.path.hasPrefix("/page/") else { return nil }
        return String(url.path.dropFirst("/page/".count))
    }

    private func leave(to url: URL) {
        if let scheme = url.scheme?.lowercased(), ["http", "https", "mailto"].contains(scheme) {
            outsideLink = url
        }
    }
}

extension PageController: WKNavigationDelegate, WKUIDelegate {
    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping @MainActor @Sendable (WKNavigationActionPolicy) -> Void) {
        guard let url = navigationAction.request.url, let scheme = url.scheme?.lowercased() else {
            decisionHandler(.cancel)
            return
        }
        let mainFrame = navigationAction.targetFrame?.isMainFrame ?? true
        if scheme == PageScheme.scheme || (scheme == "about" && !mainFrame) {
            // Links between pages are real zenmark://app/page/… addresses (kit/ios/bridge/serve.go).
            // Those the reader takes go through the history.
            if mainFrame, let path = PageController.page(of: url) {
                let tapped = navigationAction.navigationType == .linkActivated
                if tapped || (path != shownPath && !asked.contains(path)) {
                    decisionHandler(.cancel)
                    onLink?(path, url.fragment(percentEncoded: false))
                    return
                }
            } else if mainFrame {
                // Nothing else of the app may take the page's place.
                decisionHandler(.cancel)
                return
            }
            decisionHandler(.allow)
            return
        }
        // Only these may ever leave the app, and only after asking.
        if mainFrame {
            leave(to: url)
        }
        decisionHandler(.cancel)
    }

    /// Links that ask for a new window.
    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let url = navigationAction.request.url {
            if url.scheme?.lowercased() == PageScheme.scheme {
                if let path = PageController.page(of: url) {
                    onLink?(path, url.fragment(percentEncoded: false))
                }
            } else {
                leave(to: url)
            }
        }
        return nil
    }

    func webView(_ webView: WKWebView, didFinish finished: WKNavigation!) {
        guard isLoading, finished === navigation else { return }
        shown()
    }

    func webView(_ webView: WKWebView, didFail failed: WKNavigation!, withError error: Error) {
        guard failed === navigation else { return }
        isLoading = false
        webView.alpha = 1
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation failed: WKNavigation!, withError error: Error) {
        guard failed === navigation else { return }
        isLoading = false
        webView.alpha = 1
    }

    /// The system ends the web content process when it needs memory.
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        guard let path = shownPath else { return }
        load(Place(path: path, fragment: nil, scroll: wanted ?? scroll))
    }
}

extension PageController: UIGestureRecognizerDelegate {
    /// Only a touch at the page's left edge, and only with somewhere to go back to.
    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        touch.location(in: gestureRecognizer.view).x < 30 && canGoBack()
    }

    /// The system's swipe that shows the page list waits for ours.
    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer,
                           shouldBeRequiredToFailBy other: UIGestureRecognizer) -> Bool {
        other is UIPanGestureRecognizer && !(other.view is UIScrollView)
    }
}

/// The window's web view in SwiftUI.
struct PageView: UIViewRepresentable {
    let controller: PageController

    /// The web view outlives the layouts: whichever is on screen takes it.
    final class Container: UIView {
        var content: UIView?

        override func didMoveToWindow() {
            super.didMoveToWindow()
            adopt()
        }

        func adopt() {
            guard window != nil, let content = content, content.superview !== self else { return }
            content.frame = bounds
            content.autoresizingMask = [.flexibleWidth, .flexibleHeight]
            addSubview(content)
        }
    }

    func makeUIView(context: Context) -> Container {
        let container = Container()
        container.content = controller.host
        return container
    }

    func updateUIView(_ view: Container, context: Context) {
        view.adopt()
    }
}
