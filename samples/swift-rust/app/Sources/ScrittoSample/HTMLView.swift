import AppKit
import SwiftUI
import WebKit

/// Renders an email body in WKWebView with JavaScript and remote loads off.
/// Links open in the default browser instead of inside the app.
struct HTMLView: NSViewRepresentable {
    let html: String

    func makeCoordinator() -> Coordinator { Coordinator() }

    func makeNSView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.defaultWebpagePreferences.allowsContentJavaScript = false
        config.websiteDataStore = .nonPersistent()
        let view = WKWebView(frame: .zero, configuration: config)
        view.navigationDelegate = context.coordinator
        view.setValue(false, forKey: "drawsBackground") // follow the window background
        return view
    }

    func updateNSView(_ view: WKWebView, context: Context) {
        guard context.coordinator.loaded != html else { return }
        context.coordinator.loaded = html
        // Basic dark-mode friendliness for plain emails; strict CSP blocks
        // scripts and any remote content (tracking pixels, fonts).
        let page = """
        <!doctype html><html><head><meta charset="utf-8">
        <meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
        <style>
          :root { color-scheme: light dark; }
          body { margin: 8px 0 24px; font: 14px/1.6 -apple-system, system-ui, sans-serif; }
          /* Emails often set a light background inline but no text colour, so in
             dark mode the inherited light text becomes unreadable on it. An
             inline `color` still wins over this rule. */
          @media (prefers-color-scheme: dark) {
            [style*="background"] { color: #1d1d1f; }
          }
        </style></head><body>\(html)</body></html>
        """
        view.loadHTMLString(page, baseURL: nil)
    }

    final class Coordinator: NSObject, WKNavigationDelegate {
        var loaded: String?

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                     decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            if action.navigationType == .linkActivated, let url = action.request.url {
                NSWorkspace.shared.open(url)
                decisionHandler(.cancel)
            } else {
                decisionHandler(.allow)
            }
        }
    }
}
