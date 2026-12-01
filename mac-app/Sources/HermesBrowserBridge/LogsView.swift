import SwiftUI

struct LogsView: View {
    @ObservedObject var logger = BridgeLogger.shared

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(L10n.tr("Логи Hermes Browser Bridge", "Hermes Browser Bridge Logs"))
                    .font(.headline)
                Spacer()
                Button(L10n.tr("Очистить", "Clear")) {
                    logger.clear()
                }
                Button(L10n.tr("Открыть файл", "Reveal File")) {
                    NSWorkspace.shared.selectFile(logger.logFilePath, inFileViewerRootedAtPath: "")
                }
            }

            ScrollViewReader { proxy in
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 3) {
                        ForEach(Array(logger.entries.enumerated()), id: \.offset) { idx, line in
                            Text(line)
                                .font(.system(size: 11, design: .monospaced))
                                .textSelection(.enabled)
                                .id(idx)
                        }
                    }
                    .padding(8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .background(Color(NSColor.textBackgroundColor))
                .cornerRadius(6)
                .overlay(RoundedRectangle(cornerRadius: 6).stroke(Color.gray.opacity(0.25)))
                .onChange(of: logger.entries.count) { count in
                    if count > 0 {
                        withAnimation {
                            proxy.scrollTo(count - 1, anchor: .bottom)
                        }
                    }
                }
            }
        }
        .padding(14)
        .frame(width: 620, height: 380)
    }
}
