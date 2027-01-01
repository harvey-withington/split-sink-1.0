# Checks, tests and builds what a release offers for download, in dist/: the
# setup file, the portable zip and their checksums.
#
#   npm run release                                  # <version>-dev
#   $env:RELEASE_VERSION = '1.0.0'; npm run release  # as release.yml does
#   pwsh scripts/release.ps1 -SkipTests              # a quick rebuild
#
# The version is productVersion in app/wails.json, which Windows shows for the
# app. RELEASE_VERSION has to start with it, and can add to it: 1.0.0-rc1.
#
# GOOGLE_CLIENT is the Google client to build in, as the JSON the Google Cloud
# console offers. A release has to have one. Without it, users need their own.
#
# SPLITSINK_CHANNEL=next builds Split Sink Next, an app of its own to test beside
# the everyday one.
param([switch]$SkipTests)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$repo = Resolve-Path "$PSScriptRoot\.."
$app = "$repo\app"
$bin = "$app\build\bin"
$dist = "$repo\dist"
$licences = "$bin\THIRD-PARTY-LICENSES.txt"
# Not SplitSink.exe, which may be running.
$exe = "$bin\SplitSink-release.exe"
$setup = "$bin\SplitSink-setup.exe"
$commandLine = "$bin\split-sink.exe"
$extension = "$bin\split-sink-vscode.vsix"

$channel = $env:SPLITSINK_CHANNEL
if ($channel -and $channel -notin 'main', 'next') { throw "SPLITSINK_CHANNEL is $channel, not main or next." }
$key = $channel -eq 'next' ? 'SplitSinkNext' : 'SplitSink'
$env:SPLITSINK_CHANNEL = $channel ? $channel : 'main' # the installer needs it to be there
$flags = "-X main.version=VERSION" + ($channel -eq 'next' ? ' -X github.com/harvey-withington/split-sink-1.0/app/internal/instance.channel=next' : '')

$product = (Get-Content "$app\wails.json" -Raw | ConvertFrom-Json).info.productVersion
$version = $env:RELEASE_VERSION ? $env:RELEASE_VERSION : "$product-dev"
if ($version -notmatch "^$([regex]::Escape($product))(?![\d.])") {
    throw "RELEASE_VERSION is $version, but productVersion in app/wails.json is $product. Change that first."
}
if (-not (Get-Command makensis -ErrorAction Ignore)) { throw 'makensis is not on PATH. Install NSIS.' }

$client = "$app\internal\cloud\builtin\google-client.json"
if ($env:GOOGLE_CLIENT) {
    # Says nothing of what is in it: this ends up in a public log.
    $id = try { ($env:GOOGLE_CLIENT | ConvertFrom-Json).installed.client_id } catch { }
    if (-not $id) { throw 'GOOGLE_CLIENT is not the JSON of a Desktop app client.' }
} elseif ($env:RELEASE_VERSION) {
    throw 'GOOGLE_CLIENT is not set, so nobody could connect a Google account.'
} else {
    Write-Warning 'GOOGLE_CLIENT is not set: this build has no Google client.'
}

# Every library in the app asks for its licence to come with it.
function Get-Licences {
    $modules = go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' . ./cmd/split-sink | Sort-Object -Unique
    $packages = @("Go $(go env GOVERSION)|$(go env GOROOT)") + $modules
    foreach ($name in 'svelte', '@lucide/svelte') { $packages += "$name|$repo\node_modules\$name" }
    foreach ($package in $packages) {
        $name, $dir = $package -split '\|', 2
        $files = Get-ChildItem $dir -File | Where-Object Name -Match '^(LICEN[CS]E|COPYING|NOTICE|UNLICENSE)'
        if (-not $files) { throw "No licence found for $name in $dir" }
        "$('=' * 78)`n$name`n$('=' * 78)`n"
        $files | ForEach-Object { (Get-Content $_.FullName -Raw).Trim() + "`n" }
    }
}

Push-Location $app
try {
    if (-not $SkipTests) {
        'check', 'test' | ForEach-Object -Parallel {
            # As text: a mere note on stderr, such as go's downloads, would end the script.
            npm --prefix $using:repo run $_ 2>&1 | ForEach-Object { "$_" }
            if ($LASTEXITCODE) { throw "npm run $_ failed" }
        }
    }

    [void](New-Item -ItemType Directory -Force $bin, $dist)
    Get-Licences | Set-Content $licences
    Remove-Item $exe, $setup, $commandLine, $extension -ErrorAction Ignore
    $flags = $flags.Replace('VERSION', $version)
    go build -trimpath -ldflags "-s -w $flags" -o $commandLine ./cmd/split-sink
    npm --prefix $repo run extension 2>&1 | ForEach-Object { "$_" }
    Move-Item "$dist\split-sink-vscode.vsix" $extension
    if ($env:GOOGLE_CLIENT) { Set-Content $client $env:GOOGLE_CLIENT }
    wails build -m -nsis -trimpath -platform windows/amd64 -ldflags $flags -o (Split-Path $exe -Leaf)
    if (-not (Test-Path $setup)) { throw 'The setup file was not built. See the output above.' }

    Remove-Item "$dist\*" -Recurse -Force
    $name = "$key-$version-win-x64"
    Copy-Item $setup "$dist\$name-setup.exe"

    $stage = "$bin\portable"
    Remove-Item $stage -Recurse -Force -ErrorAction Ignore
    [void](New-Item -ItemType Directory $stage)
    Copy-Item $exe "$stage\$key.exe"
    Copy-Item $commandLine, $extension $stage
    Copy-Item "$repo\LICENSE" "$stage\LICENSE.txt"
    Copy-Item $licences $stage
    Set-Content "$stage\portable" 'While this file is here, Split Sink keeps its settings in a data folder beside it.'
    Compress-Archive "$stage\*" "$dist\$name-portable.zip"
    Remove-Item $stage -Recurse -Force

    # With plain line feeds, or sha256sum -c looks for names that end in a return.
    $sums = Get-ChildItem $dist -File | ForEach-Object { "$((Get-FileHash $_).Hash.ToLower())  $($_.Name)`n" }
    Set-Content "$dist\SHA256SUMS.txt" (-join $sums) -NoNewline
    Get-ChildItem $dist | Format-Table Name, @{ Name = 'MB'; Expression = { [math]::Round($_.Length / 1MB, 1) } }
} finally {
    Remove-Item $client -ErrorAction Ignore
    Pop-Location
}
