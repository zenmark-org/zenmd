import XCTest
import UIKit
@testable import ZenmarkKit

/// A sync that can be held, so that a test can look at what shows before it ends.
final class Gate: @unchecked Sendable {
    private let lock = NSCondition()
    private var open = true

    func close() { lock.lock(); open = false; lock.unlock() }
    func release() { lock.lock(); open = true; lock.broadcast(); lock.unlock() }
    func pass() { lock.lock(); while !open { lock.wait() }; lock.unlock() }

    var sync: Library.Sync {
        { [self] source, destination, progress in
            pass()
            var last = FolderMirror.Phase.pages
            return try FolderMirror.sync(from: source, to: destination) { report in
                progress?(report)
                // Held after the window was told, before any file of the step is copied.
                if report.phase != last {
                    last = report.phase
                    hold?(report.phase)
                }
            }
        }
    }

    /// Runs on the copying thread as each step begins.
    var hold: (@Sendable (FolderMirror.Phase) -> Void)? {
        get { lock.lock(); defer { lock.unlock() }; return held }
        set { lock.lock(); held = newValue; lock.unlock() }
    }
    private var held: (@Sendable (FolderMirror.Phase) -> Void)?
}

/// What the app keeps between runs, in places of this test only.
@MainActor
struct Device {
    let store: BookmarkStore
    let folders: DataFolders
    let defaults: UserDefaults
    let gate = Gate()

    init() {
        let name = "org.zenmark.ios.tests." + UUID().uuidString
        defaults = UserDefaults(suiteName: name)!
        store = BookmarkStore(defaults: defaults)
        folders = DataFolders(app: name)
    }

    /// A window, as after a start of the app.
    func library() -> Library {
        Library(services: AppServices(features: Features(["reader", "nav", "find"])),
                store: store, folders: folders, sync: gate.sync)
    }
}

/// Puts a window's web view on screen, so that it lays out and paints.
@MainActor
final class Screen {
    private let window: UIWindow

    init(_ view: UIView) {
        let scene = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        window = scene.map { UIWindow(windowScene: $0) } ?? UIWindow()
        window.frame = CGRect(x: 0, y: 0, width: 834, height: 1100)
        let controller = UIViewController()
        view.frame = window.bounds
        controller.view.addSubview(view)
        window.rootViewController = controller
        window.windowLevel = .alert
        window.makeKeyAndVisible()
    }

    func close() { window.isHidden = true }
}

extension Fixtures {
    static func source(_ files: [String: String], name: String = "source") throws -> URL {
        let folder = try temporaryFolder(name)
        for (path, text) in files {
            try write(text, to: path, in: folder)
        }
        return folder
    }

    static func long(_ title: String) -> String {
        "# \(title)\n\n" + (1...200).map { "Paragraph \($0) of \(title), long enough to scroll.\n\n" }.joined()
    }
}

/// Waits for a condition the app reaches on its own.
@MainActor
func eventually(_ seconds: Double = 5, _ condition: () -> Bool) async -> Bool {
    let end = Date().addingTimeInterval(seconds)
    while !condition() {
        if Date() > end { return false }
        try? await Task.sleep(nanoseconds: 20_000_000)
    }
    return true
}
