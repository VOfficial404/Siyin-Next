<#
.SYNOPSIS
    Builds Windows Installer (Setup.exe via Inno Setup) and Portable (.zip) packages for Siyin-Next,
    along with the standalone CLI binary.
#>
[CmdletBinding()]
param(
    [string]$OutDir = "",
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64",
    [string]$Version = "",
    [string]$Commit = "",
    [string]$BuildTime = "",
    [switch]$SkipSetup,
    [switch]$RequireSetup
)

$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutDir)) {
    $OutDir = Join-Path $RepoRoot "dist"
} elseif (-not [System.IO.Path]::IsPathRooted($OutDir)) {
    $OutDir = Join-Path (Get-Location).Path $OutDir
}
$OutDir = [System.IO.Path]::GetFullPath($OutDir)
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null

if ([string]::IsNullOrWhiteSpace($Version)) {
    $verFile = Join-Path $RepoRoot "internal\version\version.go"
    $m = Select-String -Path $verFile -Pattern 'Version\s*=\s*"([^"]+)"' | Select-Object -First 1
    if ($m) { $Version = $m.Matches[0].Groups[1].Value } else { $Version = "v0.1.1" }
}
$CleanVersion = $Version.TrimStart("v", "V")
if ([string]::IsNullOrWhiteSpace($Commit)) {
    $Commit = (& git -C $RepoRoot rev-parse --short HEAD 2>$null)
    if ([string]::IsNullOrWhiteSpace($Commit)) { $Commit = "dev" }
}
if ([string]::IsNullOrWhiteSpace($BuildTime)) {
    $BuildTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
}

$PkgMod = "github.com/VOfficial404/Siyin-Next/internal/version"
$BaseLDFlags = "-s -w -X $PkgMod.Version=$Version -X $PkgMod.Commit=$Commit -X $PkgMod.BuildTime=$BuildTime"

$IcoPath = Join-Path $RepoRoot "assets\icons\si-voice.ico"
$SysoPath = Join-Path $RepoRoot ("cmd\siyin-app\rsrc_windows_{0}.syso" -f $Arch)
$StageRoot = Join-Path $OutDir ("_stage-windows-{0}" -f $Arch)
$PortableDir = Join-Path $StageRoot "Siyin-Next-Portable"
$SetupStageDir = Join-Path $StageRoot "setup-files"

if (Test-Path -LiteralPath $StageRoot) {
    Remove-Item -LiteralPath $StageRoot -Recurse -Force
}
New-Item -ItemType Directory -Path $PortableDir, $SetupStageDir -Force | Out-Null

function Copy-CleanSidecar {
    param([string]$Src, [string]$Dst)
    New-Item -ItemType Directory -Path $Dst -Force | Out-Null
    Get-ChildItem -LiteralPath $Src -Force | ForEach-Object {
        if ($_.Name -eq "__pycache__" -or $_.Name -eq ".venv") { return }
        $target = Join-Path $Dst $_.Name
        if ($_.PSIsContainer) {
            Copy-CleanSidecar -Src $_.FullName -Dst $target
        } else {
            if ($_.Extension -in @(".pyc", ".pyo")) { return }
            Copy-Item -LiteralPath $_.FullName -Destination $target -Force
        }
    }
}

