package engine

import (
	"cmp"
	"reflect"
	"slices"
	"weak"

	"kaijuengine.com/matrix"
)

// NewEntity creates an entity associated with h, including before it has an ID.
func (h *Host) NewEntity() *Entity {
	e := NewEntity(h.WorkGroup())
	if h.workGroup.Owner == nil {
		e.idHost = weak.Make(h)
	}
	return e
}

type componentStorage interface {
	setActive(*componentSlot, bool)
	start(*componentSlot)
	release(*componentSlot)
}

// Slots are allocated together with their typed batch. The intrusive list keeps
// attachment and unlinking constant time without a map on every Entity.
type componentSlot struct {
	batch                                componentStorage
	value                                any
	entity                               *Entity
	prev, next                           *componentSlot
	index, position                      int
	generation                           uint64
	initialized, started, dirty, removed bool
}

// ComponentRef is a non-owning reference to one attachment. It becomes invalid
// on removal, including when its storage is later reused by another entity.
type ComponentRef[T any] struct {
	slot       weak.Pointer[componentSlot]
	generation uint64
}

func (r ComponentRef[T]) Get() (*T, bool) {
	s := r.slot.Value()
	if s == nil || s.generation != r.generation || s.removed {
		return nil, false
	}
	v, ok := s.value.(*T)
	return v, ok
}

// Remove requests removal only if the original attachment still exists.
func (r ComponentRef[T]) Remove() bool {
	s := r.slot.Value()
	if s == nil || s.entity == nil || s.generation != r.generation || s.removed {
		return false
	}
	s.remove()
	return true
}

// RefComponent refers to the newest matching component, or a specific instance.
func RefComponent[T any](e *Entity, instance ...*T) ComponentRef[T] {
	if s := findComponent(e, instance); s != nil {
		return ComponentRef[T]{weak.Make(s), s.generation}
	}
	return ComponentRef[T]{}
}

func findComponent[T any](e *Entity, instance []*T) *componentSlot {
	if e == nil {
		return nil
	}
	for s := e.components; s != nil; s = s.next {
		if v, ok := s.value.(*T); ok && !s.removed && (len(instance) == 0 || v == instance[0]) {
			return s
		}
	}
	return nil
}

// AddComponent attaches a zero value or a supplied initial value. The returned
// pointer can be configured immediately. Initialization and scheduling wait
// until the next simulation frame. Call structural APIs on the host thread.
func AddComponent[T any](e *Entity, initial ...T) *T {
	if e == nil || e.isDestroyed {
		return nil
	}
	h := e.idHost.Value()
	if h == nil {
		panic("AddComponent requires a host entity (use host.NewEntity)")
	}
	m := h.componentManager()
	if m.closing {
		return nil
	}
	s, v := allocateComponent[T](h, e)
	if len(initial) > 0 {
		*v = initial[0]
	}
	m.pending = append(m.pending, pendingComponent(s))
	return v
}

// GetComponent returns the most recently attached live T. Use RefComponent
// instead of holding a pointer across removals.
func GetComponent[T any](e *Entity) (*T, bool) {
	if s := findComponent[T](e, nil); s != nil {
		return s.value.(*T), true
	}
	return nil, false
}

func MustGetComponent[T any](e *Entity) *T {
	v, ok := GetComponent[T](e)
	if !ok {
		panic("missing component " + reflect.TypeFor[T]().String())
	}
	return v
}

func HasComponent[T any](e *Entity) bool { return findComponent[T](e, nil) != nil }

// GetComponents returns a snapshot, newest first. The optional buffer permits
// allocation-free queries when the caller reuses its storage.
func GetComponents[T any](e *Entity, buffer ...[]*T) []*T {
	var out []*T
	if len(buffer) > 0 {
		clear(buffer[0])
		out = buffer[0][:0]
	}
	if e != nil {
		for s := e.components; s != nil; s = s.next {
			if v, ok := s.value.(*T); ok && !s.removed {
				out = append(out, v)
			}
		}
	}
	return out
}

