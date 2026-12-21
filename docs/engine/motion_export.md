# Export Motion frames from Go

Use `kaijuengine.com/engine/motion/motionexport` to render a
[Motion canvas](motion.md) without opening a window. The exporter calls
`Canvas.PreviewInto` on the CPU, reusing one frame buffer. Set the canvas asset database with
`SetAssets` before exporting text or images. The export includes the canvas
alone. A scene behind a live overlay is outside the canvas.

This example writes a two-second, 60 fps clip and a matching transparent
still at frame 30. Pass an existing output directory to `Render`.

```go
package example

import (
    "context"
    "os"

    "kaijuengine.com/engine/motion"
    "kaijuengine.com/engine/motion/motionexport"
)

func Render(ctx context.Context, directory string) error {
    root, err := os.OpenRoot(directory)
    if err != nil {
        return err
    }
    defer root.Close()
    c := motion.New(640, 360)
    defer c.Close()
    c.Circle(520, 180, 54).Fill("#F56558").
        MoveFrom(-400, 0, 0, 2, motion.InOutCubic)
    clip := motionexport.Options{Width: 1280, Height: 720, FPS: 60, Frames: 120}
    if _, err := motionexport.Write(ctx, c, root, "transfer.mp4", clip); err != nil {
        return err
    }
    _, err = motionexport.Write(ctx, c, root, "transfer.png", motionexport.Options{
        Width: clip.Width, Height: clip.Height, Time: 30.0 / 60,
    })
    return err
}
```

## Choose an output

| Name | Result | Time options |
| --- | --- | --- |
| `transfer.png` | One transparent PNG | `Time` in seconds, default 0. Omit `FPS` and `Frames`. |
| `transfer` | New directory with `000000.png`, `000001.png`, … | `Time`, `FPS`, `Frames` |
| `transfer.mp4` | H.264 via libx264 | Same as sequence |
| `transfer.webm` | VP9 via libvpx-vp9 | Same as sequence |

Use 1–128 ASCII letters, digits, underscores or hyphens before the extension.
Names are relative to the open directory. Existing destinations are never
overwritten. Files are visible during export. Wait for `Write` to return
before consuming them. On cancellation or error the exporter removes the
files it created and reports cleanup failures. Use `Validate(name, options)`
to check the request without rendering.

Video needs FFmpeg with the selected encoder. Set
`KAIJU_FFMPEG` to the executable or add `ffmpeg` to PATH. Check with
`ffmpeg -encoders`. FFmpeg builds with the `fd` protocol can write seek
metadata directly. Older builds produce streaming WebM or fragmented MP4
and some players may omit the duration. Video uses opaque YUV 4:2:0
over black. Draw a background first for a different color. PNGs preserve
the canvas alpha and require no external tools.

## Frame selection and limits

For frame `i` starting at zero, time is `Time + float64(i)/float64(FPS)`.
Sampling is absolute, independent of the player, speed, loops and duration.
For one second at 30 fps, render 30 frames. The last frame samples 29/30 s.
To include the end pose, request an additional frame. Use fixed inputs
for procedural drawing and give the exporter exclusive use of the canvas.

Specify both output dimensions from 1 through 4096. Video requires even
dimensions. The logical canvas stays centered at its original aspect ratio.
A sequence or video accepts 1–36,000 frames at 1–240 fps and at most
2³³ output pixels in total. Split longer jobs at frame boundaries.
The exporter streams one raster at a time. Use a context with a deadline
to bound the run, including FFmpeg.

`WriteWithProgress` accepts a function that receives the number of PNGs
written or video frames sent to FFmpeg. Wait for a successful return before
consuming the result. See [background jobs](motion_automation.md#monitor-an-export)
and [reviewing encoded frames](motion_review.md) for MCP sessions.
