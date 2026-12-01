import Foundation
import Network
import CommonCrypto

final class CDPBridgeServer {
    private let logger = BridgeLogger.shared
    private let queue = DispatchQueue(label: "com.hermes.browserbridge.cdpserver")

    private var cdpListener: NWListener?
    private var extListener: NWListener?

    private var localCdpPort: Int = 9222
    private var extensionWsPort: Int = 9223

    private var extensionConnection: NWConnection?
    private var extensionUserAgent: String = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"

    private var cdpClients: [ObjectIdentifier: CDPClientConnection] = [:]
    private var pendingBridgeRequests: [String: (Result<Any?, Error>) -> Void] = [:]
    private var requestCounter: Int = 0

    var onExtensionConnectionChanged: ((Bool, String?) -> Void)?
    var onServerError: ((String) -> Void)?

    var isExtensionConnected: Bool {
        queue.sync { extensionConnection != nil }
    }

    func start(localCdpPort: Int, extensionWsPort: Int) throws {
        stop()
        self.localCdpPort = localCdpPort
        self.extensionWsPort = extensionWsPort

        try startExtensionListener(port: extensionWsPort)
        try startCdpListener(port: localCdpPort)
        logger.log("CDP server listening on 127.0.0.1:\(localCdpPort), Extension WS on 127.0.0.1:\(extensionWsPort)")
    }

    func stop() {
        queue.sync {
            cdpListener?.cancel()
            cdpListener = nil
            extListener?.cancel()
            extListener = nil

            extensionConnection?.cancel()
            extensionConnection = nil

            for client in cdpClients.values {
                client.close()
            }
            cdpClients.removeAll()

            for (_, completion) in pendingBridgeRequests {
                completion(.failure(NSError(domain: "CDPBridge", code: -1, userInfo: [NSLocalizedDescriptionKey: "Bridge stopped"])))
            }
            pendingBridgeRequests.removeAll()
        }
        DispatchQueue.main.async {
            self.onExtensionConnectionChanged?(false, nil)
        }
    }

    private func startExtensionListener(port: Int) throws {
        guard let nwPort = NWEndpoint.Port(rawValue: UInt16(port)) else {
            throw NSError(domain: "CDPBridge", code: 1, userInfo: [NSLocalizedDescriptionKey: "Invalid extension port \(port)"])
        }
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: .ipv4(.loopback), port: nwPort)
        let wsOptions = NWProtocolWebSocket.Options()
        wsOptions.autoReplyPing = true
        params.defaultProtocolStack.applicationProtocols.insert(wsOptions, at: 0)

