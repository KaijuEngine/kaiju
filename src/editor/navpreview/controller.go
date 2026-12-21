// Package navpreview owns the Stage view's disposable navigation preview.
// All renderer and planner access is confined to the editor thread.
package navpreview

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"kaijuengine.com/editor/project/navcook"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/navdebug"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type State struct {
	Panel         *PanelState      `json:"panel,omitempty"`
	Truncated     bool             `json:"truncated"`
	Options       navdebug.Options `json:"options"`
	Profiles      []string         `json:"profiles"`
	Status        string           `json:"status"`
	Error         string           `json:"error,omitempty"`
	PathStatus    string           `json:"pathStatus"`
	Distance      float32          `json:"distance"`
	Start         *nav.Position    `json:"start,omitempty"`
	Goal          *nav.Position    `json:"goal,omitempty"`
	Picking       bool             `json:"picking"`
	Tiles         int              `json:"tiles"`
	Primitives    int              `json:"primitives"`
	PendingLayers int              `json:"pendingLayers"`
}

type product struct {
	routes  map[string][]nav.BakedPath
	sectors []worldstream.Coord
	warning error
	input   *navcook.Input
	mesh    *nav.Mesh
	runtime *nav.WorldMesh
	err     error
}

type Controller struct {
	state    State
	renderer navdebug.Renderer
	product
	ticket  nav.RequestID
	done    chan product
	cancel  context.CancelFunc
	check   time.Time
	digest  [32]byte
	stage   string
	pickKey surfaceKey
	surface *tinybvh.BVH
}

// WorldMesh increments Revision as each edited layer becomes visible. Avoid
// rebuilding for unrelated overlay changes, probe endpoints or path updates.
type surfaceKey struct {
	revision   uint64
	profile    string
	walk, swim bool
	minY, maxY float32
}

func (c *Controller) State() State {
	if c.state.Status == "" {
		c.state.Options = navdebug.DefaultOptions()
		c.state.Options.Visible = false
		c.state.Status = "off"
	}
	return c.state
}

func (c *Controller) stop() {
	c.surface = nil
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
		c.done = nil
	}
	c.renderer.Clear()
	c.state.Primitives = 0
	c.state.Truncated = false
}

func (c *Controller) Hide() {
	c.State()
	c.stop()
	c.state.Options.Visible = false
	c.state.Picking = false
	c.state.Status = "off"
}

func (c *Controller) Clear() {
	o := c.State().Options
	c.stop()
	o.Visible = false
	*c = Controller{state: State{Options: o, Status: "off"}}
}

func (c *Controller) Bake(rebuild bool) {
	c.State()
	c.stop()
	c.state.Status = "queued"
	c.state.Options.Visible = true
	c.state.Error = ""
	c.check = time.Time{}
	c.digest = [32]byte{}
	if rebuild {
		c.mesh = nil
	}
}

func (c *Controller) Configure(o navdebug.Options) error {
	old := c.State().Options
	if o.MinY != 0 || o.MaxY != 0 {
		if !(o.MinY < o.MaxY && o.MinY >= -1e6 && o.MaxY <= 1e6) {
			return fmt.Errorf("expected minY < maxY within ±1000000, or both zero")
		}
	}
	if c.input != nil && o.Profile == "" {
		o.Profile = c.input.DefaultProfile
	}
	if o.Profile != "" && c.runtime != nil {
		if _, ok := c.runtime.Profile(o.Profile); !ok {
			return fmt.Errorf("unknown navigation profile %q", o.Profile)
		}
	}
	c.state.Options = o
	if !o.Visible {
		c.Hide()
		return nil
	}
	if !old.Visible {
		c.Bake(false)
	} else if o.Profile != old.Profile || o.Nodes != old.Nodes {
		c.request()
	}
	return nil
}

func (c *Controller) ClearProbe() {
	c.state.Start, c.state.Goal = nil, nil
	c.state.Picking = false
	c.request()
}
func (c *Controller) BeginProbe() {
	if !c.State().Options.Visible {
		c.Bake(false)
	}
	c.ClearProbe()
	c.state.Picking = true
	c.state.Options.Paths = true
}
func (c *Controller) Pick(p matrix.Vec3) {
	if !c.state.Picking {
		return
	}
	pt := nav.PositionFromVec3(p)
	if c.state.Start == nil {
		c.state.Start = &pt
		return
	}
	c.state.Goal = &pt
	c.state.Picking = false
	c.request()
}

