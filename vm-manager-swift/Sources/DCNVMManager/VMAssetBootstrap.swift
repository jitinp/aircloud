import Dispatch
import Foundation

#if canImport(CryptoKit)
import CryptoKit
#endif

private struct VMAssetManifest: Codable {
    let schemaVersion: Int
    let defaultVersion: String
    let versions: [String: VMAssetVersion]

    enum CodingKeys: String, CodingKey {
        case schemaVersion = "schema_version"
        case defaultVersion = "default_version"
        case versions
    }
}

private struct VMAssetVersion: Codable {
    let kernel: VMAssetFile
    let initrd: VMAssetFile?
    let baseDisk: VMAssetFile
    let kernelCommandLine: String?

    enum CodingKeys: String, CodingKey {
        case kernel
        case initrd
        case baseDisk = "base_disk"
        case kernelCommandLine = "kernel_cmdline"
    }
}

private struct VMAssetFile: Codable {
    let url: String
    let sha256: String
    let filename: String?
}

enum VMAssetBootstrap {
    static func resolveRuntimeConfig(
        kernelPath: String?,
        initrdPath: String?,
        baseDiskPath: String?,
        kernelCommandLineOverride: String?,
        networkMode: VMNetworkMode,
        manifestLocation: String?,
        assetsDirectory: String?,
        assetsVersion: String?
    ) throws -> VMRuntimeConfig {
        let hasKernel = (kernelPath?.isEmpty == false)
        let hasBaseDisk = (baseDiskPath?.isEmpty == false)

        if hasKernel || hasBaseDisk {
            guard let kernelPath, !kernelPath.isEmpty else {
                throw VMManagerError.invalidConfig("explicit VM config requires --vm-kernel-path together with --vm-base-disk-path")
            }
            guard let baseDiskPath, !baseDiskPath.isEmpty else {
                throw VMManagerError.invalidConfig("explicit VM config requires --vm-base-disk-path together with --vm-kernel-path")
            }
            return VMRuntimeConfig(
                kernelPath: kernelPath,
                initrdPath: initrdPath,
                baseDiskPath: baseDiskPath,
                kernelCommandLine: kernelCommandLineOverride ?? "console=hvc0 root=/dev/vda rw",
                networkMode: networkMode
            )
        }

        let installer = try VMAssetInstaller(
            manifestLocation: manifestLocation,
            assetsDirectory: assetsDirectory
        )
        return try installer.installRuntimeConfig(
            versionOverride: assetsVersion,
            kernelCommandLineOverride: kernelCommandLineOverride,
            networkMode: networkMode
        )
    }
}

private final class VMAssetInstaller {
    private let manifestURL: URL
    private let assetsRootURL: URL
    private let fileManager = FileManager.default

    init(manifestLocation: String?, assetsDirectory: String?) throws {
        guard let manifestLocation, !manifestLocation.isEmpty else {
            throw VMManagerError.invalidConfig(
                "missing VM assets. Provide explicit --vm-kernel-path/--vm-base-disk-path or set --assets-manifest-url"
            )
        }
        self.manifestURL = try Self.url(from: manifestLocation)
        self.assetsRootURL = try Self.resolveAssetsRootURL(from: assetsDirectory)
    }

    func installRuntimeConfig(
        versionOverride: String?,
        kernelCommandLineOverride: String?,
        networkMode: VMNetworkMode
    ) throws -> VMRuntimeConfig {
        let manifest = try loadManifest()
        let selectedVersion = versionOverride ?? manifest.defaultVersion

        guard let version = manifest.versions[selectedVersion] else {
            throw VMManagerError.invalidConfig("manifest version not found: \(selectedVersion)")
        }

        let versionDir = assetsRootURL.appendingPathComponent(selectedVersion, isDirectory: true)
        try fileManager.createDirectory(at: versionDir, withIntermediateDirectories: true)

        let kernelPath = try ensureAsset(version.kernel, label: "kernel", into: versionDir)
        let initrdPath: String?
        if let initrd = version.initrd {
            initrdPath = try ensureAsset(initrd, label: "initrd", into: versionDir)
        } else {
            initrdPath = nil
        }
        let baseDiskPath = try ensureAsset(version.baseDisk, label: "base_disk", into: versionDir)

        let kernelCommandLine = kernelCommandLineOverride ?? version.kernelCommandLine ?? "console=hvc0 root=/dev/vda rw"

        return VMRuntimeConfig(
            kernelPath: kernelPath,
            initrdPath: initrdPath,
            baseDiskPath: baseDiskPath,
            kernelCommandLine: kernelCommandLine,
            networkMode: networkMode
        )
    }

    private func loadManifest() throws -> VMAssetManifest {
        let data = try readData(from: manifestURL)
        let decoder = JSONDecoder()
        do {
            return try decoder.decode(VMAssetManifest.self, from: data)
        } catch {
            throw VMManagerError.invalidConfig("failed to parse asset manifest: \(error.localizedDescription)")
        }
    }

    private func ensureAsset(_ asset: VMAssetFile, label: String, into directory: URL) throws -> String {
        let expectedSHA = normalizedSHA256(asset.sha256)
        guard expectedSHA.count == 64 else {
            throw VMManagerError.invalidConfig("\(label) has invalid sha256 in manifest")
        }

        let sourceURL = try resolveAssetURL(from: asset.url)
        let filename = resolvedFilename(for: asset, sourceURL: sourceURL)
        let destinationURL = directory.appendingPathComponent(filename)

        if fileManager.fileExists(atPath: destinationURL.path), try fileSHA256(destinationURL) == expectedSHA {
            return destinationURL.path
        }

        let tempURL = directory.appendingPathComponent(".tmp-\(UUID().uuidString)-\(filename)")
        defer { try? fileManager.removeItem(at: tempURL) }

        try fetch(from: sourceURL, to: tempURL)
        let actualSHA = try fileSHA256(tempURL)
        guard actualSHA == expectedSHA else {
            throw VMManagerError.invalidConfig("\(label) sha256 mismatch. expected \(expectedSHA), got \(actualSHA)")
        }

        if fileManager.fileExists(atPath: destinationURL.path) {
            try fileManager.removeItem(at: destinationURL)
        }
        try fileManager.moveItem(at: tempURL, to: destinationURL)

        return destinationURL.path
    }

