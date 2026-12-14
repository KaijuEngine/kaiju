package editor

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"image/png"

	"golang.org/x/image/draw"
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/matrix"
)

// invokeVFX runs on the editor thread. Reading a background draft never
// switches workspaces. Only an explicit preview brings it to the foreground.
func (l *liveAdapter) invokeVFX(name string, a session.Args) (any, error) {
	ed := l.ed
	w, ok := workspaceAs[*vfx_workspace.Workspace](ed, vfx_workspace.ID)
	if !ok {
		return nil, errors.New("enable the VFX workspace first")
	}
	if name == "vfx.current" {
		return w.AutomationState(true)
	}
	if name == "vfx.context" {
		if ed.currentWorkspace != w || ed.history.IsInTransaction() {
			return nil, errors.New("return to the working VFX preview first")
		}
		id, _ := a["entity"].(string)
		joint, _ := a["joint"].(string)
		volume, _ := a["volume"].(bool)
		if err := w.PreviewContext(id, joint, volume); err != nil {
			return nil, err
		}
		return w.AutomationState(false)
	}
	if name == "vfx.share" {
		label, _ := a["name"].(string)
		data, _ := a["data"].([]byte)
		if err := w.ShareVariation(label, data); err != nil {
			return nil, err
		}
		return session.Args{"shared": label}, nil
	}
	if ed.history.IsInTransaction() {
		return nil, errors.New("finish the current editor operation first")
	}
	if ed.currentWorkspace != w {
		// Some workspaces persist settings on close.
		switch ed.workspaceState {
		case "stage", "scripting":
		default:
			if !l.permissions.Save || !ed.settings.MCP.AllowSave {
				return nil, errors.New("switch to Stage, Scripting or VFX before previewing")
			}
		}
	}
	var d authoring.VFXDraft
	d.Data, _ = a["data"].([]byte)
	d.Baseline, _ = a["baseline"].([]byte)
	d.ID, _ = a["id"].(string)
	d.Path, _ = a["path"].(string)
	sample, err := automation.VFXSamples(a, false)
	if err != nil {
		return nil, err
	}
	opts := vfx_workspace.PreviewOptions{Solo: sample.Solo, Moving: sample.Moving, Trigger: sample.Trigger, Parameters: sample.Parameters}
	opts.Revision, _ = a["revision"].(string)
	if v, present := a["resolution"]; present {
		resolution, ok := v.(string)
		if !ok {
			return nil, errors.New("resolution must be a string")
		}
		opts.Resolution = &resolution
	}
	if v, present := a["overdraw"]; present {
		overdraw, ok := v.(bool)
		if !ok {
			return nil, errors.New("overdraw must be a boolean")
		}
		opts.Overdraw = &overdraw
	}
	if v, present := a["qualityPercent"]; present {
		n, ok := v.(int64)
		if !ok || n < 25 || n > 100 {
			return nil, errors.New("qualityPercent must be 25, 50, 75 or 100")
		}
		opts.QualityPercent = new(int(n))
	}
	if a["time"] != nil {
		opts.Time = &sample.Times[0]
	}
	if v, present := a["playing"]; present {
		playing, ok := v.(bool)
		if !ok {
			return nil, errors.New("playing must be a boolean")
		}
		opts.Playing = &playing
	}
	if err := w.Publish(&d, opts, nil); err != nil {
		return nil, err
	}
	if ed.currentWorkspace != w {
		if err := ed.SelectWorkspace(w.ID()); err != nil {
			return nil, err
		}
	}
	return w.AutomationState(false)
}

// SaveVFX uses the same project lock, permission checks and asset events as
// all other native documents. Publish also validates any unsaved artist edits
// and prepares the new playback before the file is touched.
func (l *liveAdapter) SaveVFX(ctx context.Context, before *authoring.Document, draft *authoring.VFXDraft, revision string) (session.Args, error) {
	return l.WriteContent(ctx, before, func(ctx context.Context, d *authoring.Document) (session.Args, error) {
		w, ok := workspaceAs[*vfx_workspace.Workspace](l.ed, vfx_workspace.ID)
		if !ok {
			if revision != "" {
				return nil, errors.New("VFX workspace closed during script")
			}
			return draft.Save(ctx, d)
		}
		var result session.Args
		err := w.Publish(draft, vfx_workspace.PreviewOptions{Revision: revision}, func() error {
			var err error
			result, err = draft.Save(ctx, d)
			return err
		})
		return result, err
	})
}

