package engine

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"kaijuengine.com/box3d"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/engine/systems/navigation/navasset"
	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/matrix"
)

// StageNavigation owns the current Stage's runtime. Like StagePhysics, all calls
// belong on the simulation thread. A template joins the current Stage.
type StageNavigation struct {
	staticCuts []nav.Box
	links      []nav.Link
	host       *Host
	asset      *navasset.Asset
	sectors    []worldstream.Coord
	world      *agents.World
	err        error
	profile    string
	mask       uint32
	budget     int
	water      NavigationWaterField
	actors     map[EntityId]*navigationActor
	order      []EntityId
	cuts       map[EntityId]*navigationCut
	cutOrder   []EntityId
	routes     map[EntityId]navigationRoute
	dirty      bool
}

// Retain the original authored volumes in instrumented games. Static inputs
// stay fixed even when their source entities are moved or removed at runtime.
func (n *StageNavigation) RecordStaticCut(layer uint32, e *Entity) {
	if layer&n.mask != 0 {
		t := &e.Transform
		n.staticCuts = append(n.staticCuts, nav.Box{Center: nav.PositionFromVec3(t.WorldPosition()), Rotation: nav.PositionFromVec3(t.WorldRotation()), Half: nav.PositionFromVec3(matrix.Vec3Abs(t.WorldScale()).Scale(.5))})
	}
}

func (n *StageNavigation) RecordStaticLink(layer uint32, e *Entity, target EntityId, radius float32, both bool) {
	if end := n.host.EntityById(target); end != nil && layer&n.mask != 0 {
		n.links = append(n.links, nav.Link{Start: nav.PositionFromVec3(e.Transform.WorldPosition()), End: nav.PositionFromVec3(end.Transform.WorldPosition()), Radius: radius, Bidirectional: both})
	}
}

// StaticNavigationInputs returns copies of the Stage debug shapes recorded during load.
func (n *StageNavigation) StaticNavigationInputs() (cuts []nav.Box, links []nav.Link) {
	return slices.Clone(n.staticCuts), slices.Clone(n.links)
}

func (n *StageNavigation) SectorSize() int {
	if n.asset != nil && n.asset.Graph != nil {
		return n.asset.Graph.Size
	}
	return 0
}

func (n *StageNavigation) Budget() int       { return n.budget }
func (n *StageNavigation) LayerMask() uint32 { return n.mask }

// InspectAgent includes idle agents, which have no active planner request.
func (n *StageNavigation) InspectAgent(id EntityId) (agents.Agent, bool) {
	if n.World() == nil {
		return agents.Agent{}, false
	}
	a := n.actors[id]
	if a == nil || a.entity.IsDestroyed() || !a.entity.IsActive() {
		return agents.Agent{}, false
	}
	if moving, ok := n.world.Agent(string(id)); ok {
		return moving, true
	}
	return agents.Agent{ID: string(id), Profile: a.profile, Position: a.feet(), Status: "idle"}, true
}

// NavigationWindow selects initially resident sectors before reading any
// detail products. The default (nil) loads the entire Stage.
type NavigationWindow func(*nav.RegionGraph) []worldstream.Coord

func (h *Host) flushNavigationBindings() {
	if n := h.navigation; n != nil && n.dirty && n.err == nil {
		n.dirty = false
		n.fail(n.world.Runtime().ApplyChanges())
	}
}

type navigationActor struct {
	entity    *Entity
	offset    matrix.Vec3
	collision bool
	profile   string
	route     EntityId
	stop      int
	query     agents.Box3D
}
type navigationRoute struct {
	entity  *Entity
	loop    bool
	profile string
}
type navigationCut struct {
	entity, owner    *Entity
	ownerID          EntityId
	pose             agents.Pose
	enabled, active  bool
	invalidOwnerPose bool
}