// PickRay tests detailed surface triangles so stacked decks can be probed
// independently even where their visual mesh bounds overlap.
func (c *Controller) PickRay(origin, direction matrix.Vec3) bool {
	if !c.state.Picking || c.runtime == nil || c.state.Status != "ready" {
		return false
	}
	o := c.state.Options
	key := surfaceKey{c.runtime.Revision, o.Profile, o.Walk, o.Swim, o.MinY, o.MaxY}
	if c.surface == nil || c.pickKey != key {
		tree, err := c.buildSurface()
		if err != nil {
			c.state.Error = err.Error()
			return false
		}
		c.surface, c.pickKey = tree, key
	}
	dir := direction.Normal()
	hit, ok := c.surface.Intersect(tinybvh.Ray{Origin: origin, Direction: dir, Limit: 4e6})
	if ok {
		c.Pick(origin.Add(dir.Scale(hit.T)))
	}
	return ok
}

func (c *Controller) buildSurface() (*tinybvh.BVH, error) {
	o := c.state.Options
	lo, hi := nav.Position{-1e6, -1e6, -1e6}, nav.Position{1e6, 1e6, 1e6}
	if o.MinY < o.MaxY {
		lo[1], hi[1] = o.MinY, o.MaxY
	}
	var vertices []matrix.Vec3
	appendTriangle := func(t navdebug.Primitive) {
		vertices = append(vertices, nav.ToVec3(t.A), nav.ToVec3(t.B), nav.ToVec3(t.C))
	}
	c.runtime.VisitPolygons(o.Profile, lo, hi, func(poly []nav.Position, area uint8) {
		if area == nav.Walk && !o.Walk || area == nav.Swim && !o.Swim {
			return
		}
		for i := 2; i < len(poly); i++ {
			// Clip sloping faces before traversal. A filtered intersection
			// on a nearer deck must never obscure a valid one below it.
			t := navdebug.Primitive{A: poly[0], B: poly[i-1], C: poly[i]}
			navdebug.ClipHeight(t, lo[1], hi[1], appendTriangle)
		}
	})
	return tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8})
}

func (c *Controller) request() {
	s := &c.state
	s.PathStatus, s.Distance = "", 0
	if c.ticket != 0 {
		c.runtime.Cancel(c.ticket)
		c.ticket = 0
	}
	if c.runtime != nil {
		nav.SetDebugSearch(c.runtime, s.Options.Nodes && s.Goal != nil)
	}
	if s.Start == nil || s.Goal == nil || c.runtime == nil {
		return
	}
	id, err := c.runtime.Request(*s.Start, *s.Goal, s.Options.Profile)
	if err != nil {
		s.Error = err.Error()
		return
	}
	c.ticket = id
	s.PathStatus = string(nav.Pending)
}

func (c *Controller) Frame() navdebug.Frame {
	s := &c.state
	f := navdebug.Frame{Options: s.Options, Start: s.Start, Goal: s.Goal}
	if c.runtime == nil {
		return f
	}
	f.Runtime = c.runtime
	f.Source = &c.input.Source
	f.Cuts = f.Source.Cuts
	f.Links = f.Source.Links
	f.Agents = c.input.Agents
	f.SectorSize = c.input.SectorSize
	f.Sectors = c.sectors
	f.Routes = c.routes[s.Options.Profile]
	for _, id := range slices.Sorted(maps.Keys(c.input.Silhouettes)) {
		f.Silhouettes = append(f.Silhouettes, c.input.Silhouettes[id])
	}
	if c.ticket != 0 || c.runtime.PendingLayers() > 0 {
		c.runtime.Step(4096)
	}
	s.PendingLayers = c.runtime.PendingLayers()
	if c.ticket != 0 {
		route := c.runtime.Result(c.ticket)
		f.Probe = &route
		s.PathStatus = string(route.Status)
		s.Distance = 0
		for i := 1; i < len(route.Points); i++ {
			s.Distance += route.Points[i].Subtract(route.Points[i-1]).Length()
		}
	}
	return f
}

