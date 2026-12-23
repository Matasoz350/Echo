# Only inspect the window that the Windows adapter identified.
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
$ui=[System.Windows.Automation.AutomationElement]
$win=$ui::FromHandle([IntPtr][long]$env:ECHO_UI_HWND)
if (!$win -or $win.Current.ProcessId -ne [int]$env:ECHO_UI_PID -or $win.Current.IsOffscreen) {exit 10}
$view=@{Controls=@();Host='';Video=$false;Playing=$false;Calling=$false;Contact=$false}
$collection=$env:ECHO_VIDEO
$seen=@{}
$contact=$env:ECHO_CONTACT
$expected=$env:ECHO_HOST
$end=[DateTime]::UtcNow.AddSeconds(6)
do {
 $view.Host='';$view.Video=$false;$view.Playing=$false
 $nodes=$win.FindAll([System.Windows.Automation.TreeScope]::Descendants,[System.Windows.Automation.Condition]::TrueCondition)
 if ($nodes.Count -gt 5000) {exit 17}
 foreach ($node in $nodes) {
  try {
   $c=$node.Current
   $kind=$c.ControlType.Id
   if ($c.IsOffscreen -or !$c.IsEnabled -or $c.IsPassword) {continue}
   $name=($c.Name -replace '&','' -replace '\s+',' ').Trim() -replace '[.:\u2026]+$',''
   if ($kind -eq 50004 -and ($expected -or $env:ECHO_VIDEO -eq 'video') -and ($name -match 'address|adreso|location bar' -or $c.AutomationId -match 'urlbar|omnibox|addresseditbox')) {
    # Never use an in-page text field or an address still being edited as evidence.
    $walk=[System.Windows.Automation.TreeWalker]::ControlViewWalker
    $ancestor=$walk.GetParent($node)
    $chrome=$false
    for ($depth=0;$depth -lt 24 -and $ancestor;$depth++) {
     if ($ancestor.Current.ControlType.Id -eq 50030) {break}
     if ($ancestor.Equals($win)) {$chrome=$true;break}
     $ancestor=$walk.GetParent($ancestor)
    }
    if (!$chrome -or $c.HasKeyboardFocus) {continue}
    $pattern=$null
    if ($node.TryGetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern,[ref]$pattern)) {
     $raw=$pattern.Current.Value
     if ($raw -notmatch '^https?://') {$raw='https://'+$raw}
     $uri=$null
     if ([Uri]::TryCreate($raw,[UriKind]::Absolute,[ref]$uri) -and $uri.Scheme -eq 'https' -and !$uri.UserInfo) {$view.Host=$uri.Host -replace '^www\.',''; $view.Video=($view.Host -eq 'youtube.com' -and $uri.AbsolutePath -eq '/watch')}
    }
   }
   if (!$name -or $name.Length -gt 100) {continue}
   if ($kind -eq 50000 -and $name -match '^Pause( \(k\))?$') {$view.Playing=$true}
   if ($name -match '^(End call|Disconnect|Leave call|Hang up)$') {$view.Calling=$true}
   if ($contact -and $name -eq $contact -and $kind -in @(50020,50026)) {$view.Contact=$true}
   if ($kind -notin @(50000,50005,50007,50011,50019,50024,50031,50033) -or $seen.ContainsKey($name)) {continue}
   $selected=$false
   $pattern=$null
   if ($node.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)) {$selected=$pattern.Current.IsSelected}
   if ($contact -and $name -eq $contact -and $selected) {$view.Contact=$true}
   if ($name -match 'password|code|security|credential|sign in|address bar|payment|card number') {continue}
   $seen[$name]=$true
   if ($view.Controls.Count -lt 240) {
    $type=if($kind -eq 50005){'link'}else{'control'}
    if ($collection -in @('album','playlist') -and $kind -in @(50000,50005,50007,50031)) {
     $hint=$c.ClassName+' '+$c.AutomationId+' '+$c.HelpText+' '+$name
     if ($hint -match $collection -and $name -notmatch '^(Add|New|Play |Shuffle|View |See |Go to|Show |Browse|Back|More|Menu|Next|Previous|Pause|Library|Home|Search)') {$type=$collection}
    }
    $view.Controls+=@{Label=$name;Kind=$type;Selected=$selected}
   }
  } catch [System.Windows.Automation.ElementNotAvailableException] {continue}
 }
 if (!$expected -or $view.Host -eq $expected) {break}
 $view.Controls=@();$seen=@{}
 Start-Sleep -Milliseconds 350
} while ([DateTime]::UtcNow -lt $end)
ConvertTo-Json -InputObject $view -Depth 4 -Compress
