package automation

import (
	"context"
	"errors"
	"image"
	"image/draw"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/motion/motionexport"
)

var motionReviewMethods = []method{
	table("motion.list", session.Read, "kaiju.motion.list{offset=0,limit=100} lists saved compositions and exports in Motion/ by filename. Returns items (kind, name, path and file bytes) and total. Use a composition name with motion.open or a video name with motion.probe. Limit 1..256.", motionReviewCall),
	table("motion.probe", session.Read, "kaiju.motion.probe{name='Intro.mp4'} counts decoded video frames in an MP4 or WebM export. Returns codec, width, height, fps, frames, duration in seconds and bytes. Review with capture target motion_review using the same name and video-relative times.", motionReviewCall),
}

func motionReviewCall(b *batch, name string, a Args) (any, error) {
	doc, err := b.projectSnapshot()
	if err != nil {
		return nil, err
	}
	if name == "motion.list" {
		opts := struct{ Offset, Limit int }{Limit: 100}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		return doc.ListMotion(b.ctx, opts.Offset, opts.Limit)
	}
	var opts struct{ Name string }
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	video, err := doc.OpenMotionVideo(b.ctx, opts.Name)
	if err != nil {
		return nil, err
	}
	defer video.Close()
	return Args{"name": opts.Name, "path": authoring.MotionDir + "/" + opts.Name, "codec": video.Codec,
		"width": video.Width, "height": video.Height, "fps": video.FPS, "frames": video.Frames, "duration": video.Duration(), "bytes": video.Bytes}, nil
}

// Read the finished file independently of the current drawing and playhead.
func (w *workspace) captureMotionReview(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	var opts struct {
		Target, Name           string
		Width, Height, Columns int
		Time                   float64
		Times                  []float64
	}
	if err := materialDecode(a, &opts); err != nil {
		return empty, err
	}
	_, sheet := a["times"]
	if sheet {
		if _, ok := a["time"]; ok || len(opts.Times) < 1 || len(opts.Times) > 16 {
			return empty, errors.New("motion_review requires time or 1..16 times in seconds")
		}
	} else if _, ok := a["columns"]; ok {
		return empty, errors.New("motion_review columns require times")
	}
	doc, err := (&batch{ctx: ctx, workspace: w}).projectSnapshot()
	if err != nil {
		return empty, err
	}
	video, err := doc.OpenMotionVideo(ctx, opts.Name)
	if err != nil {
		return empty, err
	}
	defer video.Close()
	metadata := func(f motionexport.Frame) Args {
		return Args{"target": "motion_review", "renderer": "FFmpeg", "name": opts.Name,
			"time": float64(f.Index) / float64(video.FPS), "frame": f.Index,
			"width": f.Image.Rect.Dx(), "height": f.Image.Rect.Dy()}
	}
	if !sheet {
		if _, ok := a["width"]; !ok {
			opts.Width = video.Width
		}
		if _, ok := a["height"]; !ok {
			opts.Height = video.Height
		}
		frames, err := video.Decode(ctx, []float64{opts.Time}, opts.Width, opts.Height)
		if err != nil {
			return empty, err
		}
		return encodeSheet(ctx, frames[0].Image, metadata(frames[0]))
	}
	var frames []motionexport.Frame
	return renderRGBASheet(ctx, "motion_review", a, len(opts.Times), func(i int, cell *image.RGBA) (Args, error) {
		if i == 0 {
			frames, err = video.Decode(ctx, opts.Times, cell.Rect.Dx(), cell.Rect.Dy())
			if err != nil {
				return nil, err
			}
		}
		draw.Draw(cell, cell.Rect, frames[i].Image, image.Point{}, draw.Src)
		return metadata(frames[i]), nil
	})
}