// Navigation is nil in a Stage without NavigationSettings. Check Error before
// using World or Runtime, which are unavailable when the bake failed to load.
func (h *Host) Navigation() *StageNavigation { return h.navigation }
func (h *Host) BeginNavigationStage(id string) {
	h.navigationStage = id
	h.navigation = nil
}
func (n *StageNavigation) Error() error {
	if n == nil {
		return nav.ErrUnavailable
	}
	return n.err
}
func (n *StageNavigation) fail(err error) {
	if err != nil && n.err == nil {
		n.err = err
		slog.Error("Stage navigation failed", "stage", n.host.navigationStage, "error", err)
	}
}

// StartNavigation is called by NavigationSettings before gameplay components.
func (h *Host) StartNavigation(e *Entity, profile string, mask uint32, budget int) {
	if h.navigation != nil {
		slog.Error("Stage already has NavigationSettings", "stage", h.navigationStage)
		return
	}
	n := &StageNavigation{host: h, profile: profile, mask: mask, budget: budget, actors: map[EntityId]*navigationActor{}, cuts: map[EntityId]*navigationCut{}, routes: map[EntityId]navigationRoute{}}
	h.navigation = n
	e.OnDestroy.Add(func() {
		if h.navigation == n {
			h.navigation = nil
		}
	})
	n.fail(n.open())
}
func (n *StageNavigation) open() error {
	if n.host.AssetDatabase() == nil || n.host.navigationStage == "" {
		return nav.ErrUnavailable
	}
	a, err := navasset.Load(n.host.AssetDatabase().Read, n.host.navigationStage)
	if err != nil {
		return err
	}
	n.asset = a
	sectors := a.Sectors
	if a.Graph != nil && n.host.NavigationWindow != nil {
		sectors = n.host.NavigationWindow(a.Graph)
		if sectors == nil {
			sectors = a.Sectors
		}
	}
	rt, err := n.openDetail(sectors)
	if err != nil {
		return err
	}
	if _, ok := rt.Profile(n.profile); !ok || n.budget <= 0 {
		return fmt.Errorf("invalid Stage navigation profile %q or budget %d", n.profile, n.budget)
	}
	if a.Graph != nil {
		rt = nav.OpenStream(rt, a.Graph, sectors)
		n.sectors = slices.Clone(sectors)
	}
	n.world, err = agents.New(rt, agents.Options{
		Moved: n.moved, Collision: n.collision,
		UseCollision: func(id string) bool {
			a := n.actors[EntityId(id)]
			return a != nil && a.collision && n.host.Physics().IsActive()
		},
		Water: func(x, z float32) (agents.Water, bool) { return n.water.Sample(x, z) },
	})
	return err
}
func (n *StageNavigation) openDetail(sectors []worldstream.Coord) (nav.Runtime, error) {
	mesh, err := n.asset.Detail(sectors)
	if err != nil {
		return nil, err
	}
	return nav.Open(mesh, func(x, z float32) nav.Vec2 { return n.water.Flow(x, z) })
}

// SetDetail replaces streamed sectors, retaining logical requests, motor state
// and dynamic obstacles. On failure the old window remains active.
func (n *StageNavigation) SetDetail(sectors []worldstream.Coord) error {
	if err := n.Error(); err != nil {
		return err
	}
	if n.asset.Graph == nil {
		return fmt.Errorf("navigation streaming disabled")
	}
	if sectors == nil {
		sectors = n.asset.Sectors
	}
	rt, err := n.openDetail(sectors)
	if err != nil {
		return err
	}
	next, err := n.world.WithDetail(rt, sectors)
	if err != nil {
		return err
	}
	n.world = next
	n.sectors = slices.Clone(sectors)
	return nil
}
func (n *StageNavigation) DefaultProfile() string       { return n.profile }
func (n *StageNavigation) Sectors() []worldstream.Coord { return slices.Clone(n.sectors) }
func (n *StageNavigation) World() *agents.World {
	if n == nil {
		return nil
	}
	return n.world
}
func (n *StageNavigation) Runtime() nav.Runtime {
	if n.World() == nil {
		return nil
	}
	return n.world.Runtime()
}
func (n *StageNavigation) Profiles() []nav.Profile {
	if n == nil || n.asset == nil {
		return nil
	}
	return slices.Clone(n.asset.Mesh.Profiles)
}
func (n *StageNavigation) AgentIDs() []EntityId { return slices.Clone(n.order) }
func (n *StageNavigation) RouteIDs() []EntityId { return slices.Sorted(maps.Keys(n.routes)) }
func (n *StageNavigation) Silhouettes() map[EntityId]bool {
	out := make(map[EntityId]bool, len(n.cuts))
	for id, c := range n.cuts {
		out[id] = c.enabled
	}
	return out
}

