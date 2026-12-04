import ScrittoCore
import SwiftUI

/// Colours from the agreed prototype (v3).
enum Theme {
    static let accent = Color(red: 0x2f / 255, green: 0x6b / 255, blue: 0xff / 255)
    static let ok = Color(red: 0x16 / 255, green: 0xa3 / 255, blue: 0x4a / 255)
    static let warn = Color(red: 0xe0 / 255, green: 0x8a / 255, blue: 0x00 / 255)
    static let maxColumn: CGFloat = 760
}

extension RowKind {
    var tint: Color {
        switch self {
        case .reply, .newToRead, .newSender: Theme.accent
        case .todo: Theme.ok
        case .reminder: Theme.warn
        case .event: .secondary
        }
    }

    var symbol: String {
        switch self {
        case .reply: "arrowshape.turn.up.left"
        case .todo: "checkmark.circle"
        case .reminder: "bell"
        case .newToRead: "envelope.badge"
        case .newSender: "person.badge.plus"
        case .event: "calendar"
        }
    }
}

/// Small grey section label used on every page, so density matches.
struct SectionLabel: View {
    let text: String
    var count: Int? = nil
    var body: some View {
        HStack(spacing: 6) {
            Text(text).font(.system(size: 12, weight: .semibold)).foregroundStyle(.tertiary)
            if let count { Text("\(count)").font(.system(size: 12)).foregroundStyle(.tertiary) }
        }
        .padding(.top, 18).padding(.bottom, 4)
    }
}

/// Plain bordered button (blue is reserved for final confirm).
struct PlainBordered: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 12.5, weight: .medium))
            .padding(.horizontal, 10).frame(height: 26)
            .background(RoundedRectangle(cornerRadius: 7).fill(Color(nsColor: .controlBackgroundColor)))
            .overlay(RoundedRectangle(cornerRadius: 7).strokeBorder(.separator))
            .opacity(configuration.isPressed ? 0.6 : 1)
    }
}

struct Chip: View {
    let symbol: String
    let text: String
    var tint: Color = Theme.ok
    var body: some View {
        Label(text, systemImage: symbol)
            .font(.system(size: 11.5, weight: .medium))
            .padding(.horizontal, 7).padding(.vertical, 2)
            .background(RoundedRectangle(cornerRadius: 6).fill(tint.opacity(0.12)))
            .foregroundStyle(tint)
    }
}
