// Copyright (c) 2015-present Brent Farris. MIT License.
package compression

import (
	"bytes"
	"context"
	"kaijuengine.com/rendering/textures"
	"os"
	"os/exec"
	"time"
)

func webTool() string {
	tool := os.Getenv("KAIJU_FFMPEG")
	if tool == "" {
		tool = "ffmpeg"
	}
	name, _ := exec.LookPath(tool)
	return name
}

// Return nil to retain the original. Never quantize 16-bit sources or
// change grayscale storage. Verify straight RGBA including RGB at alpha zero
// because material data maps can use all four channels independently.
func SmallerWebTexture(parent context.Context, exe string, raw []byte, mask bool) []byte {
	if len(raw) < 1024 || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) || raw[24] != 8 {
		return nil
	}
	if mask && raw[25] != 0 || !mask && raw[25] != 2 && raw[25] != 6 {
		return nil
	}
	before, err := textures.ReadDataPNG(raw)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-nostdin", "-loglevel", "error", "-threads", "1", "-filter_threads", "1",
		"-f", "image2pipe", "-c:v", "png", "-i", "pipe:0", "-frames:v", "1",
		"-pix_fmt", "bgra", "-c:v", "libwebp", "-lossless", "1", "-f", "webp", "pipe:1")
	hideEncoderWindow(cmd)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil || len(out) >= len(raw) || len(out) < 16 || string(out[12:16]) != "VP8L" {
		return nil
	}
	after, err := textures.ReadDataPNG(out)
	if err != nil || before.Width != after.Width || before.Height != after.Height || !bytes.Equal(before.Mem, after.Mem) {
		return nil
	}
	return out
}
