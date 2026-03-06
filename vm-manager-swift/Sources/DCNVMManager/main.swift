import Dispatch
import Foundation
import Darwin

func detailedErrorMessage(_ error: Error) -> String {
    func describe(_ error: Error, depth: Int) -> [String] {
        let nsError = error as NSError
        let prefix = String(repeating: "  ", count: depth)
        var lines: [String] = []
        lines.append("\(prefix)\(nsError.localizedDescription) [domain=\(nsError.domain) code=\(nsError.code)]")

        if let reason = nsError.localizedFailureReason, !reason.isEmpty {
            lines.append("\(prefix)reason: \(reason)")
        }
        if let suggestion = nsError.localizedRecoverySuggestion, !suggestion.isEmpty {
            lines.append("\(prefix)suggestion: \(suggestion)")
        }
        if let underlying = nsError.userInfo[NSUnderlyingErrorKey] as? Error {
            lines.append("\(prefix)underlying:")
            lines.append(contentsOf: describe(underlying, depth: depth + 1))
        }
        return lines
    }

    return describe(error, depth: 0).joined(separator: "\n")
}

func argumentValue(_ flag: String) -> String? {
    let args = CommandLine.arguments
    guard let idx = args.firstIndex(of: flag), idx + 1 < args.count else {
        return nil
    }
    return args[idx + 1]
}

let socketPath = argumentValue("--socket-path") ?? "/tmp/dcn-agent.sock"
let kernelPath = argumentValue("--vm-kernel-path") ?? ProcessInfo.processInfo.environment["DCN_VM_KERNEL_PATH"]
let initrdPath = argumentValue("--vm-initrd-path") ?? ProcessInfo.processInfo.environment["DCN_VM_INITRD_PATH"]
let baseDiskPath = argumentValue("--vm-base-disk-path") ?? ProcessInfo.processInfo.environment["DCN_VM_BASE_DISK_PATH"]
let kernelCommandLineOverride = argumentValue("--vm-kernel-cmdline") ?? ProcessInfo.processInfo.environment["DCN_VM_KERNEL_CMDLINE"]
let networkModeRaw = argumentValue("--vm-network-mode") ?? ProcessInfo.processInfo.environment["DCN_VM_NETWORK_MODE"] ?? "none"
let assetsManifestURL = argumentValue("--assets-manifest-url") ?? ProcessInfo.processInfo.environment["DCN_VM_ASSETS_MANIFEST_URL"]
let assetsVersion = argumentValue("--assets-version") ?? ProcessInfo.processInfo.environment["DCN_VM_ASSETS_VERSION"]
let assetsDir = argumentValue("--assets-dir") ?? ProcessInfo.processInfo.environment["DCN_VM_ASSETS_DIR"]

guard let networkMode = VMNetworkMode(rawValue: networkModeRaw) else {
    fputs("invalid --vm-network-mode: \(networkModeRaw). allowed: none|nat\n", stderr)
    exit(1)
}

let runtimeConfig: VMRuntimeConfig
do {
    runtimeConfig = try VMAssetBootstrap.resolveRuntimeConfig(
        kernelPath: kernelPath,
        initrdPath: initrdPath,
        baseDiskPath: baseDiskPath,
        kernelCommandLineOverride: kernelCommandLineOverride,
        networkMode: networkMode,
        manifestLocation: assetsManifestURL,
        assetsDirectory: assetsDir,
        assetsVersion: assetsVersion
    )
} catch {
    fputs("failed to resolve VM runtime config: \(error.localizedDescription)\n", stderr)
    fputs(
        "Provide --vm-kernel-path + --vm-base-disk-path, or set --assets-manifest-url to enable automatic asset install.\n",
        stderr
    )
    exit(1)
}

let vmManager = VMManager(runtimeConfig: runtimeConfig)
signal(SIGPIPE, SIG_IGN)

let server = UnixSocketServer(socketPath: socketPath) { request in
    do {
        switch request.action {
        case "create_vm":
            let vm = await vmManager.createVM(vmID: request.vmID, cpuCores: request.cpuCores, memoryMB: request.memoryMB)
            return APIResponse(
                ok: true,
                requestID: request.requestID,
                message: VirtualizationSupport.statusMessage(),
                error: nil,
                data: [
                    "vm_id": vm.id,
                    "status": vm.status.rawValue,
                    "cpu_cores": "\(vm.cpuCores)",
                    "memory_mb": "\(vm.memoryMB)"
                ]
            )

        case "run_job":
            guard let vmID = request.vmID else {
                throw VMManagerError.invalidRequest("vm_id is required")
            }
            guard let cmd = request.cmd else {
                throw VMManagerError.invalidRequest("cmd is required")
            }
            let result = try await vmManager.runJob(
                vmID: vmID,
                cmd: cmd,
                maxDurationSeconds: request.maxDurationSeconds ?? 60,
                env: request.env
            )
            return APIResponse(
                ok: true,
                requestID: request.requestID,
                message: nil,
                error: nil,
                data: [
                    "vm_id": vmID,
                    "exit_code": "\(result.exitCode)",
                    "timed_out": result.timedOut ? "true" : "false",
                    "stdout": result.stdout,
                    "stderr": result.stderr,
                    "result_dir": result.resultDir
                ]
            )

        case "get_status":
            guard let vmID = request.vmID else {
                throw VMManagerError.invalidRequest("vm_id is required")
            }
            let vm = try await vmManager.getStatus(vmID: vmID)
            return APIResponse(
                ok: true,
                requestID: request.requestID,
                message: nil,
                error: nil,
                data: [
                    "vm_id": vm.id,
                    "status": vm.status.rawValue,
                    "last_result_dir": vm.lastResultDir ?? ""
                ]
            )

        case "destroy_vm":
            guard let vmID = request.vmID else {
                throw VMManagerError.invalidRequest("vm_id is required")
            }
            try await vmManager.destroyVM(vmID: vmID)
            return APIResponse(
                ok: true,
                requestID: request.requestID,
                message: "vm destroyed",
                error: nil,
                data: ["vm_id": vmID]
            )

        default:
            throw VMManagerError.invalidRequest("unknown action: \(request.action)")
        }
    } catch {
        return APIResponse(
            ok: false,
            requestID: request.requestID,
            message: nil,
            error: detailedErrorMessage(error),
            data: nil
        )
    }
}

do {
    try server.start()
    print("DCN VM Manager running. socket=\(socketPath)")
    print("DCN VM runtime config: \(vmManager.runtimeSummary())")
    dispatchMain()
} catch {
    fputs("failed to start server: \(detailedErrorMessage(error))\n", stderr)
    exit(1)
}
