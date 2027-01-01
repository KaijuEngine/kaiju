package motion_workspace

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motionexport"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type productionState struct {
	status       string
	open         bool
	cancel       context.CancelFunc
	result       <-chan productionResult
	progress     *atomic.Int32
	shown, total int
}

type productionResult struct {
	describe func(*localization.Messages) string
	status   string
	samples  []fields
	image    *image.RGBA
	err      error
}

// Keep the automation snapshot in English. Only the displayed log
// uses the editor locale, even when a worker produced the result.
func (w *Workspace) outputLog(status, text string) {
	w.production.status = status
	w.label("moLog", text)
	w.el("moLog").SetAttribute("title", text)
}

// The panel owns its job. Exporting through MCP still requires the separate
// motion.export save grant. An editor control cannot start a disk write.
func (w *Workspace) controlOutput(action string) error {
	if w.Doc == nil || !w.opened {
		return errors.New("open Motion FX first")
	}
	switch action {
	case "open":
		w.productionAction(w.el("moOutput"))
	case "close":
		if w.production.cancel != nil {
			return errors.New("wait for the output job or cancel it first")
		}
		w.closeProduction()
	case "cancel":
		if w.production.cancel == nil {
			return errors.New("no artist output job is running")
		}
		w.productionAction(w.el("moStop"))
	default:
		return errors.New("unknown output control")
	}
	return nil
}

func (w *Workspace) closeProduction() {
	p := &w.production
	if !p.open {
		return
	}
	if p.cancel != nil {
		p.cancel()
		// Don't allow the editor to tear down the project while the worker
		// still owns a media reader or is cleaning up an incomplete file.
		<-p.result
	}
	*p = productionState{}
	w.refresh()
}

func (w *Workspace) productionAction(e *element) {
	p := &w.production
	action := e.Attribute("id")
	switch action {
	case "moOutput":
		if w.proposal != nil || w.inspector.editSource || p.open {
			return
		}
		w.stopGesture()
		w.pause()
		p.open = true
		x, y := w.comp.Canvas.Size()
		k := min(1, 4096/float64(max(x, y)))
		fps := max(1, min(240, int(math.Round(w.comp.FPS))))
		w.setInput("moW", strconv.Itoa(max(1, int(float64(x)*k))))
		w.setInput("moH", strconv.Itoa(max(1, int(float64(y)*k))))
		w.setInput("moRate", strconv.Itoa(fps))
		w.setInput("moLength", strconv.Itoa(max(1, int(math.Ceil((w.duration()-w.time)*float64(fps))))))
		w.setInput("moFrom", strconv.FormatFloat(w.time, 'f', -1, 64))
		w.setInput("moAt", "0")
		w.setInput("moTimes", fmt.Sprintf("0, %g, %g", w.duration()/2, w.duration()))
		if w.time > 0 && w.time != w.duration()/2 && w.time != w.duration() {
			w.setInput("moTimes", fmt.Sprintf("0, %g, %g, %g", w.time, w.duration()/2, w.duration()))
		}
		if w.el("moFile").UI.ToInput().Text() == "" {
			w.setInput("moFile", "Frame.png")
		}
		w.outputLog("Export starts at the time above. Use a fresh name for each render. Video needs FFmpeg and review needs ffprobe.", w.messages().Label("editor.motion.exportStartsAtTheTimeAboveUse", "Export starts at the time above. Use a fresh name for each render. Video needs FFmpeg and review needs ffprobe."))
		w.productionResults(productionResult{})
	case "moStop":
		if p.cancel != nil {
			p.cancel()
			w.outputLog("Cancelling…", w.messages().Label("editor.motion.cancelling", "Cancelling…"))
		}
	case "moReturn":
		if p.cancel != nil {
			w.outputLog("Wait for the job or cancel it before returning.", w.messages().Label("editor.motion.waitForTheJobOrCancelIt", "Wait for the job or cancel it before returning."))
			return
		}
		w.closeProduction()
	default:
		if p.cancel != nil || !p.open {
			return
		}
		w.productionResults(productionResult{})
		if err := w.startProduction(action); err != nil {
			w.outputLog(err.Error(), w.errorText(err))
		}
	}
}

