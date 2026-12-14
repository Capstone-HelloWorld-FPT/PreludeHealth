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

# Stage llama-server.exe (Vulkan) and only its runtime DLLs into target/llama-bundle
# so the installer ships ready-to-run without ~18 MB of unused CLI tools.
$llamaTag = "b13171"
$llamaUrl = "https://github.com/ggml-org/llama.cpp/releases/download/$llamaTag/llama-$llamaTag-bin-win-vulkan-x64.zip"
$llamaZip = "$desktop\target\llama-$llamaTag-win-vulkan-x64.zip"
$llamaExtract = "$desktop\target\llama-extract"
$llamaBundle = "$desktop\target\llama-bundle"

if (-not (Test-Path $llamaZip)) {
    curl.exe -fSL --retry 3 $llamaUrl -o $llamaZip
    if ($LASTEXITCODE -ne 0) { throw "Failed to download llama-server $llamaTag" }
}

if (Test-Path $llamaExtract) { Remove-Item -Recurse -Force $llamaExtract }
if (Test-Path $llamaBundle) { Remove-Item -Recurse -Force $llamaBundle }
New-Item -ItemType Directory -Force -Path $llamaExtract, $llamaBundle | Out-Null

tar -xf $llamaZip -C $llamaExtract
if ($LASTEXITCODE -ne 0) { throw "Failed to extract $llamaZip" }

$keepPatterns = @(
    "llama-server.exe",
    "llama-server-impl.dll",
    "llama-common.dll",
    "llama.dll",
    "mtmd.dll",
    "ggml.dll",
    "ggml-base.dll",
    "ggml-vulkan.dll",
    "ggml-cpu-*.dll",
    "libomp.dll",
    "LICENSE*"
)

foreach ($pattern in $keepPatterns) {
    Get-ChildItem -Path $llamaExtract -Recurse -File -Filter $pattern | ForEach-Object {
        Copy-Item -Force $_.FullName -Destination (Join-Path $llamaBundle $_.Name)
    }
}

Remove-Item -Recurse -Force $llamaExtract

if (-not (Test-Path "$llamaBundle\llama-server.exe") -or -not (Test-Path "$llamaBundle\ggml-vulkan.dll")) {
    throw "llama-bundle is missing llama-server.exe or ggml-vulkan.dll"
}

$iscc = @(
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw "Inno Setup 6 not found. Install it: winget install JRSoftware.InnoSetup" }

& $iscc "/DAppVersion=$version" "$desktop\installer\prelude-studio.iss"
if ($LASTEXITCODE -ne 0) { throw "ISCC failed" }
