# Run from the checkout root. Outputs are written outside the repo by default.
[CmdletBinding()]
param([switch]$Android,[string]$Output="$env:TEMP/gi31",
      [string]$Adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe")
$ErrorActionPreference="Stop"
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$gallery=(Resolve-Path "$PSScriptRoot/../../docs/examples/velvet/Content/models/Nocturne.glb").Path
$keys='GOOS','GOARCH','CGO_ENABLED','GOMAXPROCS','KAIJU_TEST_VULKAN','KAIJU_GI30_GALLERY','KAIJU_GI31_REFERENCE','KAIJU_GI31_CPU','KAIJU_GI30_IMAGES'
$before=@{}
foreach($key in $keys){$before[$key]=[Environment]::GetEnvironmentVariable($key)}
$tests=@(
    @('trace31','./rendering/gi/trace','native','trace'),
    @('quality31','./integration_testing/gi30','native','quality'),
    @('cpu31','./integration_testing/gi31','native','cpu-native'),
    @('pure31','./integration_testing/gi31','purego','cpu-purego')
)
$testPattern='^TestHardware|^TestCPUVisibility|^TestCPUFallback|^TestPolicyBounds|^TestBounds$|^TestSession$'
Push-Location "$PSScriptRoot/../../src"
try{
    $env:GOMAXPROCS='4'
    $env:KAIJU_TEST_VULKAN='1'
    $env:KAIJU_GI30_GALLERY=$gallery
    $env:KAIJU_GI31_REFERENCE='1'
    $env:KAIJU_GI31_CPU='1'
    $env:KAIJU_GI30_IMAGES="$dir/quality"
    if($Android){
        $env:GOOS='android'
        $env:GOARCH='arm64'
        $env:CGO_ENABLED='0'
        $remote="/data/local/tmp/kaiju-gi31-$([guid]::NewGuid().ToString('N'))"
        & $Adb shell mkdir $remote
        if($LASTEXITCODE){throw 'Failed to create temporary device directory'}
        $created=$true
        & $Adb push $gallery "$remote/gallery.glb"
        if($LASTEXITCODE){throw 'Gallery upload failed'}
    }
    foreach($test in $tests){
        $name,$pkg,$tag,$label=$test
        if($Android){
            go test -c "-tags=$tag" -o "$dir/$name" $pkg
            if($LASTEXITCODE){throw "Build failed $name"}
            & $Adb push "$dir/$name" "$remote/$name"
            if($LASTEXITCODE){throw "Upload failed $name"}
            $log="$dir/$name.log"
            & $Adb shell "cd $remote && chmod 700 $name && GOMAXPROCS=4 KAIJU_TEST_VULKAN=1 KAIJU_GI31_REFERENCE=1 KAIJU_GI31_CPU=1 KAIJU_GI30_GALLERY=$remote/gallery.glb ./$name -test.v -test.run='$testPattern' -test.timeout=8m" > $log
        }else{
            $log="$dir/$label.log"
            go test -count=1 -v "-tags=$tag" -run $testPattern $pkg > $log
        }
        if($LASTEXITCODE -or !(Select-String -Quiet -LiteralPath $log -Pattern '^PASS$')){throw "Check $log"}
        Get-Content -LiteralPath $log -Tail 4
    }
}finally{
    if($created){
        & $Adb shell rm -f "$remote/quality31" "$remote/cpu31" "$remote/pure31" "$remote/trace31" "$remote/gallery.glb"
        & $Adb shell rmdir $remote
    }
    Pop-Location
    foreach($key in $keys){[Environment]::SetEnvironmentVariable($key,$before[$key])}
}
