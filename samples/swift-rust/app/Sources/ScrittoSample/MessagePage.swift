import ScrittoCore
import SwiftUI

/// The email, shown on top of the list. Close (or Esc) returns to the list.
struct MessagePage: View {
    @Environment(AppModel.self) private var model
    let message: MessageDetail

    var body: some View {
        let s = message.summary
        VStack(spacing: 0) {
            HStack(spacing: 8) {
                Button { model.close() } label: {
                    Label(model.page == .today ? "Today" : "Inbox", systemImage: "chevron.left")
                }
                .buttonStyle(.borderless)
                .keyboardShortcut(.cancelAction)
                Spacer()
                Button("Later") {}.buttonStyle(PlainBordered())
                Button("Mark replied") {
                    model.send(.markReplied(id: s.id))
                    model.close()
                }
                .buttonStyle(PlainBordered())
            }
            .padding(.horizontal, 20).padding(.vertical, 10)
            Divider()

            VStack(alignment: .leading, spacing: 10) {
                Text(s.subject).font(.system(size: 22, weight: .semibold))
                HStack(spacing: 10) {
                    Avatar(name: s.fromName)
                    VStack(alignment: .leading, spacing: 1) {
                        Text("\(s.fromName)  ").fontWeight(.semibold)
                            + Text(s.fromAddress).foregroundStyle(.secondary)
                        Text("to \(message.to.joined(separator: ", "))")
                            .font(.system(size: 12)).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Text(message.dateLabel).font(.system(size: 12)).foregroundStyle(.tertiary)
                }
                if let todo = s.linkedTodo {
                    Chip(symbol: "checkmark.circle", text: todo)
                }
            }
            .frame(maxWidth: Theme.maxColumn, alignment: .leading)
            .padding(.horizontal, 28).padding(.top, 20).padding(.bottom, 8)
            .frame(maxWidth: .infinity)

            HTMLView(html: message.htmlBody)
                .frame(maxWidth: Theme.maxColumn)
                .padding(.horizontal, 28)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(Color(nsColor: .windowBackgroundColor))
    }
}
