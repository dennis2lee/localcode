# A window that stops answering, for internal/appctl/e2e_windows_test.go:
# it shows, says so in the log, and after HangAfterMs its UI thread sleeps
# for two minutes without reading a message, as an app stuck in a long
# handler does. Windows reports it as not responding five seconds later.
param(
    [Parameter(Mandatory)] [string] $Log,
    [string] $Title = 'apps-e2e-hung',
    [int] $HangAfterMs = 3000
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
function L($s) { [IO.File]::AppendAllText($Log, "$s`r`n") }
$f = New-Object Windows.Forms.Form
$f.Text = $Title
$f.StartPosition = 'Manual'
$f.Location = New-Object Drawing.Point(700, 80)
$f.Size = New-Object Drawing.Size(360, 220)
$b = New-Object Windows.Forms.Button
$b.Text = 'Stuck soon'
$b.Location = New-Object Drawing.Point(20, 20)
$b.Size = New-Object Drawing.Size(160, 40)
$f.Controls.Add($b)
$t = New-Object Windows.Forms.Timer
$t.Interval = $HangAfterMs
$t.Add_Tick({
    $t.Stop()
    L 'HANGING'
    Start-Sleep -Seconds 120
    L 'WOKE'
})
$f.Add_Shown({ L ("READY " + $f.Handle); $t.Start() })
[Windows.Forms.Application]::Run($f)
