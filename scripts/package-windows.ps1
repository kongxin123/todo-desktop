[CmdletBinding()]
param(
    [string]$OutputDir
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
if (-not $OutputDir) {
    $OutputDir = Join-Path $repoRoot 'bin'
}
$version = (Get-Content -Raw -LiteralPath (Join-Path $repoRoot 'VERSION')).Trim()
if ($version -cnotmatch '^v(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$') {
    throw 'VERSION must be a release version like v0.3.0.'
}

$output = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputDir)
$zipName = "TaskCalendar-ImGui-$version-windows-x64.zip"
$destination = Join-Path $output $zipName
if (Test-Path -LiteralPath $destination) {
    throw "Package already exists: $destination. Choose a fresh output directory."
}

# Build outside the working tree so local task data cannot enter the ZIP.
$staging = Join-Path ([IO.Path]::GetTempPath()) ('TaskCalendar-' + [Guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $staging
try {
    $exe = Join-Path $staging 'TaskCalendar-ImGui.exe'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '1'
    $env:CC = 'zig cc'
    $env:CXX = 'zig c++'

    Push-Location -LiteralPath $repoRoot
    try {
        go test -mod=readonly ./...
        if ($LASTEXITCODE -ne 0) { throw "go test failed ($LASTEXITCODE)." }
        go vet -mod=readonly ./...
        if ($LASTEXITCODE -ne 0) { throw "go vet failed ($LASTEXITCODE)." }
        go build -mod=readonly -trimpath -ldflags '-H=windowsgui' -o $exe .
        if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)." }
    } finally {
        Pop-Location
    }

    $license = Join-Path $staging 'Dear-ImGui-LICENSE.txt'
    Copy-Item -LiteralPath (Join-Path $repoRoot 'internal/imgui/upstream/LICENSE.txt') -Destination $license
    $zip = Join-Path $staging $zipName
    Compress-Archive -LiteralPath @($exe, $license) -DestinationPath $zip -CompressionLevel Optimal
    $null = New-Item -ItemType Directory -Path $output -Force
    [IO.File]::Move($zip, $destination)
    Write-Output $destination
} finally {
    Remove-Item -LiteralPath $staging -Recurse -Force
}
