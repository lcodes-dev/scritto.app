// Draws an SVG as a PNG with WebKit, keeping its transparency: swift tools/draw-svg.swift in.svg out.png 512
import AppKit
import WebKit

let arguments = CommandLine.arguments
let scale = NSScreen.main?.backingScaleFactor ?? 1
let size = CGFloat(Double(arguments[3]) ?? 512) / scale
let app = NSApplication.shared

class Drawer: NSObject, WKNavigationDelegate {
  func webView(_ view: WKWebView, didFinish navigation: WKNavigation!) {
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.3) {
      let configuration = WKSnapshotConfiguration()
      configuration.snapshotWidth = NSNumber(value: Double(size))
      view.takeSnapshot(with: configuration) { image, error in
        guard let image, let data = image.tiffRepresentation, let bitmap = NSBitmapImageRep(data: data),
          let png = bitmap.representation(using: .png, properties: [:]) else {
          print(error ?? "no picture")
          exit(1)
        }
        try! png.write(to: URL(fileURLWithPath: arguments[2]))
        exit(0)
      }
    }
  }
}

let drawer = Drawer()
let view = WKWebView(frame: NSRect(x: 0, y: 0, width: size, height: size))
view.setValue(false, forKey: "drawsBackground")
view.navigationDelegate = drawer
let svg = try! String(contentsOfFile: arguments[1], encoding: .utf8)
view.loadHTMLString("<html><body style='margin:0;background:transparent'><div style='width:\(size)px;height:\(size)px'>\(svg.replacingOccurrences(of: "width=\"1024\" height=\"1024\"", with: "width=\"100%\" height=\"100%\""))</div></body></html>", baseURL: nil)
app.run()
