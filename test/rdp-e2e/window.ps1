# The remote desktop panel in the real desktop window, end to end: what the
# person sees over the panel, and what the person's own mouse and keyboard
# reach. rdp-e2e.yml runs it after the native host's own test, against the
# same Remote Desktop server (127.0.0.2) and the same logger in the remote
# session: a window in one colour that records every key and click.
#
# internal/rdp's own test hosts the control in a plain window. This one
# runs localcode-gui.exe, where the control lies over WebView2's window:
# that window drew the page's empty panel over the whole remote desktop
# until it was given WS_CLIPSIBLINGS (v0.188.1), on the screen and in the
# model's screenshot alike, and the plain window could not show it.
#
# Fails, with a RESULT line for each look, when the screen over the panel
# or the control's own picture is not the logger's colour, or when a click
# and keys of the person's do not reach the session.
#
#   pwsh test/rdp-e2e/window.ps1 <localcode-gui.exe> <out dir>
param([string]$exe, [string]$out)
$ErrorActionPreference = 'Continue'
New-Item -ItemType Directory $out -Force | Out-Null
New-Item -ItemType Directory "$env:USERPROFILE\.localcode" -Force | Out-Null
@"
{
  "auto_update": false,
  "rdp": true,
  "providers": { "local": { "type": "openai-compat", "base_url": "http://127.0.0.1:9/v1" } },
  "profiles": { "main": { "provider": "local", "model": "test-model" } },
  "agents": { "general-purpose": { "profile": "main" } },
  "default_profile": "main"
}
"@ | Set-Content -Encoding utf8 "$env:USERPROFILE\.localcode\config.json"

Add-Type -AssemblyName System.Windows.Forms
# Plain GDI, no System.Drawing: pwsh's Add-Type finds no Bitmap.
Add-Type @"
using System;
using System.IO;
using System.Text;
using System.Collections.Generic;
using System.Runtime.InteropServices;
public static class W {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [StructLayout(LayoutKind.Sequential)] public struct BIH { public uint size; public int w, h; public ushort planes, bits; public uint comp, sizeImage; public int xppm, yppm; public uint used, important; public uint m0, m1, m2, m3; }
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern IntPtr GetWindow(IntPtr h, uint cmd);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassNameW(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll")] static extern IntPtr GetWindowLongPtrW(IntPtr h, int i);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int cmd);
  [DllImport("user32.dll")] static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint f);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc p, IntPtr l);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] static extern void mouse_event(uint f, uint dx, uint dy, uint d, UIntPtr e);
  [DllImport("user32.dll")] static extern IntPtr GetDC(IntPtr h);
  [DllImport("user32.dll")] static extern int ReleaseDC(IntPtr h, IntPtr dc);
  [DllImport("gdi32.dll")] static extern IntPtr CreateCompatibleDC(IntPtr dc);
  [DllImport("gdi32.dll")] static extern IntPtr CreateCompatibleBitmap(IntPtr dc, int w, int h);
  [DllImport("gdi32.dll")] static extern IntPtr SelectObject(IntPtr dc, IntPtr o);
  [DllImport("gdi32.dll")] static extern bool BitBlt(IntPtr d, int x, int y, int w, int h, IntPtr s, int sx, int sy, uint rop);
  [DllImport("gdi32.dll")] static extern int GetDIBits(IntPtr dc, IntPtr bmp, uint start, uint lines, byte[] bits, ref BIH bi, uint usage);
  [DllImport("gdi32.dll")] static extern bool DeleteObject(IntPtr o);
  [DllImport("gdi32.dll")] static extern bool DeleteDC(IntPtr dc);
  public class Img { public int W, H; public byte[] Px; }
  public static void Click(int x, int y) { SetCursorPos(x, y); System.Threading.Thread.Sleep(150); mouse_event(2, 0, 0, 0, UIntPtr.Zero); System.Threading.Thread.Sleep(80); mouse_event(4, 0, 0, 0, UIntPtr.Zero); }
  public static string Cls(IntPtr h) { var s = new StringBuilder(256); GetClassNameW(h, s, 256); return s.ToString(); }
  public static IntPtr MainOf(uint pid) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((h, l) => { uint p; GetWindowThreadProcessId(h, out p); if (p == pid && Cls(h) == "webview") { found = h; return false; } return true; }, IntPtr.Zero);
    return found;
  }
  public static List<IntPtr> Children(IntPtr parent) {
    var l = new List<IntPtr>();
    for (var c = GetWindow(parent, 5); c != IntPtr.Zero; c = GetWindow(c, 2)) l.Add(c);
    return l;
  }
  public static IntPtr FindChild(IntPtr parent, string cls) {
    foreach (var c in Children(parent)) if (Cls(c) == cls) return c;
    return IntPtr.Zero;
  }
  public static string Styles(IntPtr parent) {
    var sb = new StringBuilder();
    foreach (var c in Children(parent)) sb.AppendFormat("{0} style={1:X}; ", Cls(c), GetWindowLongPtrW(c, -16).ToInt64());
    return sb.ToString();
  }
  static Img Grab(int w, int h, Func<IntPtr, IntPtr, bool> draw) {
    w = Math.Max(1, w); h = Math.Max(1, h);
    var screen = GetDC(IntPtr.Zero);
    var mem = CreateCompatibleDC(screen);
    var bmp = CreateCompatibleBitmap(screen, w, h);
    var old = SelectObject(mem, bmp);
    draw(mem, screen);
    SelectObject(mem, old);
    var bi = new BIH(); bi.size = 40; bi.w = w; bi.h = -h; bi.planes = 1; bi.bits = 32;
    var px = new byte[w * h * 4];
    GetDIBits(mem, bmp, 0, (uint)h, px, ref bi, 0);
    DeleteObject(bmp); DeleteDC(mem); ReleaseDC(IntPtr.Zero, screen);
    var i = new Img(); i.W = w; i.H = h; i.Px = px; return i;
  }
  // What is on the screen there: what the person sees.
  public static Img Screen(RECT r) {
    return Grab(r.R - r.L, r.B - r.T, (mem, screen) => BitBlt(mem, 0, 0, r.R - r.L, r.B - r.T, screen, r.L, r.T, 0x40CC0020));
  }
  // The window's own picture, as the model's screenshot takes it.
  public static Img Print(IntPtr hw) {
    RECT r; GetWindowRect(hw, out r);
    return Grab(r.R - r.L, r.B - r.T, (mem, screen) => PrintWindow(hw, mem, 2));
  }
  public static void Save(Img i, string path) {
    using (var f = new BinaryWriter(File.Create(path))) {
      int data = i.W * i.H * 4;
      f.Write((ushort)0x4D42); f.Write(54 + data); f.Write(0); f.Write(54);
      f.Write(40); f.Write(i.W); f.Write(-i.H); f.Write((ushort)1); f.Write((ushort)32); f.Write(0); f.Write(data); f.Write(2835); f.Write(2835); f.Write(0); f.Write(0);
      f.Write(i.Px);
    }
  }
  static bool Near(int a, int v) { return Math.Abs(a - v) < 14; }
  // The share of points in the logger's colour, and a line about the rest.
  public static int Blue(Img b, out string words) {
    int blue = 0, ink = 0, black = 0, other = 0;
    for (int y = 2; y < b.H - 2; y += 6) for (int x = 2; x < b.W - 2; x += 6) {
      int o = (y * b.W + x) * 4; int B = b.Px[o], G = b.Px[o + 1], R = b.Px[o + 2];
      if (Near(R, 51) && Near(G, 102) && Near(B, 204)) blue++;
      else if (R == 15 && G == 16 && B == 17) ink++;
      else if (R < 4 && G < 4 && B < 4) black++;
      else other++;
    }
    int n = Math.Max(1, blue + ink + black + other);
    words = string.Format("logger {0}%, panel background {1}%, black {2}%, other {3}% of {4}x{5}", blue * 100 / n, ink * 100 / n, black * 100 / n, other * 100 / n, b.W, b.H);
    return blue * 100 / n;
  }
}
"@

