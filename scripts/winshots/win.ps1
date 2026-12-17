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
  [DllImport("user32.dll")] public static extern IntPtr SendMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumChildWindows(IntPtr p, EnumProc f, IntPtr l);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetWindowText(IntPtr h, System.Text.StringBuilder s, int n);
  // a child window (a button) by its text, as Win32 sees it
  public static IntPtr Child(IntPtr p, string text) {
    IntPtr found = IntPtr.Zero;
    EnumChildWindows(p, (h, l) => { var s = new System.Text.StringBuilder(256); GetWindowText(h, s, 256); if (s.ToString().Replace("&", "") == text) { found = h; return false; } return true; }, IntPtr.Zero);
    return found;
  }
  public static bool ClickChild(IntPtr p, string text) {
    IntPtr h = Child(p, text); if (h == IntPtr.Zero) return false;
    RECT r; GetWindowRect(h, out r); Click((r.L + r.R) / 2, (r.T + r.B) / 2); return true;
  }
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("dwmapi.dll")] public static extern int DwmGetWindowAttribute(IntPtr h, int a, out RECT r, int n);
  [DllImport("user32.dll")] public static extern int GetDpiForWindow(IntPtr h);
  // where Windows 11 draws a caption button: k 0 Close, 1 Maximize/Restore, 2 Minimize,
  // each 46 px wide (at 96 dpi) from the right of the visible frame
  public static int[] Caption(IntPtr h, int k) {
    RECT r; DwmGetWindowAttribute(h, 9, out r, Marshal.SizeOf(typeof(RECT)));
    double s = GetDpiForWindow(h) / 96.0; if (s <= 0) s = 1;
    return new int[] { (int)(r.R - s * (23 + 46 * k)), (int)(r.T + s * 15) };
  }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  // where Windows itself says a title bar button is (WM_NCHITTEST): 8 Minimize, 9 Maximize, 20 Close
  public static int[] Hit(IntPtr h, int code) {
    RECT r; GetWindowRect(h, out r);
    // the middle of the run of points Windows gives that code, on the first row that has it
    for (int y = r.T + 4; y < r.T + 48; y += 2) {
      int lo = int.MaxValue, hi = int.MinValue;
      for (int x = r.R - 2; x > r.R - 400; x--)
        if ((int)SendMessage(h, 0x84, IntPtr.Zero, (IntPtr)(((y & 0xFFFF) << 16) | (x & 0xFFFF))) == code) { lo = Math.Min(lo, x); hi = Math.Max(hi, x); }
      if (hi >= lo && hi - lo > 8) return new int[] { (lo + hi) / 2, y + 8 };
    }
    return null;
  }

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
# clicks a title bar button: found by UI Automation, else where Windows hit-tests it
function ClickTitle($w, [string[]]$names, [int]$code) {
  $b = TitleButton $w $names
  if ($b) { ClickEl $b; return $true }
  $k = @{ 20 = 0; 9 = 1; 8 = 2 }[$code]
  if ($w.Current.ClassName -ne "#32770") {
    $p = [Mouse]::Caption([IntPtr]$w.Current.NativeWindowHandle, $k)
    Write-Host "($($names[0]) clicked where Windows draws it, at $($p[0]),$($p[1]))"; [Mouse]::Click($p[0], $p[1]); return $true
  }
  $p = [Mouse]::Hit([IntPtr]$w.Current.NativeWindowHandle, $code)
  if ($p) { Write-Host "($($names[0]) found by hit test at $($p[0]),$($p[1]))"; [Mouse]::Click($p[0], $p[1]); return $true }
  $false
}
function Check($ok, $what) { if ($ok) { "PASS $what" } else { "FAIL $what" } }
# a title bar button, by any of its names (Windows names Maximize "Restore"
# when the window is maximized)
function TitleButton($w, [string[]]$names) {
  # only in the title bar: the page inside has buttons with these names too
  $bar = $w.FindFirst($T::Children, (New-Object Windows.Automation.PropertyCondition($A::ControlTypeProperty, [Windows.Automation.ControlType]::TitleBar)))
  if (!$bar) { return $null }
  foreach ($n in $names) { $b = Find $bar $n ([Windows.Automation.ControlType]::Button); if ($b) { return $b } }
  $null
}
# a native dialog the app opened: a window of its process other than the main one
function Dialog {
  $p = Get-Process WorkflowStudio -ErrorAction SilentlyContinue | Select-Object -First 1
  if (!$p) { Write-Host "the app is not running"; return $null }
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
    # a script in the background may not bring a window to the front, and the
    # runner's own console sits on top: minimize everything, then restore the app
    (New-Object -ComObject Shell.Application).MinimizeAll()
    Start-Sleep 1
    $w.GetCurrentPattern([Windows.Automation.WindowPattern]::Pattern).SetWindowVisualState("Normal")
    [Mouse]::SetForegroundWindow([IntPtr]$w.Current.NativeWindowHandle) | Out-Null
    Start-Sleep 1
    "state at start: $(State $w)"
    $r = $w.Current.BoundingRectangle
    "window at $($r.X),$($r.Y) size $($r.Width)x$($r.Height); screen $([System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea)"
    Check ($r.Y -ge 0 -and $r.X -ge 0) "the title bar is on the screen"
    Desktop "w0-start"
    if (ClickTitle $w @("Maximize") 9) { Start-Sleep 1; Check ((State $w) -eq "Maximized") "Maximize button maximizes"; Desktop "w1-maximized" } else { "FAIL no Maximize button found" }
    if (ClickTitle $w @("Restore", "Restore Down") 9) { Start-Sleep 1; Check ((State $w) -eq "Normal") "Restore button restores"; Desktop "w2-restored" } else { "FAIL no Restore button found" }
    if (ClickTitle $w @("Minimize") 8) { Start-Sleep 1; Check ((State $w) -eq "Minimized") "Minimize button minimizes"; Desktop "w3-minimized" } else { "FAIL no Minimize button found" }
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
    if ($b) { ClickEl $b } elseif (![Mouse]::ClickChild([IntPtr]$d.Current.NativeWindowHandle, "Cancel")) { "FAIL no Cancel button"; break }
    Start-Sleep 1; Check (!(Dialog)) "Cancel closes the dialog"
  }
  "dialog-close" {
    $d = Dialog
    if (!$d) { "FAIL no native dialog appeared"; break }
    if (ClickTitle $d @("Close") 20) { Start-Sleep 1; Check (!(Dialog)) "the dialog's Close button closes it" } else { "FAIL no Close button on the dialog" }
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
    (New-Object -ComObject Shell.Application).MinimizeAll(); Start-Sleep 1
    $w.GetCurrentPattern([Windows.Automation.WindowPattern]::Pattern).SetWindowVisualState("Normal"); Start-Sleep 1
    $p = Get-Process WorkflowStudio | Select-Object -First 1
    [Mouse]::SetForegroundWindow([IntPtr]$w.Current.NativeWindowHandle) | Out-Null
    if (!(ClickTitle $w @("Close") 20)) { "FAIL no Close button found"; break }
    $gone = $p.WaitForExit(15000)
    Check $gone "Close button quits the app"
    if (!$gone) { Desktop "w5-after-close" }
    Check (!(Get-Process WorkflowStudio, msedgewebview2 -ErrorAction SilentlyContinue | Where-Object { $_.ProcessName -eq "WorkflowStudio" })) "no app process left"
  }
}
