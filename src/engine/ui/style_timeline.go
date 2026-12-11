package ui

import "slices"

// StyleTimeline is sampled before the manager dispatches parallel clean work.
type StyleTimeline interface{ TickStyleTimeline(dt float64) }

func (man *Manager) SetStyleTimeline(t StyleTimeline, active bool) {
	man.timelineMu.Lock()
	defer man.timelineMu.Unlock()
	i := slices.Index(man.timelines, t)
	if active && i < 0 {
		man.timelines = append(man.timelines, t)
	} else if !active && i >= 0 {
		man.timelines = slices.Delete(man.timelines, i, i+1)
	}
}

func (man *Manager) tickStyleTimelines(dt float64) {
	man.timelineMu.Lock()
	man.timelineScratch = append(man.timelineScratch[:0], man.timelines...)
	man.timelineMu.Unlock()
	for _, t := range man.timelineScratch {
		t.TickStyleTimeline(dt)
	}
	clear(man.timelineScratch)
	man.timelineScratch = man.timelineScratch[:0]
}