// NavigationWaterField samples the highest horizontal water plane containing XZ.
type NavigationWaterField []NavigationWaterPlane
type NavigationWaterPlane struct {
	Center, Scale matrix.Vec3
	Yaw, Depth    float32
	Current       matrix.Vec2
}

func (f NavigationWaterField) Sample(x, z float32) (agents.Water, bool) {
	var result agents.Water
	found := false
	for _, p := range f {
		y := float32(p.Center[1])
		if found && y <= result.Surface {
			continue
		}
		dx, dz := x-float32(p.Center[0]), z-float32(p.Center[2])
		yaw := float32(matrix.Deg2Rad(p.Yaw))
		s, c := matrix.Sin(yaw), matrix.Cos(yaw)
		if matrix.Abs(dx*c-dz*s) > matrix.Abs(float32(p.Scale[0]))*.5 || matrix.Abs(dx*s+dz*c) > matrix.Abs(float32(p.Scale[2]))*.5 {
			continue
		}
		found = true
		result = agents.Water{Surface: y, Bed: y - p.Depth, Current: nav.Vec2{float32(p.Current[0]), float32(p.Current[1])}}
	}
	return result, found
}
func (f NavigationWaterField) Flow(x, z float32) nav.Vec2 { w, _ := f.Sample(x, z); return w.Current }
func (n *StageNavigation) AddWater(e *Entity, layer uint32, depth float32, current matrix.Vec2) {
	if layer&n.mask != 0 {
		t := &e.Transform
		n.water = append(n.water, NavigationWaterPlane{t.WorldPosition(), t.WorldScale(), float32(t.WorldRotation()[1]), depth, current})
	}
}

func navigationPose(e *Entity) agents.Pose {
	t := &e.Transform
	return agents.Pose{Position: nav.PositionFromVec3(t.WorldPosition()), Rotation: nav.PositionFromVec3(t.WorldRotation()), Scale: nav.PositionFromVec3(t.WorldScale())}
}
func (n *StageNavigation) AddSilhouette(e *Entity, ownerID EntityId, enabled bool) {
	if n.err != nil {
		return
	}
	id := e.Id()
	c := &navigationCut{entity: e, enabled: enabled, ownerID: ownerID}
	if ownerID != "" {
		c.owner = n.host.EntityById(ownerID)
		if c.owner == nil {
			n.fail(fmt.Errorf("silhouette %q missing owner %q", id, ownerID))
			return
		}
	}
	n.cuts[id] = c
	n.cutOrder = append(n.cutOrder, id)
	n.fail(n.syncCut(id, c, true))
	n.dirty = true
	e.OnDestroy.Add(func() {
		if n.cuts[id] == c {
			n.removeCut(id, c)
		}
	})
}

func (n *StageNavigation) removeCut(id EntityId, c *navigationCut) {
	n.world.RemoveSilhouette(string(id))
	if c.ownerID != "" {
		n.world.ForgetOwner(string(c.ownerID))
	}
	delete(n.cuts, id)
	n.cutOrder = slices.DeleteFunc(n.cutOrder, func(k EntityId) bool { return k == id })
}

