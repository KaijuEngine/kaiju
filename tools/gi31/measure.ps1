# Measure the installed Kaiju GI 31 Activity. Run once per data file.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Log,
    [string]$Adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe",
    [ValidateSet('fast','full','mapped','base','staged','direct')][string]$Profile='fast',
    [ValidateRange(0,1800)][int]$Seconds=0,
    [switch]$Legacy,
    [switch]$Attach
)
$ErrorActionPreference='Stop'
if(Test-Path -LiteralPath $Log){throw "Output already exists: $Log"}
$legacyValue=$Legacy.IsPresent.ToString().ToLowerInvariant()
if(!$Attach){
    & $Adb shell am start -S -W -n org.kaiju.gi31/.Demo --es profile $Profile --ez benchmark true --ei seconds $Seconds --ez legacy $legacyValue
    if($LASTEXITCODE){throw 'Launch failed'}
}
$processId=(& $Adb shell pidof org.kaiju.gi31).Trim()
if($processId -notmatch '^\d+$'){throw 'No Activity process'}
$end=(Get-Date).AddSeconds($Seconds+360)
$grace=$Seconds
$seen=[Collections.Generic.HashSet[string]]::new()
do{
    Start-Sleep -Seconds 5
    $lines=& $Adb logcat --pid=$processId -d -s KaijuGI:I
    if($LASTEXITCODE){throw 'Capture failed'}
    # Retain each logcat record once across ring buffer rotation.
    $lines | ForEach-Object {
        if($seen.Add($_)){
            Add-Content -LiteralPath $Log -Value $_ -Encoding UTF8
            if($_ -match 'benchmark interrupted' -and !$Attach -and $grace -gt 0 -and
               (Select-String -Quiet -LiteralPath $Log -Pattern 'sustain bin=')){
                # Allow one restart after a foreground interruption.
                $end=$end.AddSeconds($grace)
                $grace=0
            }
        }
    }
    if($Seconds -gt 0){
        $skin=& $Adb shell dumpsys thermalservice | Select-String 'mName=SKIN,' | Select-Object -First 1
        $child=& $Adb shell ps -A | Select-String "\s$processId\s+\d+\s+\d+.*libgi31.so$" | Select-Object -First 1
        Add-Content -LiteralPath "$Log.sensors" -Value "$(Get-Date -Format o) $skin $child" -Encoding UTF8
    }
    if((Get-Date) -gt $end -or ($lines -match 'Renderer stopped|benchmark stopped')){
        throw "Benchmark failed. Check $Log"
    }
}until($lines -match 'benchmark complete')
Get-Content -LiteralPath $Log -Tail 4
