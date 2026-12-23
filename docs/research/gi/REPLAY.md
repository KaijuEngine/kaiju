# Independent verification of Experiment 31

**In the moving room, every one of 120 desktop frames matched a fresh reset in both profiles.** Preserving more stationary samples cannot cure it. This test uses the old renderer only. See the [independent historical audit](HISTORICAL_AUDIT.md) for causes, controls and limits.

[Watch the paired replay](31-motion.mp4) at 30 recorded updates per second. Fast is on the left and Full on the right. Each half is 320×200. The light, camera, gem and geometry change for four seconds, then hold for 32 further updates. This is encoded renderer output, not capture of display cadence. Judge numeric comparisons on the original pixels before video compression.

## Checks on the db5510ed2 tree

- Recomputed the original summary with `python -B tools/gi31/summary.py "$env:TEMP/gi31" --sustained` while the logs were available. All 163 lines matched [results.txt](experiments/31/results.txt). This checks transcription and aggregation. No new 30-minute trial or new estimate of production frame cost.
- Reran [checks.ps1](../../../tools/gi31/checks.ps1) with separate fresh output directories, first desktop and then `-Android` on the physical SM-F936U1. Trace, quality, CPU and purego suites passed on each. The held pose named motion repeated Full 4.063 and Fast 7.958 first-update combined RGB mean absolute error on both. Fast matched 4.063 at the four-update checkpoint. Updates two and three were not scored. The fresh phone times through readback were 40.402 ms Full versus 153.661 ms Fast to reach that error. These are individual cumulative checks with geometry already submitted. Do not rank small timing differences.
- Inspected the original [Fast first](experiments/31/fast-motion-first.png), [Full first](experiments/31/full-motion-first.png) and [Fast held](experiments/31/fast-motion-held.png) frames. Mottling on the ceiling, rear wall and floor diminishes with accumulation. The [gallery](experiments/31/gallery.png) and [street](experiments/31/street.png) show coarse silhouettes, hard shadow edges and limited scene coverage. Indirect transport alone cannot repair raster resolution or direct shadow quality.

## New phase and reset control

A temporary Go overlay on desktop retains the 31 Vulkan kernels and the independent 30 CPU walks. Change the two reference strides from 10 to 9 to cover all pixel parities. Compare each continuous frame with the corresponding forced reset in a **separate** pass. Both gave 120/120 exact packed output matches. Pose 119 and the subsequent hold use identical simulation inputs. Time spent on reference walks and writing images is irrelevant here.

| Update index | Visible probes by phase | Fast error by phase | Full error by phase |
|---|---|---|---|
| 0 | 172 / 176 / 156 / 160 | 6.109 / 5.646 / 6.744 / 6.963 | 3.428 / 2.996 / 3.607 / 3.298 |
| 60 | 170 / 170 / 156 / 157 | 7.514 / 7.976 / 7.327 / 7.609 | 4.531 / 3.965 / 4.154 / 4.072 |
| 119 | 169 / 161 / 159 / 151 | 5.245 / 6.008 / 5.340 / 6.481 | 3.002 / 3.126 / 2.885 / 3.216 |
| 151 | 169 / 161 / 159 / 151 | 1.164 / 1.178 / 1.157 / 1.174 | 1.036 / 0.921 / 0.912 / 0.932 |

Phase = x parity + 2 × y parity. Error is combined mean absolute display-code error per channel (0–255). All sampled phases favored Full during movement. Different locations contribute to each column. This diagnostic does not estimate an unbiased population error or isolate temporal error. It is a single development room, a regular grid and a shared display transform. Keep the original tests unchanged and require independently sampled linear references on unseen motion sequences for qualification.

## Reproduce without modifying the checkout

From the root with Go and Vulkan on Windows, use a fresh temporary path. The overlay adds a test only for this invocation. The clip was encoded from the saved frames with FFmpeg. Check both 120/120 log lines explicitly. A passing Go invocation alone does not assert those counts.

