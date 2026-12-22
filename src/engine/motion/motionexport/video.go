package motionexport

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/engine/motion"
)

// Keep diagnostics bounded even if the encoder logs an error for every frame.
type diagnostics struct{ strings.Builder }

func (d *diagnostics) Write(p []byte) (int, error) {
	d.Builder.Write(p[:min(len(p), 4096-d.Len())])
	return len(p), nil
}

func (o Options) video(ctx context.Context, c *motion.Canvas, file *os.File, ext string, progress func(int)) error {
	exe := os.Getenv("KAIJU_FFMPEG")
	if exe == "" {
		exe = "ffmpeg"
	}
	probe := exec.CommandContext(ctx, exe, "-hide_banner", "-protocols")
	var protocols diagnostics
	probe.Stdout = &protocols
	if err := probe.Run(); err != nil {
		return errors.Join(ctx.Err(), fmt.Errorf("motion export: check FFmpeg (set KAIJU_FFMPEG or PATH): %w", err))
	}
	_, outputs, _ := strings.Cut(protocols.String(), "Output:")
	return o.encode(ctx, c, file, ext, exe, slices.Contains(strings.Fields(outputs), "fd"), progress)
}

func (o Options) encode(ctx context.Context, c *motion.Canvas, file *os.File, ext, exe string, seekable bool, progress func(int)) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin",
		"-f", "rawvideo", "-pixel_format", "rgba", "-video_size", fmt.Sprintf("%dx%d", o.Width, o.Height),
		"-framerate", strconv.Itoa(o.FPS), "-i", "pipe:0", "-an", "-pix_fmt", "yuv420p"}
	if ext == ".mp4" {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-f", "mp4")
	} else {
		args = append(args, "-c:v", "libvpx-vp9", "-crf", "30", "-b:v", "0", "-f", "webm")
	}
	// Pass only an already opened file descriptor, never a caller-supplied
	// pathname or protocol. Older FFmpeg builds need a streaming container.
	if seekable {
		args = append(args, "-fd", "1", "fd:")
	} else {
		if ext == ".mp4" {
			args = append(args, "-bf", "0", "-movflags", "+frag_keyframe+empty_moov")
		}
		args = append(args, "pipe:1")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.WaitDelay = 2 * time.Second
	var log diagnostics
	cmd.Stderr, cmd.Stdout = &log, file
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		return fmt.Errorf("motion export: start FFmpeg (set KAIJU_FFMPEG or PATH): %w", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	for i := range o.Frames {
		t := o.sample(i)
		if e := c.PreviewInto(ctx, img, t); e != nil {
			cancel()
			in.Close()
			cmd.Wait()
			return fmt.Errorf("motion video frame %d at %gs: %w", i, t, e)
		}
		// Motion returns contiguous premultiplied RGBA. Dropping alpha in
		// the YUV conversion composites transparent pixels over black.
		if _, err = in.Write(img.Pix); err != nil {
			break
		}
		progress(i + 1)
	}
	err = errors.Join(err, in.Close(), cmd.Wait())
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("motion export: FFmpeg: %w %s", err, strings.TrimSpace(log.String()))
	}
	if stat, err := file.Stat(); err != nil {
		return err
	} else if stat.Size() == 0 {
		return errors.New("motion export: FFmpeg returned an empty file")
	}
	return nil
}
