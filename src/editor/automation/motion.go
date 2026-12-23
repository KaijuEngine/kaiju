package automation

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"slices"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/motion"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/matrix"
)

var motionMethods = []method{
	table("motion.freeze", session.Draft, "kaiju.motion.freeze{revision=kaiju.motion.inspect().draftRevision,time=.5} converts a version 1 frame script into editable shapes at absolute seconds. Defaults to the playhead. Removes script and seed in one undo step, preserving authored tracks and bindings.", motionCall),
	table("motion.timing", session.Read, "kaiju.motion.timing() returns the versioned draft's resolved moments, events, fps and track times by ID. Each track reports absolute start and finish, relative keys, duration per unit and total spread.", motionCall),
	table("motion.bounds", session.Read, "kaiju.motion.bounds{id='title',time=.5} returns evaluated logical min/max and visible. Pass point={x,y} for the topmost hit instead. Time defaults to the private playhead.", motionCall),
	table("motion.open", session.Draft, "kaiju.motion.open{path='Content/Intro.kmotion'} opens by path or id. Use name='Intro' for Motion/Intro.motion.json. Returns revision for saving, draftRevision for patches.", motionCall),
	table("motion.save", session.Save, "kaiju.motion.save{path='Content/Intro.kmotion'} creates a Content asset from the draft, upgrading legacy source. To update, pass revision from opening that path. Use name='Intro' for standalone Motion/Intro.motion.json. Save last with permission. Read action.id, action.path and action.revision after commit.", motionCall),
	table("motion.patch", session.Draft, "kaiju.motion.patch{revision=kaiju.motion.inspect().draftRevision,edits={{op='shape.update',id='title',values={x=100}}}} edits a version 1 draft atomically. shape/track/moment/event support add, update, remove, move. Use parent (group ID) and before (sibling ID) for placement, unset={'field'} to clear fields on update. Also document.update and parameter.set/remove.", motionCall),
	table("motion.undo", session.Draft, "kaiju.motion.undo{revision=kaiju.motion.inspect().draftRevision} undoes one versioned draft transaction.", motionCall),
	table("motion.redo", session.Draft, "kaiju.motion.redo{revision=kaiju.motion.inspect().draftRevision} redoes one versioned draft transaction.", motionCall),
	table("motion.validate", session.Read, "kaiju.motion.validate{times={0,.5,1},width=640,height=360} checks up to 16 absolute frames without moving playback. Defaults to start, midpoint and end at canvas size. Inspect valid and frames[].error.", motionCall),
	table("motion.profile", session.Read, "kaiju.motion.profile{times={0,.5,1},width=640,height=360} validates up to 16 frames and reports CPU milliseconds, triangles and estimated batches per frame, plus animated and procedural flags.", motionCall),
	table("motion.export", session.Save, "kaiju.motion.export{name='Intro.mp4',width=1280,height=720,time=0,fps=30,frames=120} writes a new file under Motion/ after script success. Use .mp4 or .webm for FFmpeg, omit extension for numbered PNGs, or use .png without fps and frames for a still. Default time 0. Set async=true for a background job. Poll motion.status with action.jobId. Queue last with save permission.", motionCall),
	table("motion.draw", session.Draft, `kaiju.motion.draw{width=640,height=360,background="#101826",shapes={{type="circle",x=320,y=180,radius=80,fill={radial={"#88ffff","#0055cc"}}}}} replaces a private canvas on script success. Capture target motion. In painter order use rect(width,height,radius), ellipse(rx,ry), circle(radius), line(x2,y2), arc(radius,start,sweep), path(commands,trim), text(text,size,font,align,bold,tracking,glyphs), image(key, width,height,uv) or group(children). Common x,y,rotation,pivot,scale,clip,opacity,order. Use fill, stroke, strokeWidth, roundCaps, roundJoins, shadow or glow, blend. Paint is hex or a linear/radial pair. Image keys are imported texture IDs or bundled textures. Name shapes with id. For Content use version=1, IDs on every shape and track, optional fps, moments={{id='land',time=1}}, events={{id='done',at='land'}}, parameters={ink={type='color',default='#f00'}} and fill={param='ink'}. Use instance(id,asset,overrides) to link another declarative Motion by Content ID. Optional duration, loop, pingPong, numeric parameters, tracks (see motion.animate), seed and script (bounded Lua returning extra shapes using time, parameters, width and height). Capture at time in seconds or use motion.play and motion.seek. See docs/engine/motion.md.`, motionCall),
	table("motion.inspect", session.Read, "kaiju.motion.inspect() returns ready, the original drawing with tracks and parameters for resubmission with motion.draw, and current time, duration, playing, speed, loop and pingPong. Use draftRevision for versioned edits and revision to update an opened Content asset.", motionCall),
	table("motion.animate", session.Draft, "kaiju.motion.animate{target='title',property='opacity',from=0,to=1,start=0,duration=.5,ease='outExpo'} appends a track to a shape or group by id. Use keyframes={{time=0,value=0,ease='outExpo'},{time=1,value=1}} instead of from/to/duration. Key times are relative to start in seconds. Use unit='glyph' or 'word' and stagger=.05 on text. For follow provide path commands and optional orient=true. Use '$name' to bind a numeric parameter. Version 1 requires a stable track id and supports startAt or endAt (moment ID), offset in seconds, and spread instead of stagger. Use reverse=true for last-to-first glyph or word reveals.", motionCall),
	table("motion.set", session.Draft, "kaiju.motion.set{parameters={amplitude=40}} patches declared defaults (numbers, plus text and colors in version 1) and rebuilds the drawing at the current playhead.", motionCall),
	table("motion.sample", session.Read, "kaiju.motion.sample{time=.5} returns objects keyed by id at absolute seconds or the current playhead. Set glyphs=true for transformed text bounds before clipping. Does not change playback.", motionCall),
	table("motion.seek", session.Draft, "kaiju.motion.seek{time=.5} pauses at an absolute time in seconds, clamped to the composition duration.", motionCall),
	table("motion.play", session.Draft, "kaiju.motion.play{speed=1,loop=true,pingPong=false} starts or resumes session playback. All options are optional. Use a negative speed for reverse playback.", motionCall),
	table("motion.pause", session.Draft, "kaiju.motion.pause() freezes session playback at the current time.", motionCall),
	table("motion.measure", session.Read, "kaiju.motion.measure{text='Hello',size=36,bold=true,tracking=1} returns logical width and height. Optional font, align and glyphs like a text shape.", motionCall),
	table("motion.path", session.Read, "kaiju.motion.path{commands={{'M',0,0},{'C',1,2,3,4,5,6}},t=0.5} returns length, point and unit tangent at arc-length fraction t in [0,1]. Use M, L, Q, C and Z.", motionCall),
}

