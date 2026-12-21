// Package agents follows navigation routes on a fixed simulation clock.
// Each World owns one planner. Its operations, callbacks and the planner must
// run on the same thread. All positions are world-space feet in metres.
package agents

import (
	"fmt"
	"slices"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents/simlod"
	"kaijuengine.com/matrix"
)

// Collision is a local view of the scene, excluding the moving agent.
// Walk and Vertical return the position reached and whether motion was blocked.
// Floor returns the highest support at or below limit.
type Collision interface {
	Walk(feet, delta nav.Position, radius, height, step float32) (nav.Position, bool)
	Vertical(feet nav.Position, dy, radius, height float32) (nav.Position, bool)
	Floor(feet nav.Position, radius, limit float32) float32
}

type Water struct {
	Surface, Bed float32
	Current      nav.Vec2
}

// Options supplies optional scene queries. With no collision callback, the
// motor follows the projected navmesh. Moved is called after each actual
// movement, for instance to synchronize the agent's collider. Callbacks
// must not add, remove or retarget agents while Step is running.
type Options struct {
	Steering  nav.Steering
	Avoidance nav.Avoidance
	Collision func(id string, feet nav.Position, reach float32) Collision
	// UseCollision optionally selects which agents use Collision. Returning
	// false projects movement on the navmesh instead of running physics.
	UseCollision    func(id string) bool
	Moved           func(Agent)
	Water           func(x, z float32) (Water, bool)
	IntersectsWater func(from, to nav.Position) bool
	Neighbor        func(self, other string) bool
	Active          func(nav.Position) bool
	FullRate        func(id string) bool
	Cadence         simlod.Policy
}

// Agent is an independent snapshot of a moving or arrived agent.
type Agent struct {
	ID, Profile              string
	Position, Velocity, Goal nav.Position
	Yaw                      float32
	Status                   nav.PathStatus
	Request                  nav.RequestID
}

type motion struct {
	Agent
	steering SteeringSample
	Waypoint int
	Version  uint64
	Clock    simlod.State
	phase    uint32
}

// SteeringSample is the last motor decision, before collision resolution.
// These diagnostics are independent of the deterministic checkpoint.
type SteeringSample struct {
	Waypoint  int          `json:"waypoint"`
	Desired   nav.Position `json:"desired"`
	Avoided   nav.Position `json:"avoided"`
	Neighbors int          `json:"neighbors"`
}

func (w *World) Steering(id string) (SteeringSample, bool) {
	a, ok := w.agents[id]
	if !ok {
		return SteeringSample{}, false
	}
	s := a.steering
	s.Waypoint = a.Waypoint
	return s, true
}

type World struct {
	mesh        nav.Runtime
	options     Options
	agents      map[string]*motion
	order       []string
	speed       map[string]float32
	frame       []nearbyAgent
	maxRadius   float32
	neighbors   []nav.Neighbor
	bins        map[[2]int][]int
	observers   []nav.Position
	tick        uint64
	views       map[string]segment
	owners      map[string]owner
	bindings    map[string]binding
	attached    map[string][]string
	captureSize int
}

// New accepts a regular or streamed runtime. Create a separate World for
// each independent simulation, even if they share a baked mesh.
func New(runtime nav.Runtime, o Options) (*World, error) {
	if runtime == nil {
		return nil, nav.ErrUnavailable
	}
	if o.Avoidance == nil {
		o.Avoidance = &nav.CrowdAvoidance{}
	}
	if o.Steering == nil {
		o.Steering = nav.SurfaceSteering{}
	}
	if o.Cadence == (simlod.Policy{}) {
		o.Cadence = simlod.Policy{
			Near: simlod.Boundary{Enter: 16, Leave: 20}, Medium: simlod.Boundary{Enter: 48, Leave: 52}, MediumInterval: 4, FarInterval: 12}
	}
	p := o.Cadence
	if !(p.Near.Enter >= 0 && p.Near.Enter <= p.Near.Leave && p.Near.Leave <= p.Medium.Enter && p.Medium.Enter <= p.Medium.Leave && p.MediumInterval >= 1 && p.FarInterval >= p.MediumInterval) {
		return nil, fmt.Errorf("invalid navigation motion cadence")
	}
	return &World{
		mesh: runtime, options: o,
		agents: map[string]*motion{}, speed: map[string]float32{},
		bins: map[[2]int][]int{}, views: map[string]segment{},
		owners: map[string]owner{}, bindings: map[string]binding{}, attached: map[string][]string{},
	}, nil
}

