import SwiftUI

/// What an app chooses about the shared screens: its name and its tint.
public struct Brand: Sendable {
    public let name: String
    public let tint: Color

    public init(name: String, tint: Color) {
        self.name = name
        self.tint = tint
    }
}

/// An app's windows. Everything an app shows comes from here and from its engine.
public struct ZenmarkScene: Scene {
    private let brand: Brand

    public init(brand: Brand) {
        self.brand = brand
    }

    public var body: some Scene {
        WindowGroup {
            RootView(brand: brand, services: AppServices.shared)
                .tint(brand.tint)
        }
    }
}
