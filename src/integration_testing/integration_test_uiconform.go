package integration_testing

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/rendering"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/integration_testing/nescase"
)

func loadNESInputs(db assets.Database, m nescase.Manifest, c nescase.Case) ([]byte, []byte, error) {
	html, err := db.Read(c.HTML)
	if err != nil || m.Stylesheet == "" {
		return html, nil, err
	}
	css, err := db.Read(m.Stylesheet)
	if err != nil {
		return nil, nil, err
	}
	return html, css, nil
}
func saveNESScreenshot(path string, capture func() (image.Image, error)) error {
	shot, err := capture()
	if err != nil {
		return err
	}
	if shot == nil || shot.Bounds().Empty() {
		return fmt.Errorf("GPU returned an empty screenshot")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, shot); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

func nesSnapshot(doc *document.Document) (string, bool, []string) {
	var b strings.Builder
	pending := false
	var dirty []string
	observe := func(i int, e *document.Element) {
		if e == nil || e.UI == nil || !e.UI.IsActive() {
			return
		}
		fmt.Fprintf(&b, "%d:%v:%v:%v;", i, e.UI.Entity().Transform.WorldPosition(), e.UI.Layout().PixelSize(), e.UI.ShaderData())
		if e.Stylizer.HasPendingStyle() {
			pending = true
			dirty = append(dirty, fmt.Sprintf("%d:%s#%s", i, e.Data, e.Attribute("id")))
		}
	}
	for i, e := range doc.Elements {
		observe(i, e)
		for _, g := range e.Generated {
			observe(i, g)
		}
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.String()))), pending, dirty
}

type nesFrames struct {
	host          *engine.Host
	doc           *document.Document
	c             nescase.Case
	ready         nescase.Readiness
	actions       []nescase.Action
	out           string
	hashes        map[string]string
	frames, limit int
	clockSet      bool
	observed      map[uint64]string
	observedMu    sync.Mutex
}

func newNESFrames(h *engine.Host, d *document.Document, c nescase.Case, limit int) *nesFrames {
	d.SeekAnimations(0)
	f := &nesFrames{host: h, doc: d, c: c, limit: limit, actions: nesPointerActions(c.Actions), observed: make(map[uint64]string)}
	d.StyleTrace = func(r style.Rule, err error) {
		if r.SourceAsset != "engine/ui/markup/css/testdata/nes.min.css" {
			return
		}
		f.observedMu.Lock()
		defer f.observedMu.Unlock()
		if err != nil {
			f.observed[r.Declaration] = err.Error()
		} else if _, exists := f.observed[r.Declaration]; !exists {
			f.observed[r.Declaration] = ""
		}
	}
	// Observe the initial cascade too, including content:none and inherited
	// properties on html, whose effects precede the first layout pass.
	d.ApplyStyles()
	return f
}

// Step the fixture only after the previous frame was actually presented.
// Action dispatch runs after window polling, before the next UI update.
func (f *nesFrames) afterRender(device *rendering.GPUDevice, frame engine.RenderFrame) {
	f.frames++
	signature, pending, ids := nesSnapshot(f.doc)
	settled := f.ready.Observe(signature, true, !pending)
	if f.frames > f.limit {
		if err := f.save(device, "unsettled"); err != nil {
			panic(err)
		}
		panic(fmt.Errorf("layout did not settle after %d frames; pending IDs %v", f.limit, ids))
	}
	if settled && len(f.actions) > 0 {
		a := f.actions[0]
		f.actions = f.actions[1:]
		f.host.RunNextFrame(func() {
			if err := nesApplyAction(f.host, f.doc, a); err != nil {
				panic(err)
			}
		})
		f.ready = nescase.Readiness{}
	} else if settled && !f.clockSet {
		f.host.RunNextFrame(func() { f.doc.SeekAnimations(f.c.ClockMS / 1000) })
		f.clockSet = true
		f.ready = nescase.Readiness{}
	} else if settled {
		if err := f.save(device, "engine"); err != nil {
			panic(err)
		}
		os.Exit(0)
	}
	f.host.RunAfterRender(f.afterRender)
}

