[CmdletBinding()]
param(
    [string]$OutputDir,
    [string]$GoPath,
    [string]$ZigPath
)

$ErrorActionPreference = 'Stop'

# Locate a tool from PATH, an explicit path, or the usual install folders so the
# script also works from a shell that does not have Go or Zig on PATH.
function Resolve-Tool([string]$Name, [string]$Explicit, [string[]]$Candidates) {
    if ($Explicit) {
        if (-not (Test-Path -LiteralPath $Explicit -PathType Leaf)) {
            throw "$Name was not found at $Explicit."
        }
        return (Resolve-Path -LiteralPath $Explicit).Path
    }
    $command = Get-Command $Name -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }
    foreach ($candidate in $Candidates) {
        # -Path expands the version wildcards such as D:\zig-*\zig.exe.
        $match = Get-Item -Path $candidate -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($match) {
            return $match.FullName
        }
    }
    return $null
}

$go = Resolve-Tool 'go' $GoPath @(
    'D:\Go\bin\go.exe',
    'C:\Program Files\Go\bin\go.exe',
    (Join-Path $env:LOCALAPPDATA 'Programs\Go\bin\go.exe')
)
if (-not $go) {
    throw 'Go was not found. Install Go 1.26 or newer, add its bin folder to PATH, or pass -GoPath.'
}

$zig = Resolve-Tool 'zig' $ZigPath @(
    'D:\zig-*\zig.exe',
    'C:\zig*\zig.exe',
    (Join-Path $env:USERPROFILE 'zig*\zig.exe'),
    (Join-Path $env:LOCALAPPDATA 'zig\zig.exe'),
    'C:\ProgramData\chocolatey\bin\zig.exe',
    (Join-Path $env:USERPROFILE 'scoop\shims\zig.exe')
)
if (-not $zig) {
    throw 'Zig 0.15.2 was not found. Add the folder containing zig.exe to PATH or pass -ZigPath.'
}
# Make both tools visible to the go commands below, even when the caller's
# shell only has them installed outside PATH.
$env:PATH = (Split-Path -Parent $zig) + ';' + (Split-Path -Parent $go) + ';' + $env:PATH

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
    throw "Package already exists: $destination. Delete or move it, or pass -OutputDir pointing at an empty folder."
}

# Build outside the working tree so local task data cannot enter the ZIP.
$staging = Join-Path ([IO.Path]::GetTempPath()) ('TaskCalendar-' + [Guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $staging
try {
    $exe = Join-Path $staging 'TaskCalendar-ImGui.exe'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:GOAMD64 = 'v1'
    $env:CGO_ENABLED = '1'
    # GOAMD64 does not constrain Zig. Use baseline x64 for C/C++ and the external link,
    # or Zig can emit instructions such as AVX-512 that are only supported on the build host.
    $zigTarget = '-target x86_64-windows-gnu -march=x86_64'
    $env:CC = "`"$zig`" cc $zigTarget"
    $env:CXX = "`"$zig`" c++ $zigTarget"

    $zip = Join-Path $staging $zipName
    Push-Location -LiteralPath $repoRoot
    try {
        go test -mod=readonly ./...
        if ($LASTEXITCODE -ne 0) { throw "go test failed ($LASTEXITCODE)." }
        # Headless ImGui tests (timeline layout, hit testing and other UI
        # geometry) only compile with the imguitest build tag.
        go test -mod=readonly -tags imguitest ./internal/winui/ ./internal/imgui/
        if ($LASTEXITCODE -ne 0) { throw "go test -tags imguitest failed ($LASTEXITCODE)." }
        go vet -mod=readonly ./...
        if ($LASTEXITCODE -ne 0) { throw "go vet failed ($LASTEXITCODE)." }
        go build -mod=readonly -trimpath -ldflags '-H=windowsgui' -o $exe .
        if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)." }
        go run -mod=readonly ./scripts/releasezip $exe $zip
        if ($LASTEXITCODE -ne 0) { throw "ZIP packaging or verification failed ($LASTEXITCODE)." }
    } finally {
        Pop-Location
    }

    $null = New-Item -ItemType Directory -Path $output -Force
    [IO.File]::Move($zip, $destination)
    Write-Output $destination
} finally {
    Remove-Item -LiteralPath $staging -Recurse -Force
}
