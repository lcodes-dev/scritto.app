import ScrittoCore
import SwiftUI

/// Inbox: list only. Clicking a row opens the email on top.
struct InboxPage: View {
    @Environment(AppModel.self) private var model

    var body: some View {
        @Bindable var model = model
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 0) {
                SectionLabel(text: "Today", count: model.inbox.messages.count)
                Card {
                    ForEach(model.inbox.messages) { m in InboxRow(message: m) }
                }
                if model.inbox.messages.isEmpty {
                    Text("No emails match “\(model.query)”.")
                        .foregroundStyle(.secondary).padding(.vertical, 16)
                }
            }
            .frame(maxWidth: Theme.maxColumn, alignment: .leading)
            .padding(.horizontal, 28).padding(.bottom, 40)
            .frame(maxWidth: .infinity)
        }
        .navigationTitle("Inbox")
        .searchable(text: $model.query, placement: .toolbar, prompt: "Search people, subjects")
    }
}

struct InboxRow: View {
    @Environment(AppModel.self) private var model
    let message: MessageSummary
    @State private var hover = false

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Circle().fill(message.unread ? Theme.accent : .clear).frame(width: 6, height: 6).padding(.top, 7)
            Avatar(name: message.fromName)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 6) {
                    Text(message.fromName).fontWeight(message.unread ? .semibold : .medium).lineLimit(1)
                    Spacer()
                    if message.hasAttachment { Image(systemName: "paperclip").foregroundStyle(.tertiary) }
                    Text(message.timeLabel).font(.system(size: 12)).foregroundStyle(.tertiary)
                }
                Text(message.subject).fontWeight(message.unread ? .semibold : .regular).lineLimit(1)
                Text(message.preview).font(.system(size: 12.5)).foregroundStyle(.secondary).lineLimit(1)
                if let todo = message.linkedTodo {
                    Chip(symbol: "checkmark.circle", text: todo).padding(.top, 4)
                }
            }
        }
        .padding(.horizontal, 14).padding(.vertical, 11)
        .background(hover ? Color.primary.opacity(0.04) : .clear)
        .contentShape(Rectangle())
        .onHover { hover = $0 }
        .onTapGesture { model.open(message.id) }
        .overlay(alignment: .bottom) { Divider().opacity(0.5) }
    }
}

struct Avatar: View {
    let name: String
    var body: some View {
        let initials = name.split(separator: " ").prefix(2).compactMap(\.first).map(String.init).joined()
        let hue = Double(name.unicodeScalars.reduce(0) { $0 + Int($1.value) } % 360) / 360
        Text(initials)
            .font(.system(size: 12, weight: .semibold)).foregroundStyle(.white)
            .frame(width: 32, height: 32)
            .background(Circle().fill(Color(hue: hue, saturation: 0.45, brightness: 0.75)))
    }
}
