import AppKit
import SwiftUI

@main
struct ScrittoSampleApp: App {
    @State private var model = AppModel()

    init() {
        // Needed when launched with `swift run` (no .app bundle): make it a
        // regular app with a Dock icon and a focused window.
        NSApplication.shared.setActivationPolicy(.regular)
        DispatchQueue.main.async { NSApp.activate(ignoringOtherApps: true) }
    }

    var body: some Scene {
        WindowGroup("Scritto sample") {
            RootView()
                .environment(model)
                .frame(minWidth: 820, minHeight: 560)
        }
        .windowToolbarStyle(.unified)
    }
}