// RemoveComponent requests removal of the newest T or the specified instance.
// It disappears from lookups immediately. Storage is released at frame end.
func RemoveComponent[T any](e *Entity, instance ...*T) bool {
	s := findComponent(e, instance)
	if s == nil {
		return false
	}
	s.remove()
	return true
}

type componentManager struct {
	gameplay          luaGameplayVM
	phases            [phaseCount][]*componentRunner
	pools             map[reflect.Type]interface{ close() }
	pending, spare    []componentInit
	changes, removals []slotTicket
	closing           bool
}

// A queued operation must never touch a new occupant of a recycled slot.
type slotTicket struct {
	slot       *componentSlot
	generation uint64
}

func (t slotTicket) valid() bool {
	return t.slot != nil && t.slot.generation == t.generation && t.slot.entity != nil
}
func (s *componentSlot) ticket() slotTicket { return slotTicket{s, s.generation} }

func (h *Host) componentManager() *componentManager {
	if h.components == nil {
		h.components = &componentManager{pools: make(map[reflect.Type]interface{ close() })}
	}
	return h.components
}

func (e *Entity) componentsChanged() {
	if e.components == nil {
		return
	}
	m := e.idHost.Value().components
	for s := e.components; s != nil; s = s.next {
		s.mark(m)
	}
}
func (s *componentSlot) mark(m *componentManager) {
	if !s.dirty {
		s.dirty = true
		m.changes = append(m.changes, s.ticket())
	}
}
func (s *componentSlot) remove() {
	if s.removed {
		return
	}
	s.removed = true
	m := s.entity.idHost.Value().components
	s.mark(m)
	m.removals = append(m.removals, s.ticket())
}
func (e *Entity) removeComponents() {
	for s := e.components; s != nil; s = s.next {
		s.remove()
	}
}
func (e *Entity) destroyComponents() {
	for e.components != nil {
		e.components.release()
	}
}

func (s *componentSlot) release() {
	s.removed = true
	s.batch.setActive(s, false)
	if s.prev != nil {
		s.prev.next = s.next
	} else {
		s.entity.components = s.next
	}
	if s.next != nil {
		s.next.prev = s.prev
	}
	s.batch.release(s)
}

// Apply changes only between loops. A callback cannot invalidate the dense
// indices being traversed. Start may enqueue additional changes.
func (m *componentManager) flush() {
	for i := 0; i < len(m.changes); i++ {
		t := m.changes[i]
		if !t.valid() {
			continue
		}
		s := t.slot
		s.dirty = false
		active := s.initialized && !s.removed && s.entity.IsActive()
		if active && !s.started {
			s.started = true
			s.batch.start(s)
			if !t.valid() {
				continue
			}
			active = !s.removed && s.entity.IsActive()
		}
		s.batch.setActive(s, active)
	}
	clear(m.changes)
	m.changes = m.changes[:0]
}

type componentInit struct {
	slotTicket
	entity *Entity
	legacy EntityData
	phase  EntityDataPhase
}

func pendingComponent(s *componentSlot) componentInit {
	item := componentInit{slotTicket: s.ticket(), entity: s.entity}
	if phased, ok := s.value.(EntityDataInitPhaser); ok {
		item.phase = phased.EntityDataInitPhase()
	}
	return item
}

// ComponentLoad collects the bindings of a stage. All persistent instances are
// addressable before any Init runs, including across entities.
type ComponentLoad struct{ items []componentInit }

// Bind accepts both debug prototypes and POD-decoded values.
func (l *ComponentLoad) Bind(h *Host, e *Entity, raw any) bool {
	if h == nil || e == nil || e.isDestroyed || (h.components != nil && h.components.closing) {
		return false
	}
	t := reflect.TypeOf(raw)
	if t == nil {
		return false
	}
	if t.Kind() == reflect.Pointer {
		if reflect.ValueOf(raw).IsNil() {
			return false
		}
		t = t.Elem()
	}
	if reg, ok := componentRegistry[t]; ok {
		if e.idHost.Value() != h {
			return false
		}
		s := reg.attach(h, e, raw)
		l.items = append(l.items, pendingComponent(s))
		return true
	}
	data, ok := raw.(EntityData)
	if !ok && reflect.TypeOf(raw).Kind() == reflect.Struct {
		ptr := reflect.New(t)
		ptr.Elem().Set(reflect.ValueOf(raw))
		data, ok = ptr.Interface().(EntityData)
	}
	if ok {
		l.items = append(l.items, componentInit{entity: e, legacy: data, phase: EntityDataInitPhase(data)})
	}
	return ok
}

