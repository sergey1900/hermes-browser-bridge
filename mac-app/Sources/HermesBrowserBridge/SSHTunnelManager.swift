import Foundation

final class SSHTunnelManager {
    private let logger = BridgeLogger.shared
    private var process: Process?
    private var stderrPipe: Pipe?
    private var isStoppingIntentionally = false

    var onStateChanged: ((TunnelEvent) -> Void)?

    enum TunnelEvent {
        case connected
        case disconnected(reason: String, portBusy: Bool)
        case error(String, portBusy: Bool)
    }

    var isRunning: Bool {
        process?.isRunning ?? false
    }

    func start(profile: BridgeProfile) {
        stop()
        isStoppingIntentionally = false

        var args = [
            "-N", "-T",
            "-o", "ExitOnForwardFailure=yes",
            "-o", "ServerAliveInterval=30",
            "-o", "ServerAliveCountMax=3",
            "-o", "ConnectTimeout=10",
            "-R", "\(profile.remoteCdpPort):127.0.0.1:\(profile.localCdpPort)"
        ]
        args.append(contentsOf: authAndConnectionArgs(for: profile))

        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: "/usr/bin/ssh")
        proc.arguments = args
        if let env = sshEnvironment(for: profile) {
            proc.environment = env
        }

        let errPipe = Pipe()
        proc.standardError = errPipe
        proc.standardOutput = Pipe()
        self.stderrPipe = errPipe

