# Afterlight desktop verification

The examples assume the default `.cache` directory. If you set
`KAIJU_ENGINE_CACHE`, substitute that directory for `.cache` in explicit
paths. The tools use it automatically for default inputs and outputs.
Keep required evidence outside volatile storage.

For the independent linear irradiance diagnostic, see [ideal chart interpolation](ideal/README.md). Run it separately from timing trials.

Run from the repository root with Python 3.11+ and Go. These commands read local capture files and use no game process or graphics device. Keep verification separate from timing trials.

```powershell
python -B tools/gi-production/verify/verify.py --temporal-only
python -B tools/gi-production/verify/verify.py
python -B tools/gi-production/verify/verify.py --tour
python -B tools/gi-production/verify/verify.py --candidate .cache/gi-candidate
```

The first command checks the synchronized donor audit and the EastPier motion case. The default adds original/disabled parity, masked controls, the return pose and idle diagonals. The last command adds all 36 blackout frames and hashes four 363-frame PNG sequences. Supply `--baseline DIR` and `--final DIR` to use different roots. Missing required files and failed control assertions return a nonzero exit. Motion and diagonal measurements are reported for review, so a zero exit alone does not establish visual quality.

## Regenerating the inputs

For the optional candidate comparison, use the original baseline and final roots below. Capture the new build in a third directory. At idle capture both receivers into `idle-{mode}-{receiver}` for off, lookup, shared and shared-indirect. For the vertex lattice also capture `tour-shared`, `tour-shared-indirect` and `vault-shared-indirect` with matching routes. The comparison checks disabled parity and the sealed interior. It reports all-frame RGB differences for visual review.

Use the [Afterlight build and isolated control instructions](../PLAY.md) with a single fixed authored game and its matching SDK. Prepare the controls from the same current release. Use the executable **inside each project's build directory beside its own game.dat**. Changing only the working directory can silently load the original archive. Keep the control manifest and check for fallback messages in the logs.

The baseline root defaults to `.cache/gi-images` and the final root to `.cache/gi-final`. Only the original arm uses the unmodified engine. The other baseline captures use the disabled current release. Set the following route, mode and output subdirectory for each launch. Expand brace groups once per listed mode, substituting that mode into the subdirectory.

| Root | Project | Route | Mode | Output |
| --- | --- | --- | --- | --- |
| baseline | gi-production | idle | original | idle-original |
| baseline | gi-live | idle, tour | off | idle-off, tour-off respectively |
| final | gi-live | idle | {live,indirect,shared,shared-indirect} | idle-{mode} |
| final | gi-live | vault | {indirect,shared-indirect} | vault-{mode} |
| final | gi-live | tour | {shared,shared-indirect} | tour-{mode} |
| final | gi-live | tour | {audit,live,indirect} | replay-{mode} |
| final | gi-controls/vault-off | vault | off | checked-vault-off-off |
| final | gi-controls/vault-open | vault | {indirect,shared-indirect} | checked-vault-open-{mode} |
| final | gi-controls/idle-black | idle | {indirect,shared-indirect} | checked-idle-black-{mode} |

Example for the audit row in a fresh final directory, after building the release as `build/measure.exe`. The capture process creates the run subdirectory. Use absolute paths and a fresh process per arm. Preserve stderr for the audit.

```powershell
$project = (Resolve-Path .cache/gi-live).Path
$final = (New-Item -ItemType Directory -Path .cache/gi-final -Force).FullName
if (Test-Path (Join-Path $final 'replay-audit')) { throw 'Choose a fresh run directory' }
$env:AFTERLIGHT_ROUTE = 'tour'
$env:AFTERLIGHT_MODE = 'audit'
$env:AFTERLIGHT_CAPTURE = Join-Path $final 'replay-audit'
$env:AFTERLIGHT_MEASURE = $null
$env:AFTERLIGHT_SUSTAIN = $null
Push-Location $project
try {
    & ./build/measure.exe 2> (Join-Path $final 'replay-audit.log')
    if ($LASTEXITCODE) { throw 'Afterlight capture failed' }
} finally {
    Pop-Location
    $env:AFTERLIGHT_ROUTE = $null
    $env:AFTERLIGHT_MODE = $null
    $env:AFTERLIGHT_CAPTURE = $null
}
```

Idle and vault use `012.png`. Tours use `010.png` through `372.png`. The synchronized audit must contain rows 3–372 with the render thread's update counter. During blackout the counter stays at 325 for frames 325–360. The script rejects stale or skipped samples and relative donor errors over 15% on any lit row. The renderer computes the absolute RGB residual summed across incident sites divided by same-direction exact-hit RGB energy. This measures the extra cost in accuracy from sharing. It does not measure integration error against independent light transport.

## Assumptions and interpretation

- All image values are 8-bit display codes from lossless, native 1280×720 desktop PNGs. Exact parity includes alpha. Full tour hash comparisons additionally require the same PNG encoder. Capture frame N represents simulation tick N−1. Timing and internal cache lifetime require separate evidence.
- The verifier reads the axis-aligned boxes from [gallery.py](../gallery.py) and independently traces pinhole rays. It assumes a 60° vertical field of view, −8° pitch, zero yaw at inspected poses, no jitter and the authored 360-tick camera path. Pixel centers require the same closest box throughout an 11×11 neighborhood. The opened partition keeps the same Control mask. The sealed receiver and blackout tolerate at most one code per RGB channel. Outside the receiver, the verifier reports brighter sealed pixels only if they also match the disabled output.
- Positive cases require mean red gain above two codes and more than 10% of interior pixels changing by over one code in any channel. The hidden donor control changes only Vermilion to black, retaining the visible Recess. Metal interiors must remain identical. The three idle diagonals compare the largest adjacent RGB step within one pixel of the projected edge against a line eight pixels left.
- The EastPier case is a known defect. Frame 101→102 moves the projection of (2.5, 2.7, −2.325) from (868,117) to (869,117). The verifier reports 3×3 means and independently projects a 250×200 grid on the upper face, discarding points within two pixels of either image boundary. The 42,000 remaining world samples may share pixels. The statistic is the largest absolute channel change at each sample with nearest-rank P95. The current exact composite has P95/max 1/1 and shared 3/5. Indirect alone measures 1/2 and 8/14 respectively. The aggregate donor test can pass despite this local step.
