# The window-level checks of the Windows run (scripts/winshots): the app
# window's own Minimize, Maximize, Restore and Close buttons, and the
# native file dialogs' Cancel and Close, clicked with the mouse where
# Windows draws them. Prints one "PASS"/"FAIL" line per check.
param([string]$Action, [string]$Shot = "")
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes, System.Windows.Forms, System.Drawing
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class Mouse {
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint x, uint y, uint d, IntPtr e);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  public static void Click(int x, int y) { SetCursorPos(x, y); System.Threading.Thread.Sleep(80); mouse_event(2,0,0,0,IntPtr.Zero); mouse_event(4,0,0,0,IntPtr.Zero); }
}
"@
$A = [Windows.Automation.AutomationElement]
$T = [Windows.Automation.TreeScope]

function Desktop($name) {
  $r = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $bmp = New-Object System.Drawing.Bitmap $r.Width, $r.Height
  [System.Drawing.Graphics]::FromImage($bmp).CopyFromScreen($r.Location, [System.Drawing.Point]::Empty, $r.Size)
  $bmp.Save("shots/$name.png")
}
function MainWindow {
  $p = Get-Process WorkflowStudio -ErrorAction SilentlyContinue | Where-Object MainWindowHandle -ne 0 | Select-Object -First 1
  if (!$p) { return $null }
  $A::FromHandle($p.MainWindowHandle)
}
function State($w) { $w.GetCurrentPattern([Windows.Automation.WindowPattern]::Pattern).Current.WindowVisualState }
function Find($root, $name, $type) {
  $c = New-Object Windows.Automation.AndCondition(
    (New-Object Windows.Automation.PropertyCondition($A::NameProperty, $name)),
    (New-Object Windows.Automation.PropertyCondition($A::ControlTypeProperty, $type)))
  $root.FindFirst($T::Descendants, $c)
}
function ClickEl($el) {
  $r = $el.Current.BoundingRectangle
  [Mouse]::Click([int]($r.X + $r.Width / 2), [int]($r.Y + $r.Height / 2))
}
function Check($ok, $what) { if ($ok) { "PASS $what" } else { "FAIL $what" } }
# a title bar button, by any of its names (Windows names Maximize "Restore"
# when the window is maximized)
function TitleButton($w, [string[]]$names) {
  # only in the title bar: the page inside has buttons with these names too
  $bar = $w.FindFirst($T::Children, (New-Object Windows.Automation.PropertyCondition($A::ControlTypeProperty, [Windows.Automation.ControlType]::TitleBar)))
  if (!$bar) { "no title bar" | Write-Host; return $null }
  foreach ($n in $names) { $b = Find $bar $n ([Windows.Automation.ControlType]::Button); if ($b) { return $b } }
  $null
}
# a native dialog the app opened: a window of its process other than the main one
function Dialog {
  $p = Get-Process WorkflowStudio | Select-Object -First 1
  $c = New-Object Windows.Automation.PropertyCondition($A::ProcessIdProperty, $p.Id)
  for ($i = 0; $i -lt 30; $i++) {
    foreach ($w in $A::RootElement.FindAll($T::Children, $c)) {
      foreach ($d in $w.FindAll($T::Children, (New-Object Windows.Automation.PropertyCondition($A::ControlTypeProperty, [Windows.Automation.ControlType]::Window)))) { return $d }
      if ($w.Current.ClassName -eq "#32770") { return $w }
    }
    Start-Sleep -Milliseconds 300
  }
  $null
}

switch ($Action) {
  "window" {
    $w = MainWindow
    [Mouse]::SetForegroundWindow([IntPtr]$w.Current.NativeWindowHandle) | Out-Null
    "state at start: $(State $w)"
    $max = TitleButton $w @("Maximize")
    if ($max) { ClickEl $max; Start-Sleep 1; Check ((State $w) -eq "Maximized") "Maximize button maximizes"; Desktop "w1-maximized" } else { "FAIL no Maximize button found" }
    $res = TitleButton $w @("Restore", "Restore Down")
    if ($res) { ClickEl $res; Start-Sleep 1; Check ((State $w) -eq "Normal") "Restore button restores"; Desktop "w2-restored" } else { "FAIL no Restore button found" }
    $min = TitleButton $w @("Minimize")
    if ($min) { ClickEl $min; Start-Sleep 1; Check ((State $w) -eq "Minimized") "Minimize button minimizes"; Desktop "w3-minimized" } else { "FAIL no Minimize button found" }
    # back from the taskbar
    $w.GetCurrentPattern([Windows.Automation.WindowPattern]::Pattern).SetWindowVisualState("Normal")
    Start-Sleep 1
    Check ((State $w) -eq "Normal") "comes back from minimized"
    # a double click on the title bar maximizes, and again restores
    $r = $w.Current.BoundingRectangle
    [Mouse]::Click([int]($r.X + $r.Width / 2), [int]($r.Y + 12)); [Mouse]::Click([int]($r.X + $r.Width / 2), [int]($r.Y + 12))
    Start-Sleep 1; Check ((State $w) -eq "Maximized") "double click on the title bar maximizes"
    $r = $w.Current.BoundingRectangle
    [Mouse]::Click([int]($r.X + $r.Width / 2), [int]($r.Y + 12)); [Mouse]::Click([int]($r.X + $r.Width / 2), [int]($r.Y + 12))
    Start-Sleep 1; Check ((State $w) -eq "Normal") "double click again restores"
    Desktop "w4-normal-again"
  }
  "dialog-cancel" {
    $d = Dialog
    if (!$d) { "FAIL no native dialog appeared"; break }
    "dialog: $($d.Current.Name)"
    if ($Shot) { Desktop $Shot }
    $b = Find $d "Cancel" ([Windows.Automation.ControlType]::Button)
    if ($b) { ClickEl $b; Start-Sleep 1; Check (!(Dialog)) "Cancel closes the dialog" } else { "FAIL no Cancel button" }
  }
  "dialog-close" {
    $d = Dialog
    if (!$d) { "FAIL no native dialog appeared"; break }
    $b = TitleButton $d @("Close")
    if ($b) { ClickEl $b; Start-Sleep 1; Check (!(Dialog)) "the dialog's Close button closes it" } else { "FAIL no Close button on the dialog" }
  }
  "dialog-escape" {
    $d = Dialog
    if (!$d) { "FAIL no native dialog appeared"; break }
    [Mouse]::SetForegroundWindow([IntPtr]$d.Current.NativeWindowHandle) | Out-Null
    [System.Windows.Forms.SendKeys]::SendWait("{ESC}")
    Start-Sleep 1; Check (!(Dialog)) "Esc closes the dialog"
  }
  "close" {
    $w = MainWindow
    $p = Get-Process WorkflowStudio | Select-Object -First 1
    [Mouse]::SetForegroundWindow([IntPtr]$w.Current.NativeWindowHandle) | Out-Null
    $c = TitleButton $w @("Close")
    if (!$c) { "FAIL no Close button found"; break }
    ClickEl $c
    $gone = $p.WaitForExit(15000)
    Check $gone "Close button quits the app"
    if (!$gone) { Desktop "w5-after-close" }
    Check (!(Get-Process WorkflowStudio, msedgewebview2 -ErrorAction SilentlyContinue | Where-Object { $_.ProcessName -eq "WorkflowStudio" })) "no app process left"
  }
}
