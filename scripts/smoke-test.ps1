# Starts the built SplitSink.exe for real and checks what unit tests can't: the
# tray icon beside the window, close-to-tray, and later launches reaching the
# running app. Windows appear briefly. Uses a throwaway data folder, so a Split
# Sink already running is left alone.
#
#   npm run build; pwsh scripts/smoke-test.ps1 [-Screenshot out.png] [-Exe other.exe] [-Title 'Split Sink Next']
param([string]$Screenshot, [string]$Exe = "$PSScriptRoot\..\app\build\bin\SplitSink.exe", [string]$Title = 'Split Sink')

$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path $Exe).Path
$data = Join-Path ([IO.Path]::GetTempPath()) "split-sink-smoke-$PID"
$env:SPLITSINK_DATA_DIR = $data
$log = Join-Path $data 'split-sink.log'
$plain = Join-Path $data 'plain\assets'
$project = Join-Path $data 'Présentation été'
$inProject = Join-Path $project '日本'
$fresh = Join-Path $data 'new project'
[void](New-Item -ItemType Directory -Force $plain, $inProject, $fresh, "$project\.split-sink", "$project\footage\day 1", "$project\notes")
Set-Content "$plain\clip.txt" 'a clip'
Set-Content "$project\.split-sink\project.json" '{"version":1,"name":"Smoke test","routes":[{"path":"日本","to":"nowhere"},{"path":"footage/day 1","to":"nowhere"}]}'
$ours = [Collections.Generic.List[Diagnostics.Process]]::new()
$failed = 0

Add-Type -ReferencedAssemblies System.Drawing.Common, System.Drawing.Primitives, System.Private.Windows.GdiPlus -TypeDefinition @'
using System; using System.Collections.Generic; using System.Runtime.InteropServices; using System.Text;
public static class Win {
  delegate bool Each(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(Each f, IntPtr l);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out Rect r);
  [DllImport("shell32.dll")] static extern int Shell_NotifyIconGetRect(ref IconId id, out Rect r);
  [DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(IntPtr c);
  public struct Rect { public int L, T, R, B; }
  [StructLayout(LayoutKind.Sequential)] struct IconId { public int size; public IntPtr hwnd; public uint id; public Guid guid; }
  public static IntPtr Find(int pid, string cls, string title) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((h, l) => {
      uint p; GetWindowThreadProcessId(h, out p);
      if (p != pid) return true;
      var c = new StringBuilder(256); GetClassName(h, c, 256);
      var t = new StringBuilder(256); GetWindowText(h, t, 256);
      if ((String.IsNullOrEmpty(cls) || c.ToString() == cls) && (String.IsNullOrEmpty(title) || t.ToString() == title)) { found = h; return false; }
      return true;
    }, IntPtr.Zero);
    return found;
  }
  [DllImport("user32.dll")] static extern IntPtr GetWindow(IntPtr h, uint cmd);
  public static bool IsAbove(IntPtr h, IntPtr other) {
    for (h = GetWindow(h, 2); h != IntPtr.Zero; h = GetWindow(h, 2)) if (h == other) return true;
    return false;
  }
  public static bool HasIcon(IntPtr hwnd, uint id) {
    var i = new IconId { hwnd = hwnd, id = id }; i.size = Marshal.SizeOf(i);
    Rect r; return Shell_NotifyIconGetRect(ref i, out r) == 0;
  }
}
'@

Add-Type -AssemblyName System.Windows.Forms
# Per-monitor aware, or window sizes come back scaled and screenshots are cropped.
[void][Win]::SetProcessDpiAwarenessContext(-4)

function Start-App([string[]]$Arguments) {
    $quoted = $Arguments | ForEach-Object { '"' + $_ + '"' }
    $p = if ($quoted) { Start-Process $exe -ArgumentList $quoted -PassThru } else { Start-Process $exe -PassThru }
    $ours.Add($p)
    $p
}
function Wait-Until([scriptblock]$Condition, [int]$Seconds = 15) {
    $limit = (Get-Date).AddSeconds($Seconds)
    while ((Get-Date) -lt $limit) { if (& $Condition) { return $true }; Start-Sleep -Milliseconds 50 }
    return $false
}
function Assert-That([string]$What, [scriptblock]$Condition, [int]$Seconds = 15) {
    $ok = Wait-Until $Condition $Seconds
    if (-not $ok) { $script:failed++ }
    '{0}  {1}' -f ($ok ? 'PASS' : 'FAIL'), $What
}
function Get-Launches { @(Get-Content $log -ErrorAction SilentlyContinue | Where-Object { $_ -match 'msg=launch' }) }
function Get-Running { @($ours | Where-Object { -not $_.HasExited }) }

# Puts a window of our own in front of the app's.
function Set-Cover {
    if (-not $script:cover) { $script:cover = [Windows.Forms.Form]@{ Text = 'Smoke test'; Width = 400; Height = 200; StartPosition = 'CenterScreen' }; $cover.Show() }
    # The app may still be bringing its window forward for the step before.
    $covered = Wait-Until {
        $cover.TopMost = $true; $cover.TopMost = $false
        [Windows.Forms.Application]::DoEvents()
        Start-Sleep -Milliseconds 300
        -not [Win]::IsAbove($window, $cover.Handle)
    } 5
    if (-not $covered) { throw 'The cover is not in front.' }
}
function Test-InFront { [Windows.Forms.Application]::DoEvents(); [Win]::IsWindowVisible($window) -and [Win]::IsAbove($window, $cover.Handle) }