// Finish preserves synchronous stage initialization outside simulation.
// Nested gameplay components join the next admission cycle. The game
// bootstrap itself runs in Updater, so the Stage's navigation service
// must be bound before Load returns to MainLoaded, even during simulation.
func (l *ComponentLoad) Finish(h *Host) {
	items := l.items
	l.items = nil
	if len(items) == 0 {
		return
	}
	if h.inSimulation {
		var navigation []componentInit
		items = slices.DeleteFunc(items, func(item componentInit) bool {
			if _, ok := item.legacy.(interface{ StageNavigationBinding() }); ok {
				navigation = append(navigation, item)
				return true
			}
			return false
		})
		if len(navigation) > 0 {
			// Do not flush or activate unrelated gameplay components mid-update.
			h.initBindings(navigation)
		}
		if len(items) == 0 {
			return
		}
		m := h.componentManager()
		m.pending = append(m.pending, items...)
		return
	}
	h.inSimulation = true
	h.initializeComponents(items)
	h.inSimulation = false
}
func (h *Host) initializeComponents(items []componentInit) {
	h.initBindings(items)
	if h.components != nil {
		h.components.flush()
	}
}

func (h *Host) initBindings(items []componentInit) {
	slices.SortStableFunc(items, func(a, b componentInit) int { return cmp.Compare(a.phase, b.phase) })
	for _, item := range items {
		if item.phase >= EntityDataPhaseNavigationAgent {
			h.flushNavigationBindings()
		}
		if item.entity.isDestroyed {
			continue
		}
		if item.legacy != nil {
			item.legacy.Init(item.entity, h)
		} else if item.valid() && !item.slot.removed {
			s := item.slot
			s.initialized = true
			s.mark(h.components)
			if init, ok := s.value.(EntityData); ok {
				init.Init(item.entity, h)
			}
		}
	}
	h.flushNavigationBindings()
}

func (h *Host) beginComponents() {
	h.inSimulation = true
	m := h.components
	if m == nil {
		return
	}
	items := m.pending
	m.pending, m.spare = m.spare, nil
	h.initializeComponents(items)
	clear(items)
	m.spare = items[:0]
}
func (h *Host) runComponentPhase(phase int, dt matrix.Float) {
	if m := h.components; m != nil {
		m.flush()
		for _, r := range m.phases[phase] {
			r.tick(dt)
		}
		m.flush()
	}
}
func (h *Host) updateComponents(dt matrix.Float) { h.runComponentPhase(normalPhase, dt) }
func (h *Host) fixedComponents(dt matrix.Float)  { h.runComponentPhase(fixedPhase, dt) }
func (h *Host) lateComponents(dt matrix.Float)   { h.runComponentPhase(latePhase, dt) }
func (h *Host) hasFixedComponents() bool {
	if h.components == nil {
		return false
	}
	h.components.flush()
	return len(h.components.phases[fixedPhase]) > 0
}
func (h *Host) endComponents() {
	m := h.components
	if m == nil {
		h.inSimulation = false
		return
	}
	m.flush()
	for i := 0; i < len(m.removals); i++ {
		if t := m.removals[i]; t.valid() {
			t.slot.release()
		}
	}
	clear(m.removals)
	m.removals = m.removals[:0]
	h.inSimulation = false
}
func (h *Host) closeComponents() {
	if m := h.components; m != nil {
		m.closing = true
		for _, pool := range m.pools {
			pool.close()
		}
	}
}
