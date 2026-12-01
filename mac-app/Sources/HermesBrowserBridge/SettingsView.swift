import SwiftUI

private final class DraftSettingsModel: ObservableObject {
    @Published var profile: BridgeProfile = .defaultHermes
    @Published var sshPassword: String = ""
    @Published var sshPrivateKey: String = ""
    @Published var savedNotice: Bool = false
}

struct SettingsView: View {
    @ObservedObject var manager: BridgeManager
    var onClose: (() -> Void)? = nil
    @StateObject private var draft = DraftSettingsModel()
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    // 1. Profile & SSH
                    GroupBox(L10n.tr("Подключение к VDS", "VDS Connection")) {
                        VStack(alignment: .leading, spacing: 10) {
                            HStack(spacing: 8) {
                                Text(L10n.tr("Профиль:", "Profile:"))
                                    .frame(width: 130, alignment: .leading)
                                Picker("", selection: $manager.config.selectedProfileId) {
                                    ForEach(manager.config.profiles) { p in
                                        Text(p.name).tag(p.id)
                                    }
                                }
                                .labelsHidden()
                                Button("+") {
                                    manager.addProfile()
                                    loadSelectedProfile()
                                }
                                .help(L10n.tr("Добавить профиль", "Add profile"))
                                Button("-") {
                                    manager.deleteSelectedProfile()
                                    loadSelectedProfile()
                                }
                                .disabled(manager.config.profiles.count <= 1)
                                .help(L10n.tr("Удалить профиль", "Delete profile"))
                            }

                            labeledRow(L10n.tr("Название:", "Name:")) {
                                TextField("", text: $draft.profile.name)
                                    .textFieldStyle(.roundedBorder)
                            }

                            labeledRow(L10n.tr("Авторизация SSH:", "SSH Auth:")) {
                                Picker("", selection: $draft.profile.sshTargetMode) {
                                    ForEach(SSHTargetMode.allCases) { mode in
                                        Text(mode.displayName).tag(mode)
                                    }
                                }
                                .labelsHidden()
                                .pickerStyle(.segmented)
                            }

                            if draft.profile.sshTargetMode == .manual {
                                let hasAlias = !draft.profile.sshAlias.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                                labeledRow(L10n.tr("Alias ~/.ssh/config:", "SSH Config Alias:")) {
                                    TextField(L10n.tr("необязательно (если пусто — поля ниже)", "optional (leave empty to use fields below)"), text: $draft.profile.sshAlias)
                                        .textFieldStyle(.roundedBorder)
                                }
                                labeledRow(L10n.tr("Хост (IP / домен):", "Host (IP / domain):")) {
                                    TextField("", text: $draft.profile.host)
                                        .textFieldStyle(.roundedBorder)
                                        .disabled(hasAlias)
                                        .opacity(hasAlias ? 0.5 : 1.0)
                                }
                                labeledRow(L10n.tr("Логин:", "Username:")) {
                                    HStack(spacing: 8) {
                                        TextField("", text: $draft.profile.user)
                                            .textFieldStyle(.roundedBorder)
                                        Text(L10n.tr("Порт:", "Port:"))
                                            .foregroundColor(.secondary)
                                        TextField("", value: $draft.profile.sshPort, format: .number.grouping(.never))
                                            .textFieldStyle(.roundedBorder)
                                            .frame(width: 68)
                                    }
                                    .disabled(hasAlias)
                                    .opacity(hasAlias ? 0.5 : 1.0)
                                }
                                labeledRow(L10n.tr("SSH-ключ:", "SSH Key:")) {
                                    HStack(spacing: 6) {
                                        TextField(L10n.tr("путь к файлу (необязательно, если ключ ниже)", "key file path (optional if pasted below)"), text: $draft.profile.identityFilePath)
                                            .textFieldStyle(.roundedBorder)
                                        Button(L10n.tr("Выбрать...", "Browse...")) {
                                            pickKeyFile()
                                        }
                                    }
                                    .disabled(hasAlias)
                                    .opacity(hasAlias ? 0.5 : 1.0)
                                }
                                HStack(alignment: .top, spacing: 8) {
                                    Text(L10n.tr("Или ключ текстом:", "Or paste key:"))
                                        .frame(width: 130, alignment: .leading)
                                        .padding(.top, 4)
                                    ZStack(alignment: .topLeading) {
                                        TextEditor(text: $draft.sshPrivateKey)
                                            .font(.system(size: 11, design: .monospaced))
                                            .frame(height: 64)
                                            .padding(2)
                                            .background(Color(NSColor.textBackgroundColor))
                                            .cornerRadius(5)
                                            .overlay(RoundedRectangle(cornerRadius: 5).stroke(Color.gray.opacity(0.3)))
                                        if draft.sshPrivateKey.isEmpty {
                                            Text("-----BEGIN OPENSSH PRIVATE KEY-----")
                                                .font(.system(size: 11, design: .monospaced))
                                                .foregroundColor(.secondary.opacity(0.6))
                                                .padding(.horizontal, 7)
                                                .padding(.vertical, 6)
                                                .allowsHitTesting(false)
                                        }
                                    }
                                }
                                .disabled(hasAlias)
                                .opacity(hasAlias ? 0.5 : 1.0)
                            } else {
                                labeledRow(L10n.tr("Хост (IP / домен):", "Host (IP / domain):")) {
                                    TextField("", text: $draft.profile.host)
                                        .textFieldStyle(.roundedBorder)
                                }
                                labeledRow(L10n.tr("Логин:", "Username:")) {
                                    HStack(spacing: 8) {
                                        TextField("", text: $draft.profile.user)
                                            .textFieldStyle(.roundedBorder)
                                        Text(L10n.tr("Порт:", "Port:"))
                                            .foregroundColor(.secondary)
                                        TextField("", value: $draft.profile.sshPort, format: .number.grouping(.never))
                                            .textFieldStyle(.roundedBorder)
                                            .frame(width: 68)
                                    }
                                }
                                labeledRow(L10n.tr("Пароль SSH:", "SSH Password:")) {
                                    SecureField("", text: $draft.sshPassword)
                                        .textFieldStyle(.roundedBorder)
                                }
                            }

                            Divider()

                            HStack(spacing: 12) {
                                portField(L10n.tr("Локальный CDP", "Local CDP"), value: $draft.profile.localCdpPort)
                                portField(L10n.tr("Удалённый VDS", "Remote VDS"), value: $draft.profile.remoteCdpPort)
                                portField(L10n.tr("Расширение WS", "Extension WS"), value: $draft.profile.extensionWsPort)
                            }
                        }
                        .padding(8)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }

