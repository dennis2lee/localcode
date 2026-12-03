// The real mouse in the real desktop window, on a macOS runner.
//
//   ax probe                 can this process post events, and do they move the cursor
//   ax find <pid> <text>     the screen frame of the first element of the app whose
//                            title, description or value contains text: "x y w h"
//   ax scroll <x> <y> <px>   turn the wheel over a point by px pixels, positive to show what is further down
//   ax click <x> <y>         a left click at a point
//   ax drag <x1> <y1> <x2> <y2>   press at the first point, move in steps, release at the second
//   ax front <pid>           bring the app to the front
//   ax place <pid> <x> <y>   move the app's first window there
//   ax rclick <x> <y>        a right click at a point
//   ax mclick <x> <y>        a middle click at a point
//   ax key <code> [cmd] [shift] [ctrl] [alt]   a key press, by virtual key code
//   ax menu <pid> <menu> <item>   press a menu bar item (Edit, Copy)
//   ax menuitems <pid>       the titles of the menu items now shown (a context menu)
//   ax input <id>            enable and select an input source, and print the one now selected
//
// Exit status 3 is the runner refusing what this needs (no Accessibility
// trust, events that do not arrive): an infrastructure failure, never a
// pass.
import AppKit
import ApplicationServices
import Carbon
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

func postRight(_ type: CGEventType, _ p: CGPoint) {
  guard let e = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: p, mouseButton: .right) else {
    fail(3, "infrastructure: no mouse event could be made")
  }
  e.post(tap: .cghidEventTap)
}

func postMiddle(_ type: CGEventType, _ p: CGPoint) {
  guard let e = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: p, mouseButton: .center) else {
    fail(3, "infrastructure: no mouse event could be made")
  }
  e.post(tap: .cghidEventTap)
}

func children(_ el: AXUIElement) -> [AXUIElement] {
  var kids: CFTypeRef?
  guard AXUIElementCopyAttributeValue(el, kAXChildrenAttribute as CFString, &kids) == .success,
        let arr = kids as? [AXUIElement] else { return [] }
  return arr
}

func role(_ el: AXUIElement) -> String { string(el, kAXRoleAttribute) ?? "" }

// menuItems lists the titles of every menu item under el that is shown.
func menuItems(_ el: AXUIElement, _ depth: Int, _ out: inout [String]) {
  if depth > 40 { return }
  if role(el) == kAXMenuItemRole, let t = string(el, kAXTitleAttribute), !t.isEmpty {
    var en: CFTypeRef?
    let enabled = AXUIElementCopyAttributeValue(el, kAXEnabledAttribute as CFString, &en) == .success && (en as? Bool ?? false)
    out.append(enabled ? t : "(\(t))")
  }
  for k in children(el) where role(k) != kAXMenuBarRole { menuItems(k, depth + 1, &out) }
}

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
  // The placeholder too: an empty text box shows nothing else.
  for attr in [kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute, "AXPlaceholderValue"] {
    if let s = string(el, attr), s.contains(text), let f = frame(el), f.width > 0, f.height > 0 {
      return el
    }
  }
  return nil
}

let args = CommandLine.arguments
guard args.count >= 2 else { fail(2, "usage: ax probe|find|click|drag|front|type ...") }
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
case "scroll":
  guard args.count == 5, let x = Double(args[2]), let y = Double(args[3]), let px = Int32(args[4]) else {
    fail(2, "usage: ax scroll <x> <y> <pixels>")
  }
  let p = CGPoint(x: x, y: y)
  post(.mouseMoved, p)
  usleep(200_000)
  guard let e = CGEvent(scrollWheelEvent2Source: nil, units: .pixel, wheelCount: 1, wheel1: -px, wheel2: 0, wheel3: 0) else {
    fail(1, "a scroll event could not be made")
  }
  e.location = p
  e.post(tap: .cghidEventTap)
  usleep(500_000)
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
case "rclick":
  guard args.count == 4, let x = Double(args[2]), let y = Double(args[3]) else { fail(2, "usage: ax rclick x y") }
  let p = CGPoint(x: x, y: y)
  post(.mouseMoved, p)
  usleep(200_000)
  postRight(.rightMouseDown, p)
  usleep(80_000)
  postRight(.rightMouseUp, p)
case "mclick":
  guard args.count == 4, let x = Double(args[2]), let y = Double(args[3]) else { fail(2, "usage: ax mclick x y") }
  let p = CGPoint(x: x, y: y)
  post(.mouseMoved, p)
  usleep(200_000)
  postMiddle(.otherMouseDown, p)
  usleep(80_000)
  postMiddle(.otherMouseUp, p)