type motionPreview struct {
	links, beforeLinks project.MotionRevisions
	composition        *runtime.Composition
	editorRevision     string
	before             *motiondoc.Draft
	source             authoring.MotionSource
	draft              *motiondoc.Draft
	canvas             *motion.Canvas
	media              *motionMedia
	drawing            Args
	doc                *Document
	player             motion.Player
	anchor             time.Time
}

// The session clock advances lazily. Reads and speculative edits operate on a
// copy, leaving the committed playback phase intact even on script failure.
func (p motionPreview) at(now time.Time) motionPreview {
	if p.player.Playing {
		p.player.Advance(now.Sub(p.anchor).Seconds())
	}
	p.anchor = now
	return p
}

func (p *motionPreview) state() Args {
	return Args{"time": p.player.Time(), "duration": p.player.Duration,
		"speed": p.player.Speed, "playing": p.player.Playing,
		"loop": p.player.Loop, "pingPong": p.player.PingPong}
}

func (p *motionPreview) rebuild(ctx context.Context, drawing Args) error {
	db, accept := motionAssets(p.doc)
	c, err := p.compile(drawing, accept)
	if err != nil {
		return err
	}
	if p.canvas == nil {
		p.player = c.Player()
	} else if duration := c.Duration(); duration != p.player.Duration {
		t := p.player.Time()
		p.player.Duration = duration
		p.player.Seek(t)
	}
	// Catch script errors at the current frame before publishing the draft.
	if drawing["script"] != nil {
		if _, err := c.AtTimeContext(ctx, p.player.Time()); err != nil {
			return err
		}
	}
	c.SetAssets(db)
	p.canvas, p.media, p.drawing = c, db, drawing
	return nil
}

