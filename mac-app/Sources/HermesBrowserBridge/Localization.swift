import Foundation

enum L10n {
    static let isRussian: Bool = {
        let primary = Locale.preferredLanguages.first?.lowercased() ?? "en"
        return primary.hasPrefix("ru")
    }()

    static func tr(_ ru: String, _ en: String) -> String {
        isRussian ? ru : en
    }
}
