import Foundation

final class BridgeLogger: ObservableObject {
    static let shared = BridgeLogger()

    @Published private(set) var entries: [String] = []
    private let queue = DispatchQueue(label: "com.hermes.browserbridge.logger")
    private let maxMemoryEntries = 400
    private let maxFileBytes: UInt64 = 1_048_576 // 1 MB
    private let dateFormatter: DateFormatter = {
        let df = DateFormatter()
        df.dateFormat = "yyyy-MM-dd HH:mm:ss"
        return df
    }()

    private var logFileURL: URL {
        let fm = FileManager.default
        let logsDir = fm.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Logs/HermesBrowserBridge", isDirectory: true)
        try? fm.createDirectory(at: logsDir, withIntermediateDirectories: true)
        return logsDir.appendingPathComponent("bridge.log")
    }

    func log(_ message: String, level: String = "INFO") {
        let sanitized = message
            .replacingOccurrences(of: "\r", with: "")
            .trimmingCharacters(in: .newlines)
        guard !sanitized.isEmpty else { return }

        let line = "[\(dateFormatter.string(from: Date()))] [\(level)] \(sanitized)"
        queue.async { [weak self] in
            guard let self else { return }
            self.appendToFile(line + "\n")
            DispatchQueue.main.async {
                self.entries.append(line)
                if self.entries.count > self.maxMemoryEntries {
                    self.entries.removeFirst(self.entries.count - self.maxMemoryEntries)
                }
            }
        }
    }

    func clear() {
        queue.async { [weak self] in
            guard let self else { return }
            try? "".write(to: self.logFileURL, atomically: true, encoding: .utf8)
            DispatchQueue.main.async {
                self.entries.removeAll()
            }
        }
    }

    var logFilePath: String {
        logFileURL.path
    }

    private func appendToFile(_ text: String) {
        let url = logFileURL
        let fm = FileManager.default
        if let attrs = try? fm.attributesOfItem(atPath: url.path),
           let size = attrs[.size] as? UInt64,
           size > maxFileBytes {
            let rotated = url.deletingLastPathComponent().appendingPathComponent("bridge.log.1")
            try? fm.removeItem(at: rotated)
            try? fm.moveItem(at: url, to: rotated)
        }

        guard let data = text.data(using: .utf8) else { return }
        if fm.fileExists(atPath: url.path) {
            if let handle = try? FileHandle(forWritingTo: url) {
                defer { try? handle.close() }
                _ = try? handle.seekToEnd()
                try? handle.write(contentsOf: data)
            }
        } else {
            try? data.write(to: url)
        }
    }
}
