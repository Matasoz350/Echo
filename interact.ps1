# The caller provides data via the child environment, never script fragments.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
$ui = [System.Windows.Automation.AutomationElement]
$scope = [System.Windows.Automation.TreeScope]
$any = [System.Windows.Automation.Condition]::TrueCondition
$action = $env:ECHO_UI_ACTION
$names = $env:ECHO_UI_APP -split ','
$target = $env:ECHO_UI_TARGET
$value = $env:ECHO_UI_VALUE
$walker = [System.Windows.Automation.TreeWalker]::ControlViewWalker
function Normalize-Label([string]$label) {
    return (($label -replace '&','' -replace '\s+',' ').Trim() -replace '[.:\u2026]+$','').Trim()
}
$target = Normalize-Label $target
if (!$target -or $action -notin @('click','type')) { exit 19 }
function Get-Controls {
    $ids = @(Get-Process -Name $names -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Id)
    if (!$ids.Count) {return}
    $windows = $ui::RootElement.FindAll($scope::Children,$any)
    foreach ($window in $windows) {
        try {
            if ($ids -notcontains $window.Current.ProcessId -or $window.Current.IsOffscreen -or !$window.Current.IsEnabled) {continue}
            $script:windowFound = $true
            $nodes = $window.FindAll($scope::Descendants,$any)
            if ($nodes.Count -gt 5000) {exit 17}
            foreach ($node in $nodes) {
                try {
                    $info = $node.Current
                    $kind = $info.ControlType.Id
                    if ($action -eq 'type' -and $kind -notin @(50004,50003,50030)) {continue}
                    if ($info.IsOffscreen -or !$info.IsEnabled -or $info.IsPassword) {continue}
                    $label = Normalize-Label $info.Name
                    $id = $info.AutomationId
                    if (!$label -and $info.LabeledBy) { $label = Normalize-Label $info.LabeledBy.Current.Name }
                    if (($label+' '+$id) -match '(?i)password|passcode|credential|one.time|verification code|credit card|security code|address bar') {continue}
                    $score = 0
                    if ($label -eq $target) {$score=3}
                    elseif ($id -eq $target) {$score=2}
                    elseif ($target -eq 'Search' -and ($label -match '^Search(\s|$)' -or $id -match '^Search(Box|Input|Field|Bar)?$' -or $info.HelpText -match '^Search(\s|$)')) {$score=1}
                    if (!$score) {continue}
                    if ($kind -eq 50020) {$score-=0.5}
                    [PSCustomObject]@{Node=$node; Score=$score; Window=$window; Kind=$kind}
                } catch [System.Windows.Automation.ElementNotAvailableException] {continue}
            }
        } catch [System.Windows.Automation.ElementNotAvailableException] {continue}
    }
}
$windowFound = $false
$end = [DateTime]::UtcNow.AddSeconds(10)
do {
    $found = @(Get-Controls | Sort-Object -Property Score -Descending)
    if ($found.Count -gt 1 -and $found[0].Score -eq $found[1].Score) {exit 12}
    if ($found.Count) {break}
    Start-Sleep -Milliseconds 350
} while ([DateTime]::UtcNow -lt $end)
if (!$found.Count) {if ($windowFound) {exit 11};exit 10}
$node = $found[0].Node
if ($node.Current.IsPassword -or $node.Current.IsOffscreen -or !$node.Current.IsEnabled) {exit 13}
$pattern = $null
if ($action -eq 'type') {
    if (!$node.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern,[ref]$pattern) -or $pattern.Current.IsReadOnly) {exit 14}
    if ($target -ne 'Search' -and $pattern.Current.Value -and $pattern.Current.Value -cne $value) {exit 18}
    if ($pattern.Current.Value -cne $value) {$pattern.SetValue($value)}
    for ($i=0;$i -lt 6;$i++) {
        Start-Sleep -Milliseconds 120
        if ($pattern.Current.Value -ceq $value) {Write-Output 'typed';exit 0}
    }
    exit 15
}
# Invoke only the matched element or its immediate labelled wrapper.
for ($depth=0;$depth -lt 2 -and $node -and !$node.Equals($found[0].Window);$depth++){
    if ($node.Current.IsPassword -or $node.Current.IsOffscreen -or !$node.Current.IsEnabled) {exit 13}
    if ($depth -gt 0 -and (Normalize-Label $node.Current.Name) -ne $target) {break}
    if ($node.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)){
        $pattern.Select()
        Start-Sleep -Milliseconds 180
        if ($pattern.Current.IsSelected) {Write-Output 'selected';exit 0}
        exit 15
    }
    if ($node.TryGetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern,[ref]$pattern)){
        $before=$pattern.Current.ToggleState
        $pattern.Toggle()
        Start-Sleep -Milliseconds 180
        if ($pattern.Current.ToggleState -ne $before) {Write-Output 'toggled';exit 0}
        exit 15
    }
    if ($node.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern,[ref]$pattern)){
        $pattern.Invoke()
        Write-Output 'invoked'
        exit 0
    }
    if ($node.Current.ControlType.Id -eq 50004) {
        $node.SetFocus()
        if ($node.Current.HasKeyboardFocus) {Write-Output 'focused';exit 0}
        exit 15
    }
    $node = $walker.GetParent($node)
}
exit 16
