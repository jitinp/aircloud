import Darwin
import Foundation

#if canImport(Virtualization)
import Virtualization

private let jobRequestPrefix = "DCN_JOB_JSON_BASE64:"
private let jobResultPrefix = "DCN_RESULT_JSON_BASE64:"
private let guestReadyMarker = "DCN_GUEST_READY"

private struct GuestCommandEnvelope: Codable {
    let protocolVersion: Int
    let vmID: String
    let cmd: String
    let env: [String: String]
    let maxDurationSeconds: Int
    let outputDir: String

    enum CodingKeys: String, CodingKey {
        case protocolVersion = "protocol_version"
        case vmID = "vm_id"
        case cmd
        case env
        case maxDurationSeconds = "max_duration_seconds"
        case outputDir = "output_dir"
    }
}

private struct GuestResultEnvelope: Codable {
    let exitCode: Int32
    let stdout: String
    let stderr: String
    let outputTarGzBase64: String?

    enum CodingKeys: String, CodingKey {
        case exitCode = "exit_code"
        case stdout
        case stderr
        case outputTarGzBase64 = "output_tgz_b64"
    }
}

private final class SerialCollector {
    private let lock = NSLock()
    private var buffer = Data()

    func append(_ data: Data) {
        guard !data.isEmpty else {
            return
        }
        lock.lock()
        buffer.append(data)
        lock.unlock()
    }

    func text() -> String {
        lock.lock()
        let data = buffer
        lock.unlock()
        return String(decoding: data, as: UTF8.self)
    }
}

private final class VMStopObserver: NSObject, VZVirtualMachineDelegate {
    private let semaphore = DispatchSemaphore(value: 0)
    private let lock = NSLock()
    private var stopError: Error?
    private var didStop = false

    func guestDidStop(_ virtualMachine: VZVirtualMachine) {
        lock.lock()
        didStop = true
        lock.unlock()
        semaphore.signal()
    }

    func virtualMachine(_ virtualMachine: VZVirtualMachine, didStopWithError error: Error) {
        lock.lock()
        stopError = error
        didStop = true
        lock.unlock()
        semaphore.signal()
    }

    func waitForStop(timeoutSeconds: Int) -> Bool {
        semaphore.wait(timeout: .now() + .seconds(timeoutSeconds)) == .success
    }

    func error() -> Error? {
        lock.lock()
        defer { lock.unlock() }
        return stopError
    }

    func hasStopped() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        return didStop
    }
}

final class LinuxVMJobRunner {
    private let config: VMRuntimeConfig

    init(config: VMRuntimeConfig) {
        self.config = config
    }

    func run(vmID: String, cpuCores: Int, memoryMB: Int, cmd: String, maxDurationSeconds: Int, env: [String: String]?) throws -> JobRunResult {
        try validateRuntimeFiles()

        let fm = FileManager.default
        let resultDirURL = fm.temporaryDirectory.appendingPathComponent("dcn-job-\(UUID().uuidString)", isDirectory: true)
        let outputDirURL = resultDirURL.appendingPathComponent("output", isDirectory: true)
        let diskURL = resultDirURL.appendingPathComponent("rootfs.raw")

        try fm.createDirectory(at: resultDirURL, withIntermediateDirectories: true)
        try fm.createDirectory(at: outputDirURL, withIntermediateDirectories: true)
        try cloneBaseDisk(from: URL(fileURLWithPath: config.baseDiskPath), to: diskURL)

        let hostToGuest = Pipe()
        let guestToHost = Pipe()
        let serialAttachment = VZFileHandleSerialPortAttachment(
            fileHandleForReading: hostToGuest.fileHandleForReading,
            fileHandleForWriting: guestToHost.fileHandleForWriting
        )

        let serialCollector = SerialCollector()
        guestToHost.fileHandleForReading.readabilityHandler = { handle in
            let data = handle.availableData
            if data.isEmpty {
                return
            }
            serialCollector.append(data)
        }

        let vmConfig = try buildVirtualMachineConfiguration(
            vmID: vmID,
            cpuCores: cpuCores,
            memoryMB: memoryMB,
            serialAttachment: serialAttachment,
            diskURL: diskURL
        )

        let vmQueue = DispatchQueue(label: "dcn.vm.\(vmID)")
        let virtualMachine = VZVirtualMachine(configuration: vmConfig, queue: vmQueue)
        let observer = VMStopObserver()
        virtualMachine.delegate = observer

        try startVirtualMachine(virtualMachine, on: vmQueue)
        _ = waitForGuestReady(serialCollector, timeoutSeconds: 10)

        let commandEnvelope = GuestCommandEnvelope(
            protocolVersion: 1,
            vmID: vmID,
            cmd: cmd,
            env: sanitizedGuestEnv(env),
            maxDurationSeconds: maxDurationSeconds,
            outputDir: "/output"
        )
        try sendGuestCommand(commandEnvelope, to: hostToGuest.fileHandleForWriting)

        let didStopInTime = observer.waitForStop(timeoutSeconds: maxDurationSeconds)
        var timedOut = false
        if !didStopInTime {
            timedOut = true
            forceStopVirtualMachine(virtualMachine, on: vmQueue)
            _ = observer.waitForStop(timeoutSeconds: 5)
        }

        // Avoid blocking on readDataToEndOfFile when VM stop never fully completes.
        // readabilityHandler already collected all chunks delivered while VM was active.
        guestToHost.fileHandleForReading.readabilityHandler = nil

        let serialOutput = serialCollector.text()
        let guestResult = decodeGuestResult(from: serialOutput)

        let stdout: String
        let stderr: String
        let exitCode: Int32

        if let guestResult {
            stdout = guestResult.stdout
            var combinedStderr = guestResult.stderr
            if let stopError = observer.error() {
                combinedStderr += "\nvm stop error: \(stopError.localizedDescription)"
            }
            stderr = combinedStderr.trimmingCharacters(in: .whitespacesAndNewlines)
            exitCode = timedOut ? -1 : guestResult.exitCode
            if let outputTgz = guestResult.outputTarGzBase64 {
                try writeOutputArchive(outputTgz, to: resultDirURL, outputDirURL: outputDirURL)
            }
        } else {
            stdout = serialOutput
            var fallbackStderr = "guest did not return \(jobResultPrefix) envelope"
            if let stopError = observer.error() {
                fallbackStderr += "; vm stop error: \(stopError.localizedDescription)"
            }
            stderr = fallbackStderr
            exitCode = timedOut ? -1 : Int32(observer.hasStopped() ? 1 : -1)
        }

        try stdout.write(
            to: resultDirURL.appendingPathComponent("stdout.txt"),
            atomically: true,
            encoding: .utf8
        )
        try stderr.write(
            to: resultDirURL.appendingPathComponent("stderr.txt"),
            atomically: true,
            encoding: .utf8
        )

        return JobRunResult(
            exitCode: exitCode,
            timedOut: timedOut,
            stdout: stdout,
            stderr: stderr,
            resultDir: resultDirURL.path
        )
    }

