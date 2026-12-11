# Runs inside the remote session in place of its desktop
# (internal/rdp/native_e2e_windows_test.go): a window in one colour,
# over the whole screen, that writes every key and click it receives to a
# file the test reads back on the same machine.
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$log = 'C:\rdpe2e\input.log'
function L($s) { [IO.File]::AppendAllText($log, "$s`r`n") }
L ("START session=" + [Diagnostics.Process]::GetCurrentProcess().SessionId + " user=" + $env:USERNAME)
$f = New-Object Windows.Forms.Form
$f.FormBorderStyle = 'None'
$f.StartPosition = 'Manual'
$f.Location = New-Object Drawing.Point(0, 0)
$f.WindowState = 'Maximized'
$f.TopMost = $true
$f.BackColor = [Drawing.Color]::FromArgb(51, 102, 204)
$f.KeyPreview = $true
$f.Add_Shown({ L ("READY " + $f.Width + "x" + $f.Height); $f.Activate() })
# A dialog of the desktop's own (this runner's paging file notice) can
# take the keyboard after the window opens: take it back while that
# happens, so keys sent to the session reach this window.
$keep = New-Object Windows.Forms.Timer
$keep.Interval = 500
$keep.Add_Tick({ if (-not $f.ContainsFocus) { $f.Activate() } })
$keep.Start()
$f.Add_Resize({ L ("RESIZE " + $f.Width + "x" + $f.Height) })
$f.Add_KeyDown({ L ("KEYDOWN " + $_.KeyCode + " " + $_.KeyValue + " " + $_.Modifiers) })
$f.Add_KeyPress({ L ("CHAR " + [int][char]$_.KeyChar + " " + $_.KeyChar) })
$f.Add_MouseDown({ L ("MOUSEDOWN " + $_.Button + " " + $_.X + "," + $_.Y) })
$f.Add_MouseUp({ L ("MOUSEUP " + $_.Button + " " + $_.X + "," + $_.Y) })
$f.Add_MouseDoubleClick({ L ("DBLCLICK " + $_.Button + " " + $_.X + "," + $_.Y) })
$f.Add_MouseWheel({ L ("WHEEL " + $_.Delta + " " + $_.X + "," + $_.Y) })
# F9 turns the window green, and back to blue: one key shows that input
# arrived and that the picture read afterwards is a new one.
$script:green = $false
$f.Add_KeyDown({
  if ($_.KeyCode -eq 'F9') {
    $script:green = -not $script:green
    if ($script:green) { $f.BackColor = [Drawing.Color]::FromArgb(51, 204, 102); L "COLOR green" }
    else { $f.BackColor = [Drawing.Color]::FromArgb(51, 102, 204); L "COLOR blue" }
  }
})
[Windows.Forms.Application]::Run($f)
