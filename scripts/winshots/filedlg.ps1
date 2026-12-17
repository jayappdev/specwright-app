# Answers the file dialog WebView2 opened for an <input type=file>: types
# the path into File name and presses Open ("cancel" presses Cancel).
# Temporary: .github/workflows/windows-app.yml only.
param([string]$File)
$ErrorActionPreference = "Stop"
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [Windows.Automation.AutomationElement]
$T = [Windows.Automation.TreeScope]
$cls = New-Object Windows.Automation.PropertyCondition($A::ClassNameProperty, "#32770")
$d = $null
for ($i = 0; $i -lt 50 -and !$d; $i++) {
  $d = $A::RootElement.FindFirst($T::Descendants, $cls)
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
$edit = & $byId "1148"
$edit.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern).SetValue($File)
Start-Sleep -Milliseconds 300
(& $byId "1").GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
"typed $File and pressed Open"