func (n *StageNavigation) syncCut(id EntityId, c *navigationCut, initial bool) error {
	var owner string
	active := c.entity.IsActive() && !c.entity.IsDestroyed()
	if e := c.owner; e != nil {
		owner = string(c.ownerID)
		if err := n.world.SetOwner(owner, navigationPose(e), e.IsActive()); err != nil {
			if initial {
				return err
			}
			// A transient animation or script error must not stop every agent.
			// SetOwner validates all attached volumes before changing any cut.
			if !c.invalidOwnerPose {
				slog.Warn("Keeping previous navigation silhouette pose", "owner", owner, "cut", id, "error", err)
			}
			c.invalidOwnerPose = true
		} else {
			c.invalidOwnerPose = false
		}
	}
	// With a separate owner the world keeps the bind pose. Standalone volumes
	// follow their own transform, including ordinary hierarchy animation.
	if initial || c.owner == nil {
		p := navigationPose(c.entity)
		if initial || p != c.pose {
			b := nav.Box{Center: p.Position, Rotation: p.Rotation}
			for i, x := range p.Scale {
				b.Half[i] = matrix.Abs(x) * .5
			}
			if !initial && !b.Valid() {
				n.world.RemoveSilhouette(string(id))
				c.pose = p
				return nil
			}
			if err := n.world.BindSilhouette(string(id), owner, b, c.enabled && active); err != nil {
				return err
			}
			c.pose, c.active = p, active
		}
	}
	if c.active != active {
		n.world.SetSilhouette(string(id), active && c.enabled)
		c.active = active
	}
	return nil
}

// SetSilhouette changes one volume or every volume bound to the given owner.
func (n *StageNavigation) SetSilhouette(id EntityId, enabled bool) bool {
	if n.Error() != nil || id == "" {
		return false
	}
	found := false
	for _, key := range n.cutOrder {
		c := n.cuts[key]
		if key == id || c.ownerID == id {
			c.enabled = enabled
			n.world.SetSilhouette(string(key), enabled && c.active)
			found = true
		}
	}
	return found
}

func (n *StageNavigation) AddRoute(e *Entity, profile string, loop bool) {
	if profile == "" {
		profile = n.profile
	}
	id := e.Id()
	n.routes[id] = navigationRoute{e, loop, profile}
	e.OnDestroy.Add(func() {
		if n.routes[id].entity == e {
			delete(n.routes, id)
		}
	})
}
func (n *StageNavigation) AddAgent(e *Entity, profile string, offset matrix.Vec3, collision bool, route EntityId) {
	if n.err != nil {
		return
	}
	id := e.Id()
	if profile == "" {
		profile = n.profile
	}
	a := &navigationActor{entity: e, offset: offset, collision: collision, profile: profile}
	n.actors[id] = a
	n.order = append(n.order, id)
	e.OnDestroy.Add(func() {
		if n.actors[id] == a {
			n.CancelMove(id)
			delete(n.actors, id)
			n.order = slices.DeleteFunc(n.order, func(k EntityId) bool { return k == id })
		}
	})
	if route != "" {
		n.fail(n.FollowRoute(id, route))
	}
}
func (a *navigationActor) feet() nav.Position {
	return nav.PositionFromVec3(a.entity.Transform.WorldPosition().Add(a.offset))
}
func (n *StageNavigation) collision(id string, _ nav.Position, _ float32) agents.Collision {
	a := n.actors[EntityId(id)]
	p := n.host.Physics()
	if a == nil || !a.collision || !p.IsActive() {
		return nil
	}
	body, _ := p.RigidBody(a.entity)
	a.query = agents.Box3D{World: p.World(), Filter: box3d.DefaultQueryFilter(), Self: body}
	return &a.query
}
func (n *StageNavigation) moved(agent agents.Agent) {
	a := n.actors[EntityId(agent.ID)]
	if a == nil {
		return
	}
	t := &a.entity.Transform
	t.SetWorldPosition(nav.ToVec3(agent.Position).Subtract(a.offset))
	setNavigationHeading(t, matrix.Float(agent.Yaw))
}

