# Disposable foreground benchmark. Requires Android SDK build-tools, JDK and glslc.
[CmdletBinding()]
param([string]$Adb='adb',[string]$Serial,[string]$Sdk="$env:LOCALAPPDATA/Android/Sdk",
    [string]$Output="$env:TEMP/kaiju-gi-response",[string]$Name='team',
    [string]$Modes='strata',[ValidateSet('sharedstream','regional','regionalverify','regionalgpu','regionalio','regionalcold','regionalaudit','regionaldisplay','regionalhybrid','sharedtier','sharedgpu','shared','sharedrepeat','sharedcost','sharedaudit','sharedmotion','sharedpages','sharedcut','areahidden','areamotion','areagpu','areatable','arearate','areacost','area','areaaudit','arearef','areachoice','budget','reuse','verify','pathdisplay','pathgpu','pathceiling','team','response','speed','raster','extra','rank','fixed','blind','stream')][string]$Suite='team')
$ErrorActionPreference='Stop'
if ($Modes -notmatch '^[a-z0-9]+(,[a-z0-9]+)*$' -or $Name -notmatch '^[a-zA-Z0-9_-]+$') {throw 'Invalid mode or name'}
$tests=switch($Suite){
    'sharedstream' {'^TestSharedStream$'}
    'sharedtier' {'^TestSharedTierDemand$'}
    'regional' {'^TestRegional$'}
    'regionalverify' {'^TestRegionalVerify$'}
    'regionalgpu' {'^TestRegionalGPU$'}
    'regionalcold' {'^TestRegionalIOCold$'}
    'regionalio' {'^TestRegionalIO$'}
    'regionalaudit' {'^TestRegionalAudit$'}
    'regionaldisplay' {'^TestRegionalDisplay$'}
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
    'pathdisplay' {'^TestPathDisplay$'}
    'pathgpu' {'^TestPathGPU$'}
    'pathceiling' {'^TestPathCeiling$'}
    team {'^TestSplitGPU$'}
    response {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst|TestSplitBlind|TestSplitTerms|TestResponseBlind)$'}
    speed {'^TestOperator27Driver$'}
    raster {'^TestResponseRaster$'}
    rank {'^TestResponseRank$'}
    fixed {'^(TestOperator27(Gallery|Audit|Driver)|TestHeldOutFirst)$'}
    blind {'^TestSplitBlind$'}
    stream {'^TestResponseStream$'}
    extra {'^TestResponseBlind$'}
}
$device=@()
if($Serial){$device=@('-s',$Serial)}
function Invoke-ProbeCommand {
    $exe,$params=$args
    & $exe @params
    if($LASTEXITCODE){throw "$exe failed ($LASTEXITCODE)"}
}
function Invoke-ProbeDevice {
    & $Adb @device @args
    if($LASTEXITCODE){throw "adb failed ($LASTEXITCODE)"}
}
function Get-ProbeStatus {
    Invoke-ProbeDevice shell getprop ro.product.model
    Invoke-ProbeDevice shell getprop ro.build.version.release
    Invoke-ProbeDevice shell dumpsys battery | Select-String '^\s*(level:|temperature:)' | ForEach-Object Line
    Invoke-ProbeDevice shell dumpsys thermalservice | Select-String 'Thermal Status' | ForEach-Object Line
    Invoke-ProbeDevice shell dumpsys power | Select-String 'mWakefulness=' | ForEach-Object Line
}
$pkg='org.kaiju.giprobe'
if(Invoke-ProbeDevice shell pm list packages $pkg){throw "Package exists. Refusing to replace it."}
$bt="$Sdk/build-tools/36.0.0"
$jar="$Sdk/platforms/android-37.0/android.jar"
$homeDir=(New-Item -ItemType Directory -Force "$Output/android/$Name").FullName
$work=New-Item -ItemType Directory "$homeDir/build-$([guid]::NewGuid().ToString('N'))"
$lab=(Resolve-Path "$PSScriptRoot/../src/integration_testing/gilab/meshgi").Path
$scene=(Resolve-Path "$PSScriptRoot/../docs/examples/velvet/Content/models/Nocturne.glb").Path
Push-Location $work.FullName
try {
    New-Item -ItemType Directory -Path assets/inputs,lib/arm64-v8a,classes,res/values | Out-Null
    Copy-Item -LiteralPath $scene -Destination assets/inputs/gallery.glb
    if($Suite -eq 'regionaldisplay'){
        Copy-Item -LiteralPath "$Output/desktop/regional.bin" -Destination assets/inputs/regional.bin
    }
    if($Suite -eq 'regionalgpu'){
        Invoke-ProbeCommand glslc --target-env=vulkan1.1 -O "$lab/regional.comp" -o assets/inputs/regional.spv
        foreach($i in 1..2){
            Invoke-ProbeCommand glslc --target-env=vulkan1.1 -O "-DPASS=$i" "$lab/regional.comp" -o "assets/inputs/regional$i.spv"
        }
    }
    if($Suite -eq 'sharedgpu'){
        Invoke-ProbeCommand glslc --target-env=vulkan1.1 -O "$lab/shared.comp" -o assets/inputs/shared.spv
    }
    if($Suite -eq 'areagpu'){
        foreach($i in 0..2){
            Invoke-ProbeCommand glslc --target-env=vulkan1.1 -O "-DPASS=$i" "$lab/area.comp" -o "assets/inputs/a$i.spv"
        }
    }
    if($Suite -eq 'pathgpu'){
        Invoke-ProbeCommand glslc --target-env=vulkan1.1 -O "$lab/path.comp" -o assets/inputs/path.spv
    }
    if($Suite -eq 'team'){
        foreach($i in 0..7){
            Invoke-ProbeCommand glslc -DTEAM=1 --target-env=vulkan1.1 -O "-DPASS=$i" "$lab/split.comp" -o "assets/inputs/p$i.spv"
        }
    }
    $binary="$PWD/lib/arm64-v8a/libprobe.so"
    $os,$arch,$cgo=$env:GOOS,$env:GOARCH,$env:CGO_ENABLED
    Push-Location $lab
    try {
        $env:GOOS='android'
        $env:GOARCH='arm64'
        $env:CGO_ENABLED='0'
        Invoke-ProbeCommand go test -tags gisplit -c -o $binary .
    } finally {
        $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$os,$arch,$cgo
        Pop-Location
    }
    "<resources><string name='tests'>$tests</string><string name='modes'>$Modes</string></resources>" | Set-Content -Encoding ascii res/values/config.xml
    Invoke-ProbeCommand "$bt/aapt2.exe" compile --dir res -o res.zip
    Invoke-ProbeCommand "$bt/aapt2.exe" link -I $jar --manifest "$PSScriptRoot/gi-probe/AndroidManifest.xml" -A assets/inputs --java . -o raw.apk res.zip
    $javaFiles=@(Get-ChildItem "$PSScriptRoot/gi-probe/*.java" | ForEach-Object FullName)
    Invoke-ProbeCommand javac --release 11 -classpath $jar -d classes org/kaiju/giprobe/R.java @javaFiles
    $classFiles=@(Get-ChildItem -Recurse classes -Filter *.class | ForEach-Object FullName)
    Invoke-ProbeCommand "$bt/d8.bat" --min-api 29 --lib $jar --output . @classFiles
    Invoke-ProbeCommand jar uf raw.apk classes.dex lib/arm64-v8a/libprobe.so
    Invoke-ProbeCommand "$bt/zipalign.exe" -f 4 raw.apk unsigned.apk
    Invoke-ProbeCommand keytool -genkeypair -alias probe -storepass temporary -keypass temporary -keystore probe.p12 -keyalg RSA -validity 2 -dname CN=KaijuProbe
    Invoke-ProbeCommand "$bt/apksigner.bat" sign --ks probe.p12 --ks-pass pass:temporary --out probe.apk unsigned.apk
    Get-ProbeStatus | Set-Content -Encoding ascii "$homeDir/device.txt"
    Invoke-ProbeDevice install -t probe.apk
    try {
        Invoke-ProbeDevice shell am start -W -n "$pkg/.Probe"
        $deadline=(Get-Date).AddMinutes(46)
        do {
            Start-Sleep -Seconds 3
            if((Get-Date) -gt $deadline){throw 'Foreground timeout'}
            $files=Invoke-ProbeDevice shell run-as $pkg ls files
            if($files -notcontains 'done' -and !(Invoke-ProbeDevice shell "pidof $pkg || true")){throw 'Probe exited early'}
        } until($files -contains 'done')
        Invoke-ProbeDevice shell run-as $pkg cat files/log.txt | Set-Content -Encoding ascii "$homeDir/log.txt"
        foreach($file in $files){
            if($file -match '^[a-z0-9_-]+\.png$'){
                $data=Invoke-ProbeDevice shell run-as $pkg base64 "files/$file"
                [IO.File]::WriteAllBytes("$homeDir/$file",[Convert]::FromBase64String(($data -join '')))
            }
        }
        Get-ProbeStatus | Add-Content -Encoding ascii "$homeDir/device.txt"
        Get-Content "$homeDir/log.txt" -Tail 6
        if(!(Select-String -Path "$homeDir/log.txt" -Pattern '^FOREGROUND,true,' -Quiet)){throw 'Check focus or child failure'}
        $report=Get-Content "$homeDir/log.txt"
        $report[0..([array]::LastIndexOf($report,'PASS'))] | Set-Content -Encoding ascii "$Output/android/$Name.txt"
        if((Get-Content "$homeDir/log.txt" -Tail 1) -ne 'COMPLETE'){throw 'Incomplete probe'}
    } finally {
        Invoke-ProbeDevice uninstall $pkg
    }
} finally {
    Pop-Location
}
