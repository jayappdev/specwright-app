# Answers the file dialog WebView2 opened for an <input type=file>: types
# the path into File name and presses Open ("cancel" presses Cancel).
# Temporary: .github/workflows/windows-app.yml only.
param([string]$File)
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [Windows.Automation.AutomationElement]
$T = [Windows.Automation.TreeScope]
# the app's own dialog: a #32770 window of WorkflowStudio.exe (or of WebView2)
$ids = @(Get-Process WorkflowStudio, msedgewebview2 -ErrorAction SilentlyContinue | ForEach-Object Id)
$d = $null
for ($i = 0; $i -lt 50 -and !$d; $i++) {
  foreach ($w in $A::RootElement.FindAll($T::Descendants, (New-Object Windows.Automation.PropertyCondition($A::ClassNameProperty, "#32770")))) {
    if ($ids -contains $w.Current.ProcessId) { $d = $w; break }
  }
  if (!$d) { Start-Sleep -Milliseconds 300 }
}
if (!$d) {
  "no file dialog appeared"
  Get-Process WorkflowStudio, msedgewebview2 -ErrorAction SilentlyContinue | ForEach-Object { "$($_.ProcessName) $($_.Id) '$($_.MainWindowTitle)'" }
  exit 0
}
$owner = Get-Process -Id $d.Current.ProcessId
"found '$($d.Current.Name)' owned by $($owner.ProcessName) ($($owner.Id))"
$byId = { param($id) $d.FindFirst($T::Descendants, (New-Object Windows.Automation.PropertyCondition($A::AutomationIdProperty, $id))) }
if ($File -eq "cancel") {
  (& $byId "2").GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
  "pressed Cancel"; exit 0
}
# File name: the Edit control (its combo box has the same id)
$edit = $d.FindFirst($T::Descendants, (New-Object Windows.Automation.AndCondition(
  (New-Object Windows.Automation.PropertyCondition($A::AutomationIdProperty, "1148")),
  (New-Object Windows.Automation.PropertyCondition($A::ControlTypeProperty, [Windows.Automation.ControlType]::Edit)))))
if (!$edit) { "no File name box"; exit 0 }
$edit.SetFocus()
$edit.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern).SetValue($File)
Start-Sleep -Milliseconds 300
# Open, without waiting on it: what happens next is the app's
$open = & $byId "1"
$h = [IntPtr]$open.Current.NativeWindowHandle
Add-Type 'using System; using System.Runtime.InteropServices; public static class W { [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l); }'
[W]::PostMessage($h, 0x00F5, [IntPtr]::Zero, [IntPtr]::Zero) | Out-Null # BM_CLICK
"typed $File and pressed Open"
