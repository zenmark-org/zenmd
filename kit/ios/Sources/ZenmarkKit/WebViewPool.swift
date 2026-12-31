import WebKit

/// One web view made ready ahead of time: starting WebKit's processes is what the first page
/// would otherwise wait for.
@MainActor
final class WebViewPool {
    struct Ready {
        let webView: WKWebView
        let scheme: PageScheme
    }

    static let shared = WebViewPool()

    private var spare: Ready?

    /// Makes the spare, if there is none.
    func warm() {
        if spare == nil {
            spare = make()
        }
    }

    /// The spare, or a new web view. Another is made ready for the next window or folder.
    func take() -> Ready {
        let ready = spare ?? make()
        spare = nil
        // Not at once: the caller's page goes first.
        Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: 1_000_000_000)
            self?.warm()
        }
        return ready
    }

    private func make() -> Ready {
        let scheme = PageScheme()
        let webView = WKWebView(frame: .zero, configuration: PageScheme.configuration(handler: scheme))
        webView.isOpaque = false
        webView.backgroundColor = .systemBackground
        webView.scrollView.backgroundColor = .systemBackground
        webView.loadHTMLString("<!doctype html>", baseURL: nil)
        return Ready(webView: webView, scheme: scheme)
    }
}
