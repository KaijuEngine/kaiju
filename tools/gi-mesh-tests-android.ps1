# Run the full on-device CPU research suites with ADB and Python 3.10+.
[CmdletBinding()]
param(
    [string]$Adb = 'adb',
    [string]$Serial,
    [string]$Output,
    [switch]$Energy,
    [string]$Baseline,
    [ValidateSet('all','scale','matched','controls','validation','candidate','compact')][string]$Suite = 'all',
    [ValidateRange(1,64)][int]$Workers = 4
)
$ErrorActionPreference = 'Stop'
if (!$Energy -and $Suite -in 'controls','validation','candidate','compact') { throw 'The split suites require -Energy.' }
$version = if ($Energy) { 23 } else { 22 }
if (!$Output) { $Output = Join-Path $env:TEMP "kaiju-gi-$version/android" }
$device = @()
if ($Serial) { $device = @('-s',$Serial) }
function Invoke-GiDevice {
    & $Adb @device @args
    if ($LASTEXITCODE -ne 0) { throw "adb failed ($LASTEXITCODE)" }
}
$root = Split-Path -Parent $PSScriptRoot
$dir = (New-Item -ItemType Directory -Force -Path $Output).FullName
$lab = Join-Path $root 'src/integration_testing/gilab'
$remote = "/data/local/tmp/kaiju-gi$version-" + [guid]::NewGuid().ToString('N')
function Invoke-GiSuite {
    param([string]$Pattern,[int]$Mode,[string]$Log)
    $persistent = [int]($Mode -eq 22)
    $useEnergy = [int]($Mode -eq 23)
    $envs = "KAIJU_GI_MESH=1 KAIJU_GI_BENCH_GLB=$remote/gallery.glb KAIJU_GI_PERSISTENT=$persistent KAIJU_GI_ENERGY=$useEnergy GOMAXPROCS=$Workers"
    $extra = ''
    if ($Log -like '*-refit') {
        $extra = "-test.bench '^BenchmarkGeometryRefit$' -test.benchmem -test.benchtime=1000x -test.count=3"
    }
    Invoke-GiDevice shell "$envs $remote/bench -test.v -test.run '$Pattern' -test.timeout 10m $extra" |
        Set-Content -Encoding ascii "$dir/$Log.txt"
    if (!(Select-String -Path "$dir/$Log.txt" -Pattern '^PASS$' -Quiet)) { throw "Failed suite $Log" }
}
$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $lab
try {
    $env:GOOS = 'android'
    $env:GOARCH = 'arm64'
    $env:CGO_ENABLED = '0'
    if ($Suite -in 'all','matched','candidate') {
        go test -c -o "$dir/gi$version.test" .
        if ($LASTEXITCODE -ne 0) { throw "Failed to build matched suite" }
    }
    if ($Suite -ne 'matched') {
        go test -c -o "$dir/scale.test" ./meshgi
        if ($LASTEXITCODE -ne 0) { throw "Failed to build scaling suite" }
    }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
    Pop-Location
}
Invoke-GiDevice shell mkdir $remote
try {
    if ($Suite -in 'all','matched','candidate') {
        Invoke-GiDevice push "$dir/gi$version.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        $pattern = if ($Energy) { '^TestEnergyComparison$' } else { '^TestPersistentComparison$' }
        Invoke-GiSuite $pattern $version matched
        $options = @()
        if ($Baseline) { $options += @('--baseline', $Baseline) }
        python -B "$lab/meshgi/compare$version.py" "$dir/matched.txt" @options
        if ($LASTEXITCODE -ne 0) { throw "Matched comparison failed" }
    }
    if ($Suite -ne 'matched') {
        Invoke-GiDevice push "$dir/scale.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        Invoke-GiDevice push "$root/docs/examples/velvet/Content/models/Nocturne.glb" "$remote/gallery.glb"
        if ($Suite -eq 'compact') {
            Invoke-GiSuite '^TestMeshEnergyCompact$' 23 e23-compact
            Invoke-GiSuite '^TestMeshEnergyDense$' 23 e23-dense
            return
        }
        if ($Suite -eq 'validation') {
            foreach ($id in 21,22) {
                Invoke-GiSuite '^TestMeshEnergyValidation$' $id "e$id-validation"
            }
            return
        }
        $ids = 21..$version
        if ($Suite -eq 'candidate') {
            $ids = @(23)
        } else {
            Invoke-GiSuite '^TestMeshWallReference$' 21 wall-ref
            if ($Suite -eq 'controls') { $ids = @(21,22) }
        }
        foreach ($id in $ids) {
            Invoke-GiSuite '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' $id "e$id-scale"
            if ($Energy) {
                Invoke-GiSuite '^TestMeshEnergyValidation$' $id "e$id-validation"
                Invoke-GiSuite '^$' $id "e$id-refit"
            }
        }
        if ($Suite -eq 'controls') { return }
        if ($Energy) {
            Invoke-GiSuite '^TestMeshMobileProfile$' 23 mobile-quality
            Invoke-GiSuite '^TestMeshEnergyCompact$' 23 e23-compact
            Invoke-GiSuite '^TestMeshEnergyDense$' 23 e23-dense
        }
        Push-Location $dir
        try {
            python -B "$lab/meshgi/scaling$version.py"
            if ($LASTEXITCODE -ne 0) { throw "Scale comparison failed" }
        } finally { Pop-Location }
    }
} finally {
    Invoke-GiDevice shell rm -f "$remote/bench" "$remote/gallery.glb"
    Invoke-GiDevice shell rmdir $remote
}
