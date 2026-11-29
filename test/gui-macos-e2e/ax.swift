// The real mouse in the real desktop window, on a macOS runner.
//
//   ax probe                 can this process post events, and do they move the cursor
//   ax find <pid> <text>     the screen frame of the first element of the app whose
//                            title, description or value contains text: "x y w h"
//   ax click <x> <y>         a left click at a point
//   ax drag <x1> <y1> <x2> <y2>   press at the first point, move in steps, release at the second
//   ax front <pid>           bring the app to the front
//   ax place <pid> <x> <y>   move the app's first window there
//
// Exit status 3 is the runner refusing what this needs (no Accessibility
// trust, events that do not arrive): an infrastructure failure, never a
// pass.
import AppKit
import ApplicationServices
import Foundation

func fail(_ code: Int32, _ msg: String) -> Never {
  FileHandle.standardError.write((msg + "\n").data(using: .utf8)!)
  exit(code)
}

func post(_ type: CGEventType, _ p: CGPoint) {
  guard let e = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: p, mouseButton: .left) else {
    fail(3, "infrastructure: no mouse event could be made")
  }
  e.post(tap: .cghidEventTap)
}

func cursor() -> CGPoint { CGEvent(source: nil)?.location ?? .zero }

func string(_ el: AXUIElement, _ attr: String) -> String? {
  var v: CFTypeRef?
  guard AXUIElementCopyAttributeValue(el, attr as CFString, &v) == .success else { return nil }
  return v as? String
}

func frame(_ el: AXUIElement) -> CGRect? {
  var pos: CFTypeRef?
  var size: CFTypeRef?
  guard AXUIElementCopyAttributeValue(el, kAXPositionAttribute as CFString, &pos) == .success,
        AXUIElementCopyAttributeValue(el, kAXSizeAttribute as CFString, &size) == .success else { return nil }
  var p = CGPoint.zero
  var s = CGSize.zero
  AXValueGetValue(pos as! AXValue, .cgPoint, &p)
  AXValueGetValue(size as! AXValue, .cgSize, &s)
  return CGRect(origin: p, size: s)
}

// Depth first, the smallest element that matches: a row's text rather
// than the list around it.
func find(_ el: AXUIElement, _ text: String, _ depth: Int) -> AXUIElement? {
  if depth > 80 { return nil }
  var kids: CFTypeRef?
  if AXUIElementCopyAttributeValue(el, kAXChildrenAttribute as CFString, &kids) == .success,
     let arr = kids as? [AXUIElement] {
    for k in arr {
      if let f = find(k, text, depth + 1) { return f }
    }
  }
  for attr in [kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute] {
    if let s = string(el, attr), s.contains(text), let f = frame(el), f.width > 0, f.height > 0 {
      return el
    }
  }
  return nil
}

let args = CommandLine.arguments
guard args.count >= 2 else { fail(2, "usage: ax probe|find|click|drag|front ...") }
switch args[1] {
case "probe":
  if !AXIsProcessTrusted() {
    fail(3, "infrastructure: this process is not trusted for Accessibility on this runner")
  }
  let target = CGPoint(x: 211, y: 207)
  post(.mouseMoved, target)
  usleep(300_000)
  let now = cursor()
  if abs(now.x - target.x) > 2 || abs(now.y - target.y) > 2 {
    fail(3, "infrastructure: a posted mouse move did not move the cursor (it is at \(now))")
  }
  print("ok: trusted, and a posted move moved the cursor")
case "find":
  guard args.count == 4, let pid = Int32(args[2]) else { fail(2, "usage: ax find <pid> <text>") }
  let app = AXUIElementCreateApplication(pid)
  for _ in 0..<60 {
    if let el = find(app, args[3], 0), let f = frame(el) {
      print("\(Int(f.minX)) \(Int(f.minY)) \(Int(f.width)) \(Int(f.height))")
      exit(0)
    }
    usleep(500_000)
  }
  fail(1, "no element shows \(args[3])")
case "click":
  guard args.count == 4, let x = Double(args[2]), let y = Double(args[3]) else { fail(2, "usage: ax click x y") }
  let p = CGPoint(x: x, y: y)
  post(.mouseMoved, p)
  usleep(200_000)
  post(.leftMouseDown, p)
  usleep(80_000)
  post(.leftMouseUp, p)
case "drag":
  guard args.count == 6, let x1 = Double(args[2]), let y1 = Double(args[3]),
        let x2 = Double(args[4]), let y2 = Double(args[5]) else { fail(2, "usage: ax drag x1 y1 x2 y2") }
  let a = CGPoint(x: x1, y: y1)
  post(.mouseMoved, a)
  usleep(300_000)
  post(.leftMouseDown, a)
  usleep(250_000)
  let steps = 16
  for i in 1...steps {
    let t = Double(i) / Double(steps)
    post(.leftMouseDragged, CGPoint(x: x1 + (x2 - x1) * t, y: y1 + (y2 - y1) * t))
    usleep(70_000)
  }
  usleep(400_000)
  post(.leftMouseUp, CGPoint(x: x2, y: y2))
case "place":
  guard args.count == 5, let pid = Int32(args[2]), let x = Double(args[3]), let y = Double(args[4]) else {
    fail(2, "usage: ax place <pid> <x> <y>")
  }
  let app = AXUIElementCreateApplication(pid)
  var wins: CFTypeRef?
  for _ in 0..<60 {
    if AXUIElementCopyAttributeValue(app, kAXWindowsAttribute as CFString, &wins) == .success,
       let arr = wins as? [AXUIElement], let win = arr.first {
      var p = CGPoint(x: x, y: y)
      let v = AXValueCreate(.cgPoint, &p)!
      if AXUIElementSetAttributeValue(win, kAXPositionAttribute as CFString, v) == .success {
        if let f = frame(win) { print("window at \(Int(f.minX)) \(Int(f.minY)) \(Int(f.width))x\(Int(f.height))") }
        exit(0)
      }
    }
    usleep(500_000)
  }
  fail(1, "the app's window could not be moved")
case "front":
  guard args.count == 3, let pid = Int32(args[2]), let app = NSRunningApplication(processIdentifier: pid) else {
    fail(2, "usage: ax front <pid>")
  }
  app.activate()
  usleep(500_000)
default:
  fail(2, "unknown command \(args[1])")
}
