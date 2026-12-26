import SwiftUI
import ZenmarkKit

@main
struct CookbookApp: App {
    var body: some Scene {
        ZenmarkScene(brand: Brand(name: "Cookbook", tint: .primary))
    }
}