func (w *Workspace) startProduction(action string) error {
	value := func(id string) string { return strings.TrimSpace(w.el(id).UI.ToInput().Text()) }
	doc := w.document()
	name := value("moFile")
	var task func(context.Context) productionResult
	progress := new(atomic.Int32)
	total := 0
	if action == "moDecode" {
		at, err := strconv.ParseFloat(value("moAt"), 64)
		if err != nil {
			return errors.New("enter video time in seconds")
		}
		task = func(ctx context.Context) productionResult { return decodeMotion(ctx, doc, name, at) }
	} else {
		var opt motionexport.Options
		opt.Width, _ = strconv.Atoi(value("moW"))
		opt.Height, _ = strconv.Atoi(value("moH"))
		var times []float64
		if action == "moCheck" {
			for _, raw := range strings.Split(value("moTimes"), ",") {
				t, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
				if err != nil {
					return errors.New("enter sample times in seconds separated by commas")
				}
				times = append(times, t)
			}
		} else {
			var err error
			opt.Time, err = strconv.ParseFloat(value("moFrom"), 64)
			if err != nil {
				return errors.New("enter start time in seconds")
			}
			if !strings.EqualFold(filepath.Ext(name), ".png") {
				opt.FPS, _ = strconv.Atoi(value("moRate"))
				opt.Frames, _ = strconv.Atoi(value("moLength"))
			}
			if err := motionexport.Validate(name, opt); err != nil {
				return err
			}
			total = max(1, opt.Frames)
		}
		c, err := w.compile(w.draft)
		if err != nil {
			return err
		}
		if !maps.Equal(w.links, c.links) {
			c.Canvas.Close()
			return errors.New("linked content changed, reopen and review before rendering")
		}
		automation.UseMotionMedia(c.Canvas, doc)
		task = func(ctx context.Context) productionResult {
			defer c.Canvas.Close()
			if times != nil {
				report, err := automation.SampleMotion(ctx, c.Canvas, opt.Width, opt.Height, times, true)
				if err != nil {
					return productionResult{err: err}
				}
				passed := report["valid"] == true
				describe := func(m *localization.Messages) string {
					status := m.Label("editor.animUI.samplesPassed", "All samples passed")
					if !passed {
						status = m.Label("editor.animUI.sampleFailed", "Sample failed")
					}
					return fmt.Sprintf("%s   ·   %d × %d   ·   %s", status, opt.Width, opt.Height, m.Label("editor.animUI.sampleInfo", "CPU raster time and estimated batches"))
				}
				return productionResult{describe: describe, status: describe(nil), samples: report["frames"].([]fields)}
			}
			return renderMotion(ctx, doc, c.Canvas, name, opt, progress)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan productionResult, 1)
	w.outputSerial++
	w.production = productionState{open: true, cancel: cancel, result: result, progress: progress, total: total}
	w.outputLog("Working…", w.messages().Label("editor.motion.working", "Working…"))
	go func() { result <- task(ctx) }()
	w.refresh()
	return nil
}

func renderMotion(ctx context.Context, doc *authoring.Document, c *motion.Canvas, name string, opt motionexport.Options, progress *atomic.Int32) productionResult {
	var info motionexport.Result
	_, err := doc.WriteMotion(func(root *os.Root) (fields, error) {
		var err error
		info, err = motionexport.WriteWithProgress(ctx, c, root, name, opt, func(n int) { progress.Store(int32(n)) }, ctx.Err)
		return nil, err
	})
	describe := func(m *localization.Messages) string {
		return m.FormatLabel("editor.animUI.wrote", "Wrote Motion/{file}   ·   {width} × {height}   ·   {frames} frame(s)", localization.Args{"file": name, "width": info.Width, "height": info.Height, "frames": info.Frames})
	}
	return productionResult{describe: describe, status: describe(nil), err: err}
}

func decodeMotion(ctx context.Context, doc *authoring.Document, name string, t float64) productionResult {
	v, err := doc.OpenMotionVideo(ctx, name)
	if err != nil {
		return productionResult{err: err}
	}
	defer v.Close()
	frames, err := v.Decode(ctx, []float64{t}, 512, 288)
	if err != nil {
		return productionResult{err: err}
	}
	f := frames[0]
	prefix := fmt.Sprintf("%s   ·   %s   ·   %d × %d   ·   ", name, v.Codec, v.Width, v.Height)
	fps, index, total := v.FPS, f.Index+1, v.Frames
	describe := func(m *localization.Messages) string {
		return prefix + m.FormatLabel("editor.animUI.frameInfo", "{fps} fps   ·   frame {index} of {total}", localization.Args{"fps": fps, "index": index, "total": total})
	}
	return productionResult{image: f.Image, describe: describe, status: describe(nil)}
}

func (w *Workspace) pollProduction() {
	p := &w.production
	if p.cancel == nil {
		return
	}
	select {
	case r := <-p.result:
		p.shown = int(p.progress.Load())
		p.cancel()
		p.cancel, p.result = nil, nil
		w.productionResults(r)
	default:
		if n := int(p.progress.Load()); n != p.shown {
			p.shown = n
			w.outputLog(fmt.Sprintf("Rendering   %d / %d", n, p.total), w.messages().FormatLabel("editor.animUI.render", "Rendering   {count} / {total}", localization.Args{"count": n, "total": p.total}))
		}
	}
}

func (w *Workspace) productionResults(r productionResult) {
	w.display("moStop", w.production.cancel != nil)
	w.display("moDecoded", r.image != nil)
	w.refresh()
	for i := range 16 {
		k := strconv.Itoa(i)
		w.display("moSampleRow"+k, i < len(r.samples))
		if i < len(r.samples) {
			f := r.samples[i]
			text := fmt.Sprintf("%.4f s    ·    %.2f ms    ·    %s", f["time"], f["cpuMs"], w.messages().FormatLabel("editor.animUI.geometry", "Triangles  {triangles}    ·    Batches  {batches}", localization.Args{"triangles": f["triangles"], "batches": f["batches"]}))
			if f["error"] != nil {
				text = fmt.Sprintf("%.4f s    ·    %v", f["time"], w.diagnostic(fmt.Sprint(f["error"])))
			}
			w.label("moSample"+k, text)
			w.el("moSample"+k).SetAttribute("title", text)
		}
	}
	if r.err != nil {
		w.outputLog(r.err.Error(), w.errorText(r.err))
		return
	}
	if r.describe != nil {
		w.outputLog(r.status, r.describe(w.messages()))
	}
	if r.image == nil {
		return
	}
	cache := w.Host.TextureCache()
	const key = "__editor/motion/review"
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if !ok {
		var err error
		tex, err = cache.InsertRawTexture(key, r.image.Pix, 512, 288, textures.TextureFilterLinear)
		if err != nil {
			w.outputLog(err.Error(), w.errorText(err))
			return
		}
	} else {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 512, 288}, Pixels: r.image.Pix}})
	}
	panel := w.el("moDecoded").UIPanel
	panel.SetBackground(tex)
	panel.SetColor(matrix.ColorWhite())
}