        let listener = try NWListener(using: params)
        listener.stateUpdateHandler = { [weak self] state in
            if case .failed(let err) = state {
                self?.logger.log("Extension WS listener failed: \(err.localizedDescription)", level: "ERROR")
                DispatchQueue.main.async {
                    self?.onServerError?(L10n.tr("Порт расширения \(port): \(err.localizedDescription)", "Extension port \(port): \(err.localizedDescription)"))
                }
            }
        }
        listener.newConnectionHandler = { [weak self] conn in
            self?.handleNewExtensionConnection(conn)
        }
        listener.start(queue: queue)
        self.extListener = listener
    }

    private func startCdpListener(port: Int) throws {
        guard let nwPort = NWEndpoint.Port(rawValue: UInt16(port)) else {
            throw NSError(domain: "CDPBridge", code: 2, userInfo: [NSLocalizedDescriptionKey: "Invalid CDP port \(port)"])
        }
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: .ipv4(.loopback), port: nwPort)

        let listener = try NWListener(using: params)
        listener.stateUpdateHandler = { [weak self] state in
            if case .failed(let err) = state {
                self?.logger.log("CDP listener failed on port \(port): \(err.localizedDescription)", level: "ERROR")
                DispatchQueue.main.async {
                    self?.onServerError?(L10n.tr("Локальный порт \(port) занят или недоступен: \(err.localizedDescription)", "Local port \(port) is busy or unavailable: \(err.localizedDescription)"))
                }
            }
        }
        listener.newConnectionHandler = { [weak self] conn in
            self?.handleNewCdpConnection(conn)
        }
        listener.start(queue: queue)
        self.cdpListener = listener
    }

    // MARK: - Extension WebSocket Handling

    private func handleNewExtensionConnection(_ conn: NWConnection) {
        if let old = extensionConnection {
            old.cancel()
        }
        extensionConnection = conn
        conn.stateUpdateHandler = { [weak self] state in
            guard let self else { return }
            switch state {
            case .ready:
                self.logger.log("Chrome extension connected")
                DispatchQueue.main.async {
                    self.onExtensionConnectionChanged?(true, nil)
                }
                self.receiveExtensionMessage(conn)
            case .failed(let err):
                self.logger.log("Chrome extension disconnected: \(err.localizedDescription)", level: "WARN")
                if self.extensionConnection === conn {
                    self.extensionConnection = nil
                    DispatchQueue.main.async {
                        self.onExtensionConnectionChanged?(false, nil)
                    }
                }
            case .cancelled:
                if self.extensionConnection === conn {
                    self.extensionConnection = nil
                    DispatchQueue.main.async {
                        self.onExtensionConnectionChanged?(false, nil)
                    }
                }
            default:
                break
            }
        }
        conn.start(queue: queue)
    }

    private func receiveExtensionMessage(_ conn: NWConnection) {
        conn.receiveMessage { [weak self] data, context, _, error in
            guard let self else { return }
            if let error {
                self.logger.log("Extension receive error: \(error.localizedDescription)", level: "WARN")
                conn.cancel()
                return
            }

            if let data, !data.isEmpty,
               let metadata = context?.protocolMetadata(definition: NWProtocolWebSocket.definition) as? NWProtocolWebSocket.Metadata {
                switch metadata.opcode {
                case .text, .binary:
                    self.processExtensionJson(data)
                case .close:
                    conn.cancel()
                    return
                default:
                    break
                }
            }

            if conn.state == .ready {
                self.receiveExtensionMessage(conn)
            }
        }
    }

    private func sendToExtension(_ dict: [String: Any]) {
        guard let conn = extensionConnection,
              let data = try? JSONSerialization.data(withJSONObject: dict) else {
            return
        }
        let metadata = NWProtocolWebSocket.Metadata(opcode: .text)
        let context = NWConnection.ContentContext(identifier: "textMessage", metadata: [metadata])
        conn.send(content: data, contentContext: context, isComplete: true, completion: .contentProcessed { _ in })
    }

    private func processExtensionJson(_ data: Data) {
        guard let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let type = json["type"] as? String else {
            return
        }

        switch type {
        case "hello":
            if let ua = json["userAgent"] as? String, !ua.isEmpty {
                extensionUserAgent = ua
            }
            let mode = json["mode"] as? String ?? "auto"
            logger.log("Extension hello (mode=\(mode))")
            DispatchQueue.main.async {
                self.onExtensionConnectionChanged?(true, mode)
            }

        case "pong":
            break

        case "bridge_response":
            guard let reqId = json["requestId"] as? String,
                  let completion = pendingBridgeRequests.removeValue(forKey: reqId) else {
                return
            }
            if let err = json["error"] as? String {
                completion(.failure(NSError(domain: "CDPBridge", code: -1, userInfo: [NSLocalizedDescriptionKey: err])))
            } else {
                completion(.success(json["result"]))
            }

        case "cdp_response":
            var payload: [String: Any] = [:]
            if let id = json["id"] { payload["id"] = id }
            if let sid = json["sessionId"] as? String { payload["sessionId"] = sid }
            if let error = json["error"] {
                payload["error"] = error
            } else {
                payload["result"] = json["result"] ?? [:]
            }
            broadcastToCdpClients(payload)

        case "cdp_event":
            var payload: [String: Any] = [
                "method": json["method"] as? String ?? "",
                "params": json["params"] ?? [:]
            ]
            if let sid = json["sessionId"] as? String {
                payload["sessionId"] = sid
            }
            broadcastToCdpClients(payload)

        default:
            break
        }
    }

    private func broadcastToCdpClients(_ dict: [String: Any]) {
        guard let data = try? JSONSerialization.data(withJSONObject: dict),
              let text = String(data: data, encoding: .utf8) else {
            return
        }
        for client in cdpClients.values {
            client.sendWebSocketText(text)
        }
    }

    private func callExtensionBridge(action: String, params: [String: Any] = [:], completion: @escaping (Result<Any?, Error>) -> Void) {
        queue.async { [weak self] in
            guard let self else { return }
            guard self.extensionConnection != nil else {
                completion(.failure(NSError(domain: "CDPBridge", code: 503, userInfo: [NSLocalizedDescriptionKey: "Chrome extension is not connected"])))
                return
            }
            self.requestCounter += 1
            let reqId = "req-\(self.requestCounter)"
            self.pendingBridgeRequests[reqId] = completion
            self.sendToExtension([
                "type": "bridge_request",
                "requestId": reqId,
                "action": action,
                "params": params
            ])
            self.queue.asyncAfter(deadline: .now() + 4.0) { [weak self] in
                if let cb = self?.pendingBridgeRequests.removeValue(forKey: reqId) {
                    cb(.failure(NSError(domain: "CDPBridge", code: 504, userInfo: [NSLocalizedDescriptionKey: "Extension request timed out"])))
                }
            }
        }
    }

    // MARK: - CDP Client Handling (HTTP + WebSocket on 9222)

    private func handleNewCdpConnection(_ conn: NWConnection) {
        let client = CDPClientConnection(connection: conn, queue: queue)
        let key = ObjectIdentifier(client)
        cdpClients[key] = client

        client.onHttpRequest = { [weak self] method, path in
            self?.handleHttpRequest(method: method, path: path, client: client)
        }
        client.onWebSocketMessage = { [weak self] text in
            self?.handleCdpClientMessage(text, client: client)
        }
        client.onClosed = { [weak self] in
            self?.cdpClients.removeValue(forKey: key)
        }
        client.start()
    }

    private func handleHttpRequest(method: String, path: String, client: CDPClientConnection) {
        let cleanPath = path.split(separator: "?", maxSplits: 1).first.map(String.init) ?? path

        if cleanPath == "/json/version" {
            let chromeVersion = extractChromeVersion(from: extensionUserAgent)
            let versionObj: [String: Any] = [
                "Browser": "Chrome/\(chromeVersion)",
                "Protocol-Version": "1.3",
                "User-Agent": extensionUserAgent,
                "V8-Version": "",
                "WebKit-Version": "",
                "webSocketDebuggerUrl": "ws://127.0.0.1:\(localCdpPort)/devtools/browser/hermes-bridge"
            ]
            client.sendHttpJson(status: "200 OK", object: versionObj)
            return
        }

        if cleanPath == "/json/list" || cleanPath == "/json" {
            callExtensionBridge(action: "listTargets") { [weak self] result in
                guard let self else { return }
                switch result {
                case .success(let raw):
                    let targets = (raw as? [[String: Any]]) ?? []
                    let mapped: [[String: Any]] = targets.map { t in
                        let tid = t["targetId"] as? String ?? "tab-0"
                        return [
                            "description": "",
                            "devtoolsFrontendUrl": "",
                            "id": tid,
                            "title": t["title"] as? String ?? "",
                            "type": "page",
                            "url": t["url"] as? String ?? "about:blank",
                            "webSocketDebuggerUrl": "ws://127.0.0.1:\(self.localCdpPort)/devtools/browser/hermes-bridge"
                        ]
                    }
                    client.sendHttpJson(status: "200 OK", object: mapped)
                case .failure(let err):
                    client.sendHttpJson(status: "503 Service Unavailable", object: ["error": err.localizedDescription])
                }
            }
            return
        }

        if cleanPath == "/json/new" {
            let urlParam = extractQueryParam(from: path) ?? "about:blank"
            callExtensionBridge(action: "createTarget", params: ["url": urlParam]) { [weak self] result in
                guard let self else { return }
                switch result {
                case .success(let raw):
                    let t = (raw as? [String: Any]) ?? [:]
                    let tid = t["targetId"] as? String ?? "tab-0"
                    client.sendHttpJson(status: "200 OK", object: [
                        "id": tid,
                        "title": t["title"] as? String ?? "",
                        "type": "page",
                        "url": t["url"] as? String ?? urlParam,
                        "webSocketDebuggerUrl": "ws://127.0.0.1:\(self.localCdpPort)/devtools/browser/hermes-bridge"
                    ])
                case .failure(let err):
                    client.sendHttpJson(status: "503 Service Unavailable", object: ["error": err.localizedDescription])
                }
            }
            return
        }

        client.sendHttpJson(status: "404 Not Found", object: ["error": "Not found: \(cleanPath)"])
    }

    private func handleCdpClientMessage(_ text: String, client: CDPClientConnection) {
        guard let data = text.data(using: .utf8),
              let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return
        }

        if extensionConnection == nil {
            if let id = json["id"] {
                let errResp: [String: Any] = [
                    "id": id,
                    "error": [
                        "code": -32000,
                        "message": "Chrome extension is not connected to Hermes Browser Bridge."
                    ]
                ]
                if let respData = try? JSONSerialization.data(withJSONObject: errResp),
                   let respText = String(data: respData, encoding: .utf8) {
                    client.sendWebSocketText(respText)
                }
            }
            return
        }

        var forward: [String: Any] = [
            "type": "cdp",
            "id": json["id"] ?? 0,
            "method": json["method"] as? String ?? "",
            "params": json["params"] ?? [:]
        ]
        if let sid = json["sessionId"] as? String {
            forward["sessionId"] = sid
        }
        sendToExtension(forward)
    }

    private func extractChromeVersion(from ua: String) -> String {
        if let range = ua.range(of: #"Chrome/([0-9.]+)"#, options: .regularExpression) {
            return String(ua[range]).replacingOccurrences(of: "Chrome/", with: "")
        }
        return "158.0.0.0"
    }

    private func extractQueryParam(from fullPath: String) -> String? {
        guard let idx = fullPath.firstIndex(of: "?") else { return nil }
        let query = String(fullPath[fullPath.index(after: idx)...])
        if query.isEmpty { return nil }
        if query.hasPrefix("url=") {
            return String(query.dropFirst(4)).removingPercentEncoding
        }
        return query.removingPercentEncoding
    }
}

