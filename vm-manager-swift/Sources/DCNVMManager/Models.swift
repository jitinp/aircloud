import Foundation

struct APIRequest: Codable {
    let action: String
    let requestID: String?
    let vmID: String?
    let cpuCores: Int?
    let memoryMB: Int?
    let cmd: String?
    let maxDurationSeconds: Int?
    let env: [String: String]?

    enum CodingKeys: String, CodingKey {
        case action
        case requestID = "request_id"
        case vmID = "vm_id"
        case cpuCores = "cpu_cores"
        case memoryMB = "memory_mb"
        case cmd
        case maxDurationSeconds = "max_duration_seconds"
        case env
    }
}

struct APIResponse: Codable {
    let ok: Bool
    let requestID: String?
    let message: String?
    let error: String?
    let data: [String: String]?

    enum CodingKeys: String, CodingKey {
        case ok
        case requestID = "request_id"
        case message
        case error
        case data
    }
}

enum VMStatus: String {
    case created
    case running
    case idle
    case destroyed
    case failed
}

struct VMRecord {
    let id: String
    let cpuCores: Int
    let memoryMB: Int
    var status: VMStatus
    var lastResultDir: String?
}

struct JobRunResult {
    let exitCode: Int32
    let timedOut: Bool
    let stdout: String
    let stderr: String
    let resultDir: String
}

enum VMNetworkMode: String {
    case none
    case nat
}

struct VMRuntimeConfig {
    let kernelPath: String
    let initrdPath: String?
    let baseDiskPath: String
    let kernelCommandLine: String
    let networkMode: VMNetworkMode
}

enum VMManagerError: LocalizedError {
    case vmNotFound
    case vmDestroyed
    case invalidRequest(String)
    case invalidConfig(String)
    case virtualizationUnavailable
    case vmStartTimeout
    case vmRunnerProtocol(String)

    var errorDescription: String? {
        switch self {
        case .vmNotFound:
            return "vm not found"
        case .vmDestroyed:
            return "vm is destroyed"
        case .invalidRequest(let message):
            return message
        case .invalidConfig(let message):
            return "invalid configuration: \(message)"
        case .virtualizationUnavailable:
            return "virtualization is unavailable in this environment"
        case .vmStartTimeout:
            return "virtual machine start timed out"
        case .vmRunnerProtocol(let message):
            return "guest runner protocol error: \(message)"
        }
    }
}
