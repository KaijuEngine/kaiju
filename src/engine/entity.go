/******************************************************************************/
/* entity.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"log/slog"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/rendering"
)

// EntityId is a string that represents a unique identifier for an entity. The
// identifier is only valid for entities that are not generated through template
// instantiation. The identifier may also be stripped during game runtime if the
// entity is never externally referenced by any other part of the system.
type EntityId string

// Entity is a struct that represents an arbitrary object in the host system.
// It contains a 3D transformation and can be a parent of, or a child to, other
// entities. Entities can also contain arbitrary named data to make it easier
// to access data that is specific to the entity.
//
// Child entities are unordered by default, you'll need to call
// [Entity.SetChildrenOrdered] to make them ordered. It is recommended to leave
// children unordered unless you have a specific reason to order them.
type Entity struct {
	id                    EntityId
	idHost                weak.Pointer[Host]
	components            *componentSlot
	Transform             matrix.Transform
	Parent                *Entity
	Children              []*Entity
	namedData             sync.Map
	owner                 any
	OnDestroy             events.Event
	OnDestroyRequested    events.Event
	OnActivate            events.Event
	OnDeactivate          events.Event
	name                  string
	isDestroyed           bool
	isActive              bool
	deactivatedFromParent bool
	orderedChildren       bool
	hasShaderData         bool
}

// NewEntity creates a new [Entity] struct and returns it
func NewEntity(workGroup *concurrent.WorkGroup) *Entity {
	e := &Entity{}
	e.Init(workGroup)
	return e
}

func (e *Entity) Init(workGroup *concurrent.WorkGroup) {
	if workGroup != nil {
		e.idHost, _ = workGroup.Owner.(weak.Pointer[Host])
	}
	e.isActive = true
	e.Children = make([]*Entity, 0)
	e.Transform.Initialize(workGroup)
	e.name = "Entity"
}

// ID returns the unique identifier of the entity. The Id is only valid for
// entities that are not generated through template instantiation. The Id may
// also be stripped during game runtime if the entity is never externally
// referenced by any other part of the system.
func (e *Entity) Id() EntityId { return e.id }

// IsRoot returns true if the entity is the root entity in the hierarchy
func (e *Entity) IsRoot() bool { return e.Parent == nil }

// HasChildren returns true if the entity has any children
func (e *Entity) HasChildren() bool { return len(e.Children) > 0 }

// ChildCount returns the number of children the entity has
func (e *Entity) ChildCount() int { return len(e.Children) }

// ChildAt returns the child entity at the specified index
func (e *Entity) ChildAt(idx int) *Entity { return e.Children[idx] }

// Name returns the name of the entity
func (e *Entity) Name() string { return e.name }

// SetName sets the name of the entity
func (e *Entity) SetName(name string) { e.name = name }

// IsActive will return true if the entity is active, false otherwise
func (e *Entity) IsActive() bool { return e.isActive }

// IsDestroyed will return true if the entity is destroyed, false otherwise
func (e *Entity) IsDestroyed() bool { return e.isDestroyed }

// SetChildrenOrdered sets the children of the entity to be ordered
func (e *Entity) SetChildrenOrdered() {
	e.orderedChildren = true
	e.Transform.SetChildrenOrdered()
}

// SetChildrenUnordered sets the children of the entity to be unordered
func (e *Entity) SetChildrenUnordered() {
	e.orderedChildren = false
	e.Transform.SetChildrenUnordered()
}

// Activate will set an active flag on the entity that can be queried with
// [Entity.IsActive]. It will also set the active flag on all children of the
// entity. If the entity is already active, this function will do nothing.
func (e *Entity) Activate() {
	if e.isActive {
		return
	}
	e.Transform.SetDirty()
	e.isActive = true
	e.syncDrawActivity()
	for i := range e.Children {
		e.Children[i].activateFromParent()
	}
	e.componentsChanged()
	e.OnActivate.Execute()
}

// Deactivate will set an active flag on the entity that can be queried with
// [Entity.IsActive]. It will also set the active flag on all children of the
// entity. If the entity is already inactive, this function will do nothing.
func (e *Entity) Deactivate() {
	if !e.isActive {
		return
	}
	e.deactivatedFromParent = false
	e.isActive = false
	e.syncDrawActivity()
	for i := range e.Children {
		e.Children[i].deactivateFromParent()
	}
	e.componentsChanged()
	e.OnDeactivate.Execute()
}

// SetActive will set the active flag on the entity that can be queried with
// [Entity.IsActive]. It will also set the active flag on all children of the
// entity. If the entity is already active, this function will do nothing.
func (e *Entity) SetActive(isActive bool) {
	if e.isActive != isActive {
		if isActive {
			e.Activate()
		} else {
			e.Deactivate()
		}
	} else if e.deactivatedFromParent {
		e.deactivatedFromParent = false
	}
}

// HasParent will loop through each parent and determine if any of them is the
// parent Entity supplied. If so, then it will return true, false otherwise.
func (e *Entity) HasParent(parent *Entity) bool {
	p := e.Parent
	for p != nil {
		if p == parent {
			return true
		}
		p = p.Parent
	}
	return false
}

// SetParent will set the parent of the entity. If the entity already has a
// parent, it will be removed from the parent's children list. If the new parent
// is nil, the entity will be removed from the hierarchy and will become the
// root entity. If the new parent is not nil, the entity will be added to the
// new parent's children list. If the new parent is not active, the entity will
// be deactivated as well.
//
// This will also handle the transformation parenting internally
func (e *Entity) SetParent(newParent *Entity) {
	if e == newParent {
		slog.Error("Can't set an entity to parent itself")
		return
	}
	if newParent != nil && newParent.isDestroyed {
		slog.Error("Can't set an entity to a destroyed parent")
		return
	}
	if newParent == e.Parent {
		return
	}
	// Check to see if anywhere in newParent's hierarchy is this entity
	// if so, then set it's direct descendant to take this entity's parent.
	{
		np := newParent
		for np != nil {
			if np.Parent == e {
				np.SetParent(e.Parent)
				break
			}
			np = np.Parent
		}
	}
	p := newParent
	for p != nil {
		if p.Parent == e {
			slog.Error("Can't set an entity to a child of itself")
			return
		}
		p = p.Parent
	}
	e.removeFromParent()
	e.Parent = newParent
	if newParent != nil {
		e.Transform.SetParent(&newParent.Transform)
	} else {
		e.Transform.SetParent(nil)
	}
	if e.Parent != nil {
		e.Parent.Children = append(e.Parent.Children, e)
	}
	if e.Parent != nil && !e.Parent.isActive {
		e.deactivateFromParent()
	}
}

// FindByName will search the entity and the tree of children for the first
// entity with the specified name. If no entity is found, nil will be returned.
func (e *Entity) FindByName(name string) *Entity {
	if e.name == name {
		return e
	}
	for _, c := range e.Children {
		if found := c.FindByName(name); found != nil {
			return found
		}
	}
	return nil
}

// ForceCleanup will force the full cleanup of the entity, typically this is to
// be called in very specific scenarios and not directly in game code. Unless
// there is a good reason (like this entity no longer bein gin the host).
func (e *Entity) ForceCleanup() {
	host := e.idHost.Value()
	if e.components != nil && host != nil && host.inSimulation {
		// Never recycle a slot out from under a generated batch.
		host.DestroyEntity(e)
		return
	}
	if e.components != nil {
		e.isDestroyed = true
		e.destroyComponents()
	}
	if host != nil {
		host.unregisterEntityId(e)
	}
	e.OnDestroy.Execute()
	*e = Entity{}
}

// Root will return the root entity of the entity's hierarchy
func (e *Entity) Root() *Entity {
	root := e
	for root.Parent != nil {
		root = root.Parent
	}
	return root
}

// AddNamedData allows you to add arbitrary data to the entity that can be
// accessed by a string key. This is useful for storing data that is specific
// to the entity.
//
// Named data is stored in a map of slices, so you can add multiple pieces of
// data to the same key. It is recommended to compile the data into a single
// structure so the slice length is 1, but sometimes that's not reasonable.
func (e *Entity) AddNamedData(key string, data any) {
	current, _ := e.namedData.LoadOrStore(key, []any{})
	v := current.([]any)
	v = append(v, data)
	e.namedData.Store(key, v)
}

// RemoveNamedData will remove the specified data from the entity's named data
// map. If the key does not exist, this function will do nothing.
//
// *This will remove the entire slice and all of it's data*
func (e *Entity) RemoveNamedData(key string, data any) {
	if current, ok := e.namedData.Load(key); ok {
		v := current.([]any)
		for i := range v {
			if v[i] == data {
				v = slices.Delete(v, i, i+1)
				e.namedData.Store(key, v)
				break
			}
		}
	}
}

// RemoveNamedDataByName will remove all of the stored named data
// that matches the given key on the entity
func (e *Entity) RemoveNamedDataByName(key string) {
	e.namedData.Delete(key)
}

// Owner returns the object this entity is embedded in or driven by, such as a
// UI element, or nil. Systems that own their entities use it to map an entity
// back to their own type with one type assertion, which is much cheaper than a
// named data lookup on hot paths.
func (e *Entity) Owner() any { return e.owner }

// SetOwner records the object this entity is embedded in or driven by. See
// [Entity.Owner].
func (e *Entity) SetOwner(owner any) { e.owner = owner }

// NamedData will return the data associated with the specified key. If the key
// does not exist, nil will be returned.
func (e *Entity) NamedData(key string) []any {
	if current, ok := e.namedData.Load(key); ok {
		return current.([]any)
	}
	return nil
}

func (e *Entity) removeFromParent() {
	if e.Parent == nil {
		return
	}
	for i := range e.Parent.Children {
		me := e.Parent.Children[i]
		if me == e {
			if e.orderedChildren {
				e.Parent.Children = slices.Delete(e.Parent.Children, i, i+1)
			} else {
				e.Parent.Children = klib.RemoveUnordered(e.Parent.Children, i)
			}
			break
		}
	}
}

func (e *Entity) activateFromParent() {
	if e.deactivatedFromParent {
		e.Activate()
		e.deactivatedFromParent = false
	}
}

func (e *Entity) deactivateFromParent() {
	fromParent := e.deactivatedFromParent || e.isActive
	e.Deactivate()
	e.deactivatedFromParent = fromParent
}

func (e *Entity) Duplicate(workGroup *concurrent.WorkGroup) *Entity {
	dupe := NewEntity(workGroup)
	dupe.Children = make([]*Entity, len(e.Children))
	for i := range e.Children {
		dupe.Children[i] = e.Children[i].Duplicate(workGroup)
	}
	dupe.Copy(e)
	return dupe
}

func (e *Entity) Copy(other *Entity) {
	e.SetName(other.Name())
	e.Transform.Copy(&other.Transform)
}

func (e *Entity) HasChildRecursive(child *Entity) bool {
	for i := range e.Children {
		if e.Children[i] == child {
			return true
		}
		if e.Children[i].HasChildRecursive(child) {
			return true
		}
	}
	return false
}

func (e *Entity) IndexOfChild(child *Entity) int {
	for i := range e.Children {
		if e.Children[i] == child {
			return i
		}
	}
	return -1
}

// Only Stage components that request private textures or a source mesh
// receive these named records when their drawing is created.
const (
	DynamicMaterialKey   = "stages.dynamicMaterial"
	TextureWriterMeshKey = "stages.virtualTextureMesh"
)

// StoreShaderData associates a drawing with this entity. All stored draws
// follow entity activity, including activation inherited from a parent.
// A draw hidden independently with DrawInstance.Deactivate stays hidden when
// the entity is reactivated. Its creator still owns destruction.
func (e *Entity) StoreShaderData(sd rendering.DrawInstance) {
	if sd == nil {
		return
	}
	sd.Base().SetEntityActive(e.isActive)
	e.AddNamedData("ShaderData", sd)
	e.hasShaderData = true
}

func (e *Entity) syncDrawActivity() {
	// Avoid a named data lookup for ordinary entities, including UI trees.
	if e.hasShaderData {
		for _, data := range e.NamedData("ShaderData") {
			data.(rendering.DrawInstance).Base().SetEntityActive(e.isActive)
		}
	}
}

func (e *Entity) ShaderData() rendering.DrawInstance {
	all := e.NamedData("ShaderData")
	if len(all) > 0 {
		return all[0].(rendering.DrawInstance)
	}
	return nil
}

func (e *Entity) DestroyShaderData() {
	all := e.NamedData("ShaderData")
	for i := range all {
		all[i].(rendering.DrawInstance).Destroy()
	}
}
func (e *Entity) destroy(host *Host) {
	if !e.isDestroyed {
		e.innerDestroy(host)
		e.removeFromParent()
		e.Transform.SetParent(nil)
	}
}

func (e *Entity) innerDestroy(host *Host) {
	if !e.isDestroyed {
		e.isDestroyed = true
		e.removeComponents()
		host.unregisterEntityId(e)
		for i := range e.Children {
			host.destroyedEntities = append(host.destroyedEntities, e.Children[i])
			e.Children[i].innerDestroy(host)
		}
	}
}