```powershell
$dir="$env:TEMP/gi31-review-$([guid]::NewGuid().ToString('N'))"
New-Item -Type Directory -Force $dir | Out-Null
[IO.File]::WriteAllText("$dir/pivot_test.go",@'
package gi30

import (
    "fmt"
    "slices"
    "testing"
    "kaijuengine.com/integration_testing/gi29"
    "kaijuengine.com/matrix"
    "kaijuengine.com/rendering/gi/raster"
    "kaijuengine.com/rendering/gi/trace"
)

func TestPivotReplay(t *testing.T) {
    for _, name := range []string{"fast","full"} {
        scene := gi29.NewScene()
        err := trace.Execute(qW,qH,len(scene.Triangles),trace.Policy{Resident:true,Split:true,Sparse:name=="fast"},func(draw trace.Render) error {
            same := 0
            var moving [120][]uint32
            for k:=0;k<272;k++ {
                if k==152 {t.Logf("replaying reset control")}
                pose:=gi29.Start()
                f:=qF(min(k,119))
                if k>=152 { f=qF(k-152) }
                pose.Phase=f*.04
                pose.Yaw=8*matrix.Sin(f*.04)
                scene.Set(pose)
                eye,target:=pose.Camera()
                cam:=raster.Camera{Eye:eye,Target:target,FovY:gi29.FovY}
                render:=func(reset bool) []uint32 {
                    p,e:=draw(cam,scene.Triangles,scene.Lights,0,reset,trace.Options{})
                    if e!=nil {t.Fatal(e)}
                    return p
                }
                if k>=152 {
                    if slices.Equal(moving[k-152],render(true)) {same++}
                    continue
                }
                p:=slices.Clone(render(false))
                saveQuality(t,fmt.Sprintf("%s-%03d",name,k),p)
                if k<120 { moving[k]=p }
                if k==0||k==60||k==119||k==151 {
                    hits:=[4][]pathProbe{}
                    for _,h:=range newOracle(t,scene.Triangles,scene.Lights,cam).reference(){
                        phase:=(h.index%2)+2*((h.index/qW)%2)
                        hits[phase]=append(hits[phase],h)
                    }
                    for j,h:=range hits {t.Logf("%s k=%d phase=%d hits=%d MAE=%.3f",name,k,j,len(h),probeMAE(h,p,true))}
                }
            }
            t.Logf("%s moving frames equal to explicit reset = %d/120",name,same)
            return nil
        })
        if err!=nil {t.Fatal(err)}
    }
}
'@)
Push-Location src
$src=(Resolve-Path integration_testing/gi30/quality_test.go).Path
$text=[IO.File]::ReadAllText($src).Replace('y := 5; y < qH; y += 10','y := 5; y < qH; y += 9').Replace('x := 5; x < qW; x += 10','x := 5; x < qW; x += 9')
[IO.File]::WriteAllText("$dir/quality_test.go",$text)
$virtual=Join-Path (Split-Path $src) 'pivot_test.go'
$map=@{Replace=@{$src="$dir/quality_test.go";$virtual="$dir/pivot_test.go"}}
[IO.File]::WriteAllText("$dir/overlay.json",($map | ConvertTo-Json))
$env:GOMAXPROCS='4'
$env:KAIJU_TEST_VULKAN='1'
$env:KAIJU_GI30_IMAGES=$dir
go test -overlay "$dir/overlay.json" -count=1 -v -run '^TestPivotReplay$' ./integration_testing/gi30
Pop-Location
ffmpeg -nostdin -loglevel error -n -framerate 30 -i "$dir/fast-%03d.png" -framerate 30 -i "$dir/full-%03d.png" -filter_complex "hstack=inputs=2" -c:v libx264 -crf 12 -pix_fmt yuv420p -movflags +faststart "$dir/31-motion.mp4"
```
