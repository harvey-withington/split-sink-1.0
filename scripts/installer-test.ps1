# Installs, updates and uninstalls what release.ps1 left in dist/, for real but
# in a throwaway folder with throwaway settings, and tries the portable app.
#
#   npm run release; pwsh scripts/installer-test.ps1
#
# Explorer's menu and Start with Windows are the current user's own, so they are
# saved first and put back at the end. It won't run where Split Sink is
# installed, as it would take that over.
$ErrorActionPreference = 'Stop'
$dist = "$PSScriptRoot\..\dist"
$setup = (Resolve-Path "$dist\*-setup.exe").Path
$zip = (Resolve-Path "$dist\*-portable.zip").Path
# Split Sink Next, a test build, is an app of its own.
$key = (Split-Path $setup -Leaf).StartsWith('SplitSinkNext-') ? 'SplitSinkNext' : 'SplitSink'
$title = $key -eq 'SplitSinkNext' ? 'Split Sink Next' : 'Split Sink'

$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\' + $key
$runKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$menuKeys = "HKCU\Software\Classes\Directory\shell\$key", "HKCU\Software\Classes\Directory\Background\shell\$key"
$menuCommand = "HKCU:\Software\Classes\Directory\shell\$key\shell\30\command"
$shortcut = "$([Environment]::GetFolderPath('Programs'))\$title.lnk"
if ((Test-Path $uninstallKey) -or (Test-Path $shortcut)) { throw "$title is installed here. Run this on another PC." }

$base = Join-Path ([IO.Path]::GetTempPath()) "split-sink-installer-$PID"
$dir = "$base\Split Sink"
$exe = "$dir\$key.exe"
$portable = "$base\portable\$key.exe"
[void](New-Item -ItemType Directory "$base\settings", "$base\other settings", "$base\saved")
$env:SPLITSINK_DATA_DIR = "$base\settings"
$ours = [Collections.Generic.List[Diagnostics.Process]]::new()
$failed = 0

function Start-Ours([string]$File, [string]$Arguments) {
    $p = Start-Process $File -ArgumentList $Arguments -PassThru
    [void]$p.Handle # or there is no exit code later
    $ours.Add($p)
    $p
}
# Not Start-Process -Wait, which waits for the app as well when it is left running.
function Get-ExitCode([string]$File, [string]$Arguments) {
    $p = Start-Ours $File $Arguments
    if ($p.WaitForExit(60000)) { $p.ExitCode } else { 'still running' }
}
function Wait-Until([scriptblock]$Condition, [int]$Seconds = 20) {
    $limit = (Get-Date).AddSeconds($Seconds)
    while ((Get-Date) -lt $limit) { if (& $Condition) { return $true }; Start-Sleep -Milliseconds 100 }
    return $false
}
function Assert-That([string]$What, $Got, $Want = $true) {
    if ($Got -ceq $Want) { "PASS  $What"; return }
    $script:failed++
    "FAIL  ${What}: $Got, not $Want"
}
function Start-Tray([string]$File, [string]$Data) {
    $log = "$Data\split-sink.log"
    $before = @(Get-Content $log -ErrorAction Ignore | Where-Object { $_ -match 'msg=launch' }).Count
    $p = Start-Ours $File '--tray'
    if (-not (Wait-Until { @(Get-Content $log -ErrorAction Ignore | Where-Object { $_ -match 'msg=launch' }).Count -gt $before })) { throw "$File didn't start" }
    $p
}
function Get-Menu { (Get-ItemProperty $menuCommand -ErrorAction Ignore).'(default)' }
function Get-Run { (Get-ItemProperty $runKey -ErrorAction Ignore).$key }