func (l *liveAdapter) captureVFX(ctx context.Context, a session.Args) (mcp.Result, error) {
	if a["path"] != nil || a["id"] != nil || a["transparent"] == true {
		return mcp.Result{}, errors.New("editor capture uses the open VFX workspace and opaque viewport. For additive output use studio='black'")
	}
	o, err := automation.VFXSamples(a, true)
	if err != nil {
		return mcp.Result{}, err
	}
	current := a["time"] == nil && a["times"] == nil
	ed := l.ed
	var capture *vfx_workspace.PreviewCapture
	// All accesses to capture's state, including cancellation cleanup, happen
	// on the host thread. Never wait for another frame on a cancelled request.
	defer func() {
		closed := make(chan struct{})
		ed.host.RunOnMainThread(func() {
			capture.Close()
			close(closed)
		})
		// The next sheet may be requested as soon as this one returns.
		select {
		case <-closed:
		case <-ctx.Done():
		}
	}()
	_, err = l.main(ctx, func() (any, error) {
		w, ok := ed.currentWorkspace.(*vfx_workspace.Workspace)
		if !ok {
			return nil, errors.New("preview an effect in the VFX workspace before capture")
		}
		if current {
			state, err := w.AutomationState(false)
			if err != nil {
				return nil, err
			}
			o.Times[0] = state["time"].(float64)
		}
		var err error
		variation, _ := a["variationData"].([]byte)
		settings := vfx_workspace.PreviewOptions{QualityPercent: o.Quality, Resolution: o.Resolution, Overdraw: o.Overdraw}
		capture, err = w.BeginCapture(o.Times, o.Solo, variation, settings)
		if err == nil {
			var center *matrix.Vec3
			if a["lookAt"] != nil {
				center = &o.LookAt
			}
			option := func(key string, value matrix.Float) *matrix.Float {
				if a[key] != nil {
					return &value
				}
				return nil
			}
			if a["yaw"] != nil || a["pitch"] != nil || a["span"] != nil || center != nil || o.Studio != "" || a["exposure"] != nil {
				aspect := matrix.Float(o.Width/o.Columns) / matrix.Float(o.Height/o.Rows())
				err = capture.SetView(option("yaw", o.Yaw), option("pitch", o.Pitch), option("span", o.Span), center, o.Studio, option("exposure", o.Exposure), aspect)
			}
		}
		if err == nil && o.Moving != nil {
			capture.SetMoving(*o.Moving)
		}
		if err == nil && o.Trigger != nil {
			err = capture.SetTrigger(*o.Trigger)
		}
		if err == nil && o.Parameters != nil {
			err = capture.SetParameters(o.Parameters)
		}
		return nil, err
	})
	if err != nil {
		return mcp.Result{}, err
	}
	order := o.Order()
	sheet := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	draw.Draw(sheet, sheet.Bounds(), image.Black, image.Point{}, draw.Src)
	frames := make([]session.Args, len(order))
	for _, i := range order {
		var frame session.Args
		for frame == nil {
			raw, err := l.main(ctx, func() (any, error) { return capture.Sample(&o.Times[i]) })
			if err != nil {
				return mcp.Result{}, err
			}
			frame = raw.(session.Args)
		}
		if o.ProfileFrames != 0 {
			gpu, err := l.profileVFXGPU(ctx, session.Args{"frames": int64(o.ProfileFrames)})
			if err != nil {
				return mcp.Result{}, err
			}
			frame["gpu"] = gpu
		}
		for _, k := range []string{"yaw", "pitch", "studio", "exposure", "span", "lookAt"} {
			if v, ok := a[k]; ok {
				frame[k] = v
			}
		}
		shot, err := aidriver.Capture(ctx, ed.host, session.Args{"target": "window", "settle": cmp.Or[any](a["settle"], 3)})
		if err != nil {
			return mcp.Result{}, err
		}
		img, err := png.Decode(bytes.NewReader(shot.PNG))
		if err != nil {
			return mcp.Result{}, err
		}
		raw, err := l.main(ctx, func() (any, error) {
			if _, err := capture.Sample(nil); err != nil {
				return nil, err
			}
			x, y, w, h := ed.stageView.ViewportRect()
			sx := float32(img.Bounds().Dx()) / float32(ed.host.Window.Width())
			sy := float32(img.Bounds().Dy()) / float32(ed.host.Window.Height())
			return image.Rect(int(x*sx), int(y*sy), int((x+w)*sx), int((y+h)*sy)).Intersect(img.Bounds()), nil
		})
		if err != nil {
			return mcp.Result{}, err
		}
		src := raw.(image.Rectangle)
		if src.Empty() {
			return mcp.Result{}, errors.New("empty VFX viewport")
		}
		// Keep the viewport aspect ratio even for tall or narrow sheet cells.
		w, h := o.Width/o.Columns, o.Height/o.Rows()
		if a["span"] != nil {
			// SetView framed the subject for this crop. Leave the artist's
			// full viewport intact for captures without a requested span.
			cw, ch := max(1, min(src.Dx(), src.Dy()*w/h)), max(1, min(src.Dy(), src.Dx()*h/w))
			start := src.Min.Add(image.Pt((src.Dx()-cw)/2, (src.Dy()-ch)/2))
			src = image.Rectangle{Min: start, Max: start.Add(image.Pt(cw, ch))}
			draw.ApproxBiLinear.Scale(sheet, image.Rect(0, 0, w, h).Add(image.Pt(i%o.Columns*w, i/o.Columns*h)), img, src, draw.Src, nil)
			frames[i] = frame
			continue
		}
		dw, dh := max(1, min(w, h*src.Dx()/src.Dy())), max(1, min(h, w*src.Dy()/src.Dx()))
		x, y := i%o.Columns*w+(w-dw)/2, i/o.Columns*h+(h-dh)/2
		draw.ApproxBiLinear.Scale(sheet, image.Rect(x, y, x+dw, y+dh), img, src, draw.Src, nil)
		frames[i] = frame
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		return mcp.Result{}, err
	}
	meta := session.Args{"target": "vfx", "name": frames[0]["name"], "renderer": "Vulkan editor viewport", "moving": frames[0]["moving"], "trigger": frames[0]["trigger"],
		"overrides": frames[0]["overrides"],
		"width":     o.Width, "height": o.Height, "rows": o.Rows(), "columns": o.Columns, "frames": frames, "solo": o.Solo}
	if len(frames) == 1 {
		meta["time"] = o.Times[0]
	}
	return mcp.Result{Data: meta, PNG: buf.Bytes()}, ctx.Err()
}
