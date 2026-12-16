package aidriver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

var entityDiagnosticOperations = []session.Operation{
	{Name: "game.inspect_entity", Effect: session.Read, Bind: true, Usage: "kaiju.game.inspect_entity{id='Key'} reports active state, prepared drawings, materials, default view culling and warnings. Specify id or unique name. Culling does not establish pixel visibility."},
	{Name: "game.assert_entity", Effect: session.Command, Bind: true, Usage: "kaiju.game.assert_entity{name='Key',active=false,activeDrawings=0,rendered=false} checks any supplied expectations. rendered requires game.pause() and compares framebuffer pixels with and without this entity's own mesh draws."},
	{Name: "game.assert_visible", Effect: session.Command, Bind: true, Usage: "After game.pause(), kaiju.game.assert_visible{id='Hero',minimumPixels=100} compares normal, omitted and restored frames. Returns changedPixels. Defaults to minimumPixels=1, or use maximumPixels=0 for absence. Optional tolerance (0..254, default 2 per RGB channel), region={x=0,y=0,width=200,height=200} in framebuffer pixels. The omitted frame is presented."},
}

type entityCheck struct {
	ID, Name                                string
	Active, Rendered                        *bool
	ActiveDrawings                          *int
	MinimumPixels, MaximumPixels, Tolerance *int
	Region                                  *CheckpointRegion
}

func (r *entityCheck) validate(op string) error {
	if (r.ID == "") == (r.Name == "") {
		return errors.New("supply one entity id or unique name")
	}
	if r.ID == "" {
		r.ID = r.Name
	}
	if r.ActiveDrawings != nil && *r.ActiveDrawings < 0 {
		return errors.New("negative activeDrawings")
	}
	if r.MinimumPixels != nil && *r.MinimumPixels < 1 {
		return errors.New("minimumPixels must be positive")
	}
	if r.MaximumPixels != nil && (*r.MaximumPixels < 0 || r.MinimumPixels != nil && *r.MaximumPixels < *r.MinimumPixels) {
		return errors.New("invalid maximumPixels")
	}
	if r.Tolerance != nil && (*r.Tolerance < 0 || *r.Tolerance > 254) {
		return errors.New("tolerance must be 0..254")
	}
	state := r.Active != nil || r.ActiveDrawings != nil
	pixels := r.MinimumPixels != nil || r.MaximumPixels != nil
	switch op {
	case "game.inspect_entity":
		if state || pixels || r.Rendered != nil || r.Tolerance != nil || r.Region != nil {
			return errors.New("inspection only accepts id or name")
		}
	case "game.assert_entity":
		if pixels {
			return errors.New("use game.assert_visible for pixel limits")
		}
		if !state && r.Rendered == nil {
			return errors.New("supply active, activeDrawings or rendered")
		}
		if r.Rendered != nil {
			if *r.Rendered {
				r.MinimumPixels = new(1)
			} else {
				r.MaximumPixels = new(0)
			}
		} else if r.Tolerance != nil || r.Region != nil {
			return errors.New("tolerance and region require a rendered expectation")
		}
	case "game.assert_visible":
		if state || r.Rendered != nil {
			return errors.New("use game.assert_entity for state expectations")
		}
		if !pixels {
			r.MinimumPixels = new(1)
		}
	}
	if r.Tolerance == nil {
		r.Tolerance = new(2)
	}
	return nil
}

type diagnostic struct {
	ID             string                       `json:"id"`
	Name           string                       `json:"name"`
	Active         bool                         `json:"active"`
	Drawings       []rendering.TransformDrawing `json:"drawings"`
	ActiveDrawings int                          `json:"activeDrawings"`
	Warnings       []string                     `json:"warnings"`
	ChangedPixels  *int                         `json:"changedPixels,omitempty"`
}

func inspectDrawings(h *engine.Host, e *engine.Entity) diagnostic {
	view, _ := h.RenderViews.Default()
	d := diagnostic{ID: string(e.Id()), Name: e.Name(), Active: e.IsActive(), Drawings: h.Drawings.InspectTransform(&e.Transform, view), Warnings: []string{}}
	for _, g := range d.Drawings {
		if g.Active {
			d.ActiveDrawings++
		}
	}
	if !d.Active && d.ActiveDrawings > 0 {
		d.Warnings = append(d.Warnings, "inactive entity has active drawings")
	}
	if len(d.Drawings) == 0 {
		d.Warnings = append(d.Warnings, "no prepared mesh drawings for this transform")
	}
	return d
}

func (r entityCheck) check(d diagnostic) error {
	if r.Active != nil && d.Active != *r.Active {
		return fmt.Errorf("entity %q expected active=%t, got %t", r.ID, *r.Active, d.Active)
	}
	if r.ActiveDrawings != nil && *r.ActiveDrawings != d.ActiveDrawings {
		return fmt.Errorf("entity %q expected %d active drawings, got %d", r.ID, *r.ActiveDrawings, d.ActiveDrawings)
	}
	if d.ChangedPixels != nil {
		if r.MinimumPixels != nil && *d.ChangedPixels < *r.MinimumPixels {
			return fmt.Errorf("entity %q expected at least %d changed pixels, got %d", r.ID, *r.MinimumPixels, *d.ChangedPixels)
		}
		if r.MaximumPixels != nil && *d.ChangedPixels > *r.MaximumPixels {
			return fmt.Errorf("entity %q expected at most %d changed pixels, got %d", r.ID, *r.MaximumPixels, *d.ChangedPixels)
		}
	}
	return nil
}

