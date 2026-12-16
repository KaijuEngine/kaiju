// Copyright (c) 2015-present Brent Farris. MIT License.
package ui

import (
	"fmt"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine"
)

// Instrumented games can have Go-built HUDs without a .kui document. Keep
// weak handles only, scoped to the host and pruned on registration.
var hudManagers struct {
	sync.Mutex
	refs []weak.Pointer[Manager]
}

func registerHUDManager(m *Manager) {
	hudManagers.Lock()
	defer hudManagers.Unlock()
	ref := weak.Make(m)
	hudManagers.refs = slices.DeleteFunc(hudManagers.refs, func(r weak.Pointer[Manager]) bool { return r == ref || r.Value() == nil })
	hudManagers.refs = append(hudManagers.refs, ref)
}

// AddManagers measures native and markup HUDs between updates on the host
// thread. Unnamed labels receive a manager-local diagnostic identifier.
func (c *HUDCheck) AddManagers(h *engine.Host) {
	hudManagers.Lock()
	refs := slices.Clone(hudManagers.refs)
	hudManagers.Unlock()
	for _, ref := range refs {
		man := ref.Value()
		if man == nil || man.Host != h {
			continue
		}
		n := 0
		man.pools.Each(func(elm *UI) {
			if !elm.IsValid() || !elm.IsType(ElementTypeLabel) || elm.entity.IsDestroyed() {
				return
			}
			n++
			name := elm.entity.Name()
			if name == "" {
				name = fmt.Sprintf("label%d", n)
			}
			c.Add(fmt.Sprintf("manager%d/%s", man.native.manager, name), elm.ToLabel())
		})
	}
}