    private func resolvedFilename(for asset: VMAssetFile, sourceURL: URL) -> String {
        if let filename = asset.filename, !filename.isEmpty {
            return filename
        }
        let fallback = sourceURL.lastPathComponent
        if !fallback.isEmpty {
            return fallback
        }
        return UUID().uuidString
    }

    private func fetch(from sourceURL: URL, to destinationURL: URL) throws {
        if sourceURL.isFileURL {
            try fileManager.copyItem(at: sourceURL, to: destinationURL)
            return
        }

        guard let scheme = sourceURL.scheme?.lowercased(), scheme == "https" || scheme == "http" else {
            throw VMManagerError.invalidConfig("unsupported asset URL scheme for \(sourceURL.absoluteString)")
        }

        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 60
        configuration.timeoutIntervalForResource = 3600
        let session = URLSession(configuration: configuration)
        defer { session.finishTasksAndInvalidate() }

        let semaphore = DispatchSemaphore(value: 0)
        var result: Result<URL, Error>?
        let task = session.downloadTask(with: sourceURL) { tempFileURL, response, error in
            defer { semaphore.signal() }
            if let error {
                result = .failure(error)
                return
            }
            guard let response = response as? HTTPURLResponse else {
                result = .failure(VMManagerError.invalidConfig("invalid response for \(sourceURL.absoluteString)"))
                return
            }
            guard (200...299).contains(response.statusCode) else {
                result = .failure(VMManagerError.invalidConfig("download failed \(sourceURL.absoluteString): HTTP \(response.statusCode)"))
                return
            }
            guard let tempFileURL else {
                result = .failure(VMManagerError.invalidConfig("download failed for \(sourceURL.absoluteString): empty temp file"))
                return
            }
            result = .success(tempFileURL)
        }
        task.resume()

        semaphore.wait()
        let downloadedURL = try result?.get() ?? {
            throw VMManagerError.invalidConfig("download failed for \(sourceURL.absoluteString)")
        }()
        try fileManager.moveItem(at: downloadedURL, to: destinationURL)
    }

    private func readData(from url: URL) throws -> Data {
        if url.isFileURL {
            return try Data(contentsOf: url)
        }

        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 30
        configuration.timeoutIntervalForResource = 120
        let session = URLSession(configuration: configuration)
        defer { session.finishTasksAndInvalidate() }

        let semaphore = DispatchSemaphore(value: 0)
        var result: Result<Data, Error>?
        let task = session.dataTask(with: url) { data, response, error in
            defer { semaphore.signal() }
            if let error {
                result = .failure(error)
                return
            }
            guard let response = response as? HTTPURLResponse else {
                result = .failure(VMManagerError.invalidConfig("invalid response for manifest \(url.absoluteString)"))
                return
            }
            guard (200...299).contains(response.statusCode) else {
                result = .failure(VMManagerError.invalidConfig("manifest request failed \(url.absoluteString): HTTP \(response.statusCode)"))
                return
            }
            result = .success(data ?? Data())
        }
        task.resume()

        semaphore.wait()
        return try result?.get() ?? {
            throw VMManagerError.invalidConfig("failed to read manifest \(url.absoluteString)")
        }()
    }

    private static func resolveAssetsRootURL(from value: String?) throws -> URL {
        if let value, !value.isEmpty {
            return expandPath(value)
        }

        guard let appSupport = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first else {
            throw VMManagerError.invalidConfig("unable to resolve Application Support directory")
        }
        return appSupport
            .appendingPathComponent("DCN", isDirectory: true)
            .appendingPathComponent("assets", isDirectory: true)
    }

    private static func url(from value: String) throws -> URL {
        if let parsed = URL(string: value), parsed.scheme != nil {
            return parsed
        }
        return expandPath(value)
    }

    private func resolveAssetURL(from value: String) throws -> URL {
        if let parsed = URL(string: value), parsed.scheme != nil {
            return parsed
        }

        if value.hasPrefix("/") || value.hasPrefix("~") {
            return Self.expandPath(value)
        }

        if manifestURL.isFileURL {
            let baseDir = manifestURL.deletingLastPathComponent()
            return URL(fileURLWithPath: value, relativeTo: baseDir).standardizedFileURL
        }

        if let relative = URL(string: value, relativeTo: manifestURL) {
            return relative.absoluteURL
        }

        throw VMManagerError.invalidConfig("invalid asset URL value: \(value)")
    }

    private static func expandPath(_ path: String) -> URL {
        let nsPath = (path as NSString).expandingTildeInPath
        return URL(fileURLWithPath: nsPath)
    }

    private func normalizedSHA256(_ value: String) -> String {
        value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }

    private func fileSHA256(_ url: URL) throws -> String {
        #if canImport(CryptoKit)
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }

        var hasher = SHA256()
        while true {
            guard let chunk = try handle.read(upToCount: 1024 * 1024), !chunk.isEmpty else {
                break
            }
            hasher.update(data: chunk)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
        #else
        throw VMManagerError.invalidConfig("CryptoKit is required for sha256 verification")
        #endif
    }
}