    private func validateRuntimeFiles() throws {
        let fm = FileManager.default
        if !fm.fileExists(atPath: config.kernelPath) {
            throw VMManagerError.invalidConfig("kernel path does not exist: \(config.kernelPath)")
        }
        if !fm.fileExists(atPath: config.baseDiskPath) {
            throw VMManagerError.invalidConfig("base disk path does not exist: \(config.baseDiskPath)")
        }
        if let initrdPath = config.initrdPath, !fm.fileExists(atPath: initrdPath) {
            throw VMManagerError.invalidConfig("initrd path does not exist: \(initrdPath)")
        }
    }

    private func cloneBaseDisk(from source: URL, to destination: URL) throws {
        if clonefile(source.path, destination.path, 0) == 0 {
            return
        }
        try FileManager.default.copyItem(at: source, to: destination)
    }

    private func buildVirtualMachineConfiguration(
        vmID: String,
        cpuCores: Int,
        memoryMB: Int,
        serialAttachment: VZFileHandleSerialPortAttachment,
        diskURL: URL
    ) throws -> VZVirtualMachineConfiguration {
        let bootLoader = VZLinuxBootLoader(kernelURL: URL(fileURLWithPath: config.kernelPath))
        if let initrdPath = config.initrdPath {
            bootLoader.initialRamdiskURL = URL(fileURLWithPath: initrdPath)
        }
        bootLoader.commandLine = "\(config.kernelCommandLine) dcn_control=serial dcn_vm_id=\(vmID)"

        let vmConfig = VZVirtualMachineConfiguration()
        vmConfig.platform = VZGenericPlatformConfiguration()
        vmConfig.bootLoader = bootLoader
        vmConfig.cpuCount = clampedCPUCount(cpuCores)
        vmConfig.memorySize = clampedMemorySize(memoryMB)
        vmConfig.entropyDevices = [VZVirtioEntropyDeviceConfiguration()]

        let diskAttachment = try VZDiskImageStorageDeviceAttachment(
            url: diskURL,
            readOnly: false,
            cachingMode: .cached,
            synchronizationMode: .full
        )
        let rootBlockDevice = VZVirtioBlockDeviceConfiguration(attachment: diskAttachment)
        vmConfig.storageDevices = [rootBlockDevice]

        let serialPort = VZVirtioConsoleDeviceSerialPortConfiguration()
        serialPort.attachment = serialAttachment
        vmConfig.serialPorts = [serialPort]

        switch config.networkMode {
        case .none:
            vmConfig.networkDevices = []
        case .nat:
            let net = VZVirtioNetworkDeviceConfiguration()
            net.attachment = VZNATNetworkDeviceAttachment()
            vmConfig.networkDevices = [net]
        }

        try vmConfig.validate()
        return vmConfig
    }

    private func clampedCPUCount(_ requested: Int) -> Int {
        let minCPU = Int(VZVirtualMachineConfiguration.minimumAllowedCPUCount)
        let maxCPU = Int(VZVirtualMachineConfiguration.maximumAllowedCPUCount)
        return min(max(requested, minCPU), maxCPU)
    }

