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
# what the dialog holds, for the log
$d.FindAll($T::Descendants, [Windows.Automation.Condition]::TrueCondition) | Select-Object -First 40 | ForEach-Object { "  - $($_.Current.ControlType.ProgrammaticName) id=$($_.Current.AutomationId) '$($_.Current.Name)'" }
# File name has the focus when the dialog opens: type the path and Enter,
# as a person does
Add-Type -AssemblyName System.Windows.Forms
Add-Type 'using System; using System.Runtime.InteropServices; public static class W { [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h); }'
[W]::SetForegroundWindow([IntPtr]$d.Current.NativeWindowHandle) | Out-Null
Start-Sleep -Milliseconds 500
[System.Windows.Forms.SendKeys]::SendWait("%n") # Alt+N: File name
Start-Sleep -Milliseconds 300
[System.Windows.Forms.SendKeys]::SendWait(($File -replace '([{}+^%~()\[\]])', '{$1}'))
Start-Sleep -Milliseconds 300
[System.Windows.Forms.SendKeys]::SendWait("{ENTER}")
"typed $File and pressed Enter"
