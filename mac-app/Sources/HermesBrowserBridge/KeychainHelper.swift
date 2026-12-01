import Foundation

enum KeychainHelper {
    private static var appSupportDir: URL {
        let fm = FileManager.default
        let dir = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
            .appendingPathComponent("HermesBrowserBridge", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir
    }

    private static var secretsURL: URL {
        appSupportDir.appendingPathComponent("secrets.json")
    }

    private static var keysDir: URL {
        let dir = appSupportDir.appendingPathComponent("keys", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: dir.path)
        return dir
    }

    // MARK: - SSH Passwords (stored in 0600 secrets.json, no Keychain prompts)

    static func savePassword(_ password: String, for profileId: UUID) {
        var dict = loadSecretsDict()
        if password.isEmpty {
            dict.removeValue(forKey: profileId.uuidString)
        } else {
            dict[profileId.uuidString] = password
        }
        saveSecretsDict(dict)
    }

    static func loadPassword(for profileId: UUID) -> String {
        loadSecretsDict()[profileId.uuidString] ?? ""
    }

    static func deletePassword(for profileId: UUID) {
        var dict = loadSecretsDict()
        dict.removeValue(forKey: profileId.uuidString)
        saveSecretsDict(dict)
    }

    // MARK: - Pasted SSH Private Keys (stored as 0600 .key files, like ~/.ssh/)

    static func savePrivateKey(_ keyText: String, for profileId: UUID) {
        let keyURL = keysDir.appendingPathComponent("\(profileId.uuidString).key")
        let normalized = keyText
            .replacingOccurrences(of: "\r\n", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)

        if normalized.isEmpty {
            try? FileManager.default.removeItem(at: keyURL)
            return
        }

        let content = normalized + "\n"
        try? content.write(to: keyURL, atomically: true, encoding: .utf8)
        try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: keyURL.path)
    }

    static func loadPrivateKey(for profileId: UUID) -> String {
        let keyURL = keysDir.appendingPathComponent("\(profileId.uuidString).key")
        return (try? String(contentsOf: keyURL, encoding: .utf8)) ?? ""
    }

    static func deletePrivateKey(for profileId: UUID) {
        let keyURL = keysDir.appendingPathComponent("\(profileId.uuidString).key")
        try? FileManager.default.removeItem(at: keyURL)
    }

    // MARK: - Helpers

    private static func loadSecretsDict() -> [String: String] {
        guard let data = try? Data(contentsOf: secretsURL),
              let dict = try? JSONDecoder().decode([String: String].self, from: data) else {
            return [:]
        }
        return dict
    }

    private static func saveSecretsDict(_ dict: [String: String]) {
        guard let data = try? JSONEncoder().encode(dict) else { return }
        try? data.write(to: secretsURL, options: .atomic)
        try? FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: secretsURL.path)
    }
}
