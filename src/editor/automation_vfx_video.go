package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"os/exec"
	"strconv"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
)

// The CLI owns the encoder and output file. Neither a Lua program nor a
// connected editor can choose an executable or write a path on the client.
type effectClip struct {
	width, height, frames, fps int
	start                      float64
	path, source               string
}

func (c effectClip) export(ctx context.Context, h mcp.Handler) (err error) {
	if c.frames < 1 || c.frames > 300 || c.fps < 1 || c.fps > 60 || c.start+float64(c.frames-1)/float64(c.fps) > 120 {
		return errors.New("use 1..300 frames at 1..60 fps within the first 120 seconds")
	}
	if c.width < 2 || c.height < 2 || c.width > 2048 || c.height > 2048 || c.width%2 != 0 || c.height%2 != 0 {
		return errors.New("VFX clips require even dimensions from 2 to 2048")
	}
	exe := os.Getenv("KAIJU_FFMPEG")
	if exe == "" {
		exe = "ffmpeg"
	}
	cmd := exec.CommandContext(ctx, exe, "-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "rawvideo", "-pixel_format", "rgba", "-video_size", fmt.Sprintf("%dx%d", c.width, c.height),
		"-framerate", strconv.Itoa(c.fps), "-i", "pipe:0", "-an", "-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-movflags", "+frag_keyframe+empty_moov", "-f", "mp4", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	f, err := os.OpenFile(c.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(c.path)
		}
	}()
	cmd.Stdout = f
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("start FFmpeg: %w", err)
	}
	captureErr := c.writeFrames(ctx, h, stdin)
	stdin.Close()
	encodeErr := cmd.Wait()
	if captureErr != nil {
		return fmt.Errorf("capture VFX clip: %w %s", captureErr, stderr.String())
	}
	if encodeErr != nil {
		return fmt.Errorf("encode VFX clip: %w %s", encodeErr, stderr.String())
	}
	return nil
}

// Request small contact sheets, sharing simulation work within each batch.
// Extract and stream one RGBA frame at a time to bound memory use.
func (c effectClip) writeFrames(ctx context.Context, h mcp.Handler, w io.Writer) error {
	frame := image.NewRGBA(image.Rect(0, 0, c.width, c.height))
	for first := 0; first < c.frames; {
		cols := min(4, 2048/c.width, c.frames-first)
		count := min(c.frames-first, cols*min(4, 2048/c.height))
		rows := (count + cols - 1) / cols
		times := make([]float64, count)
		for i := range times {
			times[i] = c.start + float64(first+i)/float64(c.fps)
		}
		a := session.Args{"target": "vfx", "times": times, "columns": cols, "width": cols * c.width, "height": rows * c.height}
		if c.source != "" {
			a["path"] = c.source
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return err
		}
		r, err := h(ctx, "capture", raw)
		if err != nil {
			return err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(r.PNG))
		if err != nil || cfg.Width != cols*c.width || cfg.Height != rows*c.height {
			return errors.New("unexpected VFX contact sheet dimensions")
		}
		sheet, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			return err
		}
		for i := range times {
			draw.Draw(frame, frame.Bounds(), sheet, image.Pt(i%cols*c.width, i/cols*c.height), draw.Src)
			if _, err := w.Write(frame.Pix); err != nil {
				return err
			}
		}
		first += count
	}
	return nil
}
