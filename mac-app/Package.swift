// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "HermesBrowserBridge",
    platforms: [
        .macOS(.v13)
    ],
    products: [
        .executable(name: "HermesBrowserBridge", targets: ["HermesBrowserBridge"])
    ],
    targets: [
        .executableTarget(
            name: "HermesBrowserBridge",
            path: "Sources/HermesBrowserBridge"
        )
    ]
)