$savedRun = Get-Run
foreach ($i in 0, 1) { if (Test-Path "Registry::$($menuKeys[$i])") { [void](reg export $menuKeys[$i] "$base\saved\menu$i.reg" /y) } }
try {
    Remove-ItemProperty $runKey $key -ErrorAction Ignore

    Assert-That 'installs' (Get-ExitCode $setup "/S /D=$dir") 0
    Assert-That 'the app, its licences and the uninstaller' ((Get-ChildItem $dir).Name -join ' ') "LICENSE.txt split-sink-vscode.vsix split-sink.exe $key.exe THIRD-PARTY-LICENSES.txt uninstall.exe"
    Assert-That 'the Start menu shortcut' (Test-Path $shortcut)
    Assert-That 'the Explorer menu' (Get-Menu) "`"$exe`" --sync-now `"%1`""
    Assert-That 'but not Start with Windows' (Get-Run) $null

    $app = Start-Tray $exe "$base\settings"
    Assert-That 'updates while the app runs' (Get-ExitCode $setup '/S') 0
    Assert-That 'which has quit by itself' ($app.HasExited -and $app.ExitCode -eq 0)
    Assert-That 'in the same folder, with nothing left over' ((Get-ChildItem $dir).Count) 6

    Assert-That 'the features can be swapped' (Get-ExitCode $exe '--features startWithWindows') 0
    Assert-That 'and an update' (Get-ExitCode $setup '/S') 0
    Assert-That 'leaves the menu off' (Get-Menu) $null
    Assert-That 'and Start with Windows on' (Get-Run) "`"$exe`" --tray"

    # With other settings, the app isn't the one that is asked to quit.
    $env:SPLITSINK_DATA_DIR = "$base\other settings"
    $other = Start-Tray $exe "$base\other settings"
    $env:SPLITSINK_DATA_DIR = "$base\settings"
    Assert-That 'an update that is blocked says so' (Get-ExitCode $setup '/S') 2
    Assert-That 'and leaves the old version' (((Get-ChildItem $dir).Count -eq 6) -and -not $other.HasExited)
    $env:SPLITSINK_DATA_DIR = "$base\other settings"
    Assert-That 'the app quits when asked' (Get-ExitCode $exe '--quit') 0
    Assert-That 'before the answer comes' $other.HasExited
    $env:SPLITSINK_DATA_DIR = "$base\settings"

    Set-Content "$dir\mine.txt" 'not the installer''s'
    [void](Get-ExitCode $exe '--features explorerMenu,startWithWindows')
    $app = Start-Tray $exe "$base\settings"
    [void](Get-ExitCode "$dir\uninstall.exe" '/S') # goes on in a copy of itself
    Assert-That 'uninstalls while the app runs' (Wait-Until { -not (Test-Path $uninstallKey) })
    Assert-That 'which has quit by itself' ($app.HasExited -and $app.ExitCode -eq 0)
    Assert-That 'and only takes its own files' ((Get-ChildItem $dir).Name -join ' ') 'mine.txt'
    Assert-That 'the shortcut' (Test-Path $shortcut) $false
    Assert-That 'the menu' (($menuKeys | Where-Object { Test-Path "Registry::$_" }).Count) 0
    Assert-That 'and Start with Windows' (Get-Run) $null
    Assert-That 'but not the settings' (Test-Path "$base\settings\split-sink.log")

    Expand-Archive $zip "$base\portable"
    $env:SPLITSINK_DATA_DIR = $null
    $app = Start-Tray $portable "$base\portable\data"
    Assert-That 'the portable app keeps its settings beside it' (Test-Path "$base\portable\data\split-sink.log")
    Assert-That 'and quits when asked' (Get-ExitCode $portable '--quit') 0
    Assert-That 'by itself' ($app.HasExited -and $app.ExitCode -eq 0)
} finally {
    $ours | Where-Object { -not $_.HasExited } | ForEach-Object { $_.Kill(); $_.WaitForExit() }
    foreach ($i in 0, 1) {
        Remove-Item "Registry::$($menuKeys[$i])" -Recurse -Force -ErrorAction Ignore
        if (Test-Path "$base\saved\menu$i.reg") { [void](reg import "$base\saved\menu$i.reg" 2>&1) }
    }
    if ($savedRun) { Set-ItemProperty $runKey $key $savedRun } else { Remove-ItemProperty $runKey $key -ErrorAction Ignore }
    # After a failure halfway
    Remove-Item $uninstallKey -Recurse -Force -ErrorAction Ignore
    Remove-Item $shortcut -Force -ErrorAction Ignore
    Start-Sleep 1 # WebView2 lets go of the folder
    Remove-Item $base -Recurse -Force -Confirm:$false -ErrorAction SilentlyContinue
}
if ($failed) { "$failed failed"; exit 1 }
'All passed'
