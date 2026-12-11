/******************************************************************************/
/* physics_system.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"log/slog"
	"slices"

	"kaijuengine.com/box3d"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
)

// PhysicsVector and PhysicsRotation convert engine-space values at the Box3D boundary.
func PhysicsVector(v matrix.Vec3) box3d.Vec3 {
	return box3d.Vec3{X: float32(v.X()), Y: float32(v.Y()), Z: float32(v.Z())}
}

func PhysicsRotation(degrees matrix.Vec3) box3d.Quat {
	q := matrix.QuaternionFromEuler(degrees)
	return box3d.Quat{V: box3d.Vec3{X: float32(q.X()), Y: float32(q.Y()), Z: float32(q.Z())}, S: float32(q.W())}
}

type StagePhysicsEntry struct {
	Entity *Entity
	Body   box3d.BodyId
	// Static height fields use a corner origin and grid axes in entity space.
	localOrigin   matrix.Vec3
	localRotation box3d.Quat
	// RefreshShape runs before stepping, while the world is unlocked.
	RefreshShape func()
	lastPose     box3d.WorldTransform
	destroyEvent events.Id
	synced       uint64
}

type StagePhysics struct {
	world              box3d.WorldId
	ground             box3d.BodyId
	joints             map[box3d.JointId]*Entity
	bodies             map[box3d.BodyId]*StagePhysicsEntry
	entities           map[*Entity]*StagePhysicsEntry
	ordered            []*StagePhysicsEntry
	frame              uint64
	accumulatedTime    float64
	fixedTimeStep      float64
	maxAccumulatedTime float64
	customMaxAccumTime bool
	maxSubSteps        int
}

const (
	defaultPhysicsFixedTimeStep = 1.0 / 60.0
	defaultPhysicsMaxSubSteps   = 5
)

func (p *StagePhysics) IsActive() bool       { return box3d.WorldIsValid(p.world) }
func (p *StagePhysics) World() box3d.WorldId { return p.world }

// WorldAnchor returns the fixed body used for joints attached to the world.
func (p *StagePhysics) WorldAnchor() box3d.BodyId { return p.ground }
func (p *StagePhysics) FixedTimeStep() float64 {
	p.ensureStepConfig()
	return p.fixedTimeStep
}

func (p *StagePhysics) SetFixedTimeStep(step float64) {
	if step <= 0 {
		slog.Error("stage physics fixed time step must be greater than zero")
		return
	}
	p.fixedTimeStep = step
	p.ensureMaxAccumulatedTime()
}

func (p *StagePhysics) MaxSubSteps() int {
	p.ensureStepConfig()
	return p.maxSubSteps
}

func (p *StagePhysics) SetMaxSubSteps(maxSubSteps int) {
	if maxSubSteps < 1 {
		slog.Error("stage physics max substeps must be at least one")
		return
	}
	p.maxSubSteps = maxSubSteps
	p.ensureMaxAccumulatedTime()
}

func (p *StagePhysics) MaxAccumulatedTime() float64 {
	p.ensureStepConfig()
	return p.maxAccumulatedTime
}

func (p *StagePhysics) SetMaxAccumulatedTime(maxAccumulatedTime float64) {
	if maxAccumulatedTime <= 0 {
		slog.Error("stage physics max accumulated time must be greater than zero")
		return
	}
	p.maxAccumulatedTime = maxAccumulatedTime
	p.customMaxAccumTime = true
	if p.accumulatedTime > p.maxAccumulatedTime {
		p.accumulatedTime = p.maxAccumulatedTime
	}
}

func (p *StagePhysics) Start() {
	if p.IsActive() {
		return
	}
	if p.world != box3d.NullWorldId {
		p.Destroy()
	}
	p.ensureStepConfig()
	def := box3d.DefaultWorldDef()
	def.Gravity.Y = -9.81
	p.world = box3d.CreateWorld(&def)
	body := box3d.DefaultBodyDef()
	p.ground = box3d.CreateBody(p.world, &body)
	p.joints = make(map[box3d.JointId]*Entity)
	p.bodies = make(map[box3d.BodyId]*StagePhysicsEntry)
	p.entities = make(map[*Entity]*StagePhysicsEntry)
}

func (p *StagePhysics) Destroy() {
	for _, entry := range p.entities {
		entry.Entity.OnDestroy.Remove(entry.destroyEvent)
	}
	if p.IsActive() {
		box3d.DestroyWorld(p.world)
	}
	p.world = box3d.NullWorldId
	p.ground = box3d.NullBodyId
	p.pruneJoints()
	p.joints = nil
	p.ordered = nil
	p.entities = nil
	p.bodies = nil
	p.accumulatedTime = 0
}

const PhysicsJointNamedData = "PhysicsJoint"

// TrackJoint associates an authored native joint with its owner for game code.
func (p *StagePhysics) TrackJoint(owner *Entity, id box3d.JointId) {
	if owner != nil && box3d.JointIsValid(id) && box3d.JointGetWorld(id) == p.world {
		if _, found := p.joints[id]; found {
			return
		}
		owner.AddNamedData(PhysicsJointNamedData, id)
		p.joints[id] = owner
	}
}

func (p *StagePhysics) pruneJoints() {
	for id, e := range p.joints {
		if !p.IsActive() || !box3d.JointIsValid(id) {
			e.RemoveNamedData(PhysicsJointNamedData, id)
			delete(p.joints, id)
		}
	}
}

func (p *StagePhysics) FindBody(id box3d.BodyId) (*StagePhysicsEntry, bool) {
	entry := p.bodies[id]
	if entry == nil || !p.IsActive() || !box3d.BodyIsValid(id) {
		return nil, false
	}
	return entry, true
}

func (p *StagePhysics) FindHit(hit box3d.RayResult) (*StagePhysicsEntry, bool) {
	if !hit.Hit || !box3d.ShapeIsValid(hit.ShapeId) {
		return nil, false
	}
	return p.FindBody(box3d.ShapeGetBody(hit.ShapeId))
}

func (p *StagePhysics) FindEntity(e *Entity) (*StagePhysicsEntry, bool) {
	entry := p.entities[e]
	if entry == nil {
		return nil, false
	}
	return p.FindBody(entry.Body)
}

func (p *StagePhysics) RigidBody(e *Entity) (box3d.BodyId, bool) {
	if entry, ok := p.FindEntity(e); ok {
		return entry.Body, true
	}
	return box3d.NullBodyId, false
}

// AddEntity creates a native body at the entity's world transform.
func (p *StagePhysics) AddEntity(e *Entity, def box3d.BodyDef) *StagePhysicsEntry {
	if !p.IsActive() || e == nil {
		return nil
	}
	if old := p.entities[e]; old != nil {
		if box3d.BodyIsValid(old.Body) {
			return nil
		}
		p.RemoveEntity(e)
	}
	def.Position = PhysicsVector(e.Transform.WorldPosition())
	def.Rotation = PhysicsRotation(e.Transform.WorldRotation())
	id := box3d.CreateBody(p.world, &def)
	if !box3d.BodyIsValid(id) {
		return nil
	}
	entry := &StagePhysicsEntry{Entity: e, Body: id, localRotation: box3d.QuatIdentity, lastPose: box3d.WorldTransform{P: def.Position, Q: def.Rotation}}
	entry.destroyEvent = e.OnDestroy.Add(func() { p.detach(entry) })
	p.entities[e] = entry
	p.bodies[id] = entry
	p.ordered = append(p.ordered, entry)
	return entry
}

func (p *StagePhysics) detach(entry *StagePhysicsEntry) {
	if p.entities[entry.Entity] != entry {
		return
	}
	idx := slices.Index(p.ordered, entry)
	p.ordered = slices.Delete(p.ordered, idx, idx+1)
	delete(p.entities, entry.Entity)
	delete(p.bodies, entry.Body)
	if p.IsActive() && box3d.BodyIsValid(entry.Body) {
		box3d.DestroyBody(entry.Body)
	}
	p.pruneJoints()
}

func (p *StagePhysics) RemoveEntity(e *Entity) {
	if entry := p.entities[e]; entry != nil {
		e.OnDestroy.Remove(entry.destroyEvent)
		p.detach(entry)
	}
}

// SetStaticBodyFrame positions native geometry whose origin or axes differ from the entity.
func (entry *StagePhysicsEntry) SetStaticBodyFrame(offset matrix.Vec3, rotation box3d.Quat) {
	if box3d.BodyGetType(entry.Body) != box3d.StaticBody {
		return
	}
	entry.localRotation = rotation
	entry.localOrigin = offset
	entry.syncToBody()
}

func (entry *StagePhysicsEntry) syncToBody() {
	t := &entry.Entity.Transform
	pose := box3d.WorldTransform{P: PhysicsVector(t.WorldMatrix().TransformPoint(entry.localOrigin)), Q: box3d.MulQuat(PhysicsRotation(t.WorldRotation()), entry.localRotation)}
	if pose != entry.lastPose || box3d.BodyGetType(entry.Body) == box3d.KinematicBody && pose != box3d.BodyGetTransform(entry.Body) {
		box3d.BodySetTransform(entry.Body, pose.P, pose.Q)
	}
	entry.lastPose = pose
}

// Write parent poses first even if the bodies were registered in a different order.
func (p *StagePhysics) syncToEntity(entry *StagePhysicsEntry) {
	if entry.synced == p.frame {
		return
	}
	entry.synced = p.frame
	if box3d.BodyGetType(entry.Body) != box3d.DynamicBody {
		return
	}
	for parent := entry.Entity.Parent; parent != nil; parent = parent.Parent {
		if ancestor := p.entities[parent]; ancestor != nil {
			p.syncToEntity(ancestor)
		}
	}
	pose := box3d.BodyGetTransform(entry.Body)
	q := pose.Q
	entry.Entity.Transform.SetWorldPosition(matrix.NewVec3(pose.P.X, pose.P.Y, pose.P.Z))
	entry.Entity.Transform.SetWorldRotation(matrix.NewQuaternion(q.S, q.V.X, q.V.Y, q.V.Z).ToEuler())
}

func (p *StagePhysics) Update(deltaTime float64) {
	if !p.IsActive() {
		return
	}
	p.frame++
	p.pruneJoints()
	// Native broad-phase updates follow registration order for reproducible stepping.
	for i := 0; i < len(p.ordered); {
		entry := p.ordered[i]
		if !box3d.BodyIsValid(entry.Body) {
			p.RemoveEntity(entry.Entity)
			continue
		}
		i++
		if entry.RefreshShape != nil {
			entry.RefreshShape()
		}
		if box3d.BodyGetType(entry.Body) != box3d.DynamicBody {
			entry.syncToBody()
		}
	}
	p.accumulatedTime = min(p.maxAccumulatedTime, p.accumulatedTime+max(0, deltaTime))
	for i := 0; i < p.maxSubSteps && p.accumulatedTime >= p.fixedTimeStep; i++ {
		box3d.WorldStep(p.world, float32(p.fixedTimeStep), 4)
		p.accumulatedTime -= p.fixedTimeStep
	}
	for _, entry := range p.ordered {
		p.syncToEntity(entry)
	}
}

func (p *StagePhysics) ensureStepConfig() {
	if p.fixedTimeStep <= 0 {
		p.fixedTimeStep = defaultPhysicsFixedTimeStep
	}
	if p.maxSubSteps < 1 {
		p.maxSubSteps = defaultPhysicsMaxSubSteps
	}
	p.ensureMaxAccumulatedTime()
}

func (p *StagePhysics) ensureMaxAccumulatedTime() {
	if p.fixedTimeStep <= 0 || p.maxSubSteps < 1 {
		return
	}
	if !p.customMaxAccumTime {
		p.maxAccumulatedTime = p.fixedTimeStep * float64(p.maxSubSteps)
	}
	if p.accumulatedTime > p.maxAccumulatedTime {
		p.accumulatedTime = p.maxAccumulatedTime
	}
}