case "key":
  guard args.count >= 3, let code = UInt16(args[2]) else { fail(2, "usage: ax key <code> [cmd] [shift] [ctrl] [alt]") }
  var flags: CGEventFlags = []
  for m in args.dropFirst(3) {
    switch m {
    case "cmd": flags.insert(.maskCommand)
    case "shift": flags.insert(.maskShift)
    case "ctrl": flags.insert(.maskControl)
    case "alt": flags.insert(.maskAlternate)
    default: fail(2, "unknown modifier \(m)")
    }
  }
  guard let down = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: true),
        let up = CGEvent(keyboardEventSource: nil, virtualKey: code, keyDown: false) else {
    fail(3, "infrastructure: no key event could be made")
  }
  down.flags = flags
  up.flags = flags
  down.post(tap: .cghidEventTap)
  usleep(60_000)
  up.post(tap: .cghidEventTap)
case "type":
  // Text typed as the keyboard types it, one character at a time, whatever
  // key would make it.
  guard args.count == 3 else { fail(2, "usage: ax type <text>") }
  for unit in args[2].utf16 {
    var u = unit
    for down in [true, false] {
      guard let e = CGEvent(keyboardEventSource: nil, virtualKey: 0, keyDown: down) else {
        fail(3, "infrastructure: no key event could be made")
      }
      e.keyboardSetUnicodeString(stringLength: 1, unicodeString: &u)
      e.post(tap: .cghidEventTap)
      usleep(30_000)
    }
  }
case "menu":
  guard args.count == 5, let pid = Int32(args[2]) else { fail(2, "usage: ax menu <pid> <menu> <item>") }
  let app = AXUIElementCreateApplication(pid)
  var bar: CFTypeRef?
  guard AXUIElementCopyAttributeValue(app, kAXMenuBarAttribute as CFString, &bar) == .success else {
    fail(1, "the app has no menu bar")
  }
  for top in children(bar as! AXUIElement) where string(top, kAXTitleAttribute) == args[3] {
    for menu in children(top) {
      for item in children(menu) where string(item, kAXTitleAttribute) == args[4] {
        let r = AXUIElementPerformAction(item, kAXPressAction as CFString)
        if r == .success { exit(0) }
        fail(1, "pressing \(args[3]) > \(args[4]) failed: \(r.rawValue)")
      }
    }
  }
  fail(1, "no menu item \(args[3]) > \(args[4])")
case "input":
  guard args.count == 3 else { fail(2, "usage: ax input <input source id>") }
  // An input mode (Korean 2-Set) is selectable only once its input method
  // (com.apple.inputmethod.Korean) is enabled: both are enabled, and the
  // list is read again after, before the mode is selected.
  func source(_ id: String) -> TISInputSource? {
    let filter = [kTISPropertyInputSourceID as String: id] as CFDictionary
    let list = TISCreateInputSourceList(filter, true)?.takeRetainedValue() as? [TISInputSource]
    return list?.first
  }
  let parts = args[2].split(separator: ".")
  if parts.count > 1, let parent = source(parts.dropLast().joined(separator: ".")) {
    let e = TISEnableInputSource(parent)
    print("enabled \(parts.dropLast().joined(separator: ".")): \(e)")
  }
  guard let first = source(args[2]) else { fail(1, "no input source \(args[2]) on this machine") }
  print("enabled \(args[2]): \(TISEnableInputSource(first))")
  usleep(500_000)
  guard let src = source(args[2]) else { fail(1, "\(args[2]) went away") }
  var r = TISSelectInputSource(src)
  for _ in 0..<10 where r != noErr {
    usleep(300_000)
    r = TISSelectInputSource(src)
  }
  if r != noErr { fail(1, "selecting \(args[2]) failed: \(r)") }
  usleep(500_000)
  let cur = TISCopyCurrentKeyboardInputSource().takeRetainedValue()
  if let p = TISGetInputSourceProperty(cur, kTISPropertyInputSourceID) {
    print(Unmanaged<CFString>.fromOpaque(p).takeUnretainedValue() as String)
  }
case "menuitems":
  guard args.count == 3, let pid = Int32(args[2]) else { fail(2, "usage: ax menuitems <pid>") }
  var out: [String] = []
  menuItems(AXUIElementCreateApplication(pid), 0, &out)
  print(out.joined(separator: "|"))
default:
  fail(2, "unknown command \(args[1])")
}
