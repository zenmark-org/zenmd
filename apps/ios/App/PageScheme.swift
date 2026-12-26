import Foundation
import WebKit

/// Answers zenmark://app/... from the engine.
@MainActor
final class PageScheme: NSObject, WKURLSchemeHandler {
    nonisolated static let scheme = "zenmark"

    static func url(page path: String, anchor: String? = nil) -> URL {
        var components = URLComponents()
        components.scheme = scheme
        components.host = "app"
        components.path = "/page/" + path
        if let anchor = anchor, !anchor.isEmpty {
            components.fragment = anchor
        }
        return components.url ?? URL(string: "zenmark://app/")!
    }

    static func configuration(engine: Engine) -> WKWebViewConfiguration {
        let configuration = WKWebViewConfiguration()
        configuration.setURLSchemeHandler(PageScheme(engine: engine), forURLScheme: scheme)
        return configuration
    }

    private let engine: Engine
    /// Tasks that still wait for an answer. A stopped task is taken out and is never called again.
    private var live: [ObjectIdentifier: UUID] = [:]

    init(engine: Engine) {
        self.engine = engine
    }

    func webView(_ webView: WKWebView, start urlSchemeTask: any WKURLSchemeTask) {
        let key = ObjectIdentifier(urlSchemeTask)
        let token = UUID()
        live[key] = token
        let url = urlSchemeTask.request.url
        Task { @MainActor in
            var served = Served(status: 404, mime: "text/plain", data: Data())
            if let url = url, url.host == "app" {
                let path = URLComponents(url: url, resolvingAgainstBaseURL: false)?.percentEncodedPath ?? ""
                served = await self.engine.serve(path)
            }
            guard self.live[key] == token else { return }
            self.live[key] = nil
            var headers = [
                "Content-Type": served.mime,
                "Content-Length": String(served.data.count),
                "Cache-Control": "no-cache",
                "X-Content-Type-Options": "nosniff",
            ]
            // The folder's own files are never documents of the app (engine/session/assets.go).
            if url?.path.hasPrefix("/_ws/") == true {
                headers["Content-Security-Policy"] = "sandbox"
            }
            guard let url = url,
                  let response = HTTPURLResponse(url: url, statusCode: served.status == 0 ? 500 : served.status,
                                                 httpVersion: "HTTP/1.1", headerFields: headers) else {
                urlSchemeTask.didFailWithError(URLError(.badURL))
                return
            }
            urlSchemeTask.didReceive(response)
            urlSchemeTask.didReceive(served.data)
            urlSchemeTask.didFinish()
        }
    }

    func webView(_ webView: WKWebView, stop urlSchemeTask: any WKURLSchemeTask) {
        live[ObjectIdentifier(urlSchemeTask)] = nil
    }
}