$failed = @()
$pw = $env:LOCALCODE_RDP_E2E_PASSWORD
$app = Start-Process $exe -PassThru
$base = $null
for ($i = 0; $i -lt 120 -and -not $base; $i++) {
  $ports = Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -eq $app.Id } | ForEach-Object { $_.LocalPort }
  foreach ($port in $ports) {
    try { Invoke-RestMethod "http://127.0.0.1:$port/api/version" -TimeoutSec 2 | Out-Null; $base = "http://127.0.0.1:$port"; break } catch {}
  }
  if (-not $base) { Start-Sleep 1 }
}
"window pid $($app.Id), daemon at $base"
if (-not $base) { "FAIL the window's daemon did not answer"; exit 1 }

function Api($method, $path, $body) {
  try {
    if ($null -ne $body) { Invoke-RestMethod -Method $method "$base$path" -ContentType 'application/json' -Body ($body | ConvertTo-Json -Compress -Depth 6) }
    else { Invoke-RestMethod -Method $method "$base$path" }
  } catch { Write-Host "API $method $path failed: $($_.Exception.Message) $($_.ErrorDetails.Message)" }
}

$main = [IntPtr]::Zero
for ($i = 0; $i -lt 30 -and $main -eq [IntPtr]::Zero; $i++) { $main = [W]::MainOf([uint32]$app.Id); if ($main -eq [IntPtr]::Zero) { Start-Sleep 1 } }
if ($main -eq [IntPtr]::Zero) { "FAIL no window"; exit 1 }
# Maximized: the runner's screen is 1024x768, and the panel is laid out
# after the conversation.
[W]::ShowWindow($main, 3) | Out-Null
[W]::SetForegroundWindow($main) | Out-Null
Start-Sleep 6

# The page opens a conversation of its own on a first start.
$id = $null
for ($i = 0; $i -lt 30 -and -not $id; $i++) {
  $r = Api Get '/api/sessions'
  $list = if ($r.sessions) { $r.sessions } else { $r }
  if ($list -and @($list).Count -gt 0) { $id = @($list)[0].id }
  if (-not $id) { Start-Sleep 1 }
}
"conversation $id"