func (b *batch) entityDiagnostic(op string, data []byte) (any, error) {
	var r entityCheck
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if err := r.validate(op); err != nil {
		return nil, err
	}
	pixels := r.MinimumPixels != nil || r.MaximumPixels != nil
	if pixels && b.pausedAt == nil {
		return nil, errors.New("call game.pause() in this script before asserting pixel visibility")
	}
	h := b.d.host
	type snapshot struct {
		entity     *engine.Entity
		report     diagnostic
		simulation simulationStatus
		err        error
	}
	s, err := dispatch(b.ctx, h, func(ch chan snapshot) {
		e, err := lookupEntity(h, r.ID)
		if err != nil {
			ch <- snapshot{err: err}
			return
		}
		ch <- snapshot{entity: e, report: inspectDrawings(h, e), simulation: simulationState(h)}
	})
	if err != nil {
		return nil, err
	}
	if s.err != nil {
		return nil, s.err
	}
	if err := r.check(s.report); err != nil {
		return nil, err
	}
	if !pixels {
		return s.report, nil
	}
	if len(s.report.Drawings) == 0 {
		return nil, fmt.Errorf("entity %q has no prepared mesh drawings to compare", r.ID)
	}
	var shots [3]diagnosticFrame
	for i := range shots {
		shots[i], err = b.diagnosticShot(s.entity, s.report.ID, s.simulation, i == 1)
		if err != nil {
			return nil, err
		}
	}
	changed, err := countChangedPixels(shots, *r.Tolerance, r.Region)
	if err != nil {
		return nil, fmt.Errorf("entity %q: %w", r.ID, err)
	}
	s.report.ChangedPixels = &changed
	return s.report, r.check(s.report)
}

type diagnosticFrame struct {
	pixels        []byte
	width, height int
	err           error
}

// The host thread owns all entity access. Flush previously submitted work
// before attaching a readback so it cannot consume an older presentation.
func (b *batch) diagnosticShot(e *engine.Entity, id string, status simulationStatus, omit bool) (diagnosticFrame, error) {
	h := b.d.host
	shot, err := dispatch(b.ctx, h, func(ch chan diagnosticFrame) {
		if !status.Paused || status != simulationState(h) || h.EntityById(engine.EntityId(id)) != e {
			ch <- diagnosticFrame{err: errors.New("entity and paused simulation must remain unchanged")}
			return
		}
		if !h.HasRenderer() {
			ch <- diagnosticFrame{err: errors.New("game renderer unavailable")}
			return
		}
		if err := h.WaitForRenderThread(); err != nil {
			ch <- diagnosticFrame{err: err}
			return
		}
		want := h.Frame()
		if omit {
			h.Drawings.OmitTransformOnce(&e.Transform)
		}
		h.RunAfterRender(func(device *rendering.GPUDevice, frame engine.RenderFrame) {
			if b.ctx.Err() != nil {
				return
			}
			if frame.ID != want {
				ch <- diagnosticFrame{err: errors.New("diagnostic frame skipped, retry on a stable viewport")}
				return
			}
			extent := device.LogicalDevice.SwapChain.Extent
			if extent.X() > MaxCheckpointSide || extent.Y() > MaxCheckpointSide {
				ch <- diagnosticFrame{err: errors.New("diagnostic framebuffer exceeds 4096 per side")}
				return
			}
			p, w, height, err := readDevicePixels(device)
			ch <- diagnosticFrame{p, w, height, err}
		})
	})
	if err != nil {
		return diagnosticFrame{}, err
	}
	return shot, shot.err
}

// A-B-A: demand a stable control pair even for absence checks. A pixel must
// differ from both controls to count. Ignore alpha on the final framebuffer.
func countChangedPixels(shots [3]diagnosticFrame, tolerance int, region *CheckpointRegion) (int, error) {
	a, b, c := shots[0], shots[1], shots[2]
	for _, s := range shots {
		if s.width != a.width || s.height != a.height || len(s.pixels) != a.width*a.height*4 || len(s.pixels) == 0 {
			return 0, errors.New("framebuffer changed during visibility check")
		}
	}
	if region == nil {
		region = &CheckpointRegion{Width: a.width, Height: a.height}
	}
	rect, err := region.Bounds(a.width, a.height)
	if err != nil {
		return 0, err
	}
	count := 0
	for row := rect.Min.Y; row < rect.Max.Y; row++ {
		for col := rect.Min.X; col < rect.Max.X; col++ {
			i := (row*a.width + col) * 4
			var fromA, fromC bool
			for j := i; j < i+3; j++ {
				x, y, z := int(a.pixels[j]), int(b.pixels[j]), int(c.pixels[j])
				if max(x-z, z-x) > tolerance {
					return 0, fmt.Errorf("normal frames differ at (%d,%d), pixel visibility is inconclusive", col, row)
				}
				fromA = fromA || max(x-y, y-x) > tolerance
				fromC = fromC || max(z-y, y-z) > tolerance
			}
			if fromA && fromC {
				count++
			}
		}
	}
	return count, nil
}
