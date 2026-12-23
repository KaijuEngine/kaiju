# Offscreen 720p GI. Stage only this test binary, model and shader kernels.
[CmdletBinding()]
param(
    [switch]$Phone,
    [string]$Adb='adb',
    [string]$Serial,
    [string]$Modes='mesh,world,meshhq,worldhq',
    [ValidateSet('standard','dense','fine','smoke','atlas','stagger','stages','team')][string]$Detail='standard',
    [string]$Output="$env:TEMP/kaiju-gi-split",
    [string]$Name='gpu'
)
$ErrorActionPreference='Stop'
if ($Modes -notmatch '^[a-z0-9]+(,[a-z0-9]+)*$' -or $Name -notmatch '^[a-zA-Z0-9_-]+$') {throw 'Invalid mode list or log name'}
$target = if ($Phone) {'android'} else {'desktop'}
$dir = (New-Item -Type Directory -Force "$Output/$target/$Name").FullName
$scene = (Resolve-Path "$PSScriptRoot/../docs/examples/velvet/Content/models/Nocturne.glb").Path
$binary = "$dir/measure" + $(if ($Phone) {'.test'} else {'.exe'})
$log="$dir/log.txt"
$remote='/data/local/tmp/kaiju-split-'+[guid]::NewGuid().ToString('N')
$device=@()
if($Serial){$device=@('-s',$Serial)}
function Invoke-SplitDevice {
    & $Adb @device @args
    if($LASTEXITCODE){throw "adb failed ($LASTEXITCODE)"}
}
function Get-SplitDeviceConditions {
    Invoke-SplitDevice shell getprop ro.product.model
    Invoke-SplitDevice shell getprop ro.build.version.release
    Invoke-SplitDevice shell dumpsys battery | Select-String '^\s*(level:|temperature:)' | ForEach-Object Line
    Invoke-SplitDevice shell dumpsys thermalservice | Select-String 'Thermal Status' | ForEach-Object Line
}
$saved=@{}
foreach($key in 'GOOS','GOARCH','CGO_ENABLED','KAIJU_GI_27','KAIJU_GI_27_MODES','KAIJU_GI_DETAIL','KAIJU_GI_GPU','KAIJU_GI_BENCH_GLB'){
    $saved[$key]=[Environment]::GetEnvironmentVariable($key)
}
Push-Location "$PSScriptRoot/../src/integration_testing/gilab/meshgi"
try {
    $defines=@()
    if($Detail -eq 'team'){$defines=@('-DTEAM=1')}
    $kernels=foreach($i in 0..7){
        glslc @defines --target-env=vulkan1.1 -O "-DPASS=$i" split.comp -o "$dir/p$i.spv"
        if($LASTEXITCODE){throw 'Split shader build failed'}
        "p$i.spv"
    }
    if($Phone){
        $env:GOOS='android'
        $env:GOARCH='arm64'
        $env:CGO_ENABLED='0'
    }
    go test -tags gisplit -c -o $binary .
    if($LASTEXITCODE){throw 'Split test build failed'}
    if($Phone){
        Invoke-SplitDevice shell mkdir $remote
        $captures=foreach($mode in $Modes.Split(',')){
            foreach($view in 'gallery','move','turn'){
                if($Detail -ne 'stages' -and ($Detail -ne 'smoke' -or $view -eq 'gallery')){"$mode-$view.png"}
            }
        }
        try {
            Invoke-SplitDevice push $binary "$remote/bench"
            Invoke-SplitDevice push $scene "$remote/gallery.glb"
            $inputs=$kernels | ForEach-Object {"$dir/$_"}
            Invoke-SplitDevice push @inputs "$remote/"
            Invoke-SplitDevice shell chmod 700 "$remote/bench"
            Get-SplitDeviceConditions | Set-Content -Encoding ascii "$dir/device.txt"
            $vars="KAIJU_GI_DETAIL=$Detail KAIJU_GI_GPU=$remote KAIJU_GI_27=1 KAIJU_GI_27_MODES=$Modes KAIJU_GI_BENCH_GLB=$remote/gallery.glb GOMAXPROCS=4"
            Invoke-SplitDevice shell "$vars $remote/bench -test.v -test.cpu=4 -test.run '^TestSplitGPU$' -test.timeout=45m" | Set-Content -Encoding ascii $log
            Get-SplitDeviceConditions | Add-Content -Encoding ascii "$dir/device.txt"
            foreach($capture in $captures){Invoke-SplitDevice pull "$remote/$capture" "$dir/$capture"}
        } finally {
            $files=@('bench','gallery.glb')+$kernels
            if($captures){$files+=@($captures)}
            $paths=$files | ForEach-Object {"$remote/$_"}
            Invoke-SplitDevice shell rm -f @paths
            Invoke-SplitDevice shell rmdir $remote
        }
    } else {
        $env:KAIJU_GI_27='1'
        $env:KAIJU_GI_GPU=$dir
        $env:KAIJU_GI_DETAIL=$Detail
        $env:KAIJU_GI_27_MODES=$Modes
        $env:KAIJU_GI_BENCH_GLB=$scene
        & $binary '-test.v' '-test.cpu=4' '-test.run=^TestSplitGPU$' '-test.timeout=45m' | Set-Content -Encoding ascii $log
        if($LASTEXITCODE){throw "GPU failed, check $log"}
    }
    if((Get-Content $log -Tail 1) -ne 'PASS'){throw "Incomplete $log"}
    Write-Output $log
} finally {
    foreach($key in $saved.Keys){[Environment]::SetEnvironmentVariable($key,$saved[$key])}
    Pop-Location
}
