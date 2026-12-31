import Combine

/// A place read: the page, the heading jumped to, and how far down.
struct Place: Equatable, Codable, Sendable {
    var path: String
    var fragment: String?
    var scroll: Double
}

/// Back and forward through the places read in one window, as in a browser.
@MainActor
final class History: ObservableObject {
    @Published private(set) var current: Place?
    private var behind: [Place] = []
    private var ahead: [Place] = []

    /// Where back and forward lead.
    var previous: Place? { behind.last }
    var next: Place? { ahead.last }
    var canGoBack: Bool { !behind.isEmpty }
    var canGoForward: Bool { !ahead.isEmpty }

    /// Goes to a new place, which drops what was ahead. The place already shown is not new.
    func visit(_ place: Place) {
        if let current = current {
            if current.path == place.path && current.fragment == place.fragment { return }
            behind.append(current)
        }
        ahead = []
        current = place
    }

    /// Keeps how far down the current page is.
    func updateScroll(_ scroll: Double) {
        if current != nil && current?.scroll != scroll {
            current?.scroll = scroll
        }
    }

    func back() -> Place? {
        guard let place = behind.popLast() else { return nil }
        if let current = current {
            ahead.append(current)
        }
        current = place
        return place
    }

    func forward() -> Place? {
        guard let place = ahead.popLast() else { return nil }
        if let current = current {
            behind.append(current)
        }
        current = place
        return place
    }

    /// Takes out the places next in one direction that are gone. True when any was.
    func prune(back: Bool, missing: (Place) -> Bool) -> Bool {
        var removed = false
        while let next = back ? behind.last : ahead.last, missing(next) {
            if back {
                behind.removeLast()
            } else {
                ahead.removeLast()
            }
            removed = true
        }
        if removed {
            objectWillChange.send()
        }
        return removed
    }

    /// Forgets everything: another folder.
    func clear() {
        behind = []
        ahead = []
        current = nil
    }
}
