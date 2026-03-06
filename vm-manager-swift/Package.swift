// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "DCNVMManager",
    platforms: [
        .macOS(.v12)
    ],
    products: [
        .executable(name: "DCNVMManager", targets: ["DCNVMManager"])
    ],
    targets: [
        .executableTarget(
            name: "DCNVMManager",
            path: "Sources/DCNVMManager"
        )
    ]
)
