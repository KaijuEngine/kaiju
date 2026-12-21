# Review exported Motion videos through MCP

After a [Motion export](motion_automation.md) completes, check the encoded
file in the same project. These operations work in a fresh read-only session
and leave the drawing and playhead unchanged. For a draft use capture target
`motion`. For the exported frames use `motion_review`.

## Find a composition or export

Inspect `motion.list` with optional `offset` (default 0) and `limit` (default
100, maximum 256). The response contains `total` and a sorted page of
`items`. Each item has a project-relative `path`, a `name` to use in the API,
and a `kind` of `composition`, `png`, `sequence`, `mp4` or `webm`. Regular
files include `bytes`. Discovery checks filenames and looks for the first
numbered PNG in each sequence. A file can appear while an export is still
running. Wait for completion before probing or capturing it.

```lua
local m = kaiju.motion
local page = m.list()
for _, item in ipairs(page.items) do
    if item.kind == "composition" then
        return m.open{name=item.name}
    end
end
```

## Verify the video

Inspect `motion.probe` with `{"name":"Intro.mp4"}` or send the following
Lua through `execute`. For a completed 60-frame export at 30 fps, check
both the decoded count and the frame rate.

```lua
local video = kaiju.motion.probe{name="Intro.mp4"}
assert(video.frames == 60 and video.fps == 30)
return video
```

The report includes `name`, `path`, `codec`, `width`, `height`, `fps`,
`frames`, `bytes` and `duration` in seconds. Duration is the decoded frame
count divided by the constant frame rate. Review supports Kaiju's H.264
MP4 and VP9 WebM exports under the project’s `Motion/` directory. Install
FFprobe and FFmpeg on PATH or set `KAIJU_FFPROBE` and `KAIJU_FFMPEG`.
Each subprocess has a 30-second deadline and obeys cancellation. Probing
decodes the entire stream, so long exports can hit this limit.

## Inspect frames

Send this to `capture` to compare the beginning, midpoint and last frame.

```json
{"target":"motion_review","name":"Intro.mp4","times":[0,1,1.9666666666666666],"width":1152,"height":216,"columns":3}
```

Request a single frame at native size with
`{"target":"motion_review","name":"Intro.mp4","time":1}`. A missing time
defaults to zero. Times are relative to the start of the output file, even
when the composition export started later. The returned `frame` index starts
at zero and `time` is the actual start of that frame. For a sheet the values
are in `frames` in request order. Request up to 16 times. Dimensions apply to
the entire PNG. Letterboxing preserves the video aspect ratio.

To inspect frame `i`, use `i / fps`. The last valid frame begins at
`(frames - 1) / fps`. A time at or after `duration` is outside the file.