        var collectedStderr = ""
        errPipe.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let data = handle.availableData
            guard !data.isEmpty, let str = String(data: data, encoding: .utf8) else { return }
            collectedStderr += str
            let trimmed = str.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty {
                self?.logger.log("ssh: \(trimmed)", level: "WARN")
            }
        }

        proc.terminationHandler = { [weak self] p in
            guard let self else { return }
            self.stderrPipe?.fileHandleForReading.readabilityHandler = nil
            if self.isStoppingIntentionally {
                return
            }
            let lower = collectedStderr.lowercased()
            let portBusy = lower.contains("remote port forwarding failed") || lower.contains("address already in use")
            let authFailed = lower.contains("permission denied") || lower.contains("authentication failed")
            let reason = collectedStderr.trimmingCharacters(in: .whitespacesAndNewlines)
            let displayReason: String
            if portBusy {
                displayReason = L10n.tr("Порт \(profile.remoteCdpPort) занят на VDS (старый туннель)", "Port \(profile.remoteCdpPort) is busy on VDS (stale tunnel)")
            } else if authFailed {
                displayReason = L10n.tr("Ошибка авторизации SSH (проверьте логин/пароль или ключ)", "SSH authentication failed (check credentials or key)")
            } else {
                displayReason = reason.isEmpty ? L10n.tr("SSH завершился с кодом \(p.terminationStatus)", "SSH exited with code \(p.terminationStatus)") : reason
            }
            self.logger.log("SSH tunnel terminated (code \(p.terminationStatus)): \(displayReason)", level: "ERROR")
            DispatchQueue.main.async {
                self.onStateChanged?(.disconnected(reason: displayReason, portBusy: portBusy))
            }
        }

        do {
            try proc.run()
            self.process = proc
            logger.log("Starting SSH tunnel to \(profile.sshDestination) (-R \(profile.remoteCdpPort):127.0.0.1:\(profile.localCdpPort))")
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in
                guard let self, let p = self.process, p.isRunning, !self.isStoppingIntentionally else { return }
                self.onStateChanged?(.connected)
            }
        } catch {
            logger.log("Failed to launch ssh: \(error.localizedDescription)", level: "ERROR")
            DispatchQueue.main.async {
                self.onStateChanged?(.error(error.localizedDescription, portBusy: false))
            }
        }
    }

    func stop() {
        isStoppingIntentionally = true
        stderrPipe?.fileHandleForReading.readabilityHandler = nil
        stderrPipe = nil
        if let proc = process, proc.isRunning {
            proc.terminate()
            logger.log("SSH tunnel stopped")
        }
        process = nil
    }

    // MARK: - Remote Commands

    func runRemoteCommand(profile: BridgeProfile, command: String, completion: @escaping (Result<String, Error>) -> Void) {
        DispatchQueue.global(qos: .userInitiated).async {
            var args = ["-o", "ConnectTimeout=6"]
            args.append(contentsOf: self.authAndConnectionArgs(for: profile))
            args.append(command)

            let proc = Process()
            proc.executableURL = URL(fileURLWithPath: "/usr/bin/ssh")
            proc.arguments = args
            if let env = self.sshEnvironment(for: profile) {
                proc.environment = env
            }

            let outPipe = Pipe()
            let errPipe = Pipe()
            proc.standardOutput = outPipe
            proc.standardError = errPipe

            do {
                try proc.run()
                proc.waitUntilExit()
                let outData = outPipe.fileHandleForReading.readDataToEndOfFile()
                let errData = errPipe.fileHandleForReading.readDataToEndOfFile()
                let outStr = String(data: outData, encoding: .utf8) ?? ""
                let errStr = String(data: errData, encoding: .utf8) ?? ""
                if proc.terminationStatus == 0 {
                    DispatchQueue.main.async { completion(.success(outStr.trimmingCharacters(in: .whitespacesAndNewlines))) }
                } else {
                    let msg = errStr.trimmingCharacters(in: .whitespacesAndNewlines)
                    DispatchQueue.main.async {
                        completion(.failure(NSError(domain: "SSHTunnel", code: Int(proc.terminationStatus), userInfo: [NSLocalizedDescriptionKey: msg.isEmpty ? "Exit code \(proc.terminationStatus)" : msg])))
                    }
                }
            } catch {
                DispatchQueue.main.async { completion(.failure(error)) }
            }
        }
    }

    private func authAndConnectionArgs(for profile: BridgeProfile) -> [String] {
        var args: [String] = []
        switch profile.sshTargetMode {
        case .manual:
            if profile.usesAlias {
                args.append(contentsOf: ["-o", "BatchMode=yes"])
            } else {
                args.append(contentsOf: ["-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new", "-p", "\(profile.sshPort)"])
                let keyPath = (profile.identityFilePath as NSString).expandingTildeInPath.trimmingCharacters(in: .whitespacesAndNewlines)
                if !keyPath.isEmpty {
                    args.append(contentsOf: ["-i", keyPath, "-o", "IdentitiesOnly=yes"])
                } else if let inlineKeyPath = ensureInlineKeyFile(for: profile.id) {
                    args.append(contentsOf: ["-i", inlineKeyPath, "-o", "IdentitiesOnly=yes"])
                }
            }
        case .password:
            args.append(contentsOf: [
                "-o", "PubkeyAuthentication=no",
                "-o", "PreferredAuthentications=password,keyboard-interactive",
                "-o", "NumberOfPasswordPrompts=1",
                "-o", "StrictHostKeyChecking=accept-new",
                "-p", "\(profile.sshPort)"
            ])
        }
        args.append(profile.sshDestination)
        return args
    }

    private func sshEnvironment(for profile: BridgeProfile) -> [String: String]? {
        guard profile.sshTargetMode == .password else { return nil }
        let password = KeychainHelper.loadPassword(for: profile.id)
        guard let askpassPath = ensureAskpassScript() else { return nil }

        var env = ProcessInfo.processInfo.environment
        env["SSH_ASKPASS"] = askpassPath
        env["SSH_ASKPASS_REQUIRE"] = "force"
        env["DISPLAY"] = "dummy:0"
        env["HERMES_SSH_PASS"] = password
        return env
    }

    private func ensureAskpassScript() -> String? {
        let fm = FileManager.default
        let appSupport = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
        let dir = appSupport.appendingPathComponent("HermesBrowserBridge", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        let scriptURL = dir.appendingPathComponent("askpass.sh")
        let content = "#!/bin/sh\nprintf '%s\\n' \"$HERMES_SSH_PASS\"\n"
        if !fm.fileExists(atPath: scriptURL.path) {
            try? content.write(to: scriptURL, atomically: true, encoding: .utf8)
        }
        try? fm.setAttributes([.posixPermissions: 0o700], ofItemAtPath: scriptURL.path)
        return scriptURL.path
    }

    private func ensureInlineKeyFile(for profileId: UUID) -> String? {
        let rawKey = KeychainHelper.loadPrivateKey(for: profileId)
            .replacingOccurrences(of: "\r\n", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !rawKey.isEmpty else { return nil }

        let fm = FileManager.default
        let appSupport = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
        let keysDir = appSupport.appendingPathComponent("HermesBrowserBridge/keys", isDirectory: true)
        try? fm.createDirectory(at: keysDir, withIntermediateDirectories: true)
        let keyURL = keysDir.appendingPathComponent("\(profileId.uuidString).key")

        let normalized = rawKey + "\n"
        try? normalized.write(to: keyURL, atomically: true, encoding: .utf8)
        try? fm.setAttributes([.posixPermissions: 0o600], ofItemAtPath: keyURL.path)
        return keyURL.path
    }
}
