package automation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/automation/mcp"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

// uiShot carries only the compiled document. The worker has its own window,
// input, clock and asset index, independent of any editor preview panel.
type uiShot struct {
	Play          bool
	Verify        bool
	HUD           *ui.HUDCheck
	Inputs        []StudioInput
	Actions       []string
	HTML          string
	Backdrop      string
	Width, Height int
	DPR, Seconds  float64
}

// StudioView describes preview-only inputs. A gameplay reference is drawn
// beneath the document and cannot participate in its CSS or input handling.
type StudioView struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Seconds  float64 `json:"seconds"`
	DPR      float64 `json:"dpr"`
	Backdrop string  `json:"backdrop,omitempty"`
}

func (s uiShot) dimensions() (int, int, error) {
	// Only kui.Compile output belongs here. Never run template actions or
	// document scripts while generating a preview.
	lower := strings.ToLower(s.HTML)
	if !strings.HasPrefix(lower, "<!doctype html>") || strings.Contains(lower, "{{") ||
		strings.Contains(lower, "<script") || strings.Contains(lower, "<link") {
		return 0, 0, errors.New("UI capture requires a static compiled .kui document with embedded styles")
	}
	return (StudioView{Width: s.Width, Height: s.Height, DPR: s.DPR, Seconds: s.Seconds}).dimensions()
}

func (s StudioView) dimensions() (int, int, error) {
	if s.Width < 64 || s.Height < 64 || s.Width > 4096 || s.Height > 4096 ||
		!(s.DPR >= .5 && s.DPR <= 4 && s.Seconds >= 0 && s.Seconds <= 86400) {
		return 0, 0, errors.New("UI capture requires 64..4096 logical pixels, DPR 0.5..4 and time 0..86400")
	}
	w, h := float64(s.Width)*s.DPR, float64(s.Height)*s.DPR
	if w != math.Round(w) || h != math.Round(h) || w > 4096 || h > 4096 {
		return 0, 0, errors.New("UI capture dimensions times DPR must be whole pixels up to 4096")
	}
	return int(w), int(h), nil
}

// RenderStudio captures a compiled .kui document in a hidden Vulkan worker.
func RenderStudio(ctx context.Context, root, html string, width, height int, seconds float64) (mcp.Result, error) {
	return RenderStudioScaled(ctx, root, html, width, height, seconds, 1)
}

// RenderStudioScaled measures in CSS pixels and captures in physical pixels.
func RenderStudioScaled(ctx context.Context, root, html string, width, height int, seconds, dpr float64) (mcp.Result, error) {
	return (StudioView{Width: width, Height: height, Seconds: seconds, DPR: dpr}).Render(ctx, root, html)
}

func (v StudioView) Render(ctx context.Context, root, html string) (mcp.Result, error) {
	s := &uiShot{HTML: html, Width: v.Width, Height: v.Height, DPR: v.DPR, Seconds: v.Seconds, Backdrop: v.Backdrop}
	w, h, err := s.dimensions()
	if err != nil {
		return mcp.Result{}, err
	}
	return runProduction(ctx, productionRequest{Root: root, Width: w, Height: h, UI: s})
}

func renderUIWorker(r productionRequest, writer io.Writer) error {
	s := r.UI
	w, h, err := s.dimensions()
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(r.Root)
	if err != nil {
		return err
	}
	defer root.Close()
	files := &pfs.FileSystem{Root: root}
	cache, err := db.ReadSources(files)
	if err != nil {
		return err
	}
	// Do not load the project's entry point, materials, scripts or shaders.
	adb := &previewAssets{config: lighting.Default()}
	adb.Pfs = files
	var resources []db.CachedContent
	for _, asset := range cache.List() {
		if asset.Config.Type == "Texture" || asset.Config.Type == "Font" {
			resources = append(resources, asset)
		}
	}
	adb.SetProjectContentIndex(resources)
	host := engine.NewHost("Kaiju UI capture", nil, adb)
	host.HiddenWindow = true
	if err = host.Initialize(w, h, 0, 0, nil); err != nil {
		return err
	}
	defer host.Teardown()
	if err = host.InitializeRenderer(); err != nil {
		return err
	}
	if host.UIScale() != float32(s.DPR) {
		return fmt.Errorf("UI scale %v differs from requested %v", host.UIScale(), s.DPR)
	}
	// Even an empty screen needs a color attachment for the final composite.
	base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		return err
	}
	host.Drawings.RequireWorldPass(base)
	man := new(ui.Manager)
	man.Init(host)
	if s.Backdrop != "" {
		asset, err := cache.Read(s.Backdrop)
		if err != nil || asset.Missing || asset.Virtual || asset.Id() != s.Backdrop || asset.Config.Type != "Texture" {
			return errors.New("backdrop requires an indexed project texture ID")
		}
		if err := db.ValidateSourcePath(files, asset.Path); err != nil {
			return err
		}
		texture, err := host.TextureCache().Texture(s.Backdrop, textures.TextureFilterLinear)
		if err != nil {
			return err
		}
		panel := man.Add().ToPanel()
		panel.Init(texture, ui.ElementTypePanel)
		panel.DontFitContent()
		panel.SetPointerEvents(-1)
		panel.Base().Layout().SetZ(-1)
		panel.Base().Layout().Scale(float32(w), float32(h))
	}
	if s.Play || s.Verify {
		return playWorker(host, man, s, writer, w, h)
	}
	doc := markup.DocumentFromHTMLStringStandard(man, s.HTML, "", "preview.kui", nil, nil, nil)
	if len(doc.Elements) == 0 {
		return errors.New("UI document did not create a body")
	}
	defer doc.Destroy()
	problems := traceUIStyles(doc)
	pixels, frames, err := startUI(host, doc, w, h, s.Seconds)
	if err != nil {
		return err
	}
	metrics := Args{}
	trace := doc.NewStyleInspector()
	for _, e := range doc.Elements {
		if e.UIPanel == nil {
			continue
		}
		if path := e.Attribute("data-kui-path"); path != "" {
			if _, found := metrics[path]; found {
				return fmt.Errorf("duplicate rendered UI path %q", path)
			}
			metrics[path] = trace.Measure(e, w, h)
		}
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, &image.RGBA{Pix: pixels, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}); err != nil {
		return err
	}
	data := Args{"target": "ui", "renderer": productionRenderer(host.Window.GpuInstance.PrimaryDevice()), "width": w, "height": h, "viewportWidth": s.Width, "viewportHeight": s.Height, "dpr": s.DPR, "time": s.Seconds, "readinessFrames": frames, "metrics": metrics}
	data["diagnostics"] = problems()
	if s.Backdrop != "" {
		data["backdrop"] = s.Backdrop
	}
	return json.NewEncoder(writer).Encode(productionReply{data, buf.Bytes()})
}

