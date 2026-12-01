import Foundation
import AppKit
import ServiceManagement

@MainActor
final class BridgeManager: ObservableObject {
    @Published var config: AppConfig
    @Published var overallStatus: BridgeOverallStatus = .stopped
    @Published var extensionHealth: LinkHealth = .stopped
    @Published var tunnelHealth: LinkHealth = .stopped
    @Published var vdsHealth: LinkHealth = .stopped
    @Published var extensionMode: String = "auto"
    @Published var isPortBusyOnVds: Bool = false

    let logger = BridgeLogger.shared
    private let cdpServer = CDPBridgeServer()
    private let sshTunnel = SSHTunnelManager()

    private var reconnectWorkItem: DispatchWorkItem?
    private var reconnectDelay: TimeInterval = 2.0
    private var healthTimer: Timer?
    private var wakeObserver: NSObjectProtocol?
    private var isBridgeActive = false
    private var autoPortFreeAttempts = 0
    private let instanceId = UUID().uuidString

    let isFirstLaunch: Bool

    var selectedProfile: BridgeProfile {
        config.profiles.first(where: { $0.id == config.selectedProfileId }) ?? config.profiles[0]
    }

    init() {
        self.isFirstLaunch = !ConfigStore.shared.configExists()
        self.config = ConfigStore.shared.load()
        setupCallbacks()
        setupWakeObserver()

        if config.autoStartOnLaunch {
            startBridge()
        }
    }

    deinit {
        if let wakeObserver {
            NSWorkspace.shared.notificationCenter.removeObserver(wakeObserver)
        }
    }

    private func setupCallbacks() {
        cdpServer.onExtensionConnectionChanged = { [weak self] connected, mode in
            guard let self else { return }
            if let mode { self.extensionMode = mode }
            if !self.isBridgeActive {
                self.extensionHealth = .stopped
            } else if connected {
                self.extensionHealth = .ok(L10n.tr("Подключено (\(self.extensionMode))", "Connected (\(self.extensionMode))"))
            } else {
                self.extensionHealth = .warning(L10n.tr("Ожидание Chrome-расширения (порт \(self.selectedProfile.extensionWsPort))", "Waiting for Chrome extension (port \(self.selectedProfile.extensionWsPort))"))
            }
            self.recomputeOverallStatus()
        }

        cdpServer.onServerError = { [weak self] errMsg in
            guard let self else { return }
            self.extensionHealth = .error(errMsg)
            self.recomputeOverallStatus()
        }

        sshTunnel.onStateChanged = { [weak self] event in
            guard let self else { return }
            switch event {
            case .connected:
                self.reconnectDelay = 2.0
                self.autoPortFreeAttempts = 0
                self.isPortBusyOnVds = false
                self.tunnelHealth = .ok(L10n.tr("Активен (→ \(self.selectedProfile.sshDestination):\(self.selectedProfile.remoteCdpPort))", "Active (→ \(self.selectedProfile.sshDestination):\(self.selectedProfile.remoteCdpPort))"))
                self.recomputeOverallStatus()
                if self.config.autoConfigureHermes {
                    self.ensureHermesCdpConfigured()
                }
                self.verifyVdsEndpoint()

            case .disconnected(let reason, let portBusy):
                self.isPortBusyOnVds = portBusy
                self.tunnelHealth = .error(reason)
                self.vdsHealth = .warning(L10n.tr("Нет туннеля", "No tunnel"))
                self.recomputeOverallStatus()
                if self.isBridgeActive {
                    self.handleTunnelDisconnect(portBusy: portBusy)
                }

            case .error(let reason, let portBusy):
                self.isPortBusyOnVds = portBusy
                self.tunnelHealth = .error(reason)
                self.recomputeOverallStatus()
            }
        }
    }

