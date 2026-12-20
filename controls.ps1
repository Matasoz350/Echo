$ErrorActionPreference = 'Stop'
$action = $env:ECHO_ACTION
$target = $env:ECHO_TARGET
if ($action -eq 'music') {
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
        $sessions.GetSessions() | Where-Object { $_.SourceAppUserModelId -like 'AppleInc.AppleMusic_*' } | Select-Object -First 1
    }
    $music = Find-EchoMusic
    if (!$music -or $target -eq 'open') {
        $app = Get-StartApps | Where-Object { $_.AppID -match '^AppleInc\.AppleMusic_[a-z0-9]+![a-z0-9.]+$' } | Select-Object -First 1
        if (!$app) { exit 3 }
        Start-Process explorer.exe -ArgumentList ('shell:AppsFolder\' + $app.AppID)
        if ($target -eq 'open') { exit 0 }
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
    if (!(Wait-EchoOperation $op ([bool]))) { exit 4 }
    exit 0
}
if ($action -eq 'account') {
    Add-Type -AssemblyName UIAutomationClient
    Add-Type -AssemblyName UIAutomationTypes
    $ui = [System.Windows.Automation.AutomationElement]
    $scope = [System.Windows.Automation.TreeScope]
    $name = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,$target,[System.Windows.Automation.PropertyConditionFlags]::IgnoreCase)
    $picker = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,"Who's playing?")
    $curly = New-Object System.Windows.Automation.PropertyCondition($ui::NameProperty,("Who"+[char]0x2019+"s playing?"))
    for ($i=0; $i -lt 10; $i++){
        foreach ($proc in Get-Process -Name steam,steamwebhelper -ErrorAction SilentlyContinue) {
            if (!$proc.MainWindowHandle.ToInt64()) {continue}
            $win = $ui::FromHandle($proc.MainWindowHandle)
            if (!$win.FindFirst($scope::Descendants,$picker) -and !$win.FindFirst($scope::Descendants,$curly)) {continue}
            $buttons = $win.FindAll($scope::Descendants,$name)
            if ($buttons.Count -ne 1){continue}
            $b = $buttons[0]
            if ($b.Current.IsOffscreen -or !$b.Current.IsEnabled){continue}
            $invoke = $b.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern)
            $invoke.Invoke()
            exit 0
        }
        Start-Sleep -Milliseconds 450
    }
    exit 5
}
exit 2