// Navigation measures heading from +Z about world Y. Replacing just the Y
// component of WorldRotation reuses the alternate Euler X/Z angles beyond
// 90 degrees. Turn the entire orientation instead, preserving pitch and bank.
func setNavigationHeading(t *matrix.Transform, yaw matrix.Float) {
	local := t.Rotation()
	if t.Parent() == nil && local[0] == 0 && local[2] == 0 {
		t.SetRotation(matrix.Vec3{0, yaw, 0})
		return
	}
	world := matrix.QuaternionFromEuler(local)
	parent := matrix.QuaternionIdentity()
	if p := t.Parent(); p != nil {
		parent = p.WorldMatrix().ExtractRotation()
		world = parent.Multiply(world)
	}
	basis := world.ToMat4()
	f := basis.Forward()
	heading := matrix.Atan2(f[0], f[2])
	if f[0]*f[0]+f[2]*f[2] < 1e-10 {
		// A vertical forward axis has no horizontal heading. Use +X.
		right := basis.Right()
		heading = matrix.Atan2(-right[2], right[0])
	}
	delta := matrix.Deg2Rad(yaw) - heading
	if angle := matrix.Abs(delta); angle < 1e-6 || angle > matrix.Deg2Rad(360)-1e-6 {
		return // Avoid accumulating roundoff while travelling straight.
	}
	turn := matrix.QuaternionAxisAngle(matrix.Vec3Up(), delta)
	parent.Inverse()
	t.SetRotation(parent.Multiply(turn.Multiply(world)).ToEuler())
}

func (n *StageNavigation) MoveTo(id EntityId, goal matrix.Vec3, profile string) error {
	if err := n.Error(); err != nil {
		return err
	}
	a := n.actors[id]
	if a == nil || a.entity.IsDestroyed() || !a.entity.IsActive() {
		return fmt.Errorf("no active navigation agent %q", id)
	}
	if profile == "" {
		profile = a.profile
	}
	if err := n.world.MoveTo(string(id), a.feet(), nav.PositionFromVec3(goal), profile); err != nil {
		return err
	}
	a.route = ""
	return nil
}
func (n *StageNavigation) NavStatus(id EntityId) nav.PathStatus {
	if n.World() == nil {
		return "idle"
	}
	return n.world.NavStatus(string(id))
}
func (n *StageNavigation) CancelMove(id EntityId) {
	if n.World() == nil {
		return
	}
	n.world.CancelMove(string(id))
	if a := n.actors[id]; a != nil {
		a.route = ""
	}
}
func (n *StageNavigation) FollowRoute(id, route EntityId) error {
	if err := n.Error(); err != nil {
		return err
	}
	return n.startStop(id, route, 0)
}
func (n *StageNavigation) startStop(id, route EntityId, i int) error {
	r, ok := n.routes[route]
	if !ok || i >= len(r.entity.Children) {
		return fmt.Errorf("missing navigation route %q or stop %d", route, i)
	}
	if err := n.MoveTo(id, r.entity.Children[i].Transform.WorldPosition(), r.profile); err != nil {
		return err
	}
	a := n.actors[id]
	a.route, a.stop = route, i
	return nil
}
func (n *StageNavigation) step(dt float32) error {
	for i := 0; i < len(n.cutOrder); {
		id := n.cutOrder[i]
		c := n.cuts[id]
		if c.entity.IsDestroyed() || c.owner != nil && (c.owner.IsDestroyed() || n.host.EntityById(c.ownerID) != c.owner) {
			n.removeCut(id, c)
			continue
		}
		if err := n.syncCut(id, c, false); err != nil {
			return err
		}
		i++
	}
	for _, id := range n.order {
		a := n.actors[id]
		agent, ok := n.world.Agent(string(id))
		if !ok {
			continue
		}
		if a.entity.IsDestroyed() || !a.entity.IsActive() {
			n.CancelMove(id)
			continue
		}
		feet := a.feet()
		if feet.Subtract(agent.Position).Length() > 1e-4 {
			if err := n.world.SetPosition(string(id), feet); err != nil {
				return err
			}
		}
		if a.route != "" && agent.Status == nav.Arrived {
			r, ok := n.routes[a.route]
			if !ok || len(r.entity.Children) == 0 {
				n.CancelMove(id)
				continue
			}
			i := a.stop + 1
			if i >= len(r.entity.Children) {
				if !r.loop {
					a.route = ""
					continue
				}
				i = 0
			}
			if err := n.startStop(id, a.route, i); err != nil {
				return err
			}
		}
	}
	return n.world.Step(dt, n.budget)
}