    private func setupWakeObserver() {
        wakeObserver = NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didWakeNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor in
                guard let self, self.isBridgeActive else { return }
                self.logger.log("System woke from sleep — restarting SSH tunnel")
                self.reconnectDelay = 2.0
                self.tunnelHealth = .connecting(L10n.tr("Переподключение после сна...", "Reconnecting after sleep..."))
                self.recomputeOverallStatus()
                self.sshTunnel.start(profile: self.selectedProfile)
            }
        }
    }

    func startBridge() {
        reconnectWorkItem?.cancel()
        reconnectDelay = 2.0
        autoPortFreeAttempts = 0
        isBridgeActive = true
        isPortBusyOnVds = false

        let profile = selectedProfile
        overallStatus = .starting
        extensionHealth = .connecting(L10n.tr("Запуск локального CDP...", "Starting local CDP..."))
        tunnelHealth = .connecting(L10n.tr("Подключение к \(profile.sshDestination)...", "Connecting to \(profile.sshDestination)..."))
        vdsHealth = .connecting(L10n.tr("Ожидание туннеля...", "Waiting for tunnel..."))

        do {
            try cdpServer.start(localCdpPort: profile.localCdpPort, extensionWsPort: profile.extensionWsPort)
            if cdpServer.isExtensionConnected {
                extensionHealth = .ok(L10n.tr("Подключено (\(extensionMode))", "Connected (\(extensionMode))"))
            } else {
                extensionHealth = .warning(L10n.tr("Ожидание Chrome-расширения (порт \(profile.extensionWsPort))", "Waiting for Chrome extension (port \(profile.extensionWsPort))"))
            }
        } catch {
            extensionHealth = .error(L10n.tr("Ошибка запуска CDP: \(error.localizedDescription)", "CDP start error: \(error.localizedDescription)"))
            overallStatus = .error
            return
        }

        claimOwnershipAndStartTunnel(profile: profile)
        startHealthTimer()
        recomputeOverallStatus()
    }

    private func claimOwnershipAndStartTunnel(profile: BridgeProfile) {
        let port = profile.remoteCdpPort
        let id = instanceId
        let cmd = """
        mkdir -p ~/.hermes && printf '%s' '\(id)' > ~/.hermes/bridge_owner; \
        (fuser -k \(port)/tcp 2>/dev/null || (ss -ltnp 'sport = :\(port)' | grep -o 'pid=[0-9]*' | cut -d= -f2 | xargs -r kill)); \
        sleep 0.3
        """
        sshTunnel.runRemoteCommand(profile: profile, command: cmd) { [weak self] _ in
            guard let self, self.isBridgeActive else { return }
            self.sshTunnel.start(profile: profile)
        }
    }

    private func handleTunnelDisconnect(portBusy: Bool) {
        let profile = selectedProfile
        let id = instanceId
        sshTunnel.runRemoteCommand(profile: profile, command: "cat ~/.hermes/bridge_owner 2>/dev/null || true") { [weak self] result in
            guard let self, self.isBridgeActive else { return }
            if case .success(let owner) = result {
                let trimmed = owner.trimmingCharacters(in: .whitespacesAndNewlines)
                if !trimmed.isEmpty && trimmed != id {
                    self.logger.log("Bridge taken over by another device (\(trimmed)). Stopping local bridge.")
                    self.stopBridgeWithNotice(L10n.tr("Отключено: перехвачено другим компьютером", "Disconnected: taken over by another computer"))
                    return
                }
            }
            if portBusy && self.autoPortFreeAttempts < 2 {
                self.autoPortFreeAttempts += 1
                self.tunnelHealth = .connecting(L10n.tr("Освобождение порта \(profile.remoteCdpPort) на VDS...", "Freeing port \(profile.remoteCdpPort) on VDS..."))
                self.recomputeOverallStatus()
                self.freeRemotePort()
            } else if self.config.autoReconnect && !portBusy {
                self.scheduleReconnect()
            }
        }
    }

    private func stopBridgeWithNotice(_ message: String) {
        isBridgeActive = false
        reconnectWorkItem?.cancel()
        reconnectWorkItem = nil
        healthTimer?.invalidate()
        healthTimer = nil
        sshTunnel.stop()
        cdpServer.stop()
        extensionHealth = .stopped
        tunnelHealth = .warning(message)
        vdsHealth = .stopped
        isPortBusyOnVds = false
        overallStatus = .stopped
    }

    func stopBridge() {
        isBridgeActive = false
        reconnectWorkItem?.cancel()
        reconnectWorkItem = nil
        healthTimer?.invalidate()
        healthTimer = nil

        sshTunnel.stop()
        cdpServer.stop()

        extensionHealth = .stopped
        tunnelHealth = .stopped
        vdsHealth = .stopped
        isPortBusyOnVds = false
        overallStatus = .stopped
        logger.log("Bridge stopped")
    }

    func toggleBridge() {
        if isBridgeActive {
            stopBridge()
        } else {
            startBridge()
        }
    }

    private func scheduleReconnect() {
        reconnectWorkItem?.cancel()
        let delay = reconnectDelay
        reconnectDelay = min(reconnectDelay * 2, 30.0)
        logger.log("Scheduling SSH reconnect in \(Int(delay))s")
        tunnelHealth = .connecting(L10n.tr("Переподключение через \(Int(delay))с...", "Reconnecting in \(Int(delay))s..."))
        recomputeOverallStatus()

        let item = DispatchWorkItem { [weak self] in
            guard let self, self.isBridgeActive else { return }
            self.tunnelHealth = .connecting(L10n.tr("Переподключение...", "Reconnecting..."))
            self.recomputeOverallStatus()
            self.sshTunnel.start(profile: self.selectedProfile)
        }
        reconnectWorkItem = item
        DispatchQueue.main.asyncAfter(deadline: .now() + delay, execute: item)
    }

    private func startHealthTimer() {
        healthTimer?.invalidate()
        healthTimer = Timer.scheduledTimer(withTimeInterval: 30.0, repeats: true) { [weak self] _ in
            Task { @MainActor in
                guard let self, self.isBridgeActive, self.sshTunnel.isRunning else { return }
                self.verifyVdsEndpoint()
            }
        }
    }

    func verifyVdsEndpoint() {
        let profile = selectedProfile
        vdsHealth = .connecting(L10n.tr("Проверка VDS...", "Checking VDS..."))
        let cmd = "curl -sf http://127.0.0.1:\(profile.remoteCdpPort)/json/version"
        sshTunnel.runRemoteCommand(profile: profile, command: cmd) { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let output):
                if output.contains("hermes-bridge") {
                    self.vdsHealth = .ok(L10n.tr("Hermes видит браузер (:\(profile.remoteCdpPort))", "Hermes sees browser (:\(profile.remoteCdpPort))"))
                } else {
                    self.vdsHealth = .warning(L10n.tr("Порт \(profile.remoteCdpPort) отвечает, но не нашим мостом", "Port \(profile.remoteCdpPort) responds, but not via our bridge"))
                }
            case .failure(let err):
                self.vdsHealth = .error(L10n.tr("VDS не видит порт \(profile.remoteCdpPort): \(err.localizedDescription)", "VDS cannot reach port \(profile.remoteCdpPort): \(err.localizedDescription)"))
            }
            self.recomputeOverallStatus()
        }
    }

    func freeRemotePort() {
        let profile = selectedProfile
        let port = profile.remoteCdpPort
        logger.log("Attempting to free remote port \(port) on \(profile.sshDestination)")
        let cmd = "fuser -k \(port)/tcp 2>/dev/null || (ss -ltnp 'sport = :\(port)' | grep -o 'pid=[0-9]*' | cut -d= -f2 | xargs -r kill); sleep 0.5; ss -ltn | grep -q ':\(port) ' && echo BUSY || echo FREE"
        sshTunnel.runRemoteCommand(profile: profile, command: cmd) { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let out):
                self.logger.log("Free remote port result: \(out)")
                if out.contains("FREE") {
                    self.isPortBusyOnVds = false
                    if self.isBridgeActive {
                        self.sshTunnel.start(profile: profile)
                    }
                } else {
                    self.logger.log("Port \(port) still busy on VDS: \(out)", level: "WARN")
                }
            case .failure(let err):
                self.logger.log("Failed to free remote port \(port): \(err.localizedDescription)", level: "ERROR")
            }
        }
    }

    func ensureHermesCdpConfigured() {
        let profile = selectedProfile
        let cdpUrl = "http://127.0.0.1:\(profile.remoteCdpPort)"
        let cmd = """
        if command -v hermes >/dev/null 2>&1; then
          cur=$(grep -E '^\\s*cdp_url:' ~/.hermes/config.yaml 2>/dev/null | head -n1 | awk '{print $2}')
          if [ "$cur" != "\(cdpUrl)" ]; then
            hermes config set browser.cdp_url "\(cdpUrl)" >/dev/null && echo "UPDATED"
          else
            echo "OK"
          fi
        else
          echo "NO_HERMES"
        fi
        """
        sshTunnel.runRemoteCommand(profile: profile, command: cmd) { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let out):
                if out.contains("UPDATED") {
                    self.logger.log("Automatically configured Hermes browser.cdp_url = \(cdpUrl) on VDS")
                } else if out.contains("NO_HERMES") {
                    self.logger.log("hermes CLI not found on VDS; skipped auto-config", level: "WARN")
                }
            case .failure(let err):
                self.logger.log("Auto-configure Hermes check failed: \(err.localizedDescription)", level: "WARN")
            }
        }
    }

    private func recomputeOverallStatus() {
        guard isBridgeActive else {
            overallStatus = .stopped
            return
        }
        if case .error = tunnelHealth {
            overallStatus = .error
            return
        }
        if case .error = extensionHealth {
            overallStatus = .error
            return
        }
        if extensionHealth.isOk && tunnelHealth.isOk && vdsHealth.isOk {
            overallStatus = .running
        } else if case .connecting = tunnelHealth {
            overallStatus = .starting
        } else {
            overallStatus = .degraded
        }
    }

    // MARK: - Config Persistence

    func saveConfig() {
        ConfigStore.shared.save(config)
        updateLaunchAtLogin(config.launchAtLogin)
    }

    func updateProfile(_ profile: BridgeProfile) {
        if let idx = config.profiles.firstIndex(where: { $0.id == profile.id }) {
            config.profiles[idx] = profile
            saveConfig()
        }
    }

    func addProfile() {
        var newProfile = BridgeProfile.defaultHermes
        newProfile.id = UUID()
        newProfile.name = L10n.tr("Новый профиль", "New Profile")
        config.profiles.append(newProfile)
        config.selectedProfileId = newProfile.id
        saveConfig()
    }

    func deleteSelectedProfile() {
        guard config.profiles.count > 1 else { return }
        let removedId = config.selectedProfileId
        KeychainHelper.deletePassword(for: removedId)
        KeychainHelper.deletePrivateKey(for: removedId)
        config.profiles.removeAll { $0.id == removedId }
        if let first = config.profiles.first {
            config.selectedProfileId = first.id
        }
        saveConfig()
    }

    private func updateLaunchAtLogin(_ enabled: Bool) {
        if #available(macOS 13.0, *) {
            do {
                if enabled {
                    try SMAppService.mainApp.register()
                } else {
                    try SMAppService.mainApp.unregister()
                }
            } catch {
                logger.log("Launch at login update failed: \(error.localizedDescription)", level: "WARN")
            }
        }
    }
}