func (w *World) Runtime() nav.Runtime { return w.mesh }

func (w *World) Agent(id string) (Agent, bool) {
	a, ok := w.agents[id]
	if !ok {
		return Agent{}, false
	}
	return a.Agent, true
}
func (w *World) NavStatus(id string) nav.PathStatus {
	if a := w.agents[id]; a != nil {
		return a.Status
	}
	return "idle"
}

func validPosition(v nav.Position) bool {
	for _, x := range v {
		if !(x >= -1e6 && x <= 1e6) {
			return false
		}
	}
	return true
}

// MoveTo starts or replaces a route. Repeating an unchanged command
// preserves its search frontier. Use SetPosition for external corrections.
func (w *World) MoveTo(id string, start, goal nav.Position, profile string) error {
	if id == "" || len(id) > 1024 || !validPosition(start) || !validPosition(goal) {
		return fmt.Errorf("invalid agent or destination")
	}
	old := w.agents[id]
	if old != nil && old.Goal == goal && old.Profile == profile && old.Status != nav.Unreachable && (old.Status != nav.Arrived || start.Subtract(goal).Length() < .2) {
		return nil
	}
	if _, ok := w.mesh.Profile(profile); !ok {
		return fmt.Errorf("unknown navigation profile %q", profile)
	}
	req, err := w.mesh.Request(start, goal, profile)
	if err != nil {
		return err
	}
	a := &motion{Agent: Agent{ID: id, Profile: profile, Goal: goal, Position: start, Status: nav.Pending, Request: req}, phase: simlod.Offset(id)}
	if old != nil {
		w.mesh.Cancel(old.Request)
		a.Yaw = old.Yaw
	} else {
		idx, _ := slices.BinarySearch(w.order, id)
		w.order = slices.Insert(w.order, idx, id)
	}
	w.agents[id] = a
	return nil
}

// SetPosition corrects the feet position after external movement. A teleport
// off the current corridor starts a fresh search.
func (w *World) SetPosition(id string, pos nav.Position) error {
	a := w.agents[id]
	if a == nil || !validPosition(pos) {
		return fmt.Errorf("invalid navigation position for %q", id)
	}
	if a.Position == pos {
		return nil
	}
	req, err := w.mesh.Request(pos, a.Goal, a.Profile)
	if err != nil {
		return err
	}
	w.mesh.Cancel(a.Request)
	a.Position, a.Request, a.Status = pos, req, nav.Pending
	a.Velocity, a.Waypoint, a.Version, a.Clock = nav.Position{}, 0, 0, simlod.State{}
	delete(w.views, id)
	return nil
}

func (w *World) CancelMove(id string) {
	if a := w.agents[id]; a != nil {
		w.mesh.Cancel(a.Request)
		delete(w.agents, id)
		delete(w.speed, id)
		idx, _ := slices.BinarySearch(w.order, id)
		w.order = slices.Delete(w.order, idx, idx+1)
	}
}

// SetSpeed overrides land speed for the next Step only, for root motion.
func (w *World) SetSpeed(id string, speed float32) error {
	if w.agents[id] == nil || !(speed >= 0 && speed <= 128) {
		return fmt.Errorf("invalid speed for agent %q", id)
	}
	w.speed[id] = speed
	return nil
}

func (w *World) sampleWater(x, z float32) (Water, bool) {
	if w.options.Water == nil {
		return Water{}, false
	}
	return w.options.Water(x, z)
}

func (w *World) active(p nav.Position) bool { return w.options.Active == nil || w.options.Active(p) }

