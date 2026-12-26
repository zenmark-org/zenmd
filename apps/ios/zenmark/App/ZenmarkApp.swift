import SwiftUI
import ZenmarkKit

@main
struct ZenmarkApp: App {
    var body: some Scene {
        ZenmarkScene(brand: Brand(name: "Zenmark", tint: .primary))
    }
}
