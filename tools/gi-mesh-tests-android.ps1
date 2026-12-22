# Run the full on-device CPU research suites with ADB and Python 3.10+.
[CmdletBinding()]
param(
    [string]$Adb = 'adb',
    [string]$Serial,
    [string]$Output = (Join-Path $env:TEMP 'kaiju-gi-22/android'),
    [ValidateSet('all','scale','matched')][string]$Suite = 'all',
    [ValidateRange(1,64)][int]$Workers = 4
)
$ErrorActionPreference = 'Stop'
$device = @()
if ($Serial) { $device = @('-s',$Serial) }
function Invoke-GiDevice {
    & $Adb @device @args
    if ($LASTEXITCODE -ne 0) { throw "adb failed ($LASTEXITCODE)" }
}
$root = Split-Path -Parent $PSScriptRoot
$dir = (New-Item -ItemType Directory -Force -Path $Output).FullName
$lab = Join-Path $root 'src/integration_testing/gilab'
$remote = '/data/local/tmp/kaiju-gi22-' + [guid]::NewGuid().ToString('N')
function Invoke-GiSuite {
    param([string]$Pattern,[int]$Persistent,[string]$Log)
    $envs = "KAIJU_GI_MESH=1 KAIJU_GI_BENCH_GLB=$remote/gallery.glb KAIJU_GI_PERSISTENT=$Persistent GOMAXPROCS=$Workers"
    Invoke-GiDevice shell "$envs $remote/bench -test.v -test.run '$Pattern' -test.timeout 10m" |
        Set-Content -Encoding ascii "$dir/$Log.txt"
    if (!(Select-String -Path "$dir/$Log.txt" -Pattern '^PASS$' -Quiet)) { throw "Failed suite $Log" }
}
$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $lab
try {
    $env:GOOS = 'android'
    $env:GOARCH = 'arm64'
    $env:CGO_ENABLED = '0'
    if ($Suite -ne 'scale') {
        go test -c -o "$dir/gi22.test" .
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
    if ($Suite -ne 'scale') {
        Invoke-GiDevice push "$dir/gi22.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        Invoke-GiSuite '^TestPersistentComparison$' 0 matched
        python -B "$lab/meshgi/compare22.py" "$dir/matched.txt"
        if ($LASTEXITCODE -ne 0) { throw "Matched comparison failed" }
    }
    if ($Suite -ne 'matched') {
        Invoke-GiDevice push "$dir/scale.test" "$remote/bench"
        Invoke-GiDevice shell chmod 700 "$remote/bench"
        Invoke-GiDevice push "$root/docs/examples/velvet/Content/models/Nocturne.glb" "$remote/gallery.glb"
        Invoke-GiSuite '^TestMeshWallReference$' 0 wall-ref
        foreach ($id in 21,22) {
            Invoke-GiSuite '^Test(Mesh(Scale|Streaming|VisibleArea|Gallery|Locality)|SealedRooms)$' ($id-21) "e$id-scale"
        }
        Push-Location $dir
        try {
            python -B "$lab/meshgi/scaling22.py"
            if ($LASTEXITCODE -ne 0) { throw "Scale comparison failed" }
        } finally { Pop-Location }
    }
} finally {
    Invoke-GiDevice shell rm -f "$remote/bench" "$remote/gallery.glb"
    Invoke-GiDevice shell rmdir $remote
}