func build(ctx context.Context, in *navcook.Input, old *nav.Mesh) product {
	p := product{input: in}
	if in == nil {
		p.err = fmt.Errorf("add NavigationSettings and a NavigationSurface")
		return p
	}
	p.mesh, p.err = (nav.TerrainBaker{}).Bake(ctx, in.Source, in.Profiles, old)
	if p.err == nil && ctx.Err() == nil {
		p.routes, p.warning = in.PreviewRoutes(p.mesh)
		p.runtime, p.err = in.Preview(p.mesh)
		if in.SectorSize > 0 {
			graph := nav.RegionGraph{Size: in.SectorSize}
			keys := map[worldstream.Coord]bool{}
			for _, g := range p.mesh.Groups {
				for _, tile := range g.Tiles {
					if len(tile.Layers) > 0 {
						keys[graph.Sector(tile.Layers[0].Origin)] = true
					}
				}
			}
			p.sectors = slices.SortedFunc(maps.Keys(keys), worldstream.Compare)
		}
	}
	if p.err == nil {
		p.err = ctx.Err()
	}
	return p
}

func (c *Controller) install(p product) {
	c.stop()
	c.ticket = 0
	c.product = p
	s := &c.state
	s.Status, s.PathStatus, s.Distance, s.Tiles, s.Error = "ready", "", 0, 0, ""
	s.Profiles = nil
	s.PendingLayers = 0
	if p.warning != nil {
		s.Error = p.warning.Error()
	}
	if p.err != nil {
		s.Status = "failed"
		s.Error = p.err.Error()
		return
	}
	for _, profile := range p.input.Profiles {
		s.Profiles = append(s.Profiles, profile.Name)
	}
	if !slices.Contains(s.Profiles, s.Options.Profile) {
		if s.Options.Profile != "" {
			s.Error = fmt.Sprintf("profile %q unavailable, using %s", s.Options.Profile, p.input.DefaultProfile)
		}
		s.Options.Profile = p.input.DefaultProfile
	}
	for _, g := range p.mesh.Groups {
		s.Tiles += len(g.Tiles)
	}
	c.request()
}

// Moving a gate only dirties its old and new footprints. Keep the current
// search alive so the same probe waits and replans exactly as in Play.
func (c *Controller) updateDynamic(next *navcook.Input) bool {
	if next == nil || c.runtime == nil || c.state.Status != "ready" {
		return false
	}
	old, cur := *c.input, *next
	old.Silhouettes, cur.Silhouettes = nil, nil
	old.Owners, cur.Owners = nil, nil
	old.Agents, cur.Agents = nil, nil
	if !reflect.DeepEqual(old, cur) {
		return false
	}
	for _, id := range slices.Sorted(maps.Keys(c.input.Silhouettes)) {
		if _, ok := next.Silhouettes[id]; !ok {
			c.runtime.RemoveSilhouette(id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(next.Silhouettes)) {
		box := next.Silhouettes[id]
		if err := c.runtime.SetSilhouette(id, box.Box, box.Blocking); err != nil {
			return false
		}
	}
	c.input = next
	return true
}

// Update snapshots mutable component and mesh data on the main thread. A
// replacement job gets a new result channel so stale work cannot be published.
func (c *Controller) Update(host *engine.Host, snapshot func() stages.Stage, read func(string) ([]byte, error)) {
	if !c.state.Options.Visible {
		return
	}
	now := time.Now()
	if !now.Before(c.check) {
		c.check = now.Add(180 * time.Millisecond)
		stage := snapshot()
		if c.stage != "" && stage.Id != c.stage {
			c.ClearProbe()
			c.mesh = nil
			c.state.Options.Profile = ""
		}
		c.stage = stage.Id
		raw, err := json.Marshal(stage)
		if err != nil {
			c.install(product{err: err})
			return
		}
		hash := sha256.Sum256(raw)
		if hash != c.digest {
			c.digest = hash
			in, err := navcook.Extract(stage, read)
			if err != nil {
				c.install(product{err: err})
				return
			}
			if !c.updateDynamic(in) {
				c.stop()
				ctx, cancel := context.WithCancel(context.Background())
				done := make(chan product, 1)
				c.done, c.cancel = done, cancel
				c.state.Status, c.state.Error = "baking", ""
				old := c.mesh
				go func() { done <- build(ctx, in, old) }()
			}
		}
	}
	select {
	case p := <-c.done:
		c.install(p)
	default:
	}
	if c.state.Status == "ready" {
		c.renderer.Update(host, c.Frame())
		c.state.Primitives = c.renderer.PrimitiveCount()
		c.state.Truncated = c.renderer.Truncated()
		if err := c.renderer.Error(); err != nil {
			c.state.Error = err.Error()
		}
	}
}
