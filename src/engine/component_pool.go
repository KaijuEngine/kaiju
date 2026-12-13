package engine

import (
	"errors"
	"fmt"
	"reflect"

	"kaijuengine.com/matrix"
)

// Context is passed by value. Lifecycle methods run on the simulation thread.
type Context struct {
	Host   *Host
	Entity *Entity
}

// ComponentBatch is the read-only scheduling view used by generated code.
// Only Values[i] may be mutated. Active contains the dense set of enabled slots.
type ComponentBatch[T any] struct {
	Host     *Host
	Values   []T
	Entities []*Entity
	Active   []int

	pool     *componentPool[T]
	slots    []componentSlot
	position int
}

// ComponentHooks provides one specialized loop per implemented phase per type.
// Init uses the original EntityData contract and is independent of these hooks.
type ComponentHooks[T any] struct {
	// ID overrides the authored stage key. Release POD layouts still use the
	// concrete type of the current build.
	ID                              string
	Start, Destroy                  func(*T, Context)
	Update, FixedUpdate, LateUpdate func([]*ComponentBatch[T], matrix.Float)
	AlreadyRegistered               bool
}

type componentRegistration struct {
	id     string
	hooks  any
	attach func(*Host, *Entity, any) *componentSlot
}

// Only written by package initialization. Pool instances are local to a Host.
var componentRegistry = map[reflect.Type]componentRegistration{}

// RegisterComponent binds the generated lifecycle to a persistent Go type.
// AlreadyRegistered means an existing init function owns the POD registration.
func RegisterComponent[T any](hooks ComponentHooks[T]) error {
	t := reflect.TypeFor[T]()
	if _, exists := componentRegistry[t]; exists || t.Kind() != reflect.Struct || t.Name() == "" {
		err := fmt.Errorf("duplicate or invalid persistent component %s", t)
		registrationErrors = errors.Join(registrationErrors, err)
		return err
	}
	if !hooks.AlreadyRegistered {
		if err := registerLayout(new(T), hooks.ID); err != nil {
			return err
		}
	} else if hooks.ID != "" {
		if err := rekeyDebugLayout(t, hooks.ID); err != nil {
			registrationErrors = errors.Join(registrationErrors, err)
			return err
		}
	}
	componentRegistry[t] = componentRegistration{id: hooks.ID, hooks: hooks, attach: func(h *Host, e *Entity, raw any) *componentSlot {
		slot, target := allocateComponent[T](h, e)
		if ptr, ok := raw.(*T); ok {
			*target = *ptr
		} else {
			*target = raw.(T)
		}
		return slot
	}}
	return nil
}

const (
	normalPhase = iota
	fixedPhase
	latePhase
	phaseCount
)

type componentRunner struct {
	position int
	tick     func(matrix.Float)
}

type componentPool[T any] struct {
	manager *componentManager
	hooks   ComponentHooks[T]
	chunks  []*ComponentBatch[T]
	free    []*componentSlot
	active  []*ComponentBatch[T]
	runners [phaseCount]componentRunner
	ticks   bool
}

func newComponentPool[T any](manager *componentManager) *componentPool[T] {
	var hooks ComponentHooks[T]
	if reg, ok := componentRegistry[reflect.TypeFor[T]()]; ok {
		hooks = reg.hooks.(ComponentHooks[T])
	} else {
		hooks = nativeHooks[T]()
	}
	p := &componentPool[T]{manager: manager, hooks: hooks}
	for i, tick := range []func([]*ComponentBatch[T], matrix.Float){hooks.Update, hooks.FixedUpdate, hooks.LateUpdate} {
		if tick != nil {
			p.ticks = true
			p.runners[i].tick = func(dt matrix.Float) { tick(p.active, dt) }
		}
	}
	return p
}

// Native callers can also attach runtime-only types outside an editor project.
// Select their implemented methods once per pool. Generated projects bypass
// these interface calls entirely.
func nativeHooks[T any]() (hooks ComponentHooks[T]) {
	var ptr *T
	if _, ok := any(ptr).(interface{ Start(Context) }); ok {
		hooks.Start = func(v *T, c Context) { any(v).(interface{ Start(Context) }).Start(c) }
	}
	if _, ok := any(ptr).(interface{ Destroy(Context) }); ok {
		hooks.Destroy = func(v *T, c Context) { any(v).(interface{ Destroy(Context) }).Destroy(c) }
	}
	type updating interface{ Update(Context, matrix.Float) }
	type fixed interface{ FixedUpdate(Context, matrix.Float) }
	type late interface{ LateUpdate(Context, matrix.Float) }
	if _, ok := any(ptr).(updating); ok {
		hooks.Update = nativeLoop(func(v *T, c Context, dt matrix.Float) { any(v).(updating).Update(c, dt) })
	}
	if _, ok := any(ptr).(fixed); ok {
		hooks.FixedUpdate = nativeLoop(func(v *T, c Context, dt matrix.Float) { any(v).(fixed).FixedUpdate(c, dt) })
	}
	if _, ok := any(ptr).(late); ok {
		hooks.LateUpdate = nativeLoop(func(v *T, c Context, dt matrix.Float) { any(v).(late).LateUpdate(c, dt) })
	}
	return
}

