import Observation
import ScrittoCore
import SwiftUI

enum Page: Hashable { case today, inbox }

/// Thin UI state holder. All mail logic lives in the Rust `MailStore`;
/// after every action we simply re-read the views it produces.
@Observable
final class AppModel {
    private let store = MailStore.demo()

    var page: Page = .today
    var today: TodayView
    var inbox: [MessageSummary] = []
    var unread: UInt32 = 0
    var query = "" { didSet { refresh() } }
    /// The email shown on top of the current page (nil = list visible).
    var opened: MessageDetail?
    let version = coreVersion()

    init() {
        today = store.today()
        refresh()
    }

    func refresh() {
        today = store.today()
        inbox = store.search(query: query)
        unread = store.unreadCount()
    }

    func open(_ id: String) {
        opened = try? store.openMessage(id: id)
        refresh()
    }

    func close() { opened = nil }

    func markReplied(_ id: String) {
        try? store.markReplied(id: id)
        refresh()
    }

    func decide(_ messageId: String, _ decision: SenderDecision) {
        try? store.decideSender(messageId: messageId, decision: decision)
        refresh()
    }
}

// UniFFI records already have an `id: String`; this makes them usable in ForEach.
extension MessageSummary: Identifiable {}
extension TodayRow: Identifiable {}
extension TodaySection: Identifiable { public var id: String { title } }
extension BundleCard: Identifiable { public var id: String { name } }
