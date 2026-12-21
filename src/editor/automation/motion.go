package automation

import (
	"bytes"
	"context"
	"errors"
	"image/png"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

var motionMethods = []method{
	table("motion.draw", session.Draft, `kaiju.motion.draw{width=640,height=360,background="#101826",shapes={{type="circle",x=320,y=180,radius=80,fill={radial={"#88ffff","#0055cc"}}}}} replaces a private canvas on script success. Capture target motion. In painter order use rect(width,height,radius), ellipse(rx,ry), circle(radius), line(x2,y2), arc(radius,start,sweep), path(commands,trim), text(text,size,font,align,bold,tracking,glyphs), image(key, width,height,uv) or group(children). Common x,y,rotation,pivot,scale,clip,opacity,order. Use fill, stroke, strokeWidth, roundCaps, roundJoins, shadow or glow, blend. Paint is hex or a linear/radial pair. Image keys are imported texture IDs or bundled textures. See docs/engine/motion.md.`, motionCall),
	table("motion.inspect", session.Read, "kaiju.motion.inspect() returns ready and the drawing table for modification and resubmission with motion.draw.", motionCall),
	table("motion.measure", session.Read, "kaiju.motion.measure{text='Hello',size=36,bold=true,tracking=1} returns logical width and height. Optional font, align and glyphs like a text shape.", motionCall),
	table("motion.path", session.Read, "kaiju.motion.path{commands={{'M',0,0},{'C',1,2,3,4,5,6}},t=0.5} returns length, point and unit tangent at arc-length fraction t in [0,1]. Use M, L, Q, C and Z.", motionCall),
}

type motionPreview struct {
	canvas  *motion.Canvas
	drawing Args
}

func motionCall(b *batch, name string, a Args) (any, error) {
	switch name {
	case "motion.inspect":
		if len(a) != 0 {
			return nil, errors.New("motion.inspect takes no arguments")
		}
		p := b.motionDraft
		if p == nil {
			p = b.motionPreview
		}
		if p == nil {
			return Args{"ready": false}, nil
		}
		return Args{"ready": true, "drawing": p.drawing}, nil
	case "motion.draw":
		doc, err := b.projectSnapshot()
		if err != nil {
			return nil, err
		}
		db, accept := motionAssets(doc)
		c, err := motiondoc.BuildWithImages(a, accept)
		if err != nil {
			return nil, err
		}
		c.SetAssets(db)
		b.motionDraft = &motionPreview{c, a}
		w, h := c.Size()
		return Args{"width": w, "height": h, "target": "motion"}, nil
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
	return nil, errors.New("unknown motion operation")
}

func (w *workspace) captureMotion(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	if w.motionPreview == nil {
		return empty, errors.New("use motion.draw before capturing motion")
	}
	c := w.motionPreview.canvas
	width, height := c.Size()
	scale := min(1, 4096/max(width, height))
	opts := struct {
		Target        string
		Width, Height int
	}{Width: max(1, int(width*scale)), Height: max(1, int(height*scale))}
	if err := materialDecode(a, &opts); err != nil {
		return empty, err
	}
	if opts.Width < 1 || opts.Height < 1 || opts.Width > 4096 || opts.Height > 4096 {
		return empty, errors.New("motion dimensions must be 1 to 4096")
	}
	img, err := c.Preview(ctx, opts.Width, opts.Height)
	if err != nil {
		return empty, err
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		return empty, err
	}
	return mcp.Result{Data: Args{"target": "motion", "width": opts.Width, "height": opts.Height, "renderer": "CPU"}, PNG: buf.Bytes()}, nil
}
