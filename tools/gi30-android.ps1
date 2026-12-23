# Build a locally signed ARM64 demo. Requires Go, JDK, Android SDK and build-tools.
# Install is opt-in. Reuse the development key in Output to update an existing install.
[CmdletBinding()]
param(
    [switch]$Install,
    [string]$Serial,
    [string]$Sdk="$env:LOCALAPPDATA/Android/Sdk",
    [string]$Platform='android-37.0',
    [string]$BuildTools='36.0.0',
    [string]$Output="$env:TEMP/gi30"
)
$ErrorActionPreference='Stop'

function Invoke-GIDemoCommand {
    $exe,$params=$args
    & $exe @params
    if($LASTEXITCODE){throw "$exe failed ($LASTEXITCODE)"}
}

$bt="$Sdk/build-tools/$BuildTools"
$jar="$Sdk/platforms/$Platform/android.jar"
$dir=(New-Item -ItemType Directory -Force $Output).FullName
$work=New-Item -ItemType Directory "$dir/app-$([guid]::NewGuid().ToString('N'))"
$key="$dir/gi30-debug.p12"
$apk="$dir/kaiju-gi30.apk"
$binary='lib/arm64-v8a/libgi30.so'
Push-Location $work.FullName
try {
    New-Item -ItemType Directory -Path lib/arm64-v8a,classes,assets | Out-Null
    Copy-Item -LiteralPath "$PSScriptRoot/../docs/examples/velvet/Content/models/Nocturne.glb" -Destination assets/Nocturne.glb
    $os,$arch,$cgo=$env:GOOS,$env:GOARCH,$env:CGO_ENABLED
    Push-Location "$PSScriptRoot/../src"
    try {
        $env:GOOS='android'
        $env:GOARCH='arm64'
        $env:CGO_ENABLED='0'
        Invoke-GIDemoCommand go build -trimpath -o "$($work.FullName)/$binary" ./integration_testing/gi30/cmd
    } finally {
        $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$os,$arch,$cgo
        Pop-Location
    }
    Invoke-GIDemoCommand "$bt/aapt2.exe" link -I $jar --manifest "$PSScriptRoot/gi30/AndroidManifest.xml" -o raw.apk
    Invoke-GIDemoCommand javac --release 11 -encoding UTF-8 -classpath $jar -d classes "$PSScriptRoot/gi30/Demo.java"
    $classFiles=@(Get-ChildItem -Recurse classes -Filter *.class | ForEach-Object FullName)
    Invoke-GIDemoCommand "$bt/d8.bat" --min-api 29 --lib $jar --output . @classFiles
    Invoke-GIDemoCommand jar uf raw.apk classes.dex $binary assets/Nocturne.glb
    Invoke-GIDemoCommand "$bt/zipalign.exe" -f 4 raw.apk unsigned.apk
    if (!(Test-Path -LiteralPath $key)) {
        Invoke-GIDemoCommand keytool -genkeypair -alias demo -storepass android -keypass android -keystore $key -keyalg RSA -validity 3650 -dname CN=KaijuGI30Debug
    }
    Invoke-GIDemoCommand "$bt/apksigner.bat" sign --ks $key --ks-pass pass:android --out demo.apk unsigned.apk
    Invoke-GIDemoCommand "$bt/apksigner.bat" verify demo.apk
    Copy-Item -LiteralPath demo.apk -Destination $apk -Force
    Write-Output $apk
} finally {
    Pop-Location
}
if ($Install) {
    $device=@()
    if ($Serial) { $device=@('-s',$Serial) }
    Invoke-GIDemoCommand "$Sdk/platform-tools/adb.exe" @device install -r $apk
    Invoke-GIDemoCommand "$Sdk/platform-tools/adb.exe" @device shell am start -W -n org.kaiju.gi30/.Demo
}