// Observe active processor errors through initial styles and any later input.
func traceUIStyles(doc *document.Document) func() []string {
	var mu sync.Mutex
	problems := map[string]bool{}
	doc.StyleTrace = func(rule style.Rule, err error) {
		if err != nil {
			mu.Lock()
			if len(problems) < 64 {
				problems[fmt.Sprintf("%s: %.128s (%v)", rule.Property, rule.RawValue, err)] = true
			}
			mu.Unlock()
		}
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		diagnostics := make([]string, 0, len(problems))
		for message := range problems {
			diagnostics = append(diagnostics, message)
		}
		slices.Sort(diagnostics)
		return diagnostics
	}
}

func startUI(host *engine.Host, doc *document.Document, w, h int, seconds float64) ([]byte, int, error) {
	doc.ApplyStyles()
	doc.SeekAnimations(0)
	if seconds != 0 {
		// Resolve layout-dependent animation endpoints at the starting frame.
		if _, _, err := settleUI(host, doc, w, h); err != nil {
			return nil, 0, err
		}
		doc.SeekAnimations(seconds)
	}
	return settleUI(host, doc, w, h)
}

// Require three consecutive clean, identical presented frames at the selected
// animation time. A skipped presentation or an unsettled document cannot pass.
func settleUI(host *engine.Host, doc *document.Document, w, h int) ([]byte, int, error) {
	device := host.Window.GpuInstance.PrimaryDevice()
	var previous [32]byte
	stable := 0
	presented := false
	hook := func(*rendering.GPUDevice, engine.RenderFrame) { presented = true }
	host.RunAfterRender(hook)
	for frame := 1; frame <= 60; frame++ {
		host.RunNextFrame(func() { host.Window.Mouse.TeleportTo(-1, -1, float32(w), float32(h)) })
		host.Update(1.0 / 60)
		host.Render()
		if !presented {
			stable = 0
			continue
		}
		extent := device.LogicalDevice.SwapChain.Extent
		if host.Window.Width() != w || host.Window.Height() != h || int(extent.X()) != w || int(extent.Y()) != h {
			return nil, frame, fmt.Errorf("expected UI viewport %dx%d, got %dx%d on swapchain %v", w, h, host.Window.Width(), host.Window.Height(), extent)
		}
		if !uiStylePending(doc) {
			pixels, err := device.ScreenshotRGBA()
			if err != nil {
				return nil, frame, err
			}
			if len(pixels) != 4*w*h {
				return nil, frame, errors.New("incomplete UI screenshot")
			}
			signature := sha256.Sum256(pixels)
			if signature != previous {
				stable = 0
			}
			stable++
			previous = signature
			if stable >= 3 {
				return pixels, frame, nil
			}
		} else {
			stable = 0
		}
		presented = false
		host.RunAfterRender(hook)
	}
	return nil, 60, errors.New("UI did not settle in 60 frames")
}

func uiStylePending(doc *document.Document) bool {
	for _, e := range doc.Elements {
		if e.UI != nil && e.UI.IsActive() && e.Stylizer.HasPendingStyle() {
			return true
		}
		for _, g := range e.Generated {
			if g != nil && g.UI != nil && g.UI.IsActive() && g.Stylizer.HasPendingStyle() {
				return true
			}
		}
	}
	return false
}