$c = Api Post "/api/sessions/$id/rdp/connect" @{ host = '127.0.0.2'; user = 'rdpe2e' }
$cid = $c.id
"connection $cid"
# Windows asks for the password, then about the runner's certificate.
$answered = 0
$cur = $null
$deadline = (Get-Date).AddMinutes(4)
while ((Get-Date) -lt $deadline) {
  $st = Api Get "/api/sessions/$id/rdp"
  $cur = @($st.conns) | Where-Object { $_.id -eq $cid } | Select-Object -First 1
  if ($cur.state -eq 'connected' -or $cur.state -eq 'ended') { break }
  if ($cur.prompt) {
    Start-Sleep 2
    if ($answered -eq 0) {
      [System.Windows.Forms.SendKeys]::SendWait($pw)
      [System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
    } else {
      [System.Windows.Forms.SendKeys]::SendWait('%y')
    }
    $answered++
    Start-Sleep 3
    continue
  }
  Start-Sleep -Milliseconds 400
}
"after sign-in: $($cur | ConvertTo-Json -Compress)"
if ($cur.state -ne 'connected') { "FAIL not signed in"; Stop-Process -Id $app.Id -ErrorAction SilentlyContinue; exit 1 }
# The logger may be running already, from internal/rdp's test before this
# one: the session is the same, reconnected.
for ($i = 0; $i -lt 120; $i++) {
  if (Select-String -Path C:\rdpe2e\input.log -Pattern 'READY' -Quiet) { break }
  Start-Sleep 1
}
[W]::SetForegroundWindow($main) | Out-Null
Start-Sleep 4
"the window's children: $([W]::Styles($main))"

function Look($label) {
  $atl = [W]::FindChild($main, 'AtlAxWin')
  if ($atl -eq [IntPtr]::Zero) { $script:failed += "$label`: no control"; "RESULT $label :: no control"; return }
  $r = New-Object W+RECT
  [W]::GetWindowRect($atl, [ref]$r) | Out-Null
  $scr = [W]::Screen($r)
  [W]::Save($scr, (Join-Path $out "$label-screen.bmp"))
  $prn = [W]::Print($atl)
  [W]::Save($prn, (Join-Path $out "$label-control.bmp"))
  $sw = ''; $pw2 = ''
  $sb = [W]::Blue($scr, [ref]$sw)
  $pb = [W]::Blue($prn, [ref]$pw2)
  "RESULT $label :: control at ($($r.L),$($r.T))-($($r.R),$($r.B)) :: on the screen: $sw :: the control's picture: $pw2"
  if ($sb -lt 80) { $script:failed += "$label`: the screen over the panel is not the remote desktop ($sw)" }
  if ($pb -lt 80) { $script:failed += "$label`: the control's picture is not the remote desktop ($pw2)" }
}

$script:logOff = @(Get-Content C:\rdpe2e\input.log).Count
function NewLog() {
  $lines = @(Get-Content C:\rdpe2e\input.log)
  $new = $lines | Select-Object -Skip $script:logOff
  $script:logOff = $lines.Count
  @($new)
}

Look 'shown'
# The mouse over the page makes WebView2 draw again.
[W]::SetCursorPos(200, 300) | Out-Null
Start-Sleep 1
[W]::SetCursorPos(400, 320) | Out-Null
Start-Sleep 3
Look 'after-page-redraw'

# The person's own click on the desktop, then keys, with the keyboard in
# the page first: the conversation beside the panel.
$atl = [W]::FindChild($main, 'AtlAxWin')
$r = New-Object W+RECT
[W]::GetWindowRect($atl, [ref]$r) | Out-Null
NewLog | Out-Null
$cx = [int](($r.L + $r.R) / 2); $cy = [int](($r.T + $r.B) / 2)
[W]::Click([Math]::Max(5, $r.L - 150), $cy)
Start-Sleep 1
[W]::Click($cx, $cy)
Start-Sleep 1
[System.Windows.Forms.SendKeys]::SendWait('qwe')
Start-Sleep 2
$got = NewLog
"RESULT person :: clicked ($cx,$cy) :: the session got: $($got -join ' | ')"
foreach ($want in 'MOUSEDOWN Left', 'MOUSEUP Left', 'CHAR 113 q', 'CHAR 119 w', 'CHAR 101 e') {
  if (-not ($got | Where-Object { $_ -like "*$want*" })) { $failed += "person: the session did not get $want" }
}
Look 'after-person'

# The window restored and maximized again: the page lays the panel out
# anew, and the control is placed again over it.
[W]::ShowWindow($main, 9) | Out-Null
Start-Sleep 3
[W]::ShowWindow($main, 3) | Out-Null
[W]::SetForegroundWindow($main) | Out-Null
Start-Sleep 5
Look 'after-restore'

Stop-Process -Id $app.Id -ErrorAction SilentlyContinue
if ($failed.Count -gt 0) {
  $failed | ForEach-Object { "FAIL $_" }
  exit 1
}
"PASS"