func (f *nesFrames) save(device *rendering.GPUDevice, name string) error {
	if err := saveNESScreenshot(filepath.Join(f.out, name+".png"), func() (image.Image, error) {
		pixels, width, height, err := captureScreenshotPixels(device)
		if err != nil {
			return nil, err
		}
		return &image.RGBA{Pix: pixels, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}, f.c.ValidatePixels(width, height)
	}); err != nil {
		return err
	}
	data, err := f.metadata()
	if err != nil {
		return err
	}
	if name == "unsettled" {
		data["status"] = "UNSETTLED"
	}
	data["backend"] = "vulkan"
	data["inputHashes"] = f.hashes
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(f.out, name+".json"), b, 0644)
}

func init() { tests["uiconform"] = integrationTestUIConform }

func integrationTestUIConform(h *engine.Host) {
	if engine.LaunchParams.RenderThread {
		panic("uiconform requires -renderthread=false")
	}
	suite := os.Getenv("KAIJU_NES_SUITE")
	out := os.Getenv("KAIJU_NES_OUT")
	if out == "" {
		panic("KAIJU_NES_OUT required")
	}
	b, err := os.ReadFile(filepath.Join("src", suite))
	if err != nil {
		panic(err)
	}
	m, err := nescase.Decode(b)
	if err != nil {
		panic(err)
	}
	hashes, err := m.VerifyInputs("src")
	if err != nil {
		panic(err)
	}
	hashes[suite] = nescase.Hash(b)
	c, err := m.Case(os.Getenv("KAIJU_NES_CASE"))
	if err != nil {
		panic(err)
	}
	if err := nescase.NativeSupport(c); err != nil {
		panic(err)
	}
	if rendering.UIScale != float32(c.DPR) {
		panic("UI scale must match fixture DPR")
	}
	html, _, err := loadNESInputs(h.AssetDatabase(), m, c)
	if err != nil {
		panic(err)
	}
	face := rendering.FontFace(m.Font.Family)
	if !h.FontCache().HasFace(face) || !h.AssetDatabase().Exists(m.Font.Family+".png") {
		panic("missing font atlas: " + m.Font.Family)
	}
	// Launch runs on an updater worker. Resize on the window thread and
	// exclude native window decorations from the fixture's pixel dimensions.
	h.RunNextFrame(func() {
		h.FontCache().PreloadFace(face)
		h.Window.RemoveBorder()
		nesResize(h, c.Width, c.Height)
	})
	limit, err := strconv.Atoi(os.Getenv("KAIJU_NES_MAX_FRAMES"))
	if err != nil || limit < 3 {
		panic("invalid KAIJU_NES_MAX_FRAMES")
	}
	h.RunAfterFrames(3, func() {
		man := new(ui.Manager)
		man.Init(h)
		doc := markup.DocumentFromHTMLStringStandard(man, string(html), "", c.HTML, nil, nil, nil)
		f := newNESFrames(h, doc, c, limit)
		f.out, f.hashes = out, hashes
		h.RunAfterRender(f.afterRender)
	})
}

func (f *nesFrames) metadata() (map[string]any, error) {
	c, h := f.c, f.host
	win := h.Window
	metrics := map[string]any{}
	for _, id := range c.Measure {
		e, ok := f.doc.GetElementById(id)
		if !ok || e.UI == nil {
			return nil, fmt.Errorf("missing measurement %s", id)
		}
		metrics[id] = e.RenderMetrics(win.Width(), win.Height())
	}
	controls := map[string]any{}
	for _, e := range f.doc.Elements {
		if id := e.Attribute("id"); id != "" && e.UI != nil && (e.IsProgress() || e.IsSelect() || e.IsInput() || e.IsTextArea()) {
			controls[id] = e.RenderMetrics(win.Width(), win.Height())
		}
	}
	focus := ""
	for _, e := range f.doc.Elements {
		if e.UI != nil && e.UI == f.doc.FocusedUI() {
			focus = e.Attribute("id")
			break
		}
	}
	return map[string]any{"focus": focus, "declarations": f.observed, "controls": controls, "kind": "engine", "status": "CAPTURED", "caseID": c.ID, "width": float64(win.Width()) / c.DPR, "height": float64(win.Height()) / c.DPR, "dpr": c.DPR, "readinessFrames": f.frames, "actions": c.Actions, "clockMs": c.ClockMS, "animationClockSupported": true, "metrics": metrics, "counters": map[string]int{"elements": len(f.doc.Elements), "measured": len(metrics), "controls": len(controls)}}, nil
}
