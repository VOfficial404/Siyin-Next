<#
.SYNOPSIS
    Builds console-free Windows GUI binaries for Siyin-Next with the embedded Siyin application icon.
.DESCRIPTION
    Generates cmd/siyin-app/rsrc_windows_<arch>.syso from assets/icons/si-voice.ico using
    scripts/gen_winres.go, builds cmd/siyin-app with -ldflags="-s -w -H=windowsgui", and
    optionally builds the cmd/siyin CLI binary. Cleans up the temporary .syso file unless
    -KeepSyso is specified.
#>
[CmdletBinding()]
param(
    [string]$OutDir = "",
    [ValidateSet("amd64", "386", "arm64")]
    [string]$Arch = "amd64",
    [switch]$RegenIcon,
    [switch]$KeepSyso,
    [switch]$SkipCLI
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $RepoRoot "dist"
}
if (-not (Test-Path -LiteralPath $OutDir)) {
    New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
}

$GoCmd = Get-Command go -ErrorAction SilentlyContinue
if (-not $GoCmd) {
    throw "Go toolchain not found on PATH. Please install Go 1.27+ or add go/bin to PATH."
}

$LogoPath = Join-Path $RepoRoot "assets\logo.png"
$IcoPath = Join-Path $RepoRoot "assets\icons\si-voice.ico"
if ($RegenIcon -or -not (Test-Path -LiteralPath $IcoPath)) {
    if (-not (Test-Path -LiteralPath $LogoPath)) {
        throw "Logo file not found: $LogoPath"
    }
    Push-Location $RepoRoot
    try {
        Write-Host "[0/3] Regenerating multi-size icon ($IcoPath) from assets/logo.png..."
        & go run ./scripts/gen_ico_from_logo.go -in $LogoPath -out $IcoPath
        if ($LASTEXITCODE -ne 0) {
            throw "gen_ico_from_logo.go failed with exit code $LASTEXITCODE"
        }
    }
    finally {
        Pop-Location
    }
}
if (-not (Test-Path -LiteralPath $IcoPath)) {
    throw "Icon file not found: $IcoPath"
}

$SysoPath = Join-Path $RepoRoot ("cmd\siyin-app\rsrc_windows_{0}.syso" -f $Arch)
$AppExe = Join-Path $OutDir ("siyin-app-windows-{0}.exe" -f $Arch)
$CliExe = Join-Path $OutDir ("siyin-windows-{0}.exe" -f $Arch)

Push-Location $RepoRoot
try {
    Write-Host "[1/3] Generating Windows resource file ($SysoPath)..."
    & go run ./scripts/gen_winres.go -ico $IcoPath -out $SysoPath -arch $Arch
    if ($LASTEXITCODE -ne 0) {
        throw "gen_winres.go failed with exit code $LASTEXITCODE"
    }

    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $Arch

    Write-Host "[2/3] Building Windows GUI app ($AppExe)..."
    & go build -trimpath -ldflags="-s -w -H=windowsgui" -o $AppExe ./cmd/siyin-app
    if ($LASTEXITCODE -ne 0) {
        throw "go build ./cmd/siyin-app failed with exit code $LASTEXITCODE"
    }

    if (-not $SkipCLI) {
        Write-Host "[3/3] Building Windows CLI ($CliExe)..."
        & go build -trimpath -ldflags="-s -w" -o $CliExe ./cmd/siyin
        if ($LASTEXITCODE -ne 0) {
            throw "go build ./cmd/siyin failed with exit code $LASTEXITCODE"
        }
    } else {
        Write-Host "[3/3] Skipping CLI build (-SkipCLI)."
    }

    $appInfo = Get-Item -LiteralPath $AppExe
    Write-Host ("Built GUI: {0} ({1:N0} bytes)" -f $appInfo.FullName, $appInfo.Length)
    if (-not $SkipCLI -and (Test-Path -LiteralPath $CliExe)) {
        $cliInfo = Get-Item -LiteralPath $CliExe
        Write-Host ("Built CLI: {0} ({1:N0} bytes)" -f $cliInfo.FullName, $cliInfo.Length)
    }
}
finally {
    if (-not $KeepSyso -and (Test-Path -LiteralPath $SysoPath)) {
        Remove-Item -LiteralPath $SysoPath -Force -ErrorAction SilentlyContinue
    }
    Pop-Location
}
