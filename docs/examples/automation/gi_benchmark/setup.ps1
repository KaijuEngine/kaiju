# Run with PowerShell 7 on Windows from the checkout root.
param(
    [Parameter(Mandatory)] [string] $Project,
    [Parameter(Mandatory)] [string] $ApplicationId,
    [string] $Editor = '.\kaijuengine.com.exe',
    [ValidateSet('outdoor','room','hall')] [string] $Scene = 'outdoor',
    [ValidateRange(1,100)] [int] $Lamps = 100,
    [ValidateRange(1,20)] [int] $Repeats = 3,
    [ValidateSet('cpu','compute','hardware','auto')] [string] $Backend = 'cpu',
    [switch] $PanelOff,
    [switch] $Baseline
)
$ErrorActionPreference = 'Stop'
if (Test-Path -LiteralPath $Project) { throw 'Choose a new directory for the fixture' }
if ($ApplicationId -notmatch '^com\.kaijuengine\.giprobe\.benchmark\.[a-z][a-z0-9]+$') {
    throw 'Choose a unique application ID under com.kaijuengine.giprobe.benchmark'
}
$Editor = (Resolve-Path -LiteralPath $Editor).Path
$Project = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Project)
$Source = (Resolve-Path -LiteralPath '.\src').Path
$Lua = Join-Path $PSScriptRoot 'fixture.lua'
function Invoke-FixtureStep([hashtable]$Data) {
    & $Editor run $Lua --project $Project --allow-save --params ($Data | ConvertTo-Json -Compress)
    if ($LASTEXITCODE) { throw "Failed $($Data.step)" }
}

& $Editor "-newproject=$Project" "-projectname=ProbeRoute" -enginemode=custom "-enginepath=$Source"
if ($LASTEXITCODE) { throw 'Project creation failed' }
# Validation uses a bounded offline component scan. Warm the debug package
# metadata first in case the Go build cache is cold.
$oldCgo = $env:CGO_ENABLED
Push-Location -LiteralPath $Project
try {
    $env:CGO_ENABLED = '0'
    go list -export -tags=debug kaijuengine.com/engine_entity_data/... ./src/... | Out-Null
    if ($LASTEXITCODE) { throw 'Unable to inspect the generated game' }
} finally {
    $env:CGO_ENABLED = $oldCgo
    Pop-Location
}
& $Editor validate --project $Project
if ($LASTEXITCODE) { throw 'Invalid blank project' }
$config = Join-Path $Project 'database/project.json'
$settings = Get-Content -Raw -LiteralPath $config | ConvertFrom-Json
$settings.Android.ApplicationId = $ApplicationId
$settings | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $config -Encoding utf8NoBOM
$game = New-Item -ItemType Directory -Path "$Project/src/bench"
Copy-Item -LiteralPath "$PSScriptRoot/project/route.go" -Destination $game.FullName
Copy-Item -LiteralPath "$PSScriptRoot/project/cpu_windows.go" -Destination $game.FullName
if (!$Baseline) {
    Copy-Item -LiteralPath "$PSScriptRoot/project/probes.go","$PSScriptRoot/project/probes_js.go" -Destination $game.FullName
}

# Alternating opaque and transparent stripes exercise nearest mask filtering.
New-Item -ItemType Directory -Path "$Project/Imports" -Force | Out-Null
Add-Type -AssemblyName System.Drawing
$mask = [System.Drawing.Bitmap]::new(64,64)
try {
    for ($x=0; $x -lt 64; $x++) {
        if (($x % 8) -ge 5) { continue }
        for ($y=0; $y -lt 64; $y++) { $mask.SetPixel($x,$y,[System.Drawing.Color]::White) }
    }
    $mask.Save("$Project/Imports/Slats.png",[System.Drawing.Imaging.ImageFormat]::Png)
} finally { $mask.Dispose() }
foreach ($step in 'import','plaster','canopy') { Invoke-FixtureStep @{step=$step} }
foreach ($value in .62,.82) {
    Invoke-FixtureStep @{step='roundtrip';value=$value}
    Invoke-FixtureStep @{step='verify';value=$value}
}
if ($Scene -eq 'outdoor') {
    Invoke-FixtureStep @{step='terrain'}
    Invoke-FixtureStep @{step='compile'}
}
Invoke-FixtureStep @{step='stage';scene=$Scene;lamps=$Lamps;repeats=$Repeats;panelOff=$PanelOff.IsPresent;baseline=$Baseline.IsPresent}
Invoke-FixtureStep @{step='lighting'}
if (!$Baseline) {
    Invoke-FixtureStep @{step='bake';backend=$Backend}
    Invoke-FixtureStep @{step='bake';backend=$Backend;platform='android'}
}
& $Editor validate --project $Project
if ($LASTEXITCODE) { throw 'Invalid saved fixture' }
