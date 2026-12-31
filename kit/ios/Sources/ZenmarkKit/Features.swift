/// What the app's assembly lists (Engine.info). A feature left out leaves no control behind.
struct Features: Equatable, Sendable {
    /// The page list. Without it there is only the home page.
    let nav: Bool
    /// The search field.
    let find: Bool
    /// Listen.
    let listen: Bool
    /// Record, and with it the microphone request.
    let capture: Bool
    /// The trial's Open the Demo and Results.
    let trial: Bool

    init(_ list: [String]) {
        nav = list.contains("nav")
        find = list.contains("find")
        listen = list.contains("listen")
        capture = list.contains("capture")
        trial = list.contains("trial")
    }
}
