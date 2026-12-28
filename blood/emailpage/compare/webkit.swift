// Does what measure.cjs does, in the WebKit of this Mac. Usage: swift webkit.swift PAGES_FOLDER OUT_FOLDER
import AppKit
import WebKit

let arguments = CommandLine.arguments
let pages = URL(fileURLWithPath: arguments[1], isDirectory: true), out = URL(fileURLWithPath: arguments[2], isDirectory: true)

/// The functions that measure a page, taken from measure.cjs, so that both browsers are measured alike.
func measuringScript() throws -> String {
    let script = try String(contentsOf: URL(fileURLWithPath: #filePath).deletingLastPathComponent().appendingPathComponent("measure.cjs"), encoding: .utf8)
    let start = script.range(of: "function keepOnPage()")!.lowerBound, end = script.range(of: "(async () =>")!.lowerBound
    return String(script[start..<end])
}

/// The app's own fonts, which emailviewer shows on a Mac too. The page's own rules only let fonts in as data.
let useFonts = """
for (const [family, weight, style, data] of fonts) {
  document.fonts.add(await new FontFace(family, Uint8Array.from(atob(data), (c) => c.charCodeAt(0)), { weight, style }).load());
}
const look = document.createElement('style');
look.textContent = '#scritto-email { font-family: Geist } #scritto-email :is(pre, code, kbd, samp, tt) { font-family: OpenMono !important }';
document.head.append(look);
"""

func appFonts() throws -> [[String]] {
    let folder = URL(fileURLWithPath: #filePath).deletingLastPathComponent().appendingPathComponent("../../fonts")
    return try ["Geist": [("Regular", "400"), ("Medium", "500"), ("SemiBold", "600"), ("Bold", "700 900")], "OpenMono": [("Regular", "400"), ("Bold", "700")]].flatMap { family, weights in
        try weights.flatMap { name, weight in
            try ["normal", "italic"].map { style in
                let file = "\(family)-\(style == "normal" ? name : name == "Regular" ? "Italic" : name + "Italic").ttf"
                return [family, weight, style, try Data(contentsOf: folder.appendingPathComponent(file)).base64EncodedString()]
            }
        }
    }
}

@MainActor final class Page: NSObject, WKNavigationDelegate {
    let view: WKWebView
    let window: NSWindow
    let width: CGFloat
    var loaded: CheckedContinuation<Void, Never>?

    init(width: CGFloat) {
        self.width = width
        view = WKWebView(frame: NSRect(x: 0, y: 0, width: width, height: 800))
        window = NSWindow(contentRect: view.frame, styleMask: .borderless, backing: .buffered, defer: false)
        window.contentView = view
        super.init()
        view.navigationDelegate = self
    }

    func webView(_ view: WKWebView, didFinish navigation: WKNavigation!) { loaded?.resume(); loaded = nil }

    func measure(_ file: URL, script: String, fonts: [[String]]) async throws {
        await withCheckedContinuation { loaded = $0; view.loadFileURL(file, allowingReadAccessTo: pages) }
        _ = try await view.callAsyncJavaScript("\(script); \(useFonts) keepOnPage(); return true", arguments: ["fonts": fonts], contentWorld: .page)
        let name = "\(file.deletingPathExtension().lastPathComponent)-\(Int(width))"
        for open in [false, true] {
            let quotes = try await view.callAsyncJavaScript("const all = [...document.querySelectorAll('details.scritto-quote')]; for (const quote of all) quote.open = open; return all.length", arguments: ["open": open], contentWorld: .page) as! Int
            if open && quotes == 0 { continue }
            let places = try await view.callAsyncJavaScript("\(script); return JSON.stringify(measure())", contentWorld: .page) as! String
            let height = (try JSONSerialization.jsonObject(with: Data(places.utf8)) as! [String: Any])["height"] as! Double
            let shown = open ? name + "-open" : name
            try places.write(to: out.appendingPathComponent(shown + ".json"), atomically: true, encoding: .utf8)
            view.setFrameSize(NSSize(width: width, height: max(height, 10)))
            let picture = try await view.takeSnapshot(configuration: nil)
            try NSBitmapImageRep(data: picture.tiffRepresentation!)!.representation(using: .png, properties: [:])!.write(to: out.appendingPathComponent(shown + ".png"))
            view.setFrameSize(NSSize(width: width, height: 800))
        }
    }
}

Task { @MainActor in
    do {
        let script = try measuringScript(), fonts = try appFonts()
        let files = try FileManager.default.contentsOfDirectory(at: pages, includingPropertiesForKeys: nil).filter { $0.pathExtension == "html" }
        for width in [700, 380] {
            let page = Page(width: CGFloat(width))
            for file in files { try await page.measure(file, script: script, fonts: fonts) }
        }
        exit(0)
    } catch { print(error); exit(1) }
}
NSApplication.shared.setActivationPolicy(.prohibited)
NSApplication.shared.run()