Push-Location $RepoRoot
try {
    Write-Host "[1/5] Generating Windows icon resource ($SysoPath)..."
    & go run ./scripts/gen_winres.go -ico $IcoPath -out $SysoPath -arch $Arch
    if ($LASTEXITCODE -ne 0) { throw "gen_winres.go failed" }

    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $Arch

    $AppBin = Join-Path $SetupStageDir "siyin-app.exe"
    $CliBin = Join-Path $SetupStageDir "siyin.exe"

    Write-Host "[2/5] Building Windows GUI ($Version, $Arch)..."
    & go build -trimpath -ldflags="$BaseLDFlags -H=windowsgui" -o $AppBin ./cmd/siyin-app
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/siyin-app failed" }

    Write-Host "[3/5] Building Windows CLI ($Version, $Arch)..."
    & go build -trimpath -ldflags="$BaseLDFlags" -o $CliBin ./cmd/siyin
    if ($LASTEXITCODE -ne 0) { throw "go build ./cmd/siyin failed" }

    # Export standalone CLI artifact
    $StandaloneCli = Join-Path $OutDir ("siyin-windows-{0}.exe" -f $Arch)
    Copy-Item -LiteralPath $CliBin -Destination $StandaloneCli -Force

    # Stage shared files (docs + sidecar) into setup stage
    foreach ($doc in @("LICENSE", "DISCLAIMER.md", "THIRD-PARTY-NOTICES.md")) {
        Copy-Item -LiteralPath (Join-Path $RepoRoot $doc) -Destination (Join-Path $SetupStageDir $doc) -Force
    }
    Copy-CleanSidecar -Src (Join-Path $RepoRoot "sidecar") -Dst (Join-Path $SetupStageDir "sidecar")

    Write-Host "[4/5] Packaging Windows Portable ZIP..."
    Copy-Item -Path (Join-Path $SetupStageDir "*") -Destination $PortableDir -Recurse -Force
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText((Join-Path $PortableDir "portable.flag"), "portable=1`n", $utf8NoBom)
    $portableNote = @"
Siyin-Next Portable ($Version)
==============================
- Double-click siyin-app.exe to launch the desktop workbench.
- Because portable.flag is present in this folder, all configuration, voice models,
  database, and generated audio are stored inside ./data (nothing is written to AppData).
- You can move this entire folder to another drive or USB stick at any time.
- CLI usage: run .\siyin.exe --help in PowerShell / Terminal.
"@
    [System.IO.File]::WriteAllText((Join-Path $PortableDir "README-PORTABLE.txt"), $portableNote, $utf8NoBom)

    $PortableZip = Join-Path $OutDir ("Siyin-Next-Portable-windows-{0}.zip" -f $Arch)
    if (Test-Path -LiteralPath $PortableZip) { Remove-Item -LiteralPath $PortableZip -Force }
    Compress-Archive -Path $PortableDir -DestinationPath $PortableZip -CompressionLevel Optimal
    Write-Host ("Built Portable ZIP: {0} ({1:N2} MB)" -f $PortableZip, ((Get-Item $PortableZip).Length / 1MB))

    Write-Host "[5/5] Building Windows Setup Installer (Inno Setup)..."
    if (-not $SkipSetup) {
        $iscc = $null
        $cmd = Get-Command iscc -ErrorAction SilentlyContinue
        if ($cmd) { $iscc = $cmd.Source }
        if (-not $iscc) {
            foreach ($cand in @(
                "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
                "C:\Program Files\Inno Setup 6\ISCC.exe"
            )) {
                if (Test-Path -LiteralPath $cand) { $iscc = $cand; break }
            }
        }
        if ($iscc) {
            $IssPath = Join-Path $RepoRoot "packaging\windows\siyin-next.iss"
            $SetupBase = "Siyin-Next-Setup-windows-{0}" -f $Arch
            & $iscc `
                "/DAppVersion=$CleanVersion" `
                "/DStageDir=$SetupStageDir" `
                "/DOutputDir=$OutDir" `
                "/DOutputBaseName=$SetupBase" `
                "/DRepoRoot=$RepoRoot" `
                $IssPath
            if ($LASTEXITCODE -ne 0) { throw "ISCC failed with exit code $LASTEXITCODE" }
            $SetupExe = Join-Path $OutDir ("{0}.exe" -f $SetupBase)
            Write-Host ("Built Setup EXE: {0} ({1:N2} MB)" -f $SetupExe, ((Get-Item $SetupExe).Length / 1MB))
        } elseif ($RequireSetup) {
            throw "Inno Setup compiler (ISCC.exe) not found, but -RequireSetup was specified."
        } else {
            Write-Warning "ISCC.exe (Inno Setup 6) not found locally; skipped Setup EXE build (Portable ZIP & CLI built cleanly)."
        }
    }
}
finally {
    if (Test-Path -LiteralPath $SysoPath) {
        Remove-Item -LiteralPath $SysoPath -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path -LiteralPath $StageRoot) {
        Remove-Item -LiteralPath $StageRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
    Pop-Location
}
