$ErrorActionPreference = 'Stop'
$action = $env:ECHO_ACTION
$target = $env:ECHO_TARGET
if ($action -in @('music','playback')) {
    Add-Type -AssemblyName System.Runtime.WindowsRuntime
    $manager = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime]
    function Wait-EchoOperation($operation, $resultType) {
        $asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
            $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Length -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq ('IAsyncOperation' + [char]96 + '1')
        } | Select-Object -First 1
        $task = $asTask.MakeGenericMethod($resultType).Invoke($null,@($operation))
        if (!$task.Wait(5000)) { throw 'Timeout' }
        $task.Result
    }
    $sessions = Wait-EchoOperation ($manager::RequestAsync()) $manager
    function Find-EchoMusic {
        $sessions.GetSessions() | Where-Object { $_.SourceAppUserModelId -like 'AppleInc.AppleMusic*!*' } | Select-Object -First 1
    }
    $music = Find-EchoMusic
    if ($action -eq 'playback') {
        if ($env:ECHO_PLAYER -ne 'Apple Music') {exit 4}
        if (!$music) {exit 4}
        if ($target -like 'check:album:*') {
            $parts=$target -split ':',3
            for ($i=0;$i -lt 6;$i++) {
                if ($music.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Playing') {
                    $props=Wait-EchoOperation ($music.TryGetMediaPropertiesAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime])
                    if ($props.AlbumTitle -and $parts[2].IndexOf($props.AlbumTitle,[StringComparison]::OrdinalIgnoreCase) -ge 0) {exit 0}
                }
                Start-Sleep -Milliseconds 300
            }
            exit 4
        }
        if ($target -eq 'status') {
            if ($music.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Playing') {exit 0}
            exit 4
        }
        if ($target -in @('play','resume') -and $music.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Playing') {exit 0}
    }
    if (!$music) {
        $app = Get-StartApps | Where-Object { $_.AppID -match '^AppleInc\.AppleMusic(?:Win)?_[a-z0-9]+![a-z0-9._-]+$' } | Select-Object -First 1
        if (!$app) { exit 3 }
        Start-Process explorer.exe -ArgumentList ('shell:AppsFolder\' + $app.AppID)
        for ($i=0; $i -lt 24 -and !$music; $i++) {
            Start-Sleep -Milliseconds 400
            $music = Find-EchoMusic
        }
    }
    if (!$music) { exit 4 }
    $op = switch ($target) {
        'pause' { $music.TryPauseAsync() }
        'stop' { $music.TryPauseAsync() }
        'next' { $music.TrySkipNextAsync() }
        'skip' { $music.TrySkipNextAsync() }
        'previous' { $music.TrySkipPreviousAsync() }
        default { $music.TryPlayAsync() }
    }
    $accepted=Wait-EchoOperation $op ([bool])
    if (!$accepted -and $action -ne 'playback') {exit 4}
    if ($action -eq 'playback') {
        if ($target -in @('previous','skip','next')) {exit 4}
        $wanted=if ($target -in @('pause','stop')) {'Paused'} else {'Playing'}
        for ($i=0;$i -lt 12;$i++) {
            Start-Sleep -Milliseconds 250
            $music=Find-EchoMusic
            if ($music -and $music.GetPlaybackInfo().PlaybackStatus.ToString() -eq $wanted) {exit 0}
            if ($i -eq 4 -and !$accepted -and $music -and $wanted -eq 'Playing' -and $music.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Paused' -and $music.GetPlaybackInfo().Controls.IsPlayPauseToggleEnabled) {
                $accepted=Wait-EchoOperation ($music.TryTogglePlayPauseAsync()) ([bool])
            }
        }
        exit 4
    }
    exit 0
}
if ($action -eq 'account') {
    Add-Type -AssemblyName UIAutomationClient
    Add-Type -AssemblyName UIAutomationTypes
    $ui = [System.Windows.Automation.AutomationElement]
    $scope = [System.Windows.Automation.TreeScope]
    $name = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,$target,[System.Windows.Automation.PropertyConditionFlags]::IgnoreCase)
    $help = New-Object System.Windows.Automation.PropertyCondition($ui::HelpTextProperty,$target,[System.Windows.Automation.PropertyConditionFlags]::IgnoreCase)
    $either = New-Object System.Windows.Automation.OrCondition($name,$help)
    $walker = [System.Windows.Automation.TreeWalker]::ControlViewWalker
    $picker = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,"Who's playing?")
    $curly = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,("Who"+[char]0x2019+"s playing?"))
    for ($i=0; $i -lt 30; $i++){
        $steamIds = @(Get-Process -Name steam,steamwebhelper -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Id)
        $windows = $ui::RootElement.FindAll($scope::Children,[System.Windows.Automation.Condition]::TrueCondition)
        foreach ($win in $windows) {
            try {
                if ($steamIds -notcontains $win.Current.ProcessId -or $win.Current.IsOffscreen) {continue}
                if (!$win.FindFirst($scope::Descendants,$picker) -and !$win.FindFirst($scope::Descendants,$curly)) {continue}
                $buttons = $win.FindAll($scope::Descendants,$either)
                if ($buttons.Count -ne 1) {continue}
                $b = $buttons[0]
                for ($depth=0; $depth -lt 4 -and $b -and !$b.Equals($win); $depth++) {
                    if ($b.Current.IsOffscreen -or !$b.Current.IsEnabled -or $steamIds -notcontains $b.Current.ProcessId) {break}
                    $pattern = $null
                    if ($b.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern,[ref]$pattern)) {
                        $pattern.Invoke()
                        exit 0
                    }
                    if ($b.TryGetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern,[ref]$pattern)) {
                        $pattern.Select()
                        exit 0
                    }
                    $b = $walker.GetParent($b)
                }
            } catch [System.Windows.Automation.ElementNotAvailableException] {continue}
        }
        Start-Sleep -Milliseconds 450
    }
    exit 5
}
exit 2
