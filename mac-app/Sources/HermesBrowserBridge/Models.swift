import Foundation

enum SSHTargetMode: String, Codable, CaseIterable, Identifiable {
    case manual = "manual"
    case password = "password"

    var id: String { rawValue }
    var displayName: String {
        switch self {
        case .manual: return L10n.tr("Ключ", "Key")
        case .password: return L10n.tr("Логин и пароль", "Username & Password")
        }
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        let raw = try container.decode(String.self)
        switch raw {
        case "password": self = .password
        default: self = .manual // maps legacy "alias" and "manual" to .manual
        }
    }
}

struct BridgeProfile: Codable, Identifiable, Equatable {
    var id: UUID = UUID()
    var name: String
    var sshTargetMode: SSHTargetMode
    var sshAlias: String
    var host: String
    var user: String
    var sshPort: Int
    var identityFilePath: String
    var localCdpPort: Int
    var remoteCdpPort: Int
    var extensionWsPort: Int

    static var defaultHermes: BridgeProfile {
        BridgeProfile(
            name: L10n.tr("Мой сервер", "My Server"),
            sshTargetMode: .manual,
            sshAlias: "",
            host: "",
            user: "root",
            sshPort: 22,
            identityFilePath: "",
            localCdpPort: 9222,
            remoteCdpPort: 9222,
            extensionWsPort: 9223
        )
    }

    var usesAlias: Bool {
        sshTargetMode == .manual && !sshAlias.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var sshDestination: String {
        if usesAlias {
            return sshAlias.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        let u = user.trimmingCharacters(in: .whitespacesAndNewlines)
        let h = host.trimmingCharacters(in: .whitespacesAndNewlines)
        return u.isEmpty ? h : "\(u)@\(h)"
    }

    var displaySubtitle: String {
        if usesAlias {
            return "\(sshAlias) (→ \(remoteCdpPort))"
        }
        return "\(user)@\(host):\(sshPort)"
    }
}

struct AppConfig: Codable {
    var profiles: [BridgeProfile]
    var selectedProfileId: UUID
    var autoReconnect: Bool
    var autoStartOnLaunch: Bool
    var launchAtLogin: Bool
    var autoConfigureHermes: Bool

    enum CodingKeys: String, CodingKey {
        case profiles, selectedProfileId, autoReconnect, autoStartOnLaunch, launchAtLogin, autoConfigureHermes
    }

    init(
        profiles: [BridgeProfile],
        selectedProfileId: UUID,
        autoReconnect: Bool,
        autoStartOnLaunch: Bool,
        launchAtLogin: Bool,
        autoConfigureHermes: Bool = true
    ) {
        self.profiles = profiles
        self.selectedProfileId = selectedProfileId
        self.autoReconnect = autoReconnect
        self.autoStartOnLaunch = autoStartOnLaunch
        self.launchAtLogin = launchAtLogin
        self.autoConfigureHermes = autoConfigureHermes
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        profiles = try c.decode([BridgeProfile].self, forKey: .profiles)
        selectedProfileId = try c.decode(UUID.self, forKey: .selectedProfileId)
        autoReconnect = try c.decodeIfPresent(Bool.self, forKey: .autoReconnect) ?? true
        autoStartOnLaunch = try c.decodeIfPresent(Bool.self, forKey: .autoStartOnLaunch) ?? false
        launchAtLogin = try c.decodeIfPresent(Bool.self, forKey: .launchAtLogin) ?? false
        autoConfigureHermes = try c.decodeIfPresent(Bool.self, forKey: .autoConfigureHermes) ?? true
    }

    static var defaultConfig: AppConfig {
        let profile = BridgeProfile.defaultHermes
        return AppConfig(
            profiles: [profile],
            selectedProfileId: profile.id,
            autoReconnect: true,
            autoStartOnLaunch: false,
            launchAtLogin: false,
            autoConfigureHermes: true
        )
    }
}

enum LinkHealth: Equatable {
    case stopped
    case connecting(String)
    case ok(String)
    case warning(String)
    case error(String)

    var message: String {
        switch self {
        case .stopped: return L10n.tr("Остановлено", "Stopped")
        case .connecting(let m), .ok(let m), .warning(let m), .error(let m): return m
        }
    }

    var isOk: Bool {
        if case .ok = self { return true }
        return false
    }
}

enum BridgeOverallStatus: Equatable {
    case stopped
    case starting
    case running
    case degraded
    case error

    var label: String {
        switch self {
        case .stopped: return L10n.tr("Остановлен", "Stopped")
        case .starting: return L10n.tr("Запуск...", "Starting...")
        case .running: return L10n.tr("Работает", "Running")
        case .degraded: return L10n.tr("Частично работает", "Degraded")
        case .error: return L10n.tr("Ошибка", "Error")
        }
    }
}