    private func clampedMemorySize(_ requestedMB: Int) -> UInt64 {
        let requestedBytes = UInt64(max(requestedMB, 256)) * 1024 * 1024
        let minMem = VZVirtualMachineConfiguration.minimumAllowedMemorySize
        let maxMem = VZVirtualMachineConfiguration.maximumAllowedMemorySize
        let clamped = min(max(requestedBytes, minMem), maxMem)
        let oneMB: UInt64 = 1024 * 1024
        return (clamped / oneMB) * oneMB
    }

    private func startVirtualMachine(_ vm: VZVirtualMachine, on queue: DispatchQueue) throws {
        let startSemaphore = DispatchSemaphore(value: 0)
        var startError: Error?
        queue.async {
            vm.start { result in
                if case .failure(let error) = result {
                    startError = error
                }
                startSemaphore.signal()
            }
        }

        let started = startSemaphore.wait(timeout: .now() + .seconds(20))
        guard started == .success else {
            throw VMManagerError.vmStartTimeout
        }
        if let startError {
            throw startError
        }
    }

    private func forceStopVirtualMachine(_ vm: VZVirtualMachine, on queue: DispatchQueue) {
        let stopSemaphore = DispatchSemaphore(value: 0)
        queue.async {
            if vm.canStop {
                vm.stop { _ in
                    stopSemaphore.signal()
                }
                return
            }

            if vm.canRequestStop {
                do {
                    try vm.requestStop()
                } catch {
                    _ = error
                }
            }
            stopSemaphore.signal()
        }
        _ = stopSemaphore.wait(timeout: .now() + .seconds(5))
    }

    private func sanitizedGuestEnv(_ env: [String: String]?) -> [String: String] {
        guard let env else {
            return [:]
        }
        var out: [String: String] = [:]
        for (key, value) in env {
            if key.range(of: "^[A-Za-z_][A-Za-z0-9_]*$", options: .regularExpression) != nil {
                out[key] = value
            }
        }
        return out
    }

    private func sendGuestCommand(_ envelope: GuestCommandEnvelope, to handle: FileHandle) throws {
        let payload = try JSONEncoder().encode(envelope)
        let line = jobRequestPrefix + payload.base64EncodedString() + "\n"
        try handle.write(contentsOf: Data(line.utf8))
    }

    private func waitForGuestReady(_ collector: SerialCollector, timeoutSeconds: Int) -> Bool {
        let deadline = Date().addingTimeInterval(TimeInterval(max(1, timeoutSeconds)))
        while Date() < deadline {
            if collector.text().contains(guestReadyMarker) {
                return true
            }
            Thread.sleep(forTimeInterval: 0.05)
        }
        return false
    }

    private func decodeGuestResult(from serialOutput: String) -> GuestResultEnvelope? {
        let pattern = NSRegularExpression.escapedPattern(for: jobResultPrefix) + "([A-Za-z0-9+/=]+)"
        if let regex = try? NSRegularExpression(pattern: pattern) {
            let nsText = serialOutput as NSString
            let matches = regex.matches(in: serialOutput, range: NSRange(location: 0, length: nsText.length))
            for match in matches.reversed() {
                guard match.numberOfRanges >= 2 else {
                    continue
                }
                let payloadB64 = nsText.substring(with: match.range(at: 1))
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                guard let payloadData = Data(base64Encoded: payloadB64, options: [.ignoreUnknownCharacters]),
                      let decoded = try? JSONDecoder().decode(GuestResultEnvelope.self, from: payloadData)
                else {
                    continue
                }
                return decoded
            }
        }
        return nil
    }

    private func writeOutputArchive(_ outputTgzBase64: String, to resultDirURL: URL, outputDirURL: URL) throws {
        guard let archiveData = Data(base64Encoded: outputTgzBase64) else {
            throw VMManagerError.vmRunnerProtocol("invalid output_tgz_b64")
        }

        let archiveURL = resultDirURL.appendingPathComponent("output.tgz")
        try archiveData.write(to: archiveURL)

        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/tar")
        process.arguments = ["-xzf", archiveURL.path, "-C", outputDirURL.path]

        do {
            try process.run()
            process.waitUntilExit()
        } catch {
            throw VMManagerError.vmRunnerProtocol("failed to extract output archive: \(error.localizedDescription)")
        }

        if process.terminationStatus != 0 {
            throw VMManagerError.vmRunnerProtocol("output archive extraction failed with status \(process.terminationStatus)")
        }
    }
}

#else

final class LinuxVMJobRunner {
    init(config: VMRuntimeConfig) {
        _ = config
    }

    func run(vmID: String, cpuCores: Int, memoryMB: Int, cmd: String, maxDurationSeconds: Int, env: [String: String]?) throws -> JobRunResult {
        _ = vmID
        _ = cpuCores
        _ = memoryMB
        _ = cmd
        _ = maxDurationSeconds
        _ = env
        throw VMManagerError.virtualizationUnavailable
    }
}

#endif
