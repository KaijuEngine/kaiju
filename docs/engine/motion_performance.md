# Motion rendering performance

Build a [Motion canvas](motion.md) once. Use `DrawAt` on the host thread
or `PreviewAt` for a standalone image. Both sample tracks while compiling
visible shapes. `AtTime` and procedural callbacks need an independent,
editable pose and still allocate that pose. Call `Close` when finished.

For a custom encoder, allocate one `image.NewRGBA(image.Rect(0, 0, w, h))`
and call `c.PreviewInto(ctx, dst, start + float64(i)/fps)` for each frame.
Finish consuming the pixels before drawing again. Discard a frame on
error. The image uses premultiplied alpha. The [export package](motion_export.md)
handles sampling and encoding for standard formats.

The CPU rasterizer assigns disjoint rows to up to 16 workers, capped by
`GOMAXPROCS` and image size. Each worker paints the same ordered triangles
in absolute pixel coordinates. The whole image shares the limit of
100 million triangle bounding-box pixels. Large overlapping fills, diagonal
lines and broad glows can exhaust this budget. Reduce overdraw or output
size if a capture hits the limit. Keep calls on a single canvas sequential.

On the GPU, consecutive triangles using the same texture and blend mode
share a batch of up to 2,048 triangles. Group compatible shapes where
paint order allows. An unchanged batch skips its vertex upload.

## Measure locally

From `src`, run the following commands in PowerShell.

```powershell
$env:CGO_ENABLED = "0"
go test -count=2 -cpu 1,4,24 ./engine/motion
go test -run '^$' -bench 'AnimatedGrid|PreviewAt|PreviewInto|GPUPack' -benchmem -benchtime=2s ./engine/motion
```

Example run on Windows amd64, Ryzen 9 7900X, Go 1.27, 24 logical CPUs.
Each row measures the indicated step after warm-up. GPU submission,
encoding and disk writes are outside the measurements.

| Work per iteration | Time | Allocated bytes |
| --- | ---: | ---: |
| Sample and compile 4,096 animated circles | 1.87 ms | 0 |
| Pack a changing 2,048-triangle GPU batch | 126 µs | 0 |
| Render a 1280 × 720 chart with `PreviewAt` | 17.7 ms | 3,693,562 |
| Render the same chart with `PreviewInto` | 16.8 ms | 4,815 |

The [benchmarks and stress tests](../../src/engine/motion/performance_test.go)
exercise a gradient chart, staggered bars, a curve reveal and a glowing
marker. They check byte equality against serial rendering at uneven row
boundaries and verify that replaying the grid skips all four batch uploads.
Timings vary with composition, hardware and concurrent load.