// Retain immutable stock fonts and images between reads. Any successful
// project texture read consumes the shared budget, so the next request
// starts with fresh pixels and rechecks the asset database.
func (p *motionPreview) refreshMedia() {
	if p.media.pixelsLeft != motionPixelBudget {
		p.media.pixelsLeft = motionPixelBudget
		p.canvas.SetAssets(p.media)
	}
}

func (p *motionPreview) seek(t float64) error {
	if t < 0 {
		return errors.New("motion time must be nonnegative")
	}
	p.player.Seek(t)
	return nil
}

func motionCall(b *batch, name string, a Args) (any, error) {
	switch name {
	case "motion.draw", "motion.open":
		doc, err := b.projectSnapshot()
		if err != nil {
			return nil, err
		}
		p := &motionPreview{doc: doc}
		var revision string
		if name == "motion.open" {
			var opts struct{ Name, Path, ID string }
			if err := materialDecode(a, &opts); err != nil {
				return nil, err
			}
			if opts.Path != "" || opts.ID != "" {
				if opts.Name != "" {
					return nil, errors.New("specify a Motion name, path or id")
				}
				p.source, a, err = doc.OpenMotionAsset(opts.Path, opts.ID)
				revision = p.source.Revision
			} else {
				a, revision, err = doc.OpenMotion(opts.Name)
			}
			if err != nil {
				return nil, err
			}
		}
		if err := p.rebuild(b.ctx, a); err != nil {
			return nil, err
		}
		b.motionDraft = p
		w, h := p.canvas.Size()
		out := Args{"width": w, "height": h, "target": "motion", "duration": p.player.Duration}
		p.describeDraft(out)
		if revision != "" {
			out["revision"] = revision
		}
		return out, nil
	case "motion.measure":
		c := motion.New(1, 1)
		db, _ := motionAssets(nil)
		c.SetAssets(db)
		s, err := motiondoc.Text(c, a)
		if err != nil {
			return nil, err
		}
		size, err := c.MeasureText(nil, s)
		if err != nil {
			return nil, err
		}
		return Args{"width": size[0], "height": size[1]}, nil
	case "motion.path":
		var opts struct {
			Commands any
			T        *matrix.Float
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if opts.T == nil || *opts.T < 0 || *opts.T > 1 {
			return nil, errors.New("motion.path requires t in [0,1]")
		}
		p, err := motiondoc.Path(opts.Commands)
		if err != nil {
			return nil, err
		}
		return Args{"length": p.Length(), "point": p.PointAt(*opts.T), "tangent": p.TangentAt(*opts.T)}, nil
	}
	current := b.motionDraft
	if current == nil {
		current = b.motionPreview
	}
	if (name == "motion.inspect" || name == "motion.pause") && len(a) != 0 {
		return nil, fmt.Errorf("%s takes no arguments", name)
	}
	if current == nil {
		if name == "motion.inspect" {
			return Args{"ready": false}, nil
		}
		return nil, fmt.Errorf("use motion.draw before %s", name)
	}
	p := current.at(time.Now())
	switch name {
	case "motion.timing":
		if len(a) != 0 || p.draft == nil {
			return nil, errors.New("motion.timing requires a version 1 draft and no arguments")
		}
		return p.timing()
	case "motion.bounds":
		return p.bounds(b.ctx, a)
	case "motion.preview":
		return p.publishMotion(b, a)
	case "motion.profile":
		return p.profile(b.ctx, a)
	case "motion.validate":
		return p.validate(b.ctx, a)
	case "motion.save", "motion.export":
		return p.queueOutput(b, name, a)
	case "motion.inspect":
		out := p.state()
		p.describeDraft(out)
		out["ready"], out["drawing"] = true, p.drawing
		return out, nil
	case "motion.patch", "motion.undo", "motion.redo", "motion.freeze":
		if err := p.edit(b.ctx, name, a); err != nil {
			return nil, err
		}
	case "motion.sample", "motion.seek":
		var opts struct {
			Time   *float64
			Glyphs bool
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		t := p.player.Time()
		if opts.Time != nil {
			t = *opts.Time
		}
		if name == "motion.seek" {
			if opts.Time == nil || opts.Glyphs {
				return nil, errors.New("motion.seek requires time only")
			}
			if err := p.seek(t); err != nil {
				return nil, err
			}
			t = p.player.Time()
		}
		c, err := p.canvas.AtTimeContext(b.ctx, t)
		if err != nil {
			return nil, err
		}
		if name == "motion.sample" {
			out := p.state()
			out["time"] = t
			if opts.Glyphs {
				db, _ := motionAssets(p.doc)
				c.SetAssets(db)
				objects, err := c.SnapshotWithGlyphs()
				if err != nil {
					return nil, err
				}
				out["objects"] = objects
			} else {
				out["objects"] = c.Snapshot()
			}
			return out, nil
		}
		p.player.Pause()
	case "motion.play":
		if p.player.Duration <= 0 {
			return nil, errors.New("motion.play requires a duration or animation tracks")
		}
		opts := struct {
			Speed          float64
			Loop, PingPong bool
		}{p.player.Speed, p.player.Loop, p.player.PingPong}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		if opts.Speed == 0 {
			return nil, errors.New("use motion.pause instead of zero speed")
		}
		if opts.PingPong != p.player.PingPong {
			p.player.Seek(p.player.Time())
		}
		p.player.Speed, p.player.Loop, p.player.PingPong = opts.Speed, opts.Loop, opts.PingPong
		p.player.Play()
	case "motion.pause":
		p.player.Pause()
	case "motion.set", "motion.animate":
		if p.draft != nil {
			if err := p.edit(b.ctx, name, a); err != nil {
				return nil, err
			}
			break
		}
		drawing := maps.Clone(p.drawing)
		if name == "motion.animate" {
			tracks, _ := drawing["tracks"].([]any)
			drawing["tracks"] = append(slices.Clip(tracks), a)
		} else {
			patch, ok := a["parameters"].(Args)
			if !ok || len(a) != 1 || len(patch) == 0 {
				return nil, errors.New("motion.set requires a nonempty parameters table")
			}
			declared, _ := drawing["parameters"].(Args)
			params := maps.Clone(declared)
			for key, value := range patch {
				if _, ok := declared[key]; !ok {
					return nil, fmt.Errorf("unknown motion parameter %q", key)
				}
				params[key] = value
			}
			drawing["parameters"] = params
		}
		if err := p.rebuild(b.ctx, drawing); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unknown motion operation")
	}
	b.motionDraft = &p
	out := p.state()
	p.describeDraft(out)
	return out, nil
}

func (w *workspace) captureMotion(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	if w.motionPreview == nil {
		return empty, errors.New("use motion.draw before capturing motion")
	}
	p := w.motionPreview.at(time.Now())
	p.refreshMedia()
	if a["against"] != nil {
		return p.compare(ctx, a)
	}
	if _, sheet := a["times"]; sheet {
		var samples struct {
			Target                 string
			Width, Height, Columns int
			Times                  []float64
		}
		if err := materialDecode(a, &samples); err != nil {
			return empty, err
		}
		if len(samples.Times) < 1 || len(samples.Times) > 16 {
			return empty, errors.New("motion sheet requires 1 to 16 times in seconds")
		}
		return renderRGBASheet(ctx, "motion", a, len(samples.Times), func(i int, cell *image.RGBA) (Args, error) {
			t := samples.Times[i]
			if err := p.canvas.PreviewInto(ctx, cell, t); err != nil {
				return nil, err
			}
			return Args{"target": "motion", "width": cell.Rect.Dx(), "height": cell.Rect.Dy(), "renderer": "CPU", "time": t}, nil
		})
	}
	return p.capture(ctx, a)
}

func (p motionPreview) capture(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	width, height := p.outputSize()
	opts := struct {
		Target        string
		Width, Height int
		Time          *float64
	}{Width: width, Height: height}
	if err := materialDecode(a, &opts); err != nil {
		return empty, err
	}
	if opts.Width < 1 || opts.Height < 1 || opts.Width > 4096 || opts.Height > 4096 {
		return empty, errors.New("motion dimensions must be 1 to 4096")
	}
	t := p.player.Time()
	if opts.Time != nil {
		t = *opts.Time
	}
	img, err := p.canvas.PreviewAt(ctx, opts.Width, opts.Height, t)
	if err != nil {
		return empty, err
	}
	return encodeSheet(ctx, img, Args{"target": "motion", "width": opts.Width, "height": opts.Height, "renderer": "CPU", "time": t})
}
