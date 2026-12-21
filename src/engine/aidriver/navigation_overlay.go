package aidriver

import (
	"encoding/json"
	"fmt"
	"reflect"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
)

func overlayFields() []session.Field {
	var fields []session.Field
	opt := func(name, typ string) {
		fields = append(fields, session.Field{Name: name, Type: typ, Optional: true})
	}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[navdebug.Options]()) {
		name := f.Tag.Get("json")
		// The two pre-bake heightfields require the editor's source geometry.
		if name == "heightfield" || name == "compact" {
			continue
		}
		switch f.Type.Kind() {
		case reflect.Bool:
			opt(name, "boolean")
		case reflect.Float32:
			opt(name, "number")
		case reflect.String:
			opt(name, "string")
		}
	}
	opt("start", "number[]")
	opt("goal", "number[]")
	opt("budget", "integer")
	opt("clearProbe", "boolean")
	return fields
}

func liveMetrics(r nav.Runtime) nav.PlannerMetrics {
	if stream, ok := r.(*nav.StreamRuntime); ok {
		r = stream.Runtime
	}
	if w, ok := r.(*nav.WorldMesh); ok {
		return w.Metrics()
	}
	return nav.PlannerMetrics{}
}

// All fields are owned by the game main thread. The private probe is evaluated
// only for changes to its endpoints, profile, obstacle input or detail window.
type navigationOverlay struct {
	renderer   navdebug.Renderer
	stage      *engine.StageNavigation
	options    navdebug.Options
	query      navigationRequest
	probe      *probeResult
	probeWorld nav.Runtime
	probeEdits uint64
	probeErr   error
}

func (o *navigationOverlay) clear() {
	if o.stage != nil {
		nav.SetDebugSearch(o.stage.Runtime(), false)
	}
	o.renderer.Clear()
	*o = navigationOverlay{}
}

func (o *navigationOverlay) refreshProbe(r nav.Runtime) {
	if o.probe == nil && o.probeErr == nil {
		return
	}
	edits := liveMetrics(r).Edits
	if o.probeWorld != r || o.probeEdits != edits {
		o.probe, o.probeErr = o.query.probe(r)
		o.probeWorld, o.probeEdits = r, edits
	}
}

func (d *driver) controlNavigation(name string, a session.Args, data []byte, q navigationRequest) (session.Args, error) {
	s, o := d.host.Navigation(), &d.overlay
	if o.stage != nil && o.stage != s {
		o.clear()
	}
	options := o.options
	if o.stage == nil {
		options = navdebug.DefaultOptions()
		options.Visible = false
		if s != nil {
			options.Profile = s.DefaultProfile()
		}
	}
	if name == "game.nav_overlay" {
		if s == nil || s.Runtime() == nil {
			return nil, nav.ErrUnavailable
		}
		if err := s.Error(); err != nil {
			return nil, err
		}
		options.Visible = true
		if err := json.Unmarshal(data, &options); err != nil {
			return nil, err
		}
		if options.Profile == "" {
			options.Profile = s.DefaultProfile()
		}
		if _, ok := s.Runtime().Profile(options.Profile); !ok {
			return nil, fmt.Errorf("unknown profile %q", options.Profile)
		}
		if (options.MinY != 0 || options.MaxY != 0) && (options.MinY >= options.MaxY || options.MinY < -1e6 || options.MaxY > 1e6) {
			return nil, fmt.Errorf("expected -1000000 <= minY < maxY <= 1000000 or both zero")
		}
		clearProbe, ok := a["clearProbe"].(bool)
		if !ok && a["clearProbe"] != nil {
			return nil, fmt.Errorf("clearProbe requires a boolean")
		}
		newProbe := a["start"] != nil
		if newProbe != (a["goal"] != nil) || (newProbe && clearProbe) || (a["budget"] != nil && !newProbe) {
			return nil, fmt.Errorf("supply start and goal together with optional budget, or clearProbe=true")
		}
		if !options.Visible {
			o.clear()
			return session.Args{"visible": false, "options": options}, nil
		}
		reprobe := options.Profile != o.options.Profile || options.Nodes != o.options.Nodes
		if newProbe || (!clearProbe && reprobe && (o.probe != nil || o.probeErr != nil)) {
			if !newProbe {
				q = o.query
			}
			q.Profile = options.Profile
			q.nodes = options.Nodes
			probe, err := q.probe(s.Runtime())
			if err != nil {
				return nil, err
			}
			o.probe, o.query, o.probeErr = probe, q, nil
			o.probeWorld, o.probeEdits = s.Runtime(), liveMetrics(s.Runtime()).Edits
		} else if clearProbe {
			o.probe, o.probeWorld, o.probeErr = nil, nil, nil
		}
		o.stage, o.options = s, options
		nav.SetDebugSearch(s.Runtime(), options.Nodes)
	}
	result := session.Args{"visible": options.Visible, "options": options}
	result["primitives"] = o.renderer.PrimitiveCount()
	result["truncated"] = o.renderer.Truncated()
	if err := o.renderer.Error(); err != nil {
		result["error"] = err.Error()
	}
	if s != nil && s.Runtime() != nil {
		metrics := liveMetrics(s.Runtime())
		if metrics.Budget == 0 {
			metrics.Budget = s.Budget()
		}
		result["metrics"] = metrics
		o.refreshProbe(s.Runtime())
		if o.probe != nil {
			result["probe"] = o.probe.describe(o.query)
		}
		if o.probeErr != nil {
			result["error"] = o.probeErr.Error()
		}
	}
	return result, nil
}

func (d *driver) drawNavigation() {
	o := &d.overlay
	if !o.options.Visible {
		return
	}
	s := d.host.Navigation()
	if s != o.stage || s.Error() != nil || s.Runtime() == nil {
		o.clear()
		return
	}
	o.refreshProbe(s.Runtime())
	if o.probe != nil && o.probe.pending {
		if err := o.probe.advance(o.query); err != nil {
			o.probe, o.probeErr = nil, err
		}
	}
	nav.SetDebugSearch(s.Runtime(), o.options.Nodes)
	if !d.host.HasRenderer() {
		return
	}
	o.renderer.Update(d.host, o.frame())
}

func (o *navigationOverlay) frame() navdebug.Frame {
	s := o.stage
	f := navdebug.Frame{Options: o.options, Runtime: s.Runtime(), World: s.World(), SectorSize: s.SectorSize(), Sectors: s.Sectors()}
	f.Cuts, f.Links = s.StaticNavigationInputs()
	for _, id := range s.AgentIDs() {
		if a, ok := s.InspectAgent(id); ok {
			f.Agents = append(f.Agents, a)
		}
	}
	if o.probe != nil {
		f.Search = o.probe.search
		f.Start, f.Goal, f.Probe = &o.query.Start, &o.query.Goal, &o.probe.route
	}
	return f
}
