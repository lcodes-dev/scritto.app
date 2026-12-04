import ScrittoCore
import SwiftUI

/// Today: one calm column. Needs you, then Coming up, then bundles.
struct TodayPage: View {
    @Environment(AppModel.self) private var model

    var body: some View {
        let t = model.today
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                Text(t.greeting).font(.system(size: 28, weight: .semibold)).padding(.top, 28)
                Text(Date.now.formatted(date: .complete, time: .omitted))
                    .foregroundStyle(.secondary)

                Text("Needs you").font(.system(size: 15, weight: .semibold)).padding(.top, 24)
                ForEach(t.needsYou) { section in
                    SectionLabel(text: section.title, count: section.rows.count)
                    Card {
                        ForEach(section.rows) { row in TodayRowView(row: row) }
                    }
                }
                if t.needsYou.isEmpty {
                    Text("All clear.").foregroundStyle(.secondary).padding(.vertical, 12)
                }

                Text("Coming up").font(.system(size: 15, weight: .semibold)).padding(.top, 28)
                SectionLabel(text: "Today")
                Card {
                    ForEach(t.comingUp) { row in TodayRowView(row: row) }
                }

                Text("Bundles").font(.system(size: 15, weight: .semibold)).padding(.top, 28)
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 220), spacing: 12)], spacing: 12) {
                    ForEach(t.bundles) { b in BundleTile(bundle: b) }
                }
                .padding(.top, 8)
            }
            .frame(maxWidth: Theme.maxColumn, alignment: .leading)
            .padding(.horizontal, 28).padding(.bottom, 40)
            .frame(maxWidth: .infinity)
        }
        .navigationTitle("Today")
    }
}

struct Card<Content: View>: View {
    @ViewBuilder var content: Content
    var body: some View {
        VStack(spacing: 0) { content }
            .background(RoundedRectangle(cornerRadius: 12).fill(Color(nsColor: .controlBackgroundColor)))
            .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator.opacity(0.6)))
    }
}

struct TodayRowView: View {
    @Environment(AppModel.self) private var model
    let row: TodayRow
    @State private var hover = false

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            RoundedRectangle(cornerRadius: 2).fill(row.kind.tint).frame(width: 3)
            Image(systemName: row.kind.symbol).foregroundStyle(row.kind.tint).frame(width: 18)
            VStack(alignment: .leading, spacing: 2) {
                Text(row.title).fontWeight(.medium).lineLimit(1)
                Text(row.detail).font(.system(size: 12.5)).foregroundStyle(.secondary).lineLimit(1)
                if row.kind == .newSender, let id = row.messageId {
                    HStack(spacing: 6) {
                        Button("Allow") { model.send(.decideSender(messageId: id, decision: .allow)) }
                        Button("Block sender") { model.send(.decideSender(messageId: id, decision: .blockSender)) }
                        Button("Block domain") { model.send(.decideSender(messageId: id, decision: .blockDomain)) }
                    }
                    .buttonStyle(PlainBordered()).padding(.top, 6)
                }
            }
            Spacer(minLength: 8)
            Text(row.timeLabel).font(.system(size: 12, design: .monospaced)).foregroundStyle(.tertiary)
        }
        .padding(.horizontal, 14).padding(.vertical, 10)
        .background(hover ? Color.primary.opacity(0.04) : .clear)
        .contentShape(Rectangle())
        .onHover { hover = $0 }
        .onTapGesture { if let id = row.messageId { model.open(id) } }
        .overlay(alignment: .bottom) { Divider().opacity(0.5) }
    }
}

struct BundleTile: View {
    let bundle: BundleCard
    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: bundle.name == "Newsletters" ? "newspaper" : "bell.badge")
                .frame(width: 32, height: 32)
                .background(RoundedRectangle(cornerRadius: 9).fill(Theme.accent.opacity(0.12)))
                .foregroundStyle(Theme.accent)
            VStack(alignment: .leading, spacing: 1) {
                Text("\(bundle.name) · \(bundle.count)").fontWeight(.medium)
                Text(bundle.senders.joined(separator: ", "))
                    .font(.system(size: 12)).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer()
        }
        .padding(12)
        .background(RoundedRectangle(cornerRadius: 12).fill(Color(nsColor: .controlBackgroundColor)))
        .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(.separator.opacity(0.6)))
    }
}
