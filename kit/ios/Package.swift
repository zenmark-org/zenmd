// swift-tools-version: 6.2
import PackageDescription

// The screens and services every Zenmark app on iPhone and iPad shares (specs/kit/ios).
// The engine is not part of the package: each app links its own archive, which defines
// the symbols ZMBridge declares. The Go sources in bridge/ are outside Sources.
let package = Package(
    name: "ZenmarkKit",
    platforms: [.iOS(.v26)],
    products: [
        .library(name: "ZenmarkKit", type: .static, targets: ["ZenmarkKit"]),
    ],
    targets: [
        .target(name: "ZMBridge"),
        .target(name: "ZenmarkKit", dependencies: ["ZMBridge"]),
    ],
    swiftLanguageModes: [.v5]
)
