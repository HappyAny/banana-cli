# SPDX-License-Identifier: GPL-3.0-only
param([string]$OutputDir = 'dist')
$ErrorActionPreference = 'Stop'
if ($env:OS -ne 'Windows_NT' -or ![Environment]::Is64BitOperatingSystem) { throw 'Build on Windows x64' }
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$dist = [IO.Path]::GetFullPath($OutputDir, $root)
$stage = Join-Path $root ('build\pack-' + [guid]::NewGuid().ToString('N'))
$name = 'banana-windows-x64'
$payload = Join-Path $stage $name
$exe = Join-Path $payload 'banana.exe'
$utf = [Text.UTF8Encoding]::new($false)
$original = @{}
foreach ($key in 'GOOS','GOARCH','CGO_ENABLED','GOWORK','BANANA_TEST_EXE','BANANA_TEST_AGENT','BANANA_HOME','BANANA_AGY','GEMINI_API_KEY','GOOGLE_API_KEY') {
    $original[$key] = [Environment]::GetEnvironmentVariable($key,'Process')
}
Push-Location -LiteralPath $root
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $env:GOWORK = 'off'
    $env:BANANA_TEST_AGENT = $null
    $env:BANANA_AGY = $null
    $env:GEMINI_API_KEY = $null
    $env:GOOGLE_API_KEY = $null
    $env:BANANA_HOME = Join-Path $stage 'isolated'
    foreach ($dir in $payload,$dist) {
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
    }
    go mod verify
    if ($LASTEXITCODE) {throw 'Module integrity failed'}
    go vet ./...
    if ($LASTEXITCODE) {throw 'go vet failed'}
    go build -trimpath -buildvcs=false -ldflags '-s -w' -o $exe .
    if ($LASTEXITCODE) {throw 'Go build failed'}
    $env:BANANA_TEST_EXE = $exe
    $cover = Join-Path $stage 'coverage.out'
    go test -count=1 -v '-coverpkg=./...' "-coverprofile=$cover" './...'
    if ($LASTEXITCODE) {throw 'Workflow tests failed'}
    go tool cover "-func=$cover" | Select-Object -Last 1
    if ($LASTEXITCODE) {throw 'Coverage failed'}

    foreach ($file in 'LICENSE','README.md') { Copy-Item -LiteralPath (Join-Path $root $file) -Destination $payload }
    $notice = [Text.StringBuilder]::new()
    $goRoot = go env GOROOT
    [void]$notice.AppendLine((go version))
    [void]$notice.AppendLine([IO.File]::ReadAllText((Join-Path $goRoot 'LICENSE')))
    $deps = go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' . | Sort-Object -Unique
    if ($LASTEXITCODE -or !$deps) {throw 'Unable to list licenses'}
    foreach ($dep in $deps) {
        if (!$dep.Trim()) {continue}
        $mod,$ver,$dir = $dep.Split('|')
        $texts = @(Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICENSE|COPYING|NOTICE|COPYRIGHT)(\.|$)' })
        if (!$texts.Count) {throw "Missing license for $mod"}
        [void]$notice.AppendLine("----- $mod $ver -----")
        foreach($file in $texts) { [void]$notice.AppendLine([IO.File]::ReadAllText($file.FullName)) }
    }
    [IO.File]::WriteAllText((Join-Path $payload 'THIRD_PARTY_NOTICES.txt'),$notice.ToString(),$utf)
    $archive = Join-Path $stage "$name.zip"
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::CreateFromDirectory($payload,$archive,[IO.Compression.CompressionLevel]::Optimal,$true)
    $unpack = Join-Path $stage 'portable copy'
    [IO.Compression.ZipFile]::ExtractToDirectory($archive,$unpack)
    $copy = Join-Path $unpack $name
    $files = @('banana.exe','LICENSE','README.md','THIRD_PARTY_NOTICES.txt')
    if (@(Get-ChildItem -LiteralPath $copy -Force).Count -ne $files.Count){throw 'Unexpected files'}
    foreach($file in $files) {
        if ((Get-FileHash -LiteralPath (Join-Path $payload $file)).Hash -ne (Get-FileHash -LiteralPath (Join-Path $copy $file)).Hash) {throw "Corrupt archive entry $file"}
    }
    $env:BANANA_TEST_EXE = Join-Path $copy 'banana.exe'
    go test -count=1 -run '^TestPortableExecutable$' .
    if ($LASTEXITCODE) {throw 'Extracted executable failed'}
    $folder = Join-Path $dist $name
    New-Item -ItemType Directory -Path $folder -Force | Out-Null
    foreach($file in $files) {Copy-Item -LiteralPath (Join-Path $copy $file) -Destination $folder -Force}
    Copy-Item -LiteralPath $archive -Destination $dist -Force
    $hashes = foreach ($file in "$name.zip","$name/banana.exe"){
        $h = (Get-FileHash -LiteralPath (Join-Path $dist $file) -Algorithm SHA256).Hash.ToLowerInvariant()
        "$h  $file"
    }
    [IO.File]::WriteAllLines((Join-Path $dist 'SHA256SUMS.txt'),[string[]]$hashes,$utf)
    Write-Output $hashes
} finally {
    Pop-Location
    foreach($key in $original.Keys){[Environment]::SetEnvironmentVariable($key,$original[$key],'Process')}
}
