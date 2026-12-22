package automation

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"math"
	"os"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/motion"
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
	return p.sampleOutput(ctx, a, false)
}

func (p *motionPreview) profile(ctx context.Context, a Args) (Args, error) {
	return p.sampleOutput(ctx, a, true)
}

func (p *motionPreview) sampleOutput(ctx context.Context, a Args, profile bool) (Args, error) {
	var opts struct {
		Width, Height int
		Times         []float64
	}
	opts.Width, opts.Height = p.outputSize()
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	p.refreshMedia()
	result, err := SampleMotion(ctx, p.canvas, opts.Width, opts.Height, opts.Times, profile)
	if err == nil {
		tracks, _ := p.drawing["tracks"].([]any)
		result["tracks"] = len(tracks)
	}
	return result, err
}

// UseMotionMedia installs an isolated, budgeted image and font reader on
// a private canvas before handing it to a background render.
func UseMotionMedia(c *motion.Canvas, doc *Document) {
	db, _ := motionAssets(doc)
	c.SetAssets(db)
}

// SampleMotion runs identical frame checks in Output and MCP. CPU times
// include tessellation, media lookup and software rasterization.
func SampleMotion(ctx context.Context, canvas *motion.Canvas, width, height int, times []float64, profile bool) (Args, error) {
	if width < 1 || width > 4096 || height < 1 || height > 4096 {
		return nil, errors.New("motion dimensions must be 1 to 4096")
	}
	if times == nil {
		times = []float64{0}
		if d := canvas.Duration(); d > 0 {
			times = append(times, d/2, d)
		}
	}
	if len(times) < 1 || len(times) > 16 {
		return nil, errors.New("expected 1..16 sample times")
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	var frames []Args
	valid := true
	for _, t := range times {
		if !(t >= 0) || math.IsInf(t, 0) {
			return nil, errors.New("motion time must be nonnegative")
		}
		frame := Args{"time": t}
		start := time.Now()
		if err := canvas.PreviewInto(ctx, dst, t); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			valid, frame["error"] = false, err.Error()
		} else if profile {
			frame["cpuMs"] = float64(time.Since(start)) / float64(time.Millisecond)
			frame["triangles"], frame["batches"] = canvas.LastFrameStats()
		}
		frames = append(frames, frame)
	}
	result := Args{"valid": valid, "width": width, "height": height, "duration": canvas.Duration(), "frames": frames}
	if profile {
		result["animated"], result["procedural"] = canvas.AnimationKinds()
	}
	return result, nil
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
