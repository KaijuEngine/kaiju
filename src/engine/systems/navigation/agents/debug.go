package agents

import (
	"maps"
	"slices"
)

// VisitAgents and VisitSilhouettes report independent diagnostic snapshots.
// The caller must not modify the world during either visit.
func (w *World) VisitAgents(visit func(Agent)) {
	for _, id := range w.order {
		if a, ok := w.Agent(id); ok {
			visit(a)
		}
	}
}

func (w *World) VisitSilhouettes(visit func(Silhouette)) {
	for _, id := range slices.Sorted(maps.Keys(w.bindings)) {
		s, _ := w.Silhouette(id)
		visit(s)
	}
}
