package navlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/engine/systems/worldstream"
)

type args = session.Args
type coord = worldstream.Coord

type Simulation struct {
	*bake
	world *agents.World
	ids
	sectors []coord
	saved   *checkpoint
}

// Keep direct request IDs separate from agent-owned planner tickets.
type ids struct {
	requests              map[nav.RequestID]bool
	movers, boxes, owners map[string]bool
}

type checkpoint struct {
	data    []byte
	sectors []coord
	ids
}

func (s *Simulation) capture() (*checkpoint, error) {
	data, err := s.world.Capture()
	if err != nil {
		return nil, err
	}
	return &checkpoint{data, s.sectors, s.ids}, nil
}

func (s *Simulation) restore(c *checkpoint) error {
	base := s.world
	if !slices.Equal(s.sectors, c.sectors) {
		w, err := s.bake.open(c.sectors)
		if err != nil {
			return err
		}
		base = w.world
	}
	next, err := base.Restored(c.data)
	if err != nil {
		return err
	}
	s.world, s.sectors = next, c.sectors
	s.ids = ids{maps.Clone(c.requests), maps.Clone(c.movers), maps.Clone(c.boxes), maps.Clone(c.owners)}
	return nil
}

// encoding/json silently truncates extra coordinates or pads short arrays.
// Reject them before decoding into the runtime's fixed-size vectors.
func vector(v any, n int) bool {
	values, ok := v.([]any)
	if !ok || len(values) != n {
		return false
	}
	for _, item := range values {
		switch x := item.(type) {
		case int64:
			if x < -1e6 || x > 1e6 {
				return false
			}
		case float64:
			if !(x >= -1e6 && x <= 1e6) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func validateGeometry(name string, a args) error {
	checkBox := func(box args) bool {
		return vector(box["center"], 3) && vector(box["half"], 3) && (box["rotation"] == nil || vector(box["rotation"], 3))
	}
	if box, ok := a["box"].(args); ok && !checkBox(box) {
		return fmt.Errorf("expected box center, half and optional rotation vectors")
	}
	for _, key := range []string{"cuts", "colliders", "stops", "observers", "faces", "links"} {
		items, _ := a[key].([]any)
		for i, value := range items {
			object, _ := value.(args)
			valid := false
			switch key {
			case "cuts", "colliders":
				valid = checkBox(object)
			case "links":
				valid = vector(object["start"], 3) && vector(object["end"], 3)
			case "stops":
				valid = vector(object["position"], 3)
			case "observers":
				valid = vector(value, 3)
			case "faces":
				if name == "navigation.bake" {
					value = object["points"]
				}
				points, _ := value.([]any)
				valid = len(points) == 3 && vector(points[0], 3) && vector(points[1], 3) && vector(points[2], 3)
			}
			if !valid {
				return fmt.Errorf("invalid 3D vectors in %s[%d]", key, i+1)
			}
		}
	}
	return nil
}

// Call shares immutable bake products. The first command in a script forks
// mutable state, including pending cuts and in-flight search frontiers. The
// host only publishes draft after the entire script commits.
func (s *Simulation) Call(ctx context.Context, draft **Simulation, name string, a args) (any, error) {
	m := lookup(name)
	if m == nil {
		return nil, fmt.Errorf("unknown navigation operation %q", name)
	}
	for k := range a {
		if !slices.ContainsFunc(m.Parameters, func(f session.Field) bool { return k == f.Name }) {
			return nil, fmt.Errorf("%s: unknown parameter %q", name, k)
		}
	}
	for _, f := range m.Parameters {
		v := a[f.Name]
		if !f.Optional && v == nil {
			return nil, fmt.Errorf("%s requires %s", name, f.Name)
		}
		if v != nil && f.Type == "number[]" {
			size := 3
			switch f.Name {
			case "current":
				size = 2
			case "floor":
				size = 5
			}
			if !vector(v, size) {
				return nil, fmt.Errorf("%s expects %d numbers", f.Name, size)
			}
		}
	}
	if err := validateGeometry(name, a); err != nil {
		return nil, err
	}
	var o options
	o.Enabled, o.Active = true, true
	o.Scale = nav.Position{1, 1, 1}
	o.DT, o.Ticks, o.Budget = 1.0/60, 1, 128
	o.Limit = 128
	o.Min, o.Max = nav.Position{-1e6, -1e6, -1e6}, nav.Position{1e6, 1e6, 1e6}
	o.SectorSize = 64
	if name == "navigation.probe" {
		o.Budget = 4096
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&o); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if o.Budget < 1 || o.Budget > 1<<20 || o.Ticks < 1 || o.Ticks > 600 || o.DT <= 0 || o.DT > 1 {
		return nil, fmt.Errorf("%s: budget must be 1..1048576, ticks 1..600 and dt in (0,1]", name)
	}
	if o.Limit < 1 || o.Limit > 1024 || o.Offset < 0 || o.Fraction < 0 || o.Fraction > 1 {
		return nil, fmt.Errorf("%s: limit must be 1..1024, offset nonnegative and fraction in [0,1]", name)
	}
	if *draft != nil {
		s = *draft
	}
	key := strings.TrimPrefix(name, "navigation.")
	switch key {
	case "reset":
		*draft = &Simulation{}
		return (*draft).summary(), nil
	case "bake":
		next, err := s.build(ctx, o)
		if err != nil {
			return nil, err
		}
		*draft = next
		return next.summary(), nil
	case "summary":
		return s.summary(), nil
	}
	if s.world == nil {
		return nil, fmt.Errorf("call navigation.bake before %s", name)
	}
	if key == "open" {
		next, err := s.bake.open(o.Sectors)
		if err != nil {
			return nil, err
		}
		*draft = next
		return next.summary(), nil
	}
	if o.Profile == "" {
		o.Profile = s.defaultProfile()
	}
	if _, ok := s.world.Runtime().Profile(o.Profile); !ok {
		return nil, fmt.Errorf("unknown profile %q", o.Profile)
	}
	if a["request"] != nil && !s.requests[o.Request] {
		return nil, fmt.Errorf("unknown navigation request %d", o.Request)
	}
	if m.Effect == command && *draft == nil {
		c, err := s.capture()
		if err != nil {
			return nil, err
		}
		next := *s
		if err := next.restore(c); err != nil {
			return nil, err
		}
		*draft = &next
		s = &next
	}
	return s.run(ctx, key, o)
}

type options struct {
	geometry
	ID, Profile, Owner                               string
	Request                                          nav.RequestID
	Limit, Offset, Budget, Ticks                     int
	DT, Speed, Fraction                              float32
	Min, Max, Position, Rotation, Scale, Start, Goal nav.Position
	Box                                              *nav.Box
	Active, Enabled, Remove, Loop                    bool
	Stops                                            []nav.Stop
	Observers                                        []nav.Position
	Colliders                                        []nav.Box
}

func (s *Simulation) detail() *nav.WorldMesh {
	m := s.world.Runtime()
	if stream, ok := m.(*nav.StreamRuntime); ok {
		m = stream.Runtime
	}
	return m.(*nav.WorldMesh)
}

func route(r nav.Route) args {
	return args{"version": r.Version, "status": r.Status, "points": slices.Clone(r.Points), "links": slices.Clone(r.Links)}
}

func (s *Simulation) run(ctx context.Context, key string, o options) (any, error) {
	w := s.world
	runtime := w.Runtime()
	switch key {
	case "corridor":
		if s.sectors == nil {
			return nil, fmt.Errorf("pass sectors to navigation.open or navigation.bake first")
		}
		path, connected := s.graph.Corridor(o.Profile, o.Start, o.Goal)
		return args{"connected": connected, "crossings": path}, nil
	case "owner":
		pose, active, ok := w.Owner(o.ID)
		if !ok {
			return nil, fmt.Errorf("unknown silhouette owner %q", o.ID)
		}
		return args{"position": pose.Position, "rotation": pose.Rotation, "scale": pose.Scale, "active": active}, nil
	case "silhouette":
		box, ok := w.Silhouette(o.ID)
		if !ok {
			return nil, fmt.Errorf("unknown silhouette %q", o.ID)
		}
		return box, nil
	case "request":
		id, err := runtime.Request(o.Start, o.Goal, o.Profile)
		if err != nil {
			return nil, err
		}
		s.requests[id] = true
		return args{"request": id}, nil
	case "result":
		return route(runtime.Result(o.Request)), nil
	case "cancel":
		runtime.Cancel(o.Request)
		delete(s.requests, o.Request)
	case "set_position":
		runtime.SetPosition(o.Request, o.Position)
	case "probe", "trace", "bake_path":
		if err := runtime.ApplyChanges(); err != nil {
			return nil, err
		}
		switch key {
		case "trace":
			points, areas, err := s.detail().Trace(o.Start, o.Goal, o.Profile)
			names := make([]string, len(areas))
			for i, a := range areas {
				names[i] = areaName(a)
			}
			return args{"points": points, "areas": names}, err
		case "bake_path":
			path, err := s.detail().BakePath(o.Profile, nav.Itinerary{Loop: o.Loop, Stops: o.Stops})
			if err != nil {
				return nil, err
			}
			if s.size == 0 {
				return args{"path": path, "sectors": []coord{}}, nil
			}
			sectors, err := path.Sectors(s.size)
			return args{"path": path, "sectors": sectors}, err
		}
		id, err := runtime.Request(o.Start, o.Goal, o.Profile)
		if err != nil {
			return nil, err
		}
		defer runtime.Cancel(id)
		runtime.Step(o.Budget)
		return route(runtime.Result(id)), s.detail().Error()
	case "check":
		return args{"clear": runtime.SegmentClear(o.Profile, o.Start, o.Goal), "traversable": runtime.ConstrainStep(o.Profile, o.Start, o.Goal)}, nil
	case "project":
		pos, ok := s.detail().Project(o.Profile, o.Position)
		return args{"found": ok, "position": pos}, nil
	case "apply":
		if err := runtime.ApplyChanges(); err != nil {
			return nil, err
		}
	case "step":
		if len(o.Colliders) > 0 {
			if err := stepWithBoxes(ctx, w, o); err != nil {
				return nil, err
			}
			return s.summary(), s.detail().Error()
		}
		for range o.Ticks {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := w.Step(o.DT, o.Budget); err != nil {
				return nil, err
			}
		}
		return s.summary(), s.detail().Error()
	case "set_owner":
		pose := agents.Pose{Position: o.Position, Rotation: o.Rotation, Scale: o.Scale}
		if err := w.SetOwner(o.ID, pose, o.Active); err != nil {
			return nil, err
		}
		s.owners[o.ID] = true
	case "set_silhouette":
		switch {
		case o.Remove:
			if !s.boxes[o.ID] {
				return nil, fmt.Errorf("unknown silhouette %q", o.ID)
			}
			w.RemoveSilhouette(o.ID)
			delete(s.boxes, o.ID)
		case o.Box != nil:
			if err := w.BindSilhouette(o.ID, o.Owner, *o.Box, o.Enabled); err != nil {
				return nil, err
			}
			s.boxes[o.ID] = true
		case !w.SetSilhouette(o.ID, o.Enabled):
			return nil, fmt.Errorf("unknown silhouette or owner %q", o.ID)
		}
	case "water_walkway":
		var faces [][3]nav.Position
		if len(o.Faces) > 0 {
			if err := json.Unmarshal(o.Faces, &faces); err != nil {
				return nil, err
			}
		}
		if err := runtime.(nav.WaterWalkways).SetWaterWalkway(o.ID, faces); err != nil {
			return nil, err
		}
	case "move_to":
		if err := w.MoveTo(o.ID, o.Start, o.Goal, o.Profile); err != nil {
			return nil, err
		}
		s.movers[o.ID] = true
	case "cancel_move":
		w.CancelMove(o.ID)
		delete(s.movers, o.ID)
	case "set_speed":
		if err := w.SetSpeed(o.ID, o.Speed); err != nil {
			return nil, err
		}
	case "correct":
		if err := w.SetPosition(o.ID, o.Position); err != nil {
			return nil, err
		}
	case "observers":
		w.SetObservers(o.Observers)
	case "nav_status":
		a, ok := w.Agent(o.ID)
		if !ok {
			return args{"status": "idle"}, nil
		}
		pos, yaw, _ := w.DisplayPose(o.ID, o.Fraction)
		return args{"id": a.ID, "position": a.Position, "velocity": a.Velocity, "goal": a.Goal, "profile": a.Profile, "yaw": a.Yaw, "status": a.Status, "route": route(runtime.Result(a.Request)), "displayPosition": pos, "displayYaw": yaw}, nil
	case "stream":
		if s.sectors == nil {
			return nil, fmt.Errorf("pass sectors to navigation.open or navigation.bake first")
		}
		local, err := s.bake.local(o.Sectors)
		if err != nil {
			return nil, err
		}
		next, err := w.WithDetail(local, o.Sectors)
		if err != nil {
			return nil, err
		}
		s.world, s.sectors = next, o.Sectors
		return s.summary(), nil
	case "capture":
		c, err := s.capture()
		if err != nil {
			return nil, err
		}
		c.ids = ids{maps.Clone(c.requests), maps.Clone(c.movers), maps.Clone(c.boxes), maps.Clone(c.owners)}
		s.saved = c
		return args{"bytes": len(c.data)}, nil
	case "restore":
		if s.saved == nil {
			return nil, fmt.Errorf("call navigation.capture first")
		}
		if err := s.restore(s.saved); err != nil {
			return nil, err
		}
		return s.summary(), nil
	case "tiles", "regions", "polygons":
		return s.page(key, o)
	default:
		return nil, fmt.Errorf("unknown navigation operation %q", key)
	}
	return args{"ok": true}, nil
}
