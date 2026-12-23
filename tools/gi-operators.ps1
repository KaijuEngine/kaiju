# E27 and fixed-layer standalone measurement. Start from the repository root, in PowerShell.
[CmdletBinding()]
param(
    [switch]$Phone,
    [string]$Adb = 'adb',
    [string]$Serial,
    [string]$Modes = 'energy,differential,indexed,sparsefull,sparse,compressed,preview,full,hybrid,fine,cascade,residual',
    [ValidateSet('shareddense','sharededge','sharedimages','sharedstream','regional','regionalverify','regionalgpu','regionalio','regionalcold','regionalaudit','regionalimport','regionalhybrid','sharedtier','sharedgpu','shared','sharedrepeat','sharedcost','sharedaudit','sharedmotion','sharedpages','sharedcut','areahidden','areamotion','areagpu','areatable','arearate','areaimages','areacost','area','areaaudit','arearef','areachoice','budget','reuse','verify','pathgpu','allocation','pathceiling','all','quality','speed','audit','resolve','sensitivity','fixed','held','ceiling','visible','lifted','split','blind','terms','deep','response','extra','rank','stream','source','atlas','dense')][string]$Suite = 'all',
    [string]$Output = "$env:TEMP/kaiju-gi-27",
    [string]$Name = 'final'
)
$ErrorActionPreference = 'Stop'
if ($Modes -notmatch '^[a-z0-9]+(,[a-z0-9]+)*$' -or $Name -notmatch '^[a-zA-Z0-9_-]+$') {throw 'Invalid mode list or log name'}
$target = if ($Phone) {'android'} else {'desktop'}
$dir = (New-Item -Type Directory -Force "$Output/$target").FullName
$scene = (Resolve-Path "$PSScriptRoot/../docs/examples/velvet/Content/models/Nocturne.glb").Path
$match = switch($Suite) {
    'sharedstream' {'^TestSharedStream$'}
    'sharedtier' {'^TestSharedTierDemand$'}
    'shareddense' {'^TestSharedDense$'}
    'sharededge' {'^TestSharedEdge$'}
    'sharedimages' {'^TestSharedImages$'}
    'regional' {'^TestRegional$'}
    'regionalverify' {'^TestRegionalVerify$'}
    'regionalgpu' {'^TestRegionalGPU$'}
    'regionalcold' {'^TestRegionalIOCold$'}
    'regionalio' {'^TestRegionalIO$'}
    'regionalaudit' {'^TestRegionalAudit$'}
    'regionalimport' {'^TestRegionalImport$'}
    'regionalhybrid' {'^TestRegionalHybrid$'}
    'sharedgpu' {'^TestSharedGPU$'}
    'shared' {'^TestSharedQuality$'}
    'sharedrepeat' {'^TestSharedRepeat$'}
    'sharedcost' {'^TestSharedCost$'}
    'sharedaudit' {'^TestSharedAudit$'}
    'sharedmotion' {'^TestSharedMotion$'}
    'sharedpages' {'^TestSharedPages$'}
    'sharedcut' {'^TestSharedCut$'}
    'areagpu' {'^TestAreaGPU$'}
    'areatable' {'^TestAreaTableQuality$'}
    'arearate' {'^TestAreaTableSpeed$'}
    'areaimages' {'^TestAreaImages$'}
    'areacost' {'^TestAreaCost$'}
    'area' {'^TestAreaQuality$'}
    'areaaudit' {'^TestAreaAudit$'}
    'areamotion' {'^TestAreaMotion$'}
    'areahidden' {'^TestAreaHidden$'}
    'arearef' {'^TestAreaReference$'}
    'areachoice' {'^TestAreaChoice$'}
    'budget' {'^TestPathBudget$'}
    'reuse' {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst|TestSplitBlind|TestResponseBlind|TestPathTerms|TestPathCut)$'}
    'verify' {'^TestPathVerify$'}
    'pathgpu' {'^TestPathGPU$'}
    'allocation' {'^TestPathAllocation$'}
    'pathceiling' {'^TestPathCeiling$'}
    'response' {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst|TestSplitBlind|TestSplitTerms|TestResponseBlind)$'}
    'extra' {'^TestResponseBlind$'}
    'rank' {'^TestResponseRank$'}
    'stream' {'^TestResponseStream$'}
    'source' {'^TestResponseSource$'}
    'atlas' {'^TestResponse(Atlas|Divider)$'}
    'dense' {'^TestResponse(Dense|Divider)$'}
    'split'   {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst|TestSplitBlind|TestSplitTerms)$'}
    'blind'   {'^TestSplitBlind$'}
    'terms'   {'^TestSplitTerms$'}
    'deep'    {'^TestSplitDeep$'}
    'fixed'   {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst)$'}
    'lifted'  {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst|TestFluxSupport)$'}
    'visible' {'^Test(VisibleFirst|FluxSupport)$'}
    'ceiling' {'^TestFirstCeiling$'}
    'held'    {'^TestHeldOutFirst$'}
    'all'     {'^TestOperator27(Gallery|Audit|Driver)$'}
    'speed'   {'^TestOperator27Driver$'}
    'quality' {'^TestOperator27Gallery$'}
    'sensitivity' {'^TestSensitivity27$'}
    'resolve' {'^TestResolve27$'}
    'audit'   {'^TestOperator27Audit$'}
}
$binary = "$dir/measure-$Name" + $(if ($Phone) {'.test'} else {'.exe'})
$log = "$dir/$Name.txt"
$remote = '/data/local/tmp/kaiju-op27-' + [guid]::NewGuid().ToString('N')
$device = @()
if ($Serial) { $device = @('-s',$Serial) }
function Invoke-OperatorDevice {
    & $Adb @device @args
    if ($LASTEXITCODE) {throw "adb failed ($LASTEXITCODE)"}
}
function Get-OperatorConditions {
    Invoke-OperatorDevice shell getprop ro.product.model
    Invoke-OperatorDevice shell getprop ro.build.version.release
    Invoke-OperatorDevice shell dumpsys battery | Select-String '^\s*(level:|temperature:)' | ForEach-Object Line
    Invoke-OperatorDevice shell dumpsys thermalservice | Select-String 'Thermal Status' | ForEach-Object Line
}
$keys = 'GOOS','GOARCH','CGO_ENABLED','KAIJU_GI_GPU','KAIJU_GI_27','KAIJU_GI_27_MODES','KAIJU_GI_27_PILOT','KAIJU_GI_27_DEEP','KAIJU_GI_BENCH_GLB'
$saved = @{}
foreach ($key in $keys) {$saved[$key] = [Environment]::GetEnvironmentVariable($key)}
Push-Location "$PSScriptRoot/../src/integration_testing/gilab/meshgi"
try {
    if ($Phone) {
        $env:GOOS = 'android'
        $env:GOARCH = 'arm64'
        $env:CGO_ENABLED = '0'
    }
    if ($Suite -eq 'sharedimages') {
        if ($Phone) {throw 'Use desktop for image diagnostics'}
        $env:KAIJU_GI_GPU = $dir
        go test -c -o $binary .
    } elseif ($Suite -eq 'regionalimport') {
        if ($Phone) {throw 'Import on desktop'}
        $env:KAIJU_GI_GPU = $dir
        go test -tags gisplit -c -o $binary .
    } elseif ($Suite -eq 'regionalgpu') {
        if ($Phone) {throw 'Use gi-probe.ps1 for foreground Android GPU work'}
        $env:KAIJU_GI_GPU = $dir
        glslc --target-env=vulkan1.1 -O regional.comp -o "$dir/regional.spv"
        if ($LASTEXITCODE) {throw 'Failed to build the regional shader'}
        foreach ($i in 1..2) {
            glslc --target-env=vulkan1.1 -O "-DPASS=$i" regional.comp -o "$dir/regional$i.spv"
            if ($LASTEXITCODE) {throw 'Failed to build the staged regional shader'}
        }
        go test -tags gisplit -c -o $binary .
    } elseif ($Suite -eq 'sharedgpu') {
        if ($Phone) {throw 'Use gi-probe.ps1 for foreground Android GPU work'}
        $env:KAIJU_GI_GPU = $dir
        glslc --target-env=vulkan1.1 -O shared.comp -o "$dir/shared.spv"
        if ($LASTEXITCODE) {throw 'Failed to build the shared visibility shader'}
        go test -tags gisplit -c -o $binary .
    } elseif ($Suite -in 'areagpu','areaimages') {
        if ($Phone) {throw 'Use gi-probe.ps1 for foreground Android GPU work'}
        $env:KAIJU_GI_GPU = $dir
        if ($Suite -eq 'areagpu') {
            foreach ($i in 0..2) {
                glslc --target-env=vulkan1.1 -O "-DPASS=$i" area.comp -o "$dir/a$i.spv"
                if ($LASTEXITCODE) {throw 'Failed to build the area shader'}
            }
        }
        go test -tags gisplit -c -o $binary .
    } elseif ($Suite -eq 'pathgpu') {
        if ($Phone) {throw 'Use gi-probe.ps1 for foreground Android GPU work'}
        $env:KAIJU_GI_GPU = $dir
        glslc --target-env=vulkan1.1 -O path.comp -o "$dir/path.spv"
        if ($LASTEXITCODE) {throw 'Failed to build the path shader'}
        go test -tags gisplit -c -o $binary .
    } else {
        go test -c -o $binary .
    }
    if ($LASTEXITCODE) {throw 'Failed to build the operator tests'}
    if ($Phone) {
        Invoke-OperatorDevice shell mkdir $remote
        try {
            Invoke-OperatorDevice push $binary "$remote/bench"
            Invoke-OperatorDevice push $scene "$remote/gallery.glb"
            Invoke-OperatorDevice shell chmod 700 "$remote/bench"
            Get-OperatorConditions | Set-Content -Encoding ascii "$dir/$Name-device.txt"
            $vars = "KAIJU_GI_27_DEEP=1 KAIJU_GI_27=1 KAIJU_GI_27_MODES=$Modes KAIJU_GI_BENCH_GLB=$remote/gallery.glb GOMAXPROCS=4"
            Invoke-OperatorDevice shell "$vars $remote/bench -test.v -test.cpu=4 -test.run '$match' -test.timeout=45m" | Set-Content -Encoding ascii $log
            Get-OperatorConditions | Add-Content -Encoding ascii "$dir/$Name-device.txt"
        } finally {
            Invoke-OperatorDevice shell rm -f "$remote/bench" "$remote/gallery.glb"
            Invoke-OperatorDevice shell rmdir $remote
        }
    } else {
        $env:KAIJU_GI_27 = '1'
        $env:KAIJU_GI_27_MODES = $Modes
        $env:KAIJU_GI_27_PILOT = '0'
        $env:KAIJU_GI_27_DEEP = '1'
        $env:KAIJU_GI_BENCH_GLB = $scene
        & $binary '-test.v' '-test.cpu=4' '-test.run' $match '-test.timeout=45m' | Set-Content -Encoding ascii $log
        if ($LASTEXITCODE) {throw "Failed operator suite, see $log"}
    }
    if (!(Select-String -Path $log -Pattern '^PASS$' -Quiet)) {throw "Incomplete run in $log"}
    Write-Output $log
} finally {
    foreach ($key in $keys) { [Environment]::SetEnvironmentVariable($key,$saved[$key]) }
    Pop-Location
}
