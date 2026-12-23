# Run from a checkout. The runtime shaders are embedded in the binaries.
[CmdletBinding()]
param([string]$Output="$env:TEMP/gi31",[switch]$Measure,[switch]$BuildOnly,[switch]$Small,
 [ValidateSet('fast','base','staged','full','mapped','direct')][string]$Profile='fast',
 [ValidateRange(0,3600)][int]$Seconds=0)
$ErrorActionPreference='Stop'
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$exe="$dir/kaiju-gi31.exe"
$backend,$capture,$smallMode=$env:KAIJU_RENDERER,$env:KAIJU_GI31_CAPTURE,$env:KAIJU_GI31_SMALL
$profileBefore,$secondsBefore=$env:GI31_PROFILE,$env:GI31_SECONDS
Push-Location "$PSScriptRoot/../src"
try {
    go build -tags="debug,editor,filedrop,rawsrc" -o $exe ./
    if ($LASTEXITCODE){ throw 'Kaiju build failed' }
    if ($BuildOnly){ return }
    Set-Location ..
    $env:GI31_PROFILE=$Profile
    $env:GI31_SECONDS=if($Seconds){ "$Seconds" }else{$null}
    $env:KAIJU_RENDERER='vulkan'
    $env:KAIJU_GI31_CAPTURE=if ($Measure -or $Seconds) { "$dir/desktop" } else { $null }
    $env:KAIJU_GI31_SMALL=if ($Small) { '1' } else { $null }
    & $exe -integrationtest=gi31
    if ($LASTEXITCODE){throw "Kaiju failed ($LASTEXITCODE)"}
} finally {
    Pop-Location
    $env:GI31_PROFILE,$env:GI31_SECONDS=$profileBefore,$secondsBefore
    $env:KAIJU_RENDERER,$env:KAIJU_GI31_CAPTURE,$env:KAIJU_GI31_SMALL=$backend,$capture,$smallMode
}
