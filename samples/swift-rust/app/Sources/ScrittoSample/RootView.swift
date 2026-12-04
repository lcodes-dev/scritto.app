import ScrittoCore
import SwiftUI

struct RootView: View {
    @Environment(AppModel.self) private var model

    var body: some View {
        @Bindable var model = model
        NavigationSplitView {
            List(selection: $model.page) {
                Label("Today", systemImage: "sun.max").tag(Page.today)
                Label("Inbox", systemImage: "tray")
                    .badge(Int(model.inbox.unread))
                    .tag(Page.inbox)
            }
            .navigationSplitViewColumnWidth(min: 180, ideal: 210)
            .safeAreaInset(edge: .bottom) {
                Text(model.version)
                    .font(.caption2).foregroundStyle(.tertiary)
                    .frame(maxWidth: .infinity, alignment: .leading).padding(12)
            }
        } detail: {
            ZStack {
                switch model.page {
                case .today: TodayPage()
                case .inbox: InboxPage()
                }
                // An opened email sits on top of the page; closing returns to it.
                if let msg = model.opened {
                    MessagePage(message: msg)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                        .zIndex(1)
                }
            }
            .animation(.snappy(duration: 0.22), value: model.opened?.summary.id)
        }
        .onChange(of: model.page) { model.close() }
    }
}
