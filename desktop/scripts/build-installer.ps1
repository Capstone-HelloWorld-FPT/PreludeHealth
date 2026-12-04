# Builds the Windows installer: target/installer/PreludeStudio-Setup-<version>.exe
# Needs Inno Setup 6 (winget install JRSoftware.InnoSetup).
# Exit codes are checked by hand: in Windows PowerShell 5.1, "Stop" would turn
# cargo's progress output on stderr into a terminating error.
$desktop = Split-Path -Parent $PSScriptRoot

$version = (Select-String -Path "$desktop\Cargo.toml" -Pattern '^version = "(.+)"').Matches[0].Groups[1].Value

Push-Location $desktop
try {
    cargo build --release
    if ($LASTEXITCODE -ne 0) { throw "cargo build failed" }
} finally {
    Pop-Location
}

$iscc = @(
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw "Inno Setup 6 not found. Install it: winget install JRSoftware.InnoSetup" }

& $iscc "/DAppVersion=$version" "$desktop\installer\prelude-studio.iss"
if ($LASTEXITCODE -ne 0) { throw "ISCC failed" }
