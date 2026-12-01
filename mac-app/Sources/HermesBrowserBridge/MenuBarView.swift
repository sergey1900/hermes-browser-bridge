import SwiftUI

struct MenuBarView: View {
    @ObservedObject var manager: BridgeManager
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            // Header
            HStack {
                statusDot(for: manager.overallStatus)
                VStack(alignment: .leading, spacing: 2) {
                    Text("Hermes Browser Bridge")
                        .font(.headline)
                    Text(manager.overallStatus.label)
                        .font(.caption)
                        .foregroundColor(.secondary)
                }
                Spacer()
            }

            // Profile picker
            if manager.config.profiles.count > 1 {
                Picker("Профиль", selection: $manager.config.selectedProfileId) {
                    ForEach(manager.config.profiles) { p in
                        Text(p.name).tag(p.id)
                    }
                }
                .labelsHidden()
                .onChange(of: manager.config.selectedProfileId) { _ in
                    manager.saveConfig()
                    if manager.overallStatus != .stopped {
                        manager.startBridge()
                    }
                }
            } else {
                Text(manager.selectedProfile.name)
                    .font(.caption)
                    .foregroundColor(.secondary)
            }

            // Main Start/Stop Button
            Button(action: { manager.toggleBridge() }) {
                HStack {
                    Image(systemName: manager.overallStatus == .stopped ? "play.fill" : "stop.fill")
                    Text(manager.overallStatus == .stopped ? L10n.tr("Запустить мост", "Start Bridge") : L10n.tr("Остановить всё", "Stop All"))
                        .fontWeight(.semibold)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 6)
            }
            .buttonStyle(.borderedProminent)
            .tint(manager.overallStatus == .stopped ? .blue : .red)

            Divider()

            // 3-link Health Status
            VStack(alignment: .leading, spacing: 8) {
                healthRow(title: L10n.tr("Chrome-расширение", "Chrome Extension"), health: manager.extensionHealth)
                healthRow(title: L10n.tr("SSH-туннель", "SSH Tunnel"), health: manager.tunnelHealth)
                healthRow(title: "VDS / Hermes", health: manager.vdsHealth)
            }

            Divider()

            // Quick Actions
            VStack(spacing: 4) {
                if manager.overallStatus != .stopped {
                    menuActionButton(L10n.tr("Проверить связь с VDS", "Check VDS Connection"), icon: "checkmark.shield") {
                        manager.verifyVdsEndpoint()
                    }
                }
                menuActionButton(L10n.tr("Настройки...", "Settings..."), icon: "gearshape") {
                    SettingsWindowController.shared.show(manager: manager)
                }
                menuActionButton(L10n.tr("Логи...", "Logs..."), icon: "doc.text") {
                    NSApp.activate(ignoringOtherApps: true)
                    openWindow(id: "logs")
                }
                menuActionButton(L10n.tr("Выход", "Quit"), icon: "power") {
                    manager.stopBridge()
                    NSApp.terminate(nil)
                }
            }
        }
        .padding(14)
        .frame(width: 310)
    }

    @ViewBuilder
    private func statusDot(for status: BridgeOverallStatus) -> some View {
        let color: Color = {
            switch status {
            case .stopped: return .gray
            case .starting, .degraded: return .orange
            case .running: return .green
            case .error: return .red
            }
        }()
        Circle()
            .fill(color)
            .frame(width: 10, height: 10)
    }

    @ViewBuilder
    private func healthRow(title: String, health: LinkHealth) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Circle()
                .fill(healthColor(health))
                .frame(width: 8, height: 8)
                .padding(.top, 4)
            VStack(alignment: .leading, spacing: 1) {
                Text(title)
                    .font(.caption)
                    .fontWeight(.medium)
                Text(health.message)
                    .font(.caption2)
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private func healthColor(_ health: LinkHealth) -> Color {
        switch health {
        case .stopped: return .gray
        case .connecting, .warning: return .orange
        case .ok: return .green
        case .error: return .red
        }
    }

    @ViewBuilder
    private func menuActionButton(_ title: String, icon: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack {
                Image(systemName: icon)
                    .frame(width: 16)
                Text(title)
                Spacer()
            }
            .contentShape(Rectangle())
            .padding(.vertical, 3)
        }
        .buttonStyle(.plain)
    }
}
