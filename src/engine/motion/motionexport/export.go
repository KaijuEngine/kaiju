// Package motionexport renders a Motion canvas to PNG, numbered PNG frames,
// MP4 or WebM without a window or GPU.
package motionexport

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"kaijuengine.com/engine/motion"
)

// Options describes the raster size and absolute sample times in seconds.
// Omit FPS and Frames for a single PNG.
type Options struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Time   float64 `json:"time"`
	FPS    int     `json:"fps"`
	Frames int     `json:"frames"`
}

// Result reports the actual samples written. A still has one frame and zero FPS.
type Result Options

var filename = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}(?i:\.(png|mp4|webm))?$`)

// Validate checks an export request without opening any files.
func Validate(name string, opts Options) error {
	if !filename.MatchString(name) || !filepath.IsLocal(name) {
		return errors.New("motion export: use a name of 1..128 letters, digits, underscores or hyphens with optional .png, .mp4 or .webm")
	}
	if opts.Width < 1 || opts.Width > 4096 || opts.Height < 1 || opts.Height > 4096 {
		return errors.New("motion export: dimensions must be 1..4096")
	}
	if !(opts.Time >= 0) || math.IsInf(opts.Time, 0) {
		return errors.New("motion export: expected finite nonnegative time")
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		if opts.FPS != 0 || opts.Frames != 0 {
			return errors.New("motion export: omit fps and frames for a still, or omit the extension for a PNG sequence")
		}
		return nil
	case ".mp4", ".webm":
		if opts.Width%2 != 0 || opts.Height%2 != 0 {
			return errors.New("motion export: video dimensions must be even")
		}
	}
	if opts.FPS < 1 || opts.FPS > 240 || opts.Frames < 1 || opts.Frames > 36000 {
		return errors.New("motion export: use 1..36000 frames at 1..240 fps")
	}
	if int64(opts.Width*opts.Height)*int64(opts.Frames) > 1<<33 {
		return errors.New("motion export: more than 2^33 pixels, split the render or lower the resolution")
	}
	return nil
}

// Write renders the canvas to a new file in root. A name without an extension
// creates a directory of transparent PNGs starting at 000000.png. The caller
// owns the canvas and must not use it concurrently. Samples use Time+i/FPS,
// independent of playback settings. In-progress files are visible until return.
func Write(ctx context.Context, c *motion.Canvas, root *os.Root, name string, opts Options) (Result, error) {
	return WriteWithCommit(ctx, c, root, name, opts, nil)
}

// WriteWithCommit runs beforeCommit after closing the output. A rejected
// commit, cancellation or render error removes the new files. Callers must
// authorize the initial write before calling this function.
func WriteWithCommit(ctx context.Context, c *motion.Canvas, root *os.Root, name string, opts Options, beforeCommit func() error) (Result, error) {
	return WriteWithProgress(ctx, c, root, name, opts, nil, beforeCommit)
}

// WriteWithProgress reports completed PNG files or frames supplied to FFmpeg.
// Only successful return guarantees a finalized and committed output.
func WriteWithProgress(ctx context.Context, c *motion.Canvas, root *os.Root, name string, opts Options, progress func(int), beforeCommit func() error) (Result, error) {
	if progress == nil {
		progress = func(int) {}
	}
	if err := Validate(name, opts); err != nil {
		return Result{}, err
	}
	if c == nil || root == nil {
		return Result{}, errors.New("motion export: canvas and destination required")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".png" {
		opts.Frames = 1
	}
	var dir *os.Root
	var written int
	var err error
	if ext == "" {
		if err := root.Mkdir(name, 0700); err != nil {
			return Result{}, err
		}
		dir, err = root.OpenRoot(name)
		if err == nil {
			written, err = opts.writePNGs(ctx, c, dir, "", progress)
		}
	} else if ext == ".png" {
		written, err = opts.writePNGs(ctx, c, root, name, progress)
		if written == 0 {
			return Result{}, err
		}
	} else {
		file, e := create(root, name)
		if e != nil {
			return Result{}, e
		}
		err = errors.Join(opts.video(ctx, c, file, ext, progress), file.Close())
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && beforeCommit != nil {
		err = beforeCommit()
	}
	if dir != nil {
		// Only remove files created by this call, never unrelated entries.
		if err != nil {
			var cleanup error
			for i := range written {
				if e := dir.Remove(frameName(i)); e != nil && cleanup == nil {
					cleanup = e
				}
			}
			err = errors.Join(err, cleanup)
		}
		dir.Close()
	}
	if err != nil {
		return Result{}, errors.Join(err, root.Remove(name))
	}
	return Result(opts), nil
}

func create(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}

func frameName(i int) string { return fmt.Sprintf("%06d.png", i) }

func (o Options) sample(i int) float64 {
	if i == 0 {
		return o.Time
	}
	return o.Time + float64(i)/float64(o.FPS)
}

// Keep the compressor scratch space local to one export.
type pngBuffer struct{ buf *png.EncoderBuffer }

func (b *pngBuffer) Get() *png.EncoderBuffer    { return b.buf }
func (b *pngBuffer) Put(buf *png.EncoderBuffer) { b.buf = buf }

func (o Options) writePNGs(ctx context.Context, c *motion.Canvas, root *os.Root, still string, progress func(int)) (int, error) {
	enc := png.Encoder{BufferPool: &pngBuffer{}}
	img := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	for i := range o.Frames {
		name := still
		if name == "" {
			name = frameName(i)
		}
		file, err := create(root, name)
		if err != nil {
			return i, err
		}
		t := o.sample(i)
		err = c.PreviewInto(ctx, img, t)
		if err == nil {
			err = enc.Encode(file, img)
		}
		if err = errors.Join(err, file.Close()); err != nil {
			return i + 1, fmt.Errorf("motion PNG frame %d at %gs: %w", i, t, err)
		}
		progress(i + 1)
	}
	return o.Frames, nil
}
