# A window that covers part of another, for
# internal/appctl/e2e_windows_test.go: always on top, never taking the
# front when shown, and writing every click and key it receives to a log
# the test reads back. A click the backend sends at a point this window
# covers must never arrive here.
param(
    [Parameter(Mandatory)] [string] $Log,
    [Parameter(Mandatory)] [int] $X,
    [Parameter(Mandatory)] [int] $Y,
    [Parameter(Mandatory)] [int] $W,
    [Parameter(Mandatory)] [int] $H,
    [string] $Title = 'apps-e2e-cover'
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type -ReferencedAssemblies System.Windows.Forms, System.Drawing -TypeDefinition @'
using System.Windows.Forms;
public class AppsE2ECover : Form {
    // Shown without taking the front, so the window under it keeps it.
    protected override bool ShowWithoutActivation { get { return true; } }
    protected override CreateParams CreateParams {
        get {
            CreateParams cp = base.CreateParams;
            cp.ExStyle |= 0x00000008; // WS_EX_TOPMOST
            return cp;
        }
    }
}
'@
function L($s) { [IO.File]::AppendAllText($Log, "$s`r`n") }
$f = New-Object AppsE2ECover
$f.Text = $Title
$f.FormBorderStyle = 'None'
$f.ShowInTaskbar = $false
$f.StartPosition = 'Manual'
$f.Location = New-Object Drawing.Point($X, $Y)
$f.Size = New-Object Drawing.Size($W, $H)
$f.TopMost = $true
$f.BackColor = [Drawing.Color]::FromArgb(204, 51, 102)
$f.KeyPreview = $true
$f.Add_Shown({ L ("READY " + $f.Handle + " " + $f.Left + "," + $f.Top + " " + $f.Width + "x" + $f.Height) })
$f.Add_MouseDown({ L ("MOUSEDOWN " + $_.Button + " " + $_.X + "," + $_.Y) })
$f.Add_MouseUp({ L ("MOUSEUP " + $_.Button + " " + $_.X + "," + $_.Y) })
$f.Add_KeyDown({ L ("KEYDOWN " + $_.KeyCode) })
$f.Add_KeyPress({ L ("CHAR " + [int][char]$_.KeyChar) })
[Windows.Forms.Application]::Run($f)
