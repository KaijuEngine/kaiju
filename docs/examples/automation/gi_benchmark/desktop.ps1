# Run on a project generated with setup.ps1, after building the game.
param(
    [Parameter(Mandatory)] [string] $Project,
    [Parameter(Mandatory)] [string[]] $Adapters,
    [ValidateSet('auto','immediate','vsync')] [string] $Presentation = 'auto'
)
$ErrorActionPreference = 'Stop'
$p = (Resolve-Path -LiteralPath $Project).Path
$settings = Get-Content -Raw -LiteralPath "$p/database/project.json" | ConvertFrom-Json
if ($settings.Android.ApplicationId -notmatch '^com\.kaijuengine\.giprobe\.benchmark\.[a-z][a-z0-9]+$') {
    throw 'Expected an isolated GI fixture'
}
$oldAdapter, $oldResults = $env:KAIJU_GPU_ID, $env:KAIJU_GI_RESULTS
$oldPresentation = $env:KAIJU_GI_PRESENT
try {
    $env:KAIJU_GI_PRESENT = $Presentation.ToLowerInvariant()
    foreach ($adapter in $Adapters) {
        if ($adapter -notmatch '^[0-9a-f]{4}:[0-9a-f]{4}$') { throw 'Specify vendor:device in hex' }
        $env:KAIJU_GPU_ID = $adapter
        $name = "measure-$($adapter.Replace(':','-'))-$(Get-Date -Format yyyyMMdd-HHmmss)"
        $dir = (New-Item -ItemType Directory -Path "$p/$name").FullName
        $env:KAIJU_GI_RESULTS = $dir
        $game = Start-Process -FilePath "$p/build/game.exe" -WorkingDirectory "$p/build" -PassThru -WindowStyle Hidden -RedirectStandardOutput "$dir/stdout.log" -RedirectStandardError "$dir/stderr.log"
        if (!$game.WaitForExit(900000)) { throw "Timed out on $adapter, check PID $($game.Id)" }
        if ($game.ExitCode -ne 0) { throw "Game exit $($game.ExitCode), see $dir" }
        # Older renderers continued updating after a device loss and could
        # write a successful report with implausibly high CPU-only FPS.
        if (Select-String -LiteralPath "$dir/stderr.log" -Quiet -Pattern 'VK_ERROR_DEVICE_LOST|"(result|code)"\s*:\s*-4\b') {
            throw "Vulkan device lost on $adapter, discard the run in $dir"
        }
        $r = Get-Content -Raw -LiteralPath "$dir/report.json" | ConvertFrom-Json
        if ($r.Adapter -ne $adapter) { throw "Wrong GPU selected, got $($r.Adapter)" }
        if ($r.Error) { throw $r.Error }
        if ($r.RequestedPresentation -ne $Presentation) { throw 'Rebuild the fixture with the current route component' }
        Write-Output "$($r.Device) $($r.Raster -join 'x') $($r.RequestedPresentation) $dir"
        $r.Runs | ForEach-Object {
            if ($_.CaptureError) { Write-Warning $_.CaptureError }
            if ($_.TimingError -or $_.TimestampFrames -ne $r.Frames) {
                throw "Incomplete GPU timings for $($_.Mode) run $($_.Iteration), see $dir"
            }
            [pscustomobject]@{
                Mode=$_.Mode; Run=$_.Iteration; Present=$_.Presentation; FPS=$_.FPS; WallP95=$_.WallMS.P95; CPU=$_.ProcessMSPerFrame
                GPU=$_.GPUMS.Median; GPUP95=$_.GPUMS.P95; ResidentGPU=$_.Probes.BufferBytes
                Live=$_.Probes.LiveLights; Baked=$_.Probes.BakedLights; Upload=$_.UploadPeakBytes
            }
        } | Format-Table
    }
} finally {
    $env:KAIJU_GPU_ID, $env:KAIJU_GI_RESULTS = $oldAdapter, $oldResults
    $env:KAIJU_GI_PRESENT = $oldPresentation
}