func nativeLoop[T any](call func(*T, Context, matrix.Float)) func([]*ComponentBatch[T], matrix.Float) {
	return func(batches []*ComponentBatch[T], dt matrix.Float) {
		for _, b := range batches {
			for _, i := range b.Active {
				call(&b.Values[i], Context{b.Host, b.Entities[i]}, dt)
			}
		}
	}
}

func (p *componentPool[T]) grow(h *Host) {
	// Never append to Values or slots. Moving either would invalidate live
	// component pointers. Large structs get smaller chunks.
	size := int(reflect.TypeFor[T]().Size() + reflect.TypeFor[componentSlot]().Size())
	n := min(8<<min(len(p.chunks), 5), max(1, 32768/size))
	b := &ComponentBatch[T]{Host: h, pool: p, Values: make([]T, n), slots: make([]componentSlot, n)}
	p.chunks = append(p.chunks, b)
	if p.ticks {
		b.Entities = make([]*Entity, n)
		b.Active = make([]int, 0, n)
	}
	for i := n - 1; i >= 0; i-- {
		s := &b.slots[i]
		s.batch, s.index, s.position = b, i, -1
		p.free = append(p.free, s)
	}
}

func (p *componentPool[T]) close() {
	for _, b := range p.chunks {
		for i := range b.slots {
			if s := &b.slots[i]; s.entity != nil {
				s.release()
			}
		}
	}
}

func allocateComponent[T any](h *Host, e *Entity) (*componentSlot, *T) {
	m := h.componentManager()
	t := reflect.TypeFor[T]()
	p, ok := m.pools[t].(*componentPool[T])
	if !ok {
		p = newComponentPool[T](m)
		m.pools[t] = p
	}
	if len(p.free) == 0 {
		p.grow(h)
	}
	last := len(p.free) - 1
	s := p.free[last]
	p.free = p.free[:last]
	b := s.batch.(*ComponentBatch[T])
	if p.ticks {
		b.Entities[s.index] = e
	}
	s.entity = e
	s.value = &b.Values[s.index]
	s.generation++
	s.next = e.components
	if s.next != nil {
		s.next.prev = s
	}
	e.components = s
	return s, &b.Values[s.index]
}

func (b *ComponentBatch[T]) start(s *componentSlot) {
	if f := b.pool.hooks.Start; f != nil {
		f(&b.Values[s.index], Context{b.Host, s.entity})
	}
}

func (b *ComponentBatch[T]) release(s *componentSlot) {
	p := b.pool
	if f := p.hooks.Destroy; s.initialized && f != nil {
		f(&b.Values[s.index], Context{b.Host, s.entity})
	}
	if p.ticks {
		b.Entities[s.index] = nil
	}
	var zero T
	b.Values[s.index] = zero
	*s = componentSlot{batch: b, index: s.index, generation: s.generation, position: -1}
	p.free = append(p.free, s)
}

// Swap removal changes scheduling order only. Both the value and its slot stay put.
func (b *ComponentBatch[T]) setActive(s *componentSlot, active bool) {
	p := b.pool
	if !p.ticks || active == (s.position >= 0) {
		return
	}
	if active {
		if len(b.Active) == 0 {
			if len(p.active) == 0 {
				p.schedule(true)
			}
			b.position = len(p.active)
			p.active = append(p.active, b)
		}
		s.position = len(b.Active)
		b.Active = append(b.Active, s.index)
		return
	}
	last := len(b.Active) - 1
	moved := b.Active[last]
	b.Active[s.position] = moved
	b.slots[moved].position = s.position
	b.Active = b.Active[:last]
	s.position = -1
	if last == 0 {
		i := len(p.active) - 1
		p.active[b.position] = p.active[i]
		p.active[b.position].position = b.position
		p.active[i] = nil
		p.active = p.active[:i]
		if i == 0 {
			p.schedule(false)
		}
	}
}

func (p *componentPool[T]) schedule(active bool) {
	for i := range p.runners {
		r := &p.runners[i]
		if r.tick == nil {
			continue
		}
		list := p.manager.phases[i]
		if active {
			r.position = len(list)
			list = append(list, r)
		} else {
			last := len(list) - 1
			list[r.position] = list[last]
			list[r.position].position = r.position
			list[last] = nil
			list = list[:last]
		}
		p.manager.phases[i] = list
	}
}
