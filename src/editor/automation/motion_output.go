package automation

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"os"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/motion/motionexport"
)

func (p *motionPreview) outputSize() (int, int) {
	w, h := p.canvas.Size()
	scale := min(1, 4096/max(w, h))
	return max(1, int(w*scale)), max(1, int(h*scale))
}

// Use the real rasterizer to exercise dynamic Lua output, assets, glyph
// layout, tessellation and the same resource limits as the final export.
func (p *motionPreview) validate(ctx context.Context, a Args) (Args, error) {
	var opts struct {
		Width, Height int
		Times         []float64
	}
	opts.Width, opts.Height = p.outputSize()
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	if opts.Width < 1 || opts.Width > 4096 || opts.Height < 1 || opts.Height > 4096 {
		return nil, errors.New("motion dimensions must be 1 to 4096")
	}
	if opts.Times == nil {
		opts.Times = []float64{0}
		if d := p.player.Duration; d > 0 {
			opts.Times = append(opts.Times, d/2, d)
		}
	}
	if len(opts.Times) < 1 || len(opts.Times) > 16 {
		return nil, errors.New("motion.validate requires 1..16 sample times")
	}
	p.refreshMedia()
	dst := image.NewRGBA(image.Rect(0, 0, opts.Width, opts.Height))
	var frames []Args
	valid := true
	for _, t := range opts.Times {
		if t < 0 {
			return nil, errors.New("motion time must be nonnegative")
		}
		frame := Args{"time": t}
		if err := p.canvas.PreviewInto(ctx, dst, t); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			valid, frame["error"] = false, err.Error()
		}
		frames = append(frames, frame)
	}
	tracks, _ := p.drawing["tracks"].([]any)
	return Args{"valid": valid, "width": opts.Width, "height": opts.Height,
		"duration": p.player.Duration, "tracks": len(tracks), "frames": frames}, nil
}

func (p *motionPreview) queueOutput(b *batch, op string, a Args) (Args, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	// A session can outlive the editor project it was created for.
	check := func() error {
		if !b.p.Save {
			return errors.New("save permission required")
		}
		return b.a.CheckProjectWrite(b.ctx, p.doc)
	}
	commit := func() error {
		if err := check(); err != nil {
			return err
		}
		return mcp.BeginCommit(b.ctx)
	}
	var write func(*os.Root) (Args, error)
	var path string
	if op == "motion.save" {
		var opts struct{ Name, Path, Revision string }
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if opts.Path != "" {
			if opts.Name != "" {
				return nil, errors.New("choose name or path for motion.save")
			}
			return p.queueContent(b, opts.Path, opts.Revision)
		}
		file, err := authoring.MotionFile(opts.Name)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(p.drawing)
		if err != nil {
			return nil, err
		}
		if len(data) > 8<<20 {
			return nil, errors.New("motion document exceeds 8 MiB")
		}
		path = authoring.MotionDir + "/" + file
		write = func(root *os.Root) (Args, error) {
			return p.doc.SaveMotion(root, opts.Name, opts.Revision, data, commit)
		}
	} else {
		var opts struct {
			Name  string
			Async bool
			motionexport.Options
		}
		opts.Width, opts.Height = p.outputSize()
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if err := motionexport.Validate(opts.Name, opts.Options); err != nil {
			return nil, err
		}
		path = authoring.MotionDir + "/" + opts.Name
		if opts.Async {
			if o, ok := b.a.(*Offline); ok && o.OneShot {
				return nil, errors.New("async export requires a persistent MCP session")
			}
			b.publish = func() (any, error) {
				if err := check(); err != nil {
					return nil, err
				}
				return b.jobs.start(b.ctx, b.a, p, opts.Name, opts.Options)
			}
			return Args{"path": path}, nil
		}
		b.longCommit = opts.Frames > 1
		write = func(root *os.Root) (Args, error) {
			p.refreshMedia()
			result, err := motionexport.WriteWithCommit(b.ctx, p.canvas, root, opts.Name, opts.Options, commit)
			if err != nil {
				return nil, err
			}
			return Args{"path": path, "width": result.Width, "height": result.Height,
				"time": result.Time, "fps": result.FPS, "frames": result.Frames}, nil
		}
	}
	b.publish = func() (any, error) {
		if err := check(); err != nil {
			return nil, err
		}
		return p.doc.WriteMotion(write)
	}
	return Args{"path": path}, nil
}
