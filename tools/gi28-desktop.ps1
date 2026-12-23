# Run from a checkout. The runtime shaders are embedded in the binaries.
[CmdletBinding()]
param([string]$Output="$env:TEMP/kaiju-gi28",[switch]$Measure,[switch]$BuildOnly,[switch]$Gallery)
$ErrorActionPreference='Stop'
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$exe="$dir/kaiju-gi28.exe"
$backend,$capture,$scene=$env:KAIJU_RENDERER,$env:KAIJU_GI28_CAPTURE,$env:KAIJU_GI28_GALLERY
Push-Location "$PSScriptRoot/../src"
try {
    go build -tags="debug,editor,filedrop,rawsrc" -o $exe ./
    if ($LASTEXITCODE){ throw 'Kaiju build failed' }
    if ($BuildOnly){ return }
    Set-Location ..
    $env:KAIJU_RENDERER='vulkan'
    $env:KAIJU_GI28_GALLERY=if ($Gallery) { '1' } else { $null }
    $name=if ($Gallery) { 'gallery' } else { 'desktop' }
    $env:KAIJU_GI28_CAPTURE=if ($Measure) { "$dir/$name" } else { $null }
    & $exe -integrationtest=gi28
    if ($LASTEXITCODE){throw "Kaiju failed ($LASTEXITCODE)"}
} finally {
    Pop-Location
    $env:KAIJU_RENDERER,$env:KAIJU_GI28_CAPTURE,$env:KAIJU_GI28_GALLERY=$backend,$capture,$scene
}
