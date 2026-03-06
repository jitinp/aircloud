import Foundation

actor VMManager {
    private let runtimeConfig: VMRuntimeConfig
    private let vmRunner: LinuxVMJobRunner
    private var vms: [String: VMRecord] = [:]

    init(runtimeConfig: VMRuntimeConfig) {
        self.runtimeConfig = runtimeConfig
        self.vmRunner = LinuxVMJobRunner(config: runtimeConfig)
    }

    func createVM(vmID: String?, cpuCores: Int?, memoryMB: Int?) -> VMRecord {
        let id = vmID ?? UUID().uuidString
        let cpu = max(1, cpuCores ?? 1)
        let memory = max(256, memoryMB ?? 512)

        let existing = vms[id]
        if var existing {
            existing.status = .idle
            vms[id] = existing
            return existing
        }

        let vm = VMRecord(id: id, cpuCores: cpu, memoryMB: memory, status: .created, lastResultDir: nil)
        vms[id] = vm
        return vm
    }

    func destroyVM(vmID: String) throws {
        guard var vm = vms[vmID] else {
            throw VMManagerError.vmNotFound
        }
        vm.status = .destroyed
        vms[vmID] = vm
    }

    func getStatus(vmID: String) throws -> VMRecord {
        guard let vm = vms[vmID] else {
            throw VMManagerError.vmNotFound
        }
        return vm
    }

    func runJob(vmID: String, cmd: String, maxDurationSeconds: Int, env: [String: String]?) throws -> JobRunResult {
        guard var vm = vms[vmID] else {
            throw VMManagerError.vmNotFound
        }
        if vm.status == .destroyed {
            throw VMManagerError.vmDestroyed
        }

        vm.status = .running
        vms[vmID] = vm

        do {
            let result = try vmRunner.run(
                vmID: vmID,
                cpuCores: vm.cpuCores,
                memoryMB: vm.memoryMB,
                cmd: cmd,
                maxDurationSeconds: max(1, maxDurationSeconds),
                env: env
            )
            vm.status = .idle
            vm.lastResultDir = result.resultDir
            vms[vmID] = vm
            return result
        } catch {
            vm.status = .failed
            vms[vmID] = vm
            throw error
        }
    }

    nonisolated func runtimeSummary() -> String {
        let initrd = runtimeConfig.initrdPath ?? "(none)"
        return "kernel=\(runtimeConfig.kernelPath), initrd=\(initrd), disk=\(runtimeConfig.baseDiskPath), network=\(runtimeConfig.networkMode.rawValue)"
    }
}
