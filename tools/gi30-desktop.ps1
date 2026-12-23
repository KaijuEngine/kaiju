# Run from a checkout. The runtime shaders are embedded in the binaries.
[CmdletBinding()]
param([string]$Output="$env:TEMP/gi30",[switch]$Measure,[switch]$BuildOnly,[switch]$Small)
$ErrorActionPreference='Stop'
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$exe="$dir/kaiju-gi30.exe"
$backend,$capture,$smallMode=$env:KAIJU_RENDERER,$env:KAIJU_GI30_CAPTURE,$env:KAIJU_GI30_SMALL
Push-Location "$PSScriptRoot/../src"
try {
    go build -tags="debug,editor,filedrop,rawsrc" -o $exe ./
    if ($LASTEXITCODE){ throw 'Kaiju build failed' }
    if ($BuildOnly){ return }
    Set-Location ..
    $env:KAIJU_RENDERER='vulkan'
    $env:KAIJU_GI30_CAPTURE=if ($Measure) { "$dir/desktop" } else { $null }
    $env:KAIJU_GI30_SMALL=if ($Small) { '1' } else { $null }
    & $exe -integrationtest=gi30
    if ($LASTEXITCODE){throw "Kaiju failed ($LASTEXITCODE)"}
} finally {
    Pop-Location
    $env:KAIJU_RENDERER,$env:KAIJU_GI30_CAPTURE,$env:KAIJU_GI30_SMALL=$backend,$capture,$smallMode
}
