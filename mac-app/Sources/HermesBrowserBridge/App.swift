import SwiftUI
import AppKit

@MainActor
final class SettingsWindowController {
    static let shared = SettingsWindowController()
    private var window: NSWindow?

    func show(manager: BridgeManager) {
        if let window {
            window.makeKeyAndOrderFront(nil)
            NSApp.activate(ignoringOtherApps: true)
            return
        }

        let view = SettingsView(manager: manager) { [weak self] in
            self?.window?.close()
        }
        let hosting = NSHostingController(rootView: view)
        let win = NSWindow(contentViewController: hosting)
        win.title = L10n.tr("Настройки — Hermes Browser Bridge", "Settings — Hermes Browser Bridge")
        win.styleMask = [.titled, .closable, .miniaturizable]
        win.isReleasedWhenClosed = false
        win.center()
        self.window = win

        win.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }
}

@main
struct HermesBrowserBridgeApp: App {
    @StateObject private var manager: BridgeManager

    init() {
        let m = BridgeManager()
        _manager = StateObject(wrappedValue: m)
        if m.isFirstLaunch {
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
                SettingsWindowController.shared.show(manager: m)
            }
        }
    }

    var body: some Scene {
        MenuBarExtra {
            MenuBarView(manager: manager)
        } label: {
            Image(nsImage: makeMenuBarIcon(active: manager.overallStatus != .stopped))
        }
        .menuBarExtraStyle(.window)

        Window(L10n.tr("Логи — Hermes Browser Bridge", "Logs — Hermes Browser Bridge"), id: "logs") {
            LogsView()
        }
    }

    private func makeMenuBarIcon(active: Bool) -> NSImage {
        let size = NSSize(width: 18, height: 18)
        let image = NSImage(size: size, flipped: false) { _ in
            let rect = NSRect(x: 1.5, y: 1.5, width: 15, height: 15)
            let box = NSBezierPath(roundedRect: rect, xRadius: 3.5, yRadius: 3.5)

            let hBars = [
                NSRect(x: 5.0, y: 4.5, width: 2.2, height: 9.0),
                NSRect(x: 10.8, y: 4.5, width: 2.2, height: 9.0),
                NSRect(x: 5.0, y: 8.0, width: 8.0, height: 2.0)
            ]

            if active {
                NSColor.black.setFill()
                box.fill()

                if let cg = NSGraphicsContext.current?.cgContext {
                    cg.saveGState()
                    cg.setBlendMode(.clear)
                    for bar in hBars {
                        NSBezierPath(rect: bar).fill()
                    }
                    cg.restoreGState()
                }
            } else {
                NSColor.black.setStroke()
                box.lineWidth = 1.4
                box.stroke()

                NSColor.black.setFill()
                for bar in hBars {
                    NSBezierPath(rect: bar).fill()
                }
            }
            return true
        }
        image.isTemplate = true
        return image
    }
}
