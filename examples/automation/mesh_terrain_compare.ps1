# Run from the repository root with PowerShell 7.3+ and the built editor.
# Saves PNGs and a JSON report only in the specified output directory.
param(
    [Parameter(Mandatory)][ValidateSet('islands','valley')][string]$Scene,
    [Parameter(Mandatory)][string]$Project,
    [string]$Destination = '.cache/terrain_comparison',
    [string]$Kaiju = '.\kaijuengine.com.exe'
)
$ErrorActionPreference = 'Stop'
$Scene = $Scene.ToLowerInvariant()
$scriptPath = Join-Path $PSScriptRoot 'mesh_terrain_compare.lua'
$overlook = if ($Scene -eq 'islands') { 'Pass overlook' } else { 'Main Camera' }
$views = [ordered]@{overlook = $overlook; ground = 'Ground'}
New-Item -ItemType Directory -Path $Destination -Force | Out-Null
function Invoke-TerrainComparison {
    param([hashtable]$Options,[string[]]$Capture)
    $json = ConvertTo-Json -InputObject $Options -Compress
    $result = & $Kaiju run $scriptPath --project $Project --params $json @Capture
    if ($LASTEXITCODE -ne 0) { throw "Terrain comparison failed for $json" }
    ($result | ConvertFrom-Json).value
}
$settings = [ordered]@{}
$reports = foreach ($tier in 'High','Mid','Low') {
    foreach ($view in $views.Keys) {
        $file = Join-Path $Destination "$Scene-$view-$tier.png"
        $settings[$tier] = Invoke-TerrainComparison @{scene=$Scene; tier=$tier} @(
            '--target','production','--camera',$views[$view],
            '--width','1280','--height','720','--out',$file)
    }
    if ($tier -ne 'High') {
        foreach ($shot in 'overlook','ground','move') {
            Invoke-TerrainComparison @{scene=$Scene; tier=$tier; shot=$shot}
        }
    }
}
@{settings=$settings; comparisons=$reports} | ConvertTo-Json -Depth 8 |
    Set-Content -LiteralPath (Join-Path $Destination "$Scene-results.json") -Encoding utf8
$reports | Select-Object shot, tier, @{n='HighP95';e={$_.baseline.gpuP95MS}},
    @{n='TierP95';e={$_.candidate.gpuP95MS}}, @{n='RGBError';e={$_.lastFrame.rmse}}