// MARK: - HTTP + RFC 6455 WebSocket Connection

private final class CDPClientConnection {
    private let connection: NWConnection
    private let queue: DispatchQueue
    private var buffer = Data()
    private var isWebSocket = false

    var onHttpRequest: ((String, String) -> Void)?
    var onWebSocketMessage: ((String) -> Void)?
    var onClosed: (() -> Void)?

    init(connection: NWConnection, queue: DispatchQueue) {
        self.connection = connection
        self.queue = queue
    }

    func start() {
        connection.stateUpdateHandler = { [weak self] state in
            switch state {
            case .ready:
                self?.receiveLoop()
            case .failed, .cancelled:
                self?.onClosed?()
            default:
                break
            }
        }
        connection.start(queue: queue)
    }

    func close() {
        connection.cancel()
    }

    private func receiveLoop() {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 65536) { [weak self] data, _, isComplete, error in
            guard let self else { return }
            if let data, !data.isEmpty {
                self.buffer.append(data)
                if self.isWebSocket {
                    self.parseWebSocketFrames()
                } else {
                    self.parseHttpHandshake()
                }
            }
            if isComplete || error != nil {
                self.connection.cancel()
                self.onClosed?()
                return
            }
            self.receiveLoop()
        }
    }

    private func parseHttpHandshake() {
        guard let separatorRange = buffer.range(of: Data("\r\n\r\n".utf8)) else { return }
        let headerData = buffer.subdata(in: 0..<separatorRange.lowerBound)
        buffer.removeSubrange(0..<separatorRange.upperBound)

        guard let headerStr = String(data: headerData, encoding: .utf8) else {
            connection.cancel()
            return
        }

        let lines = headerStr.components(separatedBy: "\r\n")
        guard let requestLine = lines.first else {
            connection.cancel()
            return
        }
        let parts = requestLine.split(separator: " ")
        guard parts.count >= 2 else {
            connection.cancel()
            return
        }
        let method = String(parts[0])
        let path = String(parts[1])

        var headers: [String: String] = [:]
        for line in lines.dropFirst() {
            if let colon = line.firstIndex(of: ":") {
                let k = line[..<colon].trimmingCharacters(in: .whitespaces).lowercased()
                let v = line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces)
                headers[k] = v
            }
        }

        if headers["upgrade"]?.lowercased() == "websocket",
           let wsKey = headers["sec-websocket-key"] {
            let accept = computeWebSocketAccept(key: wsKey)
            let response =
                "HTTP/1.1 101 Switching Protocols\r\n" +
                "Upgrade: websocket\r\n" +
                "Connection: Upgrade\r\n" +
                "Sec-WebSocket-Accept: \(accept)\r\n\r\n"
            connection.send(content: Data(response.utf8), completion: .contentProcessed { [weak self] _ in
                self?.isWebSocket = true
                self?.parseWebSocketFrames()
            })
        } else {
            onHttpRequest?(method, path)
        }
    }

    func sendHttpJson(status: String, object: Any) {
        let body = (try? JSONSerialization.data(withJSONObject: object, options: [.prettyPrinted])) ?? Data("{}".utf8)
        let header =
            "HTTP/1.1 \(status)\r\n" +
            "Content-Type: application/json; charset=utf-8\r\n" +
            "Content-Length: \(body.count)\r\n" +
            "Connection: close\r\n\r\n"
        var full = Data(header.utf8)
        full.append(body)
        connection.send(content: full, completion: .contentProcessed { [weak self] _ in
            self?.connection.cancel()
        })
    }

    func sendWebSocketText(_ text: String) {
        sendWebSocketFrame(opcode: 0x1, payload: Data(text.utf8))
    }

    private func sendWebSocketFrame(opcode: UInt8, payload: Data) {
        var frame = Data()
        frame.append(0x80 | opcode) // FIN = 1
        let len = payload.count
        if len < 126 {
            frame.append(UInt8(len))
        } else if len <= 65535 {
            frame.append(126)
            var be = UInt16(len).bigEndian
            frame.append(Data(bytes: &be, count: 2))
        } else {
            frame.append(127)
            var be = UInt64(len).bigEndian
            frame.append(Data(bytes: &be, count: 8))
        }
        frame.append(payload)
        connection.send(content: frame, completion: .contentProcessed { _ in })
    }

    private func parseWebSocketFrames() {
        while buffer.count >= 2 {
            let b0 = buffer[buffer.startIndex]
            let b1 = buffer[buffer.startIndex + 1]
            let opcode = b0 & 0x0F
            let masked = (b1 & 0x80) != 0
            var payloadLen = Int(b1 & 0x7F)
            var offset = 2

            if payloadLen == 126 {
                guard buffer.count >= offset + 2 else { return }
                payloadLen = (Int(buffer[offset]) << 8) | Int(buffer[offset + 1])
                offset += 2
            } else if payloadLen == 127 {
                guard buffer.count >= offset + 8 else { return }
                var val: UInt64 = 0
                for i in 0..<8 {
                    val = (val << 8) | UInt64(buffer[offset + i])
                }
                payloadLen = Int(val)
                offset += 8
            }

            let maskLen = masked ? 4 : 0
            guard buffer.count >= offset + maskLen + payloadLen else { return }

            var maskKey = [UInt8]()
            if masked {
                maskKey = Array(buffer[offset..<(offset + 4)])
                offset += 4
            }

            var payload = Data(buffer[offset..<(offset + payloadLen)])
            buffer.removeSubrange(0..<(offset + payloadLen))

            if masked {
                for i in 0..<payload.count {
                    payload[i] ^= maskKey[i % 4]
                }
            }

            switch opcode {
            case 0x1, 0x2: // text or binary
                if let text = String(data: payload, encoding: .utf8) {
                    onWebSocketMessage?(text)
                }
            case 0x8: // close
                sendWebSocketFrame(opcode: 0x8, payload: Data())
                connection.cancel()
                return
            case 0x9: // ping
                sendWebSocketFrame(opcode: 0xA, payload: payload)
            default:
                break
            }
        }
    }

    private func computeWebSocketAccept(key: String) -> String {
        let combined = key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
        let data = Data(combined.utf8)
        var digest = [UInt8](repeating: 0, count: Int(CC_SHA1_DIGEST_LENGTH))
        data.withUnsafeBytes { bytes in
            _ = CC_SHA1(bytes.baseAddress, CC_LONG(data.count), &digest)
        }
        return Data(digest).base64EncodedString()
    }
}
