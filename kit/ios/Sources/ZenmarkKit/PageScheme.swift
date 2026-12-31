import Foundation
import WebKit

/// Answers zenmark://app/... from the open folder of the web view it was made for. A web view
/// is made before its folder is chosen, and serves one folder only: another folder gets another
/// web view (PageController). Only a newer session of the same copy takes a session's place.
@MainActor
final class PageScheme: NSObject, WKURLSchemeHandler {
    nonisolated static let scheme = "zenmark"

    /// The address of a page, or with a leading slash of another of the app's files.
    static func url(page path: String, anchor: String? = nil) -> URL {
        var components = URLComponents()
        components.scheme = scheme
        components.host = "app"
        components.path = path.hasPrefix("/") ? path : "/page/" + path
        if let anchor = anchor, !anchor.isEmpty {
            components.fragment = anchor
        }
        return components.url ?? URL(string: "zenmark://app/")!
    }

    /// A page's path as it stands in a URL.
    nonisolated static func encoded(_ path: String) -> String {
        path.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? path
    }

    static func configuration(folder: Folder) -> WKWebViewConfiguration {
        configuration(handler: PageScheme(folder: folder))
    }

    static func configuration(handler: PageScheme) -> WKWebViewConfiguration {
        let configuration = WKWebViewConfiguration()
        configuration.setURLSchemeHandler(handler, forURLScheme: scheme)
        return configuration
    }

    /// Held so that the session stays open while the web view and its tasks live.
    var folder: Folder?
    /// Tasks that still wait for an answer. A stopped task is taken out and is never called again.
    private var live: [ObjectIdentifier: UUID] = [:]

    init(folder: Folder? = nil) {
        self.folder = folder
    }

    func webView(_ webView: WKWebView, start urlSchemeTask: any WKURLSchemeTask) {
        let key = ObjectIdentifier(urlSchemeTask)
        let token = UUID()
        live[key] = token
        let url = urlSchemeTask.request.url
        Task { @MainActor in
            var served = Served(status: 404, mime: "text/plain", data: Data())
            if let url = url, url.host == "app", let folder = self.folder {
                let path = URLComponents(url: url, resolvingAgainstBaseURL: false)?.percentEncodedPath ?? ""
                served = await folder.serve(path)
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