$WM_CLOSE = 0x10; $WM_COMMAND = 0x111; $trayIconId = 100; $menuOpen = 9; $menuQuit = 10
try {
    $timer = [Diagnostics.Stopwatch]::StartNew()
    $main = Start-App '--sync-to', $plain
    Assert-That 'first launch shows the window' { $script:window = [Win]::Find($main.Id, $null, $title); $window -ne 0 -and [Win]::IsWindowVisible($window) }
    "      after $($timer.ElapsedMilliseconds) ms"
    Assert-That 'the tray icon is there' { $script:tray = [Win]::Find($main.Id, 'SystrayClass', $null); $tray -ne 0 -and [Win]::HasIcon($tray, $trayIconId) }

    [void][Win]::PostMessage($window, $WM_CLOSE, 0, 0)
    Assert-That 'closing the window hides it' { -not [Win]::IsWindowVisible($window) }
    Assert-That 'and the app keeps running' { -not $main.HasExited }

    $timer.Restart()
    $second = Start-App '--sync-now', $inProject
    Assert-That 'a second launch exits' { $second.HasExited }
    "      after $($timer.ElapsedMilliseconds) ms"
    Assert-That 'its folder reaches the running app intact' { (Get-Launches)[-1] -match 'sync-now' -and (Get-Launches)[-1] -match 'Présentation été\\\\日本|Présentation été\\日本' }
    Assert-That 'and its project is synced' { $list = Get-Content "$data\projects.json" -Raw -ErrorAction SilentlyContinue; $list -match '"Smoke test"' -and $list -notmatch '"0001-' }
    Assert-That 'and the end of it told in a notification' { Get-Content $log | Where-Object { $_ -match 'level=INFO msg=notification' } }
    Assert-That 'Sync now shows the window' { [Win]::IsWindowVisible($window) }

    # Explorer's menu, with the window open behind another.
    Set-Cover
    [void](Start-App '--send-to', 'git', $inProject)
    Assert-That 'Default (git) takes the folder out of the project file' { (Get-Content "$project\.split-sink\project.json" -Raw) -notmatch '日本' }
    Assert-That 'and brings the window to the front' { Test-InFront }
    Set-Cover
    [void](Start-App '--add-project', $fresh)
    Assert-That 'so does Add a project…' { Test-InFront }
    Assert-That 'which asks first' { -not (Test-Path "$fresh\.split-sink") } 1
    Set-Cover
    [void](Start-App '--sync-now', $inProject)
    Assert-That 'and Sync now' { Test-InFront }
    Set-Cover
    [void](Start-App '--open-project', $inProject)
    Assert-That 'and Open in Split Sink' { Test-InFront }
    Start-Sleep -Milliseconds 500
    Assert-That 'without errors' { -not (Get-Content $log | Where-Object { $_ -match 'level=ERROR|sync problem' }) } 1
    if ($Screenshot) {
        Start-Sleep 3
        $r = [Win+Rect]::new(); [void][Win]::GetWindowRect($window, [ref]$r)
        $bitmap = [Drawing.Bitmap]::new($r.R - $r.L, $r.B - $r.T)
        $graphics = [Drawing.Graphics]::FromImage($bitmap); $dc = $graphics.GetHdc()
        [void][Win]::PrintWindow($window, $dc, 2); $graphics.ReleaseHdc($dc)
        $bitmap.Save($Screenshot); $graphics.Dispose(); $bitmap.Dispose()
    }

    [void][Win]::PostMessage($window, $WM_CLOSE, 0, 0)
    [void](Wait-Until { -not [Win]::IsWindowVisible($window) })
    Set-Cover
    [void](Start-App '--sync-to', $plain)
    Assert-That 'Sync to… shows a closed window, in front' { Test-InFront }
    # Windows only gives focus to launches from the app in front, which this script
    # rarely is and Explorer always is, so this can't fail the test.
    $focused = Wait-Until { [Win]::GetForegroundWindow() -eq $window } 2
    "NOTE  has the keyboard: $focused"

    [void][Win]::PostMessage($window, $WM_CLOSE, 0, 0)
    [void](Wait-Until { -not [Win]::IsWindowVisible($window) })
    [void][Win]::PostMessage($tray, $WM_COMMAND, $menuOpen, 0)
    Assert-That 'the tray menu opens the window' { [Win]::IsWindowVisible($window) }

    $before = (Get-Launches).Count
    1..8 | ForEach-Object { [void](Start-App '--sync-now', "C:\burst\$_") }
    Assert-That '8 launches at once all arrive' { (Get-Launches).Count -eq $before + 8 }
    Assert-That 'and one app is left running' { (Get-Running).Count -eq 1 }

    [void][Win]::PostMessage($tray, $WM_COMMAND, $menuQuit, 0)
    Assert-That 'Quit in the tray menu ends the app' { $main.HasExited }

    # Explorer starts one process per selected folder, possibly before any app runs.
    $before = (Get-Launches).Count
    1..8 | ForEach-Object { [void](Start-App '--sync-now', "C:\cold\$_") }
    Assert-That '8 launches with no app running all arrive' { (Get-Launches).Count -eq $before + 8 }
    Assert-That 'and exactly one app is left running' { (Get-Running).Count -eq 1 }
    Assert-That 'which was the only one to start' { @(Get-Content $log | Where-Object { $_ -match 'Environment created' }).Count -eq 2 } 1
    "      $((Get-Launches).Count - $before) of 8 arrived, $((Get-Running).Count) running"
} finally {
    if ($cover) { $cover.Dispose() }
    Get-Running | ForEach-Object { $_.Kill(); $_.WaitForExit() }
    Start-Sleep 1 # its WebView2 processes let go of the folder
    Remove-Item $data -Recurse -Force -Confirm:$false -ErrorAction SilentlyContinue
}
if ($failed) { "$failed failed"; exit 1 }
'All passed'
