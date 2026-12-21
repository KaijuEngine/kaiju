package editor_stage_manager

import (
	"errors"
	"time"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
)

var ErrStageLoading = errors.New("stage is still loading components")

// BindingLoad belongs to a single stage restore on the editor thread.
// Pending fields stay serialized until discovery succeeds. Build all typed
// entries privately so neither snapshots nor renderers see a half-bound scene.
type BindingLoad struct {
	manager   *StageManager
	imported  bool
	lookup    bindingLookup
	work      []pendingEntity
	next      int
	published bool
}

type pendingEntity struct {
	entity  *StageEntity
	entries []*entity_data_binding.EntityDataEntry
}

func (m *StageManager) BeginBindingLoad() *BindingLoad {
	m.bindingLoad = &BindingLoad{manager: m}
	return m.bindingLoad
}

func (m *StageManager) stageImportLocked() bool {
	return m.bindingLoad != nil && (m.bindingLoad.imported || m.bindingLoad.lookup != nil)
}

// CheckStageReady guards all paths that could persist a partial stage,
// including automation and build actions with no pending history.
func (m *StageManager) CheckStageReady() error {
	if m.stageLoadErr != nil {
		return m.stageLoadErr
	}
	if m.bindingLoad != nil {
		return ErrStageLoading
	}
	return nil
}

func (l *BindingLoad) ImportError() error { return l.manager.stageLoadErr }

func (l *BindingLoad) Active() bool { return l.manager.bindingLoad == l }

// Prepare captures a single immutable catalog for every entity, even if
// a later refresh replaces the project's bindings during a multi-frame load.
func (l *BindingLoad) Prepare(catalog []codegen.GeneratedType) error {
	if !l.Active() || l.lookup != nil {
		return errors.New("stage load is no longer awaiting discovery")
	}
	if err := l.manager.stageLoadErr; err != nil {
		return err
	}
	l.lookup = catalogLookup(catalog)
	for _, e := range l.manager.entities {
		if len(e.pendingBindings) != 0 {
			l.work = append(l.work, pendingEntity{e, make([]*entity_data_binding.EntityDataEntry, 0, len(e.pendingBindings))})
		}
	}
	return nil
}

func catalogLookup(catalog []codegen.GeneratedType) bindingLookup {
	byID := make(map[string]*codegen.GeneratedType, len(catalog))
	for i := range catalog {
		byID[catalog[i].RegisterKey] = &catalog[i]
	}
	return func(key string) (codegen.GeneratedType, bool) {
		if g := byID[key]; g != nil {
			return *g, true
		}
		return codegen.GeneratedType{}, false
	}
}

// Step budgets by binding, not by entity. A single entity may have thousands.
// The caller attaches previews after publication, while saves are still locked.
func (l *BindingLoad) Step(attach func(*StageEntity, *entity_data_binding.EntityDataEntry)) bool {
	if !l.Active() || l.lookup == nil || l.manager.stageLoadErr != nil {
		return false
	}
	deadline := time.Now().Add(3 * time.Millisecond)
	for n := 0; ; n++ {
		if l.next == len(l.work) {
			if l.published {
				l.manager.bindingLoad = nil
				l.manager.MarkContentSaved()
				return true
			}
			// Publish as one main-thread operation, without a yield or a callback.
			for _, w := range l.work {
				w.entity.dataBindings = w.entries
				w.entity.pendingBindings = nil
			}
			l.published = true
			l.next = 0
			if len(l.work) == 0 {
				continue
			}
		}
		// Finish small cached scenes in one pass. Yielding after the
		// first renderer initializes can cost an entire preview render.
		if n >= 128 || (n >= 32 && time.Now().After(deadline)) {
			return false
		}
		w := &l.work[l.next]
		if !l.published {
			saved := w.entity.pendingBindings
			w.entries = append(w.entries, w.entity.resolveBinding(l.lookup, saved[len(w.entries)]))
			if len(w.entries) == len(saved) {
				l.next++
			}
			continue
		}
		entry := w.entries[0]
		w.entries = w.entries[1:]
		if entry.BoundData != nil {
			attach(w.entity, entry)
			if !l.Active() {
				return false
			}
		}
		if len(w.entries) == 0 {
			l.next++
		}
	}
}
