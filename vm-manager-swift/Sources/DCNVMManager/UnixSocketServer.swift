import Foundation
import Darwin

final class UnixSocketServer {
    private let socketPath: String
    private let queue = DispatchQueue(label: "dcn.vmmanager.socket", qos: .userInitiated, attributes: .concurrent)
    private let handler: (APIRequest) async -> APIResponse
    private var serverFD: Int32 = -1

    init(socketPath: String, handler: @escaping (APIRequest) async -> APIResponse) {
        self.socketPath = socketPath
        self.handler = handler
    }

    func start() throws {
        if FileManager.default.fileExists(atPath: socketPath) {
            try FileManager.default.removeItem(atPath: socketPath)
        }

        serverFD = Darwin.socket(AF_UNIX, SOCK_STREAM, 0)
        guard serverFD >= 0 else {
            throw NSError(domain: "UnixSocketServer", code: Int(errno), userInfo: [NSLocalizedDescriptionKey: "socket() failed: \(String(cString: strerror(errno)))"])
        }

        var addr = sockaddr_un()
        addr.sun_family = sa_family_t(AF_UNIX)
        addr.sun_len = UInt8(MemoryLayout<sockaddr_un>.size)

        let pathBytes = socketPath.utf8CString
        let maxPathLength = MemoryLayout.size(ofValue: addr.sun_path)
        guard pathBytes.count <= maxPathLength else {
            Darwin.close(serverFD)
            throw NSError(domain: "UnixSocketServer", code: 1, userInfo: [NSLocalizedDescriptionKey: "socket path too long: \(socketPath)"])
        }

        withUnsafeMutablePointer(to: &addr.sun_path) { ptr in
            _ = pathBytes.withUnsafeBufferPointer { pathPtr in
                memcpy(ptr, pathPtr.baseAddress!, pathBytes.count)
            }
        }

        let bindResult = withUnsafePointer(to: &addr) { ptr -> Int32 in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sockPtr in
                Darwin.bind(serverFD, sockPtr, socklen_t(MemoryLayout<sockaddr_un>.size))
            }
        }

        guard bindResult == 0 else {
            let err = errno
            Darwin.close(serverFD)
            throw NSError(domain: "UnixSocketServer", code: Int(err), userInfo: [NSLocalizedDescriptionKey: "bind() failed: \(String(cString: strerror(err)))"])
        }

        guard Darwin.listen(serverFD, SOMAXCONN) == 0 else {
            let err = errno
            Darwin.close(serverFD)
            throw NSError(domain: "UnixSocketServer", code: Int(err), userInfo: [NSLocalizedDescriptionKey: "listen() failed: \(String(cString: strerror(err)))"])
        }

        print("socket listening on \(socketPath)")
        queue.async { [weak self] in
            self?.acceptLoop()
        }
    }

    private func acceptLoop() {
        while true {
            let clientFD = Darwin.accept(serverFD, nil, nil)
            if clientFD < 0 {
                if errno == EINTR {
                    continue
                }
                fputs("accept() failed: \(String(cString: strerror(errno)))\n", stderr)
                continue
            }

            queue.async { [weak self] in
                self?.handleClient(fd: clientFD)
            }
        }
    }

    private func handleClient(fd: Int32) {
        defer { Darwin.close(fd) }
        var buffer = Data()
        var scratch = [UInt8](repeating: 0, count: 4096)

        while true {
            let readCount = Darwin.read(fd, &scratch, scratch.count)
            if readCount < 0 {
                if errno == EINTR {
                    continue
                }
                fputs("client read error: \(String(cString: strerror(errno)))\n", stderr)
                break
            }
            if readCount == 0 {
                break
            }

            buffer.append(contentsOf: scratch[0..<readCount])

            while let newline = buffer.firstIndex(of: 0x0A) {
                let line = Data(buffer[..<newline])
                buffer.removeSubrange(...newline)

                let response = waitForResponse(line: line)
                send(response: response, onFD: fd)
            }
        }
    }

    private func waitForResponse(line: Data) -> APIResponse {
        let semaphore = DispatchSemaphore(value: 0)
        let box = ResponseBox(
            APIResponse(ok: false, requestID: nil, message: nil, error: "internal server error", data: nil)
        )

        Task {
            let response = await process(line: line)
            box.set(response)
            semaphore.signal()
        }

        semaphore.wait()
        return box.get()
    }

    private func process(line: Data) async -> APIResponse {
        let decoder = JSONDecoder()
        do {
            let request = try decoder.decode(APIRequest.self, from: line)
            return await handler(request)
        } catch {
            return APIResponse(
                ok: false,
                requestID: nil,
                message: nil,
                error: "invalid JSON request: \(error.localizedDescription)",
                data: nil
            )
        }
    }

    private func send(response: APIResponse, onFD fd: Int32) {
        let encoder = JSONEncoder()
        do {
            var payload = try encoder.encode(response)
            payload.append(0x0A)
            try payload.withUnsafeBytes { rawBuffer in
                guard let baseAddress = rawBuffer.baseAddress else { return }
                var sent = 0
                while sent < rawBuffer.count {
                    let wrote = Darwin.write(fd, baseAddress.advanced(by: sent), rawBuffer.count - sent)
                    if wrote < 0 {
                        if errno == EINTR {
                            continue
                        }
                        throw NSError(
                            domain: "UnixSocketServer",
                            code: Int(errno),
                            userInfo: [NSLocalizedDescriptionKey: "write() failed: \(String(cString: strerror(errno)))"]
                        )
                    }
                    sent += wrote
                }
            }
        } catch {
            fputs("send error: \(error.localizedDescription)\n", stderr)
        }
    }
}

final class ResponseBox: @unchecked Sendable {
    private let lock = NSLock()
    private var value: APIResponse

    init(_ value: APIResponse) {
        self.value = value
    }

    func set(_ value: APIResponse) {
        lock.lock()
        self.value = value
        lock.unlock()
    }

    func get() -> APIResponse {
        lock.lock()
        defer { lock.unlock() }
        return value
    }
}
