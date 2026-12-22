# Build the headless GI benchmark for Android/arm64.
# The only stdout from a device run is the benchmark CSV.
[CmdletBinding()]
param(
    [string] $Serial,
    [string] $Adb = 'adb',
    [string] $Binary = (Join-Path $env:TEMP 'kaiju-gimeshbench-arm64'),
    [switch] $BuildOnly,
    [switch] $PureGo,
    [int] $Frames = 120,
    [int] $Warm = 32,
    [int] $Repeat = 1,
    [int] $Workers = 0,
    [int] $Pages,
    [int] $Rays,
    [int] $Width,
    [int] $Height,
    [double] $Spacing,
    [switch] $Flat,
    [switch] $Persistent,
    [switch] $Energy,
    [switch] $Differential,
    [switch] $Selective,
    [switch] $Indexed
)
$ErrorActionPreference = 'Stop'
if (@($Flat, $Persistent, $Energy, $Differential, $Selective, $Indexed).Where({ $_.IsPresent }).Count -gt 1) {
    throw 'Select at most one of -Flat, -Persistent, -Energy, -Differential, -Selective or -Indexed.'
}
$root = Split-Path -Parent $PSScriptRoot
$scene = Join-Path $root 'docs\examples\velvet\Content\models\Nocturne.glb'
$Binary = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Binary)
$build = @('build', '-o', $Binary)
if ($PureGo) { $build += @('-tags', 'purego') }
$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location (Join-Path $root 'src')
try {
    $env:GOOS = 'android'
    $env:GOARCH = 'arm64'
    $env:CGO_ENABLED = '0'
    & go @build ./integration_testing/gilab/meshgi/cmd/gimeshbench
    if ($LASTEXITCODE -ne 0) { throw "go build failed ($LASTEXITCODE)" }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
    Pop-Location
}
if ($BuildOnly) { return $Binary }

$device = @()
if ($Serial) { $device = @('-s', $Serial) }
function Invoke-GiAdb {
    & $Adb @device @args
    if ($LASTEXITCODE -ne 0) { throw "adb $args failed ($LASTEXITCODE)" }
}

$remote = '/data/local/tmp/kaiju-gi21-' + [guid]::NewGuid().ToString('N')
$options = @('-scene', "$remote/Nocturne.glb", '-frames', $Frames, '-warm', $Warm, '-repeat', $Repeat, '-workers', $Workers)
foreach ($key in @('Pages', 'Rays', 'Width', 'Height', 'Spacing')) {
    if ($PSBoundParameters.ContainsKey($key)) {
        $options += @(( '-' + $key.ToLowerInvariant() ), $PSBoundParameters[$key].ToString([cultureinfo]::InvariantCulture))
    }
}
if ($Flat) { $options += '-flat' }
if ($Persistent) { $options += '-persistent' }
if ($Energy) { $options += '-energy' }
if ($Differential) { $options += '-differential' }
if ($Selective) { $options += '-selective' }
if ($Indexed) { $options += '-indexed' }
Invoke-GiAdb shell mkdir $remote | Write-Verbose
try {
    Invoke-GiAdb push $Binary "$remote/gimeshbench" | Write-Verbose
    Invoke-GiAdb push $scene "$remote/Nocturne.glb" | Write-Verbose
    Invoke-GiAdb shell chmod 700 "$remote/gimeshbench" | Write-Verbose
    Invoke-GiAdb shell "$remote/gimeshbench" @options
} finally {
    Invoke-GiAdb shell rm -f "$remote/gimeshbench" "$remote/Nocturne.glb" | Write-Verbose
    Invoke-GiAdb shell rmdir $remote | Write-Verbose
}
