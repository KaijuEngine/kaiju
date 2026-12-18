# Working with large 2D assets

In [Sprite Studio](sprite_studio.md), scroll the region list or enter a one-based region number between the two page buttons. Drag a region into the animation strip as usual. In [Paint Tiles](tile_painting.md), scroll to a tile, choose **Edit tile**, then use **Return** to restore the brush and palette position.

Above 64 entries, both lists reuse rows around the visible area. Stage maps each visible tile to its source rectangle on a shared sheet. Scrolling the palette requires no new PNGs or texture uploads. The pool can grow when more entries fit in the viewport.

## Editing while work is pending

Large bounded paint operations run on a copy of the layer. The worker prepares cell data, packed chunks, bounds and the undo entry. Stage keeps displaying the last committed layer. You can scroll the palette while the fill runs. New strokes wait until the job ends. Press **Escape** to leave painting and discard the result. Changing the target layer or its grid also invalidates pending changes. Save after the pending message disappears.

This path covers Rect, Clear, Fill, Replace, Pattern, Scatter and Ellipse when the requested area exceeds 4,096 cells or the layer has more than 16,384 cells. Contiguous runs of equal before and after poses share a single history entry per span. Irregular patches keep individual cell changes.

In **Sprite Studio → Import**, PSD, Aseprite JSON and lists of 16 or more images get a background preview. Review the changes with **Previous** and **Next**. **Cancel** discards the result. Changing the request requires a new preview. **Apply** checks the source revision again before writing. Applying an import, undoing a fill and opening or saving a document still use the editor thread. Large visible mesh builds and collision rebuilds can add to the commit time.

## Reproduce the measurements

From the repository root in PowerShell, build a debug editor and generate the Tiles fixture. The scene test prints an absolute evidence directory. Use its `Tiles` subdirectory in the second block.

```powershell
Push-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-scale.exe ./
$env:KAIJU_SCENE2D_EDITOR = (Resolve-Path ../kaiju-scale.exe).Path
go test -tags="debug,editor,filedrop,rawsrc" -count=1 -v -run '^TestScene2D$/^Tiles$' ./integration_testing
go test -tags="debug,editor,filedrop,rawsrc" -count=1 -bench 'BenchmarkTileFillHistory|BenchmarkColdTileEdits' -benchmem ./editor/editor_workspace/stage_workspace ./engine_entity_data/engine_entity_data_tilemap
Pop-Location
```

```powershell
$env:KAIJU_SCENE2D_PROJECT = (Resolve-Path .cache/scene2d-EXAMPLE/Tiles).Path
.\kaiju-scale.exe -integrationtest=editor-scale
.\kaiju-scale.exe -integrationtest=tile-streaming
```

`editor-scale` validates a private project copy before and after editing. It expands three source tiles into 4,096 distinct tile and region IDs on one sheet, selects the last tile with mouse events, visits Sprite Studio five times and tests scrolling during fill and reimport. It reads the saved artwork back after changing and restoring the first frame, including its stable ID. Inspect `.cache/editor-scale-palette.png`, `.cache/editor-scale-tail.png` and `.cache/editor-scale-regions.png`. The separate streaming run checks rendered pixels after moving the camera across distant edits.

## Reference run

Windows amd64, Ryzen 9 7900X, Vulkan, debug editor at 1280 × 720. These are observations from one run. Source pixel count, visible chunks, collision shapes and system load can change the timings.

| Operation | Observed result |
| --- | --- |
| Saved and reopened 4,096 regions and 4,096 tiles | 35.12 ms save, 18.89 ms load |
| Mounted and scrolled the tile palette | 29.90 ms mount, 45–56 pooled cards, 18.2 µs to request the jump |
| Selected a recycled region | 142 µs, 30–33 pooled rows |
| Five Stage → Sprite → Stage trips | 17.79–32.33 ms to open, 37.07–40.22 ms to return |
| CPU command recording across eight frames each | Stage mean 1.243 ms, peak 3.330 ms. With palette mean 0.990 ms, peak 1.263 ms |
| Painted a 256 × 256 offscreen rectangle | 32 µs to enqueue, 45.46 ms through commit across 28 frames, longest frame interval 3.62 ms |
| Streamed backing store during fill | 4 → 68 chunks, 4 resident throughout, zero rebuilt meshes |
| Undo | 35.84 ms. Changes for 65,536 identical transitions occupy 26,624 bytes in 256 spans versus 6,291,456 bytes individually |
| Imported 1,024 Aseprite frames | Preview observed ready at 30.07 ms, apply 23.42 ms |
| Changed and restored one imported frame | Preview observed ready at 14.16–16.31 ms over 4–5 frames, apply 28.54–35.18 ms |

Open, return and selection measure the editor handlers. Recording measures CPU command generation. Neither includes time until the monitor displays a frame. Artwork polling starts after four frames to exercise simultaneous scrolling. The test verifies state, counts and cancellation without imposing hardware-specific timing assertions.

The [259-chunk streaming baseline](tile_streaming.md) retained the same three initial meshes, rebuilt two on a boundary edit and loaded one at the distant edit. The cold two-cell benchmark previously measured 59 µs within a chunk and 116 µs across the edge. Profiling identified repeated bounds work. For identical tile poses on a linear projected row, only the endpoints can extend its bounds. Alternating columns still test every cell. The new run measured 14.82 µs within a chunk and 19.24 µs across the edge. Temporary allocations increased from 9,304 to 9,328 bytes and from 17,776 to 17,824 bytes respectively. Packed storage stayed at 16,384 bytes for 2,048 cells.
