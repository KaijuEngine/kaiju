# Run the full on-device CPU research suites with ADB and Python 3.10+.
# First run -Indexed, -Selective or -Differential with the default suite, or -Suite matched.
# Then run -Suite ablation with the same solver, device and output
# directory. Its parser checks the shared solvers against matched.csv.
[CmdletBinding()]
param(
    [string]$Adb = 'adb',
    [string]$Serial,
    [string]$Output,
    [switch]$Energy,
    [switch]$Differential,
    [switch]$Selective,
    [switch]$Indexed,
    [string]$Baseline,
    [ValidateSet('all','scale','matched','controls','validation','candidate','compact','audit','ablation','relight','profile')][string]$Suite = 'all',
    [ValidateRange(1,64)][int]$Workers = 4
)
$ErrorActionPreference = 'Stop'
if (([int][bool]$Energy + [int][bool]$Differential + [int][bool]$Selective + [int][bool]$Indexed) -gt 1) { throw 'Select one of -Energy, -Differential, -Selective or -Indexed.' }
if ($Suite -eq 'profile' -and !($Selective -or $Indexed)) { throw 'Use -Indexed or -Selective for the refit profile.' }
if ($Suite -in 'audit','ablation','relight' -and !($Differential -or $Selective -or $Indexed)) { throw "The $Suite suite requires -Differential, -Selective or -Indexed." }
$version = if ($Indexed) { 26 } elseif ($Selective) { 25 } elseif ($Differential) { 24 } elseif ($Energy) { 23 } else { 22 }
if ($version -lt 23 -and $Suite -in 'controls','validation','candidate','compact') { throw 'The split suites require -Energy, -Differential, -Selective or -Indexed.' }
if (!$Output) { $Output = Join-Path $env:TEMP "kaiju-gi-$version/android" }
$device = @()
if ($Serial) { $device = @('-s',$Serial) }
function Invoke-GiDevice {
    & $Adb @device @args
    if ($LASTEXITCODE -ne 0) { throw "adb failed ($LASTEXITCODE)" }
}
$root = Split-Path -Parent $PSScriptRoot
$dir = (New-Item -ItemType Directory -Force -Path $Output).FullName
if ($Suite -eq 'ablation' -and !(Test-Path -LiteralPath "$dir/matched.csv" -PathType Leaf)) {
    throw "Run -Suite matched with the same solver first to create $dir/matched.csv"
}
$runMatched = $Suite -in 'all','matched','candidate','ablation'
$runScale = $Suite -notin 'matched','ablation'
$lab = Join-Path $root 'src/integration_testing/gilab'
$remote = "/data/local/tmp/kaiju-gi$version-" + [guid]::NewGuid().ToString('N')
function Invoke-GiSuite {
    param([string]$Pattern,[int]$Mode,[string]$Log)
    $persistent = [int]($Mode -eq 22)
    $useEnergy = [int]($Mode -eq 23)
    $useDifferential = [int]($Mode -eq 24)
    $useSelective = [int]($Mode -eq 25)
    $useIndexed = [int]($Mode -eq 26)
    $envs = "KAIJU_GI_MESH=1 KAIJU_GI_BENCH_GLB=$remote/gallery.glb KAIJU_GI_PERSISTENT=$persistent KAIJU_GI_ENERGY=$useEnergy KAIJU_GI_DIFFERENTIAL=$useDifferential KAIJU_GI_SELECTIVE=$useSelective KAIJU_GI_INDEXED=$useIndexed GOMAXPROCS=$Workers"
    $extra = ''
    if ($Log -eq 'audit') { $envs += ' KAIJU_GI_AUDIT=1' }
    if ($Log -eq 'profile') {
        $bench = if ($Indexed) { '^BenchmarkIndexedRefit$' } else { '^BenchmarkSelectiveRefit$' }
        $extra = "-test.bench '$bench' -test.benchmem -test.benchtime=256x -test.count=3"
    }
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
    if ($runMatched) {
        go test -c -o "$dir/gi$version.test" .
        if ($LASTEXITCODE -ne 0) { throw "Failed to build matched suite" }
    }
    if ($runScale) {
        go test -c -o "$dir/scale.test" ./meshgi
        if ($LASTEXITCODE -ne 0) { throw "Failed to build scaling suite" }
    }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
    Pop-Location
}
Invoke-GiDevice shell mkdir $remote
try {
    if ($runMatched) {
        Invoke-GiDevice push "$dir/gi$version.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        if ($Suite -eq 'ablation') {
            $pattern = if ($Indexed) { '^TestIndexedAblation$' } elseif ($Selective) { '^TestSelectiveAblation$' } else { '^TestDifferentialAblation$' }
            Invoke-GiSuite $pattern $version ablation
            python -B "$lab/meshgi/ablation$version.py" "$dir/ablation.txt"
            if ($LASTEXITCODE -ne 0) { throw "Differential ablation failed" }
            return
        }
        $pattern = if ($Indexed) { '^TestIndexedComparison$' } elseif ($Selective) { '^TestSelectiveComparison$' } elseif ($Differential) { '^TestDifferentialComparison$' } elseif ($Energy) { '^TestEnergyComparison$' } else { '^TestPersistentComparison$' }
        Invoke-GiSuite $pattern $version matched
        $options = @()
        if ($Baseline) { $options += @('--baseline', $Baseline) }
        python -B "$lab/meshgi/compare$version.py" "$dir/matched.txt" @options
        if ($LASTEXITCODE -ne 0) { throw "Matched comparison failed" }
    }
    if ($runScale) {
        Invoke-GiDevice push "$dir/scale.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        Invoke-GiDevice push "$root/docs/examples/velvet/Content/models/Nocturne.glb" "$remote/gallery.glb"
        if ($Suite -eq 'profile') {
            Invoke-GiSuite '^$' $version profile
            return
        }
        $auditPattern = if ($Indexed) { '^TestMesh(Loss|Differential|Selective|Indexed)Audit$' } elseif ($Selective) { '^TestMesh(Loss|Differential|Selective)Audit$' } else { '^TestMesh(Loss|Differential)Audit$' }
        if (($Suite -in 'relight','all' -and $version -ge 24) -or ($Suite -eq 'candidate' -and $version -ge 25)) {
            Invoke-GiSuite '^TestMeshRelightQuality$' $version relight
            if ($Suite -eq 'relight') { return }
        }
        if ($Suite -eq 'audit') {
            Invoke-GiSuite $auditPattern $version audit
            return
        }
        if ($Suite -eq 'compact') {
            Invoke-GiSuite '^TestMeshEnergyCompact$' $version "e$version-compact"
            Invoke-GiSuite '^TestMeshEnergyDense$' $version "e$version-dense"
            return
        }
        if ($Suite -eq 'validation') {
            foreach ($id in 21..($version - 1)) {
                Invoke-GiSuite '^TestMeshEnergyValidation$' $id "e$id-validation"
            }
            return
        }
        $ids = 21..$version
        if ($Suite -eq 'candidate') {
            $ids = @($version)
        } else {
            Invoke-GiSuite '^TestMeshWallReference$' 21 wall-ref
            if ($Suite -eq 'controls') { $ids = 21..($version - 1) }
        }
        foreach ($id in $ids) {
            Invoke-GiSuite '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' $id "e$id-scale"
            if ($version -ge 23) {
                Invoke-GiSuite '^TestMeshEnergyValidation$' $id "e$id-validation"
                Invoke-GiSuite '^$' $id "e$id-refit"
                if ($id -ge 23) {
                    Invoke-GiSuite '^TestMeshEnergyCompact$' $id "e$id-compact"
                    Invoke-GiSuite '^TestMeshEnergyDense$' $id "e$id-dense"
                }
            }
        }
        if ($Suite -eq 'controls') { return }
        if ($version -ge 23) {
            Invoke-GiSuite '^TestMeshMobileProfile$' $version mobile-quality
        }
        if ($version -ge 24 -and $Suite -in 'candidate','all') {
            Invoke-GiSuite $auditPattern $version audit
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
