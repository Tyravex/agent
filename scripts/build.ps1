param(
    [ValidateSet("windows", "linux")]
    [string]$TargetOS = "windows",
    [ValidateSet("amd64", "arm64")]
    [string]$Architecture = "amd64",
    [string]$OutputDirectory = "bin"
)

$ErrorActionPreference = "Stop"
$repositoryRoot = Split-Path -Parent $PSScriptRoot
$previousTargetOS = $env:GOOS
$previousArchitecture = $env:GOARCH
$previousCGO = $env:CGO_ENABLED
Push-Location $repositoryRoot

try {
    $version = (Get-Content -LiteralPath "VERSION" -Raw).Trim()
    $commit = (& git -c "safe.directory=$repositoryRoot" rev-parse --short HEAD).Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read Agent source revision" }
    $localChanges = @(& git -c "safe.directory=$repositoryRoot" status --porcelain)
    if ($LASTEXITCODE -ne 0) { throw "Could not inspect Agent working tree" }
    if ($localChanges.Count -gt 0) { $commit += "-dirty" }
    $buildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
    $ldflags = @(
        "-X github.com/Tyravex/agent/internal/buildinfo.Number=$version"
        "-X github.com/Tyravex/agent/internal/buildinfo.Commit=$commit"
        "-X github.com/Tyravex/agent/internal/buildinfo.BuildDate=$buildDate"
    ) -join " "

    $outputPath = [System.IO.Path]::GetFullPath($OutputDirectory)
    New-Item -ItemType Directory -Path $outputPath -Force | Out-Null
    $binaryName = if ($TargetOS -eq "windows") { "tyravex-agent.exe" } else { "tyravex-agent" }
    $binaryPath = Join-Path $outputPath $binaryName
    $env:GOOS = $TargetOS
    $env:GOARCH = $Architecture
    & go build -ldflags $ldflags -o $binaryPath ./cmd/tyravex-agent
    if ($LASTEXITCODE -ne 0) { throw "Agent build failed" }

    $env:GOOS = "linux"
    $env:CGO_ENABLED = "0"
    & go build -o (Join-Path $outputPath "tyravex-workspace-linux-$Architecture") ./cmd/tyravex-workspace
    if ($LASTEXITCODE -ne 0) { throw "Workspace helper build failed" }

    Write-Output "Built Tyravex Agent v$version ($TargetOS/$Architecture, $commit)"
    Write-Output $binaryPath
} finally {
    $env:GOOS = $previousTargetOS
    $env:GOARCH = $previousArchitecture
    $env:CGO_ENABLED = $previousCGO
    Pop-Location
}
