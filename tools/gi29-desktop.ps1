# Run from a checkout. The runtime shaders are embedded in the binaries.
[CmdletBinding()]
param([string]$Output="$env:TEMP/kaiju-gi29",[switch]$Measure,[switch]$BuildOnly)
$ErrorActionPreference='Stop'
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$exe="$dir/kaiju-gi29.exe"
$backend,$capture=$env:KAIJU_RENDERER,$env:KAIJU_GI29_CAPTURE
Push-Location "$PSScriptRoot/../src"
try {
    go build -tags="debug,editor,filedrop,rawsrc" -o $exe ./
    if ($LASTEXITCODE){ throw 'Kaiju build failed' }
    if ($BuildOnly){ return }
    Set-Location ..
    $env:KAIJU_RENDERER='vulkan'
    $env:KAIJU_GI29_CAPTURE=if ($Measure) { "$dir/desktop" } else { $null }
    & $exe -integrationtest=gi29
    if ($LASTEXITCODE){throw "Kaiju failed ($LASTEXITCODE)"}
} finally {
    Pop-Location
    $env:KAIJU_RENDERER,$env:KAIJU_GI29_CAPTURE=$backend,$capture
}
