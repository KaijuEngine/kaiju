package automation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// StudioScenario describes one independent run. Data is compiled by the caller
// against a checked source snapshot. Inputs contain a recording OR Steps a
// shorthand sequence, never both. Neither form runs project callbacks.
type StudioScenario struct {
	Name         string              `json:"name"`
	View         StudioView          `json:"view"`
	Data         Args                `json:"data,omitempty"`
	Inputs       []StudioInput       `json:"inputs,omitempty"`
	Steps        []StudioStep        `json:"steps,omitempty"`
	Requirements []StudioRequirement `json:"requirements,omitempty"`
	Safe         StudioInsets        `json:"safe,omitempty"`
	Tolerance    float64             `json:"tolerance,omitempty"`
}

type StudioInsets struct {
	Left   float64 `json:"left,omitempty"`
	Top    float64 `json:"top,omitempty"`
	Right  float64 `json:"right,omitempty"`
	Bottom float64 `json:"bottom,omitempty"`
}

type StudioRequirement struct {
	Kind     string   `json:"kind"`
	Path     string   `json:"path,omitempty"`
	Other    string   `json:"other,omitempty"`
	Property string   `json:"property,omitempty"`
	Value    string   `json:"value,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
}

type StudioFinding struct {
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

type StudioReport struct {
	Name          string          `json:"name"`
	Passed        bool            `json:"passed"`
	Simulated     bool            `json:"simulated"`
	PNG, Diff     []byte          `json:"-"`
	Metrics       Args            `json:"metrics,omitempty"`
	Focus         string          `json:"focus"`
	Actions       []string        `json:"actions"`
	Failures      []StudioFinding `json:"failures"`
	Warnings      []StudioFinding `json:"warnings"`
	HUDChecked    int             `json:"hudChecked,omitempty"`
	Profile       StudioProfile   `json:"profile"`
	Seconds       float64         `json:"seconds"`
	Compared      bool            `json:"compared"`
	RMS           float64         `json:"rms"`
	ChangedPixels int             `json:"changedPixels"`
}

type StudioProfile struct {
	Frames     int     `json:"frames"`
	UpdateMs   float64 `json:"updateMs"`
	RenderMs   float64 `json:"renderMs"`
	FrameMs    float64 `json:"frameMs"`
	PeakMs     float64 `json:"peakMs"`
	AllocBytes float64 `json:"allocBytes"`
}

const StudioRecordingLimit = 1800

func (s StudioScenario) Validate() error {
	if strings.TrimSpace(s.Name) == "" || len(s.Name) > 128 || strings.ContainsAny(s.Name, "\x00\r\n") {
		return errors.New("expected a scenario name of 1–128 bytes on a single line")
	}
	if _, _, err := s.View.dimensions(); err != nil {
		return err
	}
	i := s.Safe
	if !(i.Left >= 0 && i.Top >= 0 && i.Right >= 0 && i.Bottom >= 0 && i.Left+i.Right < float64(s.View.Width) && i.Top+i.Bottom < float64(s.View.Height)) {
		return errors.New("safe insets must be nonnegative and leave space inside the viewport")
	}
	if !(s.Tolerance >= 0 && s.Tolerance <= 1) {
		return errors.New("expected normalized image tolerance in 0..1")
	}
	if len(s.Requirements) > 128 {
		return errors.New("at most 128 requirements per scenario")
	}
	hud := false
	for idx, r := range s.Requirements {
		if r.Kind == "hud" {
			if hud {
				return errors.New("at most one HUD requirement per scenario")
			}
			hud = true
		}
		if err := r.validate(); err != nil {
			return fmt.Errorf("requirement %d: %w", idx+1, err)
		}
	}
	_, err := s.sequence()
	return err
}

func (s StudioScenario) sequence() ([]StudioInput, error) {
	if len(s.Steps) > 0 {
		if len(s.Inputs) > 0 {
			return nil, errors.New("choose recorded inputs or steps")
		}
		return (studioSequence{Width: s.View.Width, Height: s.View.Height, Steps: s.Steps}).inputs()
	}
	if len(s.Inputs) > StudioRecordingLimit {
		return nil, fmt.Errorf("recording exceeds %d frames", StudioRecordingLimit)
	}
	for idx, f := range s.Inputs {
		if !(f.Delta >= 0 && f.Delta <= .25 && f.X >= -65536 && f.X <= 65536 && f.Y >= -65536 && f.Y <= 65536 && f.ScrollX >= -100 && f.ScrollX <= 100 && f.ScrollY >= -100 && f.ScrollY <= 100) {
			return nil, fmt.Errorf("invalid position, scroll or delta on frame %d", idx+1)
		}
		switch f.Navigate {
		case "", "Tab", "Shift+Tab", "Enter", "Escape", "Space":
		default:
			return nil, fmt.Errorf("invalid navigation on frame %d", idx+1)
		}
		for _, edges := range [][]int{f.Keys, f.Releases} {
			if len(edges) > hid.KeyboardKeyMaximum {
				return nil, fmt.Errorf("too many key events on frame %d", idx+1)
			}
			for _, k := range edges {
				// Native text controls handle clipboard shortcuts. Recorded
				// commands must never read or replace workstation contents.
				if k < 0 || k >= hid.KeyboardKeyMaximum || k == hid.KeyboardKeyLeftCtrl || k == hid.KeyboardKeyRightCtrl || k == hid.KeyboardKeyLeftMeta || k == hid.KeyboardKeyRightMeta {
					return nil, fmt.Errorf("invalid key or unsupported Ctrl/Meta on frame %d", idx+1)
				}
			}
		}
	}
	return s.Inputs, nil
}

func (r StudioRequirement) validate() error {
	if len(r.Path) > 4096 || len(r.Other) > 4096 || len(r.Property) > 256 || len(r.Value) > 4096 {
		return errors.New("requirement field too long")
	}
	if r.Path == "" && r.Kind != "accessible" && r.Kind != "performance" && r.Kind != "action" && r.Kind != "hud" {
		return errors.New("expected a rendered path")
	}
	if r.Min != nil && !(*r.Min >= -1e15 && *r.Min <= 1e15) || r.Max != nil && !(*r.Max >= -1e15 && *r.Max <= 1e15) || r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return errors.New("invalid minimum or maximum")
	}
	// Reject unused fields so misspelled assertions can never silently pass.
	left := r
	left.Kind = ""
	if r.Kind != "performance" && r.Kind != "hud" {
		left.Path = ""
	}
	switch r.Kind {
	case "hud":
		if r.Min != nil && (*r.Min < 1 || *r.Min > 21) {
			return errors.New("hud minimum contrast must be in 1..21")
		}
		left.Min = nil
	case "visible", "absent", "focus", "accessible", "reachable", "hit":
	case "safe":
		if r.Min != nil && *r.Min < 0 {
			return errors.New("safe minimum cannot be negative")
		}
		left.Min = nil
	case "inside", "separate":
		if r.Other == "" || r.Path == r.Other {
			return errors.New("expected a second distinct rendered path")
		}
		left.Other = ""
	case "action":
		if r.Value == "" {
			return errors.New("action requires a handler name in value")
		}
		left.Value = ""
	case "style":
		if r.Property == "" || r.Value == "" {
			return errors.New("style requires property and value")
		}
		left.Property, left.Value = "", ""
	case "metric":
		if !slices.Contains([]string{"x", "y", "width", "height", "scrollX", "scrollY", "maxScrollY", "lineCount", "firstLine", "lastLine", "realizedLines"}, r.Property) || r.Min == nil && r.Max == nil {
			return errors.New("metric requires bounds, scroll or textarea line metrics and min or max")
		}
		left.Property, left.Min, left.Max = "", nil, nil
	case "performance":
		if !slices.Contains([]string{"updateMs", "renderMs", "frameMs", "peakMs", "allocBytes"}, r.Property) || r.Max == nil || *r.Max < 0 {
			return errors.New("performance requires updateMs/renderMs/frameMs/peakMs/allocBytes and nonnegative max")
		}
		left.Property, left.Max = "", nil
	default:
		return fmt.Errorf("unknown requirement kind %q", r.Kind)
	}
	if left != (StudioRequirement{}) {
		return fmt.Errorf("unexpected fields for %s", r.Kind)
	}
	return nil
}

// RunStudioScenario checks a fresh native document. Errors mean there is no
// verifiable result. Requirement failures retain the capture for diagnosis.
func RunStudioScenario(ctx context.Context, root, html string, actions []string, scenario StudioScenario, baseline []byte) (StudioReport, error) {
	var r StudioReport
	if err := scenario.Validate(); err != nil {
		return r, err
	}
	v := scenario.View
	inputs, _ := scenario.sequence()
	shot := &uiShot{HTML: html, Actions: actions, Width: v.Width, Height: v.Height, DPR: v.DPR, Seconds: v.Seconds, Backdrop: v.Backdrop, Verify: true, Inputs: inputs}
	w, h, err := shot.dimensions()
	if err != nil {
		return r, err
	}
	for _, q := range scenario.Requirements {
		if q.Kind == "hud" {
			minimum := float32(4.5)
			if q.Min != nil {
				minimum = float32(*q.Min)
			}
			i := scenario.Safe
			shot.HUD = &ui.HUDCheck{Width: w, Height: h, MinContrast: minimum, Safe: matrix.Vec4{matrix.Float(i.Left * v.DPR), matrix.Float(i.Top * v.DPR), matrix.Float(i.Right * v.DPR), matrix.Float(i.Bottom * v.DPR)}}
		}
	}
	result, err := runProduction(ctx, productionRequest{Root: root, Width: w, Height: h, UI: shot})
	if err != nil {
		return r, err
	}
	data, ok := result.Data.(Args)
	if !ok {
		return r, errors.New("invalid scenario worker response")
	}
	r.Metrics, _ = data["metrics"].(Args)
	r.Focus, _ = data["focus"].(string)
	r.Seconds, _ = data["seconds"].(float64)
	if err = materialDecode(data["profile"], &r.Profile); err != nil {
		return r, err
	}
	if len(r.Metrics) == 0 || len(result.PNG) == 0 || r.Profile.Frames == 0 {
		return r, errors.New("incomplete scenario capture")
	}
	if err = materialDecode(data["actions"], &r.Actions); err != nil {
		return r, err
	}
	r.PNG = result.PNG
	r.Name = scenario.Name
	r.Simulated = true
	r.Failures, r.Warnings = []StudioFinding{}, []StudioFinding{}
	var diagnostics []string
	if err = materialDecode(data["diagnostics"], &diagnostics); err != nil {
		return r, err
	}
	for _, msg := range diagnostics {
		r.Failures = append(r.Failures, StudioFinding{"css", "", msg})
	}
	if baseline != nil {
		r.Diff, r.RMS, r.ChangedPixels, err = CompareStudioPNGs(baseline, r.PNG)
		if err != nil {
			return StudioReport{}, err
		}
		r.Compared = true
		if r.RMS > scenario.Tolerance {
			r.Failures = append(r.Failures, StudioFinding{"visual", "", fmt.Sprintf("image RMS %.8g exceeds %.8g (%d pixels changed)", r.RMS, scenario.Tolerance, r.ChangedPixels)})
		}
	}
	r.evaluate(scenario)
	if shot.HUD != nil {
		var hud ui.HUDReport
		if err = materialDecode(data["hud"], &hud); err != nil {
			return StudioReport{}, err
		}
		if !hud.Passed && len(hud.Failures) == 0 || hud.Passed && hud.Checked == 0 {
			return StudioReport{}, errors.New("incomplete HUD evidence")
		}
		r.HUDChecked = hud.Checked
		for _, f := range hud.Failures {
			r.Failures = append(r.Failures, StudioFinding{"hud." + f.Kind, f.Path, f.Message})
		}
		for _, f := range hud.Warnings {
			r.Warnings = append(r.Warnings, StudioFinding{"hud." + f.Kind, f.Path, f.Message})
		}
		r.Passed = len(r.Failures) == 0
	}
	return r, nil
}

type studioBounds struct{ x, y, w, h float64 }

// A painted edge reconstructed from float32 centers and extents can miss a
// shared boundary by a fraction of a pixel even for a whole-pixel layout.
const studioEdgeEpsilon = 0.001

func metricRect(m Args) (studioBounds, bool) {
	rect, _ := m["rect"].(Args)
	x, xOK := rect["x"].(float64)
	y, yOK := rect["y"].(float64)
	w, wOK := rect["width"].(float64)
	h, hOK := rect["height"].(float64)
	return studioBounds{x, y, w, h}, xOK && yOK && wOK && hOK
}
func (b studioBounds) margin(outer studioBounds) float64 {
	return min(b.x-outer.x, b.y-outer.y, outer.x+outer.w-b.x-b.w, outer.y+outer.h-b.y-b.h)
}
func (b studioBounds) overlap(c studioBounds) (float64, float64) {
	return min(b.x+b.w, c.x+c.w) - max(b.x, c.x), min(b.y+b.h, c.y+c.h) - max(b.y, c.y)
}
func (r StudioReport) accessIssues(view StudioView) []StudioFinding {
	paths := make([]string, 0, len(r.Metrics))
	for path := range r.Metrics {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	issues := []StudioFinding{}
	for _, path := range paths {
		m, _ := r.Metrics[path].(Args)
		if m["active"] != true {
			continue
		}
		add := func(msg string) { issues = append(issues, StudioFinding{"accessible", path, msg}) }
		if m["textOverflow"] == true {
			add("measured text exceeds its containing box")
		}
		if m["control"] != true || m["disabled"] == true {
			continue
		}
		if m["named"] != true {
			add("interactive control has no text or label")
		}
		if m["reachable"] != true {
			add("control was not reached by Tab")
		}
		if b, ok := metricRect(m); !ok || b.w < 24 || b.h < 24 {
			add(fmt.Sprintf("target %.2f × %.2f is smaller than 24 × 24 logical pixels", b.w, b.h))
		}
		if !visibleBox(m, view) {
			add("control has no visible box in the viewport")
		}
	}
	return issues
}

func visibleBox(m Args, view StudioView) bool {
	b, ok := metricRect(m)
	opacity, _ := m["opacity"].(float64)
	dx, dy := b.overlap(studioBounds{0, 0, float64(view.Width), float64(view.Height)})
	return ok && m["active"] == true && opacity > 0 && dx > 0 && dy > 0
}
func (r *StudioReport) evaluate(s StudioScenario) {
	r.Warnings = r.accessIssues(s.View)
	for _, q := range s.Requirements {
		if q.Kind == "hud" {
			continue
		} // Evaluated by the native worker before keyboard traversal.
		if q.Kind == "accessible" && q.Path == "" && len(r.Warnings) > 0 {
			r.Failures = append(r.Failures, r.Warnings[0])
			continue
		}
		if msg := r.requirement(s, q); msg != "" {
			r.Failures = append(r.Failures, StudioFinding{q.Kind, q.Path, msg})
		}
	}
	r.Passed = len(r.Failures) == 0
}

func (r StudioReport) requirement(s StudioScenario, q StudioRequirement) string {
	m, exists := r.Metrics[q.Path].(Args)
	if q.Kind == "absent" {
		if exists {
			return "expected path to be absent"
		}
		return ""
	}
	if q.Kind == "action" {
		for _, event := range r.Actions {
			name, path, ok := strings.Cut(event, "  /  ")
			if ok && name == q.Value && (q.Path == "" || q.Path == path) {
				return ""
			}
		}
		return fmt.Sprintf("expected action %q was not dispatched", q.Value)
	}
	if q.Path != "" && !exists {
		return "missing rendered path"
	}
	if q.Kind == "accessible" {
		for _, warning := range r.Warnings {
			if q.Path == warning.Path {
				return warning.Message
			}
		}
		return ""
	}
	check := func(value float64) string {
		epsilon := 0.0
		if q.Kind == "metric" {
			epsilon = studioEdgeEpsilon
		}
		if q.Min != nil && value < *q.Min-epsilon {
			return fmt.Sprintf("%s %.5g below minimum %.5g", q.Property, value, *q.Min)
		}
		if q.Max != nil && value > *q.Max+epsilon {
			return fmt.Sprintf("%s %.5g above maximum %.5g", q.Property, value, *q.Max)
		}
		return ""
	}
	if q.Kind == "performance" {
		p := r.Profile
		if p.Frames == 0 {
			return "missing performance samples"
		}
		return check(map[string]float64{"frameMs": p.FrameMs, "peakMs": p.PeakMs, "updateMs": p.UpdateMs, "renderMs": p.RenderMs, "allocBytes": p.AllocBytes}[q.Property])
	}
	b, ok := metricRect(m)
	if !ok {
		return "missing rendered bounds"
	}
	switch q.Kind {
	case "visible":
		if !visibleBox(m, s.View) {
			return "expected a nontransparent box intersecting the viewport"
		}
	case "hit":
		if !visibleBox(m, s.View) || m["hit"] != true || b.x+b.w/2 < 0 || b.y+b.h/2 < 0 || b.x+b.w/2 >= float64(s.View.Width) || b.y+b.h/2 >= float64(s.View.Height) {
			return "center is outside the viewport or rejected by the element's native hit test"
		}
	case "reachable":
		if m["reachable"] != true {
			return "not reached by Tab"
		}
	case "focus":
		if r.Focus != q.Path {
			return fmt.Sprintf("expected focus here, actual %q", r.Focus)
		}
	case "style":
		styles, _ := m["styles"].(Args)
		value, ok := styles[q.Property].(string)
		if !ok {
			return "missing rendered property " + q.Property
		}
		if value != q.Value {
			return fmt.Sprintf("expected %s %q, actual %q", q.Property, q.Value, value)
		}
	case "metric":
		target := m
		if slices.Contains([]string{"x", "y", "width", "height"}, q.Property) {
			target = m["rect"].(Args)
		}
		value, ok := target[q.Property].(float64)
		if !ok {
			return "missing metric " + q.Property
		}
		return check(value)
	case "safe", "inside", "separate":
		if b.w <= 0 || b.h <= 0 || m["active"] != true {
			return "expected a nonempty active box"
		}
		i := s.Safe
		outer := studioBounds{i.Left, i.Top, float64(s.View.Width) - i.Left - i.Right, float64(s.View.Height) - i.Top - i.Bottom}
		if q.Kind != "safe" {
			o, _ := r.Metrics[q.Other].(Args)
			outer, ok = metricRect(o)
			if !ok || outer.w <= 0 || outer.h <= 0 || o["active"] != true {
				return fmt.Sprintf("missing or empty second box %q", q.Other)
			}
		}
		if q.Kind == "separate" {
			dx, dy := b.overlap(outer)
			if dx > studioEdgeEpsilon && dy > studioEdgeEpsilon {
				return fmt.Sprintf("overlaps %q by %.4g × %.4g px", q.Other, dx, dy)
			}
			return ""
		}
		minimum := 0.0
		if q.Min != nil {
			minimum = *q.Min
		}
		if margin := b.margin(outer); margin < minimum-studioEdgeEpsilon {
			return fmt.Sprintf("nearest edge %.4g px, required at least %.4g px", margin, minimum)
		}
	default:
		return "unknown requirement"
	}
	return ""
}