                    // 2. Behavior
                    GroupBox(L10n.tr("Поведение", "Behavior")) {
                        VStack(alignment: .leading, spacing: 8) {
                            Toggle(L10n.tr("Автоматически настраивать Hermes на сервере", "Automatically configure Hermes on server"), isOn: $manager.config.autoConfigureHermes)
                                .onChange(of: manager.config.autoConfigureHermes) { _ in manager.saveConfig() }
                            Text(L10n.tr("Прописывает адрес браузера (browser.cdp_url) в конфиг Hermes, если он ещё не задан.", "Writes browser address (browser.cdp_url) into Hermes config if not set yet."))
                                .font(.caption)
                                .foregroundColor(.secondary)
                                .padding(.leading, 20)

                            Toggle(L10n.tr("Автоматически переподключаться при обрыве и после сна", "Auto-reconnect on disconnect and wake"), isOn: $manager.config.autoReconnect)
                                .onChange(of: manager.config.autoReconnect) { _ in manager.saveConfig() }

                            Toggle(L10n.tr("Запускать мост автоматически при старте приложения", "Start bridge automatically on app launch"), isOn: $manager.config.autoStartOnLaunch)
                                .onChange(of: manager.config.autoStartOnLaunch) { _ in manager.saveConfig() }

                            Toggle(L10n.tr("Запускать приложение при входе в macOS", "Launch app at login"), isOn: $manager.config.launchAtLogin)
                                .onChange(of: manager.config.launchAtLogin) { _ in manager.saveConfig() }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(8)
                    }
                }
                .padding(16)
                .frame(width: 540)
            }

            Divider()

            HStack {
                if draft.savedNotice {
                    Text(L10n.tr("Сохранено", "Saved"))
                        .font(.caption)
                        .foregroundColor(.green)
                }
                Spacer()
                Button(L10n.tr("Сохранить", "Save")) {
                    saveAll()
                    if let onClose {
                        onClose()
                    } else {
                        dismiss()
                    }
                }
                .buttonStyle(.borderedProminent)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
        }
        .frame(width: 540, height: 610)
        .onAppear {
            loadSelectedProfile()
        }
        .onChange(of: manager.config.selectedProfileId) { _ in
            loadSelectedProfile()
        }
    }

    @ViewBuilder
    private func labeledRow<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .frame(width: 130, alignment: .leading)
            content()
        }
    }

    @ViewBuilder
    private func portField(_ title: String, value: Binding<Int>) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.caption)
                .foregroundColor(.secondary)
            TextField("", value: value, format: .number.grouping(.never))
                .textFieldStyle(.roundedBorder)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func pickKeyFile() {
        let panel = NSOpenPanel()
        panel.title = L10n.tr("Выберите файл SSH-ключа", "Select SSH Key File")
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        panel.showsHiddenFiles = true
        let sshDir = FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(".ssh")
        if FileManager.default.fileExists(atPath: sshDir.path) {
            panel.directoryURL = sshDir
        }
        if panel.runModal() == .OK, let url = panel.url {
            let home = FileManager.default.homeDirectoryForCurrentUser.path
            if url.path.hasPrefix(home) {
                draft.profile.identityFilePath = "~" + url.path.dropFirst(home.count)
            } else {
                draft.profile.identityFilePath = url.path
            }
        }
    }

    private func loadSelectedProfile() {
        draft.profile = manager.selectedProfile
        draft.sshPassword = KeychainHelper.loadPassword(for: draft.profile.id)
        draft.sshPrivateKey = KeychainHelper.loadPrivateKey(for: draft.profile.id)
        draft.savedNotice = false
    }

    private func saveAll() {
        if draft.profile.sshTargetMode == .password {
            KeychainHelper.savePassword(draft.sshPassword, for: draft.profile.id)
        } else {
            KeychainHelper.savePrivateKey(draft.sshPrivateKey, for: draft.profile.id)
        }
        manager.updateProfile(draft.profile)
        draft.savedNotice = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
            draft.savedNotice = false
        }
    }
}
