# HTML and CSS conformance tests

Run these commands from `src` with the editor's Go and Vulkan build prerequisites, Node 24 and a local Edge or Chromium executable. The driver defaults to Edge on Windows. Pass `--browser <path>` to the reference command to select another executable. The driver uses a temporary profile, serves local fixtures on loopback, and blocks external page requests.

Output defaults to `../.cache/uiconform/nes`. Setting `KAIJU_ENGINE_CACHE`
changes the default to `<cache root>/uiconform/nes`. An explicit `--out`
overrides either default.

## Compare the engine with a browser

```powershell
go run ./tools/uiconform reference --record --suite all
go run ./tools/uiconform build
go run ./tools/uiconform capture --suite all
go run ./tools/uiconform compare --pair --suite all
```

The last command exits nonzero if any comparison fails. Open `index.html` in the output directory to inspect the images, overlay, pixel differences and per-element measurements. The last invocation writes the summary in `run.json`. Use the same `--out` directory for all four steps. Use a separate directory for comparisons you want to keep.

To inspect one fixture, add `--case buttons-default` to the reference, capture and compare commands. The default suite is the NES gallery. A manifest path relative to `src` also works.

| Manifest under integration_testing/html | Cases | Coverage |
| --- | ---: | --- |
| nes/manifest.json | 71 | Controls, focus, pseudo-elements, scrolling, CSS painting and responsive layout |
| css-motion.json | 3 | Explicit animation clocks |
| formant.json | 20 | Layout, breakpoint and interaction scenarios |
| night_shift.json | 15 | Dialogs, keyboard navigation and resizing |
| tide_station.json | 2 | Desktop and mobile layouts |

The gallery uses a pinned, test-only subset of NES.css in `engine/ui/markup/css/testdata`. It omits the original icon artwork and uses a geometric grid to exercise the 401-shadow workload. The icon and character case IDs are retained for compatibility. They exercise original geometric patterns, scrolling and stepped animation. The checkerboard, fonts and font licenses are local test assets.

## Interpret a comparison

- `MATCH` means the two recorded frames and checked measurements agree. It does not approve the browser candidate.
- `RED` identifies differences or invalid evidence. Check `cases/<id>/metrics-diff.json`, including the CSS rectangle deltas, computed styles and control states. Pixel comparison is exact. The geometry tolerance is 0.5 CSS pixels. Rasterization differences alone can cause a failure.
- `ERROR` or `BLOCKED` during capture means the test could not produce valid evidence. Inspect the case logs. A failed capture is never a match.

The native runner uses the editor integration test and Vulkan framebuffer. It waits for two unchanged document snapshots after frame submission, freezes CSS animation time at fixture timestamps, and checks physical image size against the requested CSS viewport and device pixel ratio. Only the conformance build allows oversized Windows test viewports. Images are never resized for comparison. OS cursors and native popups require separate inspection.

## Baselines and diagnostics

`reference --record` creates unapproved candidates. After visually reviewing one, use `reference --approve --case <id> --candidate <pngSHA256>` with the same manifest and output directory. This writes a baseline beside the manifest. Approval is separate from capture. Use `compare` without `--pair` for approved comparisons, or `run` to rebuild, capture and compare against recorded references. Only approved matches receive `PASS`.

`audit` traces declarations for the default stylesheet suite. It returns nonzero while coverage or approval is outstanding. `bench` reports document counts and frames to readiness. Run `build` again after changing source, shaders, fonts or fixtures.

## Test the harness

```powershell
go test -tags="debug,editor,filedrop,rawsrc" ./engine/ui/... ./integration_testing/... ./tools/uiconform
node --test tools/uiconform/*.test.mjs

# After a recorded build, also run the live geometry and repeatability checks.
$cacheRoot = if ($env:KAIJU_ENGINE_CACHE) { $env:KAIJU_ENGINE_CACHE } else { '../.cache' }
$env:NES_INTEGRATION_OUT = (Resolve-Path -LiteralPath (Join-Path $cacheRoot 'uiconform/nes')).Path
go test -count=1 ./tools/uiconform -run 'TestNES(NativeButtonsGeometry|CaptureDeterministicTwice)'
```
