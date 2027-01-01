// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

// Attribute each optimized instruction to one canonical origin. Shared
// instructions are charged once even when several inlined calls use them.
func costOverlay(program m.Program, scope string, d m.Document) (map[string]int, map[string]int) {
	nodes, layers := map[string]int{}, map[string]int{}
	owners := map[string]string{}
	for _, l := range ms.Layers(d) {
		for _, suffix := range []string{"", ".effect", ".amount", ".blend", ".mask", ".weight"} {
			owners[l.ID+suffix] = l.ID
		}
	}
	for _, n := range d.Nodes {
		if owner, ok := strings.CutPrefix(n.Role, "control:"); ok {
			owners[n.ID] = owner
		}
	}
	for _, mod := range program.Modules {
		for _, ins := range mod.Instructions {
			if len(ins.Origins) == 0 {
				continue
			}
			tokens := strings.Split(strings.TrimPrefix(ins.Origins[0], "nodes/"), "/")
			if owner := owners[tokens[0]]; owner != "" {
				layers[owner]++
			}
			if scope == "" {
				nodes[tokens[0]]++
				continue
			}
			for i := 1; i+1 < len(tokens); i += 2 {
				if tokens[i] == scope {
					nodes[tokens[i+1]]++
					break
				}
			}
		}
	}
	return nodes, layers
}
func (w *Workspace) costToggle(r controls) {
	r.check(r.w.messages().Label("editor.panel.iRCostOverlay", "IR cost overlay"), w.messages().Label("editor.material.help.cost.cost", "Show compiled shader operation counts on nodes and layers. Shared work counts only at its first origin. These counts do not measure GPU time."), w.quality.overlay, func(v bool) { w.quality.overlay = v; w.graph.Refresh(); w.refresh() })
	if w.quality.overlay {
		r.hint(w.messages().Label("editor.material.help.cost.ir", "Graph and Layers show IR counts. Shared work is charged to its first origin."))
	}
}