// SetObservers enables distance-based movement cadence. Nil runs at full
// rate. A non-nil empty slice sleeps all motors without accruing elapsed time.
func (w *World) SetObservers(points []nav.Position) {
	w.observers = slices.Clone(points)
}

// StepWithCollision temporarily overrides the collision query for one
// step. The physics scene need only be alive for the duration of the call.
func (w *World) StepWithCollision(dt float32, budget int, query func(string, nav.Position, float32) Collision) error {
	previous := w.options.Collision
	defer func() { w.options.Collision = previous }()
	w.options.Collision = query
	return w.Step(dt, budget)
}

// Step advances the planner and follows paths using a single snapshot of
// neighbor positions. The budget counts polygon expansions.
func (w *World) Step(dt float32, budget int) error {
	if !(dt > 0 && dt <= 1) || budget <= 0 {
		return fmt.Errorf("invalid navigation timestep or search budget")
	}
	w.mesh.Step(budget)
	if q, ok := w.mesh.(interface{ Error() error }); ok && q.Error() != nil {
		return q.Error()
	}
	w.tick++
	for k, v := range w.views {
		if w.tick-v.start >= uint64(v.span) {
			delete(w.views, k)
		}
	}
	for k, b := range w.bins {
		if len(b) == 0 {
			delete(w.bins, k)
		} else {
			w.bins[k] = b[:0]
		}
	}
	w.frame = slices.Grow(w.frame[:0], len(w.order))[:len(w.order)]
	w.maxRadius = 0
	for i, id := range w.order {
		a := w.agents[id]
		p, _ := w.mesh.Profile(a.Profile)
		w.frame[i] = nearbyAgent{Neighbor: nav.Neighbor{Position: a.Position, Velocity: a.Velocity, Radius: p.Radius}, shape: p, motion: a}
		key := agentBin(a.Position)
		w.bins[key] = append(w.bins[key], i)
		w.maxRadius = max(w.maxRadius, p.Radius)
	}
	for i, id := range w.order {
		entry := &w.frame[i]
		a := entry.motion
		full := w.observers == nil || w.options.FullRate != nil && w.options.FullRate(id)
		eligible := (w.observers == nil || len(w.observers) > 0) && w.active(a.Position)
		distance := simlod.NearestXZSquared(a.Position, w.observers)
		ticks := w.options.Cadence.Step(&a.Clock, w.tick, a.phase, distance, eligible, full)
		if a.Clock.Tier < simlod.Medium {
			delete(w.views, id)
		}
		if ticks == 0 {
			continue
		}
		before := sample{a.Position, a.Yaw}
		w.advanceAgent(entry, dt, ticks)
		after := sample{a.Position, a.Yaw}
		if before != after && a.Clock.Tier >= simlod.Medium {
			if v, ok := w.views[id]; ok && v.to == before {
				before = v.at(w.tick, 0)
			}
			w.views[id] = segment{before, after, w.tick, w.options.Cadence.Interval(a.Clock.Tier)}
		}
	}
	clear(w.speed)
	return nil
}

type sample struct {
	position nav.Position
	yaw      float32
}
type segment struct {
	from, to sample
	start    uint64
	span     uint8
}

func (v segment) at(tick uint64, fraction float32) sample {
	t := max(0, min(1, (float32(tick-v.start)+fraction)/float32(v.span)))
	angle := v.to.yaw - v.from.yaw
	angle -= 360 * matrix.Floor((angle+180)/360)
	return sample{v.from.position.Add(v.to.position.Subtract(v.from.position).Scale(t)), v.from.yaw + angle*t}
}

// DisplayPose smooths lower-frequency motor steps without feeding a
// cosmetic transform back into the simulation. Fraction is sub-tick time.
func (w *World) DisplayPose(id string, fraction float32) (nav.Position, float32, bool) {
	a := w.agents[id]
	if v, ok := w.views[id]; ok && (a == nil || v.to == (sample{a.Position, a.Yaw})) {
		p := v.at(w.tick, fraction)
		return p.position, p.yaw, true
	}
	if a == nil {
		return nav.Position{}, 0, false
	}
	return a.Position, a.Yaw, true
}
