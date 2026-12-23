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
# Some Win32 providers present every child as a generic pane. Only use
# documented Edit and Button messages on a validated, visible child handle.
function Enable-StandardControls {
    if ('EchoStandardControl' -as [type]) {return}
    Add-Type -TypeDefinition @'
using System;
using System.Text;
using System.Runtime.InteropServices;
using System.Text.RegularExpressions;
public static class EchoStandardControl {
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder b, int n);
    [DllImport("user32.dll")] static extern int GetWindowLong(IntPtr h,int index);
    [DllImport("user32.dll")] static extern bool IsWindowEnabled(IntPtr h);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
    [DllImport("user32.dll")] static extern bool IsChild(IntPtr parent,IntPtr h);
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h,out uint pid);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern IntPtr SendMessageTimeout(IntPtr h,uint msg,IntPtr w,StringBuilder text,uint flags,uint timeout,out IntPtr result);
    [DllImport("user32.dll",CharSet=CharSet.Unicode,EntryPoint="SendMessageTimeoutW",ExactSpelling=true)] static extern IntPtr SendText(IntPtr h,uint msg,IntPtr w,string text,uint flags,uint timeout,out IntPtr result);
    public static string Kind(IntPtr h) {
        var b=new StringBuilder(256);
        if(h==IntPtr.Zero || GetClassName(h,b,256)==0) return "";
        var m=Regex.Match(b.ToString(),@"^(?:WindowsForms\d+\.)?(Edit|Button|Static)(?:\.|$)",RegexOptions.IgnoreCase);
        return m.Groups[1].Value.ToLowerInvariant();
    }
    static bool Allowed(IntPtr h,IntPtr parent,uint pid,string kind) {
        uint current;
        GetWindowThreadProcessId(h,out current);
        return pid==current && IsChild(parent,h) && IsWindowVisible(h) && IsWindowEnabled(h) && Kind(h)==kind;
    }
    public static bool Fill(IntPtr h,IntPtr parent,uint pid,string value,bool replace) {
        if(!Allowed(h,parent,pid,"edit") || (GetWindowLong(h,-16)&0x820)!=0) return false;
        IntPtr result;
        if(SendMessageTimeout(h,0xE,IntPtr.Zero,null,2,1500,out result)==IntPtr.Zero || (!replace && result!=IntPtr.Zero)) return false;
        if(SendText(h,0xC,IntPtr.Zero,value,2,1500,out result)==IntPtr.Zero || result==IntPtr.Zero) return false;
        var check=new StringBuilder(value.Length+2);
        return SendMessageTimeout(h,0xE,IntPtr.Zero,null,2,1500,out result)!=IntPtr.Zero && result.ToInt64()==value.Length
            && SendMessageTimeout(h,0xD,new IntPtr(check.Capacity),check,2,1500,out result)!=IntPtr.Zero && check.ToString()==value;
    }
    public static bool Press(IntPtr h, IntPtr parent,uint pid) {
        IntPtr result;
        return Allowed(h,parent,pid,"button") && SendMessageTimeout(h,0xF5,IntPtr.Zero,null,2,1500,out result)!=IntPtr.Zero;
    }
}
'@
}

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
            if ([long]$env:ECHO_UI_HWND -ne 0 -and ($window.Current.NativeWindowHandle -ne [long]$env:ECHO_UI_HWND -or $window.Current.ProcessId -ne [long]$env:ECHO_UI_PID)) {continue}
            if ($ids -notcontains $window.Current.ProcessId -or $window.Current.IsOffscreen -or !$window.Current.IsEnabled) {continue}
            $script:windowFound = $true
            $nodes = $window.FindAll($scope::Descendants,$any)
            if ($nodes.Count -gt 5000) {exit 17}
            foreach ($node in $nodes) {
                try {
                    $info = $node.Current
                    $kind = $info.ControlType.Id
                    $standard = ''
                    if ($kind -eq 50033 -and $info.NativeWindowHandle) {
                        Enable-StandardControls
                        $standard = [EchoStandardControl]::Kind([IntPtr]$info.NativeWindowHandle)
                        if ($standard -eq 'edit') {$kind=50004}
                        if ($standard -eq 'button') {$kind=50000}
                        if ($standard -eq 'static') {$kind=50020}
                    }
                    if ($action -eq 'type' -and $kind -notin @(50004,50003,50030)) {continue}
                    if ($info.IsOffscreen -or !$info.IsEnabled -or $info.IsPassword) {continue}
                    $label = Normalize-Label $info.Name
                    $id = $info.AutomationId
                    if (!$label -and $info.LabeledBy) { $label = Normalize-Label $info.LabeledBy.Current.Name }
                    if ($standard -eq 'edit' -and !$label) {
                        $caption = $walker.GetPreviousSibling($node)
                        if ($caption -and [EchoStandardControl]::Kind([IntPtr]$caption.Current.NativeWindowHandle) -eq 'static') {
                            $label = Normalize-Label $caption.Current.Name
                        }
                    }
                    if (($label+' '+$id) -match '(?i)password|passcode|credential|one.time|verification code|credit card|security code|address bar') {continue}
                    $score = 0
                    if ($label -eq $target) {$score=3}
                    elseif ($id -eq $target) {$score=2}
                    elseif ($target -eq 'Search' -and ($label -match '^Search(\s|$)' -or $id -match '^Search(Box|Input|Field|Bar)?$' -or $info.HelpText -match '^Search(\s|$)')) {$score=1}
                    if (!$score) {continue}
                    if ($kind -eq 50020) {$score-=0.5}
                    [PSCustomObject]@{Node=$node; Score=$score; Window=$window; Kind=$kind; Standard=$standard}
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
$h = [IntPtr]$node.Current.NativeWindowHandle
$parent = [IntPtr]$found[0].Window.Current.NativeWindowHandle
$ownerId = $found[0].Window.Current.ProcessId
if ($action -eq 'click' -and $env:ECHO_POINTER -eq '1') {
    $rect=$node.Current.BoundingRectangle
    if ($rect.IsEmpty -or $rect.Width -lt 2 -or $rect.Height -lt 2) {exit 20}
    $nameBefore=$node.Current.Name
    $x=[int]($rect.X+$rect.Width/2)
    $y=[int]($rect.Y+$rect.Height/2)
    [Console]::WriteLine("aim $($parent.ToInt64()) $ownerId $x $y")
    [Console]::Out.Flush()
    if ([Console]::In.ReadLine() -ne 'proceed') {exit 20}
    $again=$node.Current
    if ($again.IsOffscreen -or !$again.IsEnabled -or $again.IsPassword -or $again.Name -cne $nameBefore -or !$again.BoundingRectangle.Equals($rect)) {exit 20}
}
if ($found[0].Standard -eq 'edit' -and $action -eq 'type') {
    if (![EchoStandardControl]::Fill($h,$parent,$ownerId,$value,($target -eq 'Search'))) {exit 15}
    Write-Output 'typed'
    exit 0
}
if ($found[0].Standard -eq 'button' -and $action -eq 'click') {
    if (![EchoStandardControl]::Press($h,$parent,$ownerId)) {exit 15}
    Write-Output 'invoked'
    exit 0
}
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
