import Foundation

#if canImport(Virtualization)
import Virtualization

enum VirtualizationSupport {
    static func statusMessage() -> String {
        if #available(macOS 12.0, *) {
            return "Virtualization.framework available"
        }
        return "Virtualization.framework unavailable (requires macOS 12+)"
    }
}
#else
enum VirtualizationSupport {
    static func statusMessage() -> String {
        return "Virtualization.framework not importable in this build environment"
    }
}
#endif
