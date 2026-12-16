package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"runtime"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// Replay inside the worker so a long recording doesn't stream every 4K frame
// through the editor or include PNG encoding and GPU readback in the budget.
func verifyUIWorker(host *engine.Host, doc *document.Document, s *uiShot, out io.Writer, w, h int, problems func() []string, drain func() []string) error {
	p := StudioProfile{}
	clock := s.Seconds
	inputs := s.Inputs
	if len(inputs) == 0 {
		// Static captures sample steady-state cost at the requested frozen time.
		inputs = make([]StudioInput, 8)
		for i := range inputs {
			inputs[i] = StudioInput{X: -1, Y: -1, Pause: true}
		}
	} else {
		doc.ResumeAnimations()
	}
	events := []string{}
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	for i, input := range inputs {
		if err := playUIInput(host, doc, input, w, h, &clock, &p); err != nil {
			return fmt.Errorf("frame %d: %w", i+1, err)
		}
		batch := drain()
		if len(batch) > 64 || len(events)+len(batch) > 256 {
			return errors.New("too many UI action events")
		}
		events = append(events, batch...)
	}
	runtime.ReadMemStats(&end)
	p.AllocBytes = float64(end.TotalAlloc-start.TotalAlloc) / float64(p.Frames)
	p.UpdateMs /= float64(p.Frames)
	p.FrameMs /= float64(p.Frames)
	p.RenderMs = p.FrameMs - p.UpdateMs
	if uiStylePending(doc) {
		return errors.New("unsettled styles at end of scenario, record another frame")
	}
	pixels, err := host.Window.GpuInstance.PrimaryDevice().ScreenshotRGBA()
	if err != nil {
		return err
	}
	if len(pixels) != 4*w*h {
		return errors.New("incomplete UI screenshot")
	}
	diagnostics := problems()
	if s.HUD != nil {
		for _, e := range doc.Elements {
			path := e.Attribute("data-kui-path")
			if e.UIPanel == nil || path == "" {
				continue
			}
			for _, child := range e.Children {
				if child.UI != nil && child.IsText() && child.UI.IsType(ui.ElementTypeLabel) {
					s.HUD.Add(path, child.UI.ToLabel())
				}
			}
		}
	}
	metrics, focus, err := verifyUIMetrics(doc, w, h)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err = enc.Encode(&buf, &image.RGBA{Pix: pixels, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}); err != nil {
		return err
	}
	data := Args{"metrics": metrics, "actions": events, "focus": focus, "profile": p, "seconds": clock, "diagnostics": diagnostics}
	if s.HUD != nil {
		data["hud"] = s.HUD.Report()
	}
	return json.NewEncoder(out).Encode(productionReply{data, buf.Bytes()})
}

// Inspect only after the last render. Walk actual document keyboard navigation
// after capturing pixels and measurements, since Tab itself changes the state.
func verifyUIMetrics(doc *document.Document, w, h int) (Args, string, error) {
	metrics := Args{}
	trace := doc.NewStyleInspector()
	names := map[string]bool{}
	for _, e := range doc.Elements {
		if e.Data == "label" && e.UI != nil && e.UI.IsActive() && hasStudioLabel(e) {
			names[e.Attribute("for")] = true
		}
	}
	focus := ""
	paths := map[*ui.UI]string{}
	for _, e := range doc.Elements {
		path := e.Attribute("data-kui-path")
		if e.UIPanel == nil || path == "" {
			continue
		}
		if _, seen := metrics[path]; seen {
			return nil, "", fmt.Errorf("duplicate UI path %q", path)
		}
		paths[e.UI] = path
		if e.UI == doc.FocusedUI() {
			focus = path
		}
		m := trace.Measure(e, w, h)
		m["tag"] = e.Data
		m["active"] = e.UI.IsActive()
		m["scrollX"], m["scrollY"] = e.UIPanel.ScrollX()/e.UIScale(), e.UIPanel.ScrollY()/e.UIScale()
		if e.IsTextArea() {
			// The inner virtual list owns scrolling, not the outer panel.
			area := e.UI.ToTextArea()
			first, last := area.VisibleLineRange()
			m["scrollY"], m["maxScrollY"] = area.ScrollY()/e.UIScale(), area.MaxScrollY()/e.UIScale()
			m["lineCount"], m["firstLine"], m["lastLine"] = area.LineCount(), first, last
			m["realizedLines"] = last - first + 1
		}
		m["control"] = e.IsButton() || e.IsInput() || e.IsTextArea() || e.IsSelect() || e.HasAttribute("onclick")
		m["disabled"] = e.UI.IsDisabled()
		id := e.Attribute("id")
		named := hasStudioLabel(e) || id != "" && names[id]
		for a := e.Parent.Value(); a != nil; a = a.Parent.Value() {
			if a.Data == "label" && hasStudioLabel(a) {
				named = true
			}
		}
		m["named"] = named
		m["reachable"] = false
		paint := e.UI.PaintModel()
		m["hit"] = e.UI.IsActive() && !e.UI.IsDisabled() && e.UI.PaintContainsPoint(matrix.Vec2{paint[12], paint[13]})
		opacity := e.UIPanel.CSSOpacity()
		for a := e.Parent.Value(); a != nil; a = a.Parent.Value() {
			if a.UIPanel != nil {
				opacity *= a.UIPanel.CSSOpacity()
			}
		}
		m["opacity"] = opacity
		for _, child := range e.Children {
			if child.UI == nil || !child.IsText() || !child.UI.IsActive() || !child.UI.IsType(ui.ElementTypeLabel) {
				continue
			}
			measured := child.UI.ToLabel().Measure()
			size := e.UI.Layout().PixelSize()
			if measured.X() > size.X()+1 || measured.Y() > size.Y()+1 {
				m["textOverflow"] = true
			}
		}
		metrics[path] = m
	}
	seen := map[*ui.UI]bool{}
	for i := 0; i <= len(doc.Elements); i++ {
		if err := doc.HandleKey("Tab"); err != nil {
			return nil, "", err
		}
		f := doc.FocusedUI()
		if f == nil || seen[f] {
			break
		}
		seen[f] = true
		if path := paths[f]; path != "" {
			metrics[path].(Args)["reachable"] = true
		}
	}
	return metrics, focus, nil
}

func hasStudioLabel(e *document.Element) bool {
	if e.IsText() && strings.TrimSpace(e.Data) != "" {
		return true
	}
	for _, key := range []string{"aria-label", "alt", "title"} {
		if strings.TrimSpace(e.Attribute(key)) != "" {
			return true
		}
	}
	if e.IsButton() && e.Attribute("value") != "" {
		return true
	}
	for _, child := range e.Children {
		if child.UI != nil && child.UI.IsActive() && hasStudioLabel(child) {
			return true
		}
	}
	return false
}
