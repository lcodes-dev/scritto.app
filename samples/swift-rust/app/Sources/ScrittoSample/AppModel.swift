import Observation
import ScrittoCore
import SwiftUI

enum Page: Hashable { case today, inbox }

/// The whole Swift side of the bridge. Rust owns state and rules; this model
/// holds the screens it last read, sends actions, and re-reads a screen when
/// the core says it changed. New features need no new code here: views call
/// `model.send(.someNewAction(...))` and render the records they get.
@MainActor @Observable
final class AppModel {
    private let core = Core.demo()

    var page: Page = .today
    var today: TodayView
    var inbox: InboxView
    var query = "" { didSet { reload([.inbox]) } }
    /// The email shown on top of the current page (nil = list visible).
    var opened: MessageDetail?
    var version: String { core.version() }

    init() {
        today = core.today()
        inbox = core.inbox(query: "")
        core.subscribe(listener: Observer { [weak self] topics in
            Task { @MainActor in self?.reload(topics) }
        })
    }

    /// The only write path. Errors would become a toast in the real app.
    func send(_ action: Action) {
        try? core.dispatch(action: action)
    }

    func open(_ id: String) {
        opened = try? core.message(id: id)
        send(.openMessage(id: id))
    }

    func close() { opened = nil }

    private func reload(_ topics: [Topic]) {
        for topic in topics {
            switch topic {
            case .today: today = core.today()
            case .inbox: inbox = core.inbox(query: query)
            case .message:
                if let id = opened?.summary.id { opened = try? core.message(id: id) }
            }
        }
    }
}

/// Receives change notices from Rust (any thread) and hands them to a closure.
private final class Observer: Listener {
    let onChange: @Sendable ([Topic]) -> Void
    init(_ onChange: @escaping @Sendable ([Topic]) -> Void) { self.onChange = onChange }
    func changed(topics: [Topic]) { onChange(topics) }
}

// UniFFI records already have an `id: String`; this makes them usable in ForEach.
extension MessageSummary: Identifiable {}
extension TodayRow: Identifiable {}
extension TodaySection: Identifiable { public var id: String { title } }
extension BundleCard: Identifiable { public var id: String { name } }
