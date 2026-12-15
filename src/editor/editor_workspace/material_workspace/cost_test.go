// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"testing"
)

func TestMaterialCostOverlay(t *testing.T) {
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	nodes, layers := costOverlay(p, "", s.Doc)
	total, sum := 0, 0
	for _, mod := range p.Modules {
		total += len(mod.Instructions)
	}
	for _, n := range nodes {
		sum += n
	}
	if total == 0 || total != sum {
		t.Fatal("shared instructions double-counted", total, sum)
	}
	for _, l := range ms.Layers(s.Doc) {
		nested, _ := costOverlay(p, l.Function, s.Doc)
		if len(nested) == 0 || layers[l.ID] == 0 {
			t.Fatalf("missing cost on %s / %s: %v", l.ID, l.Function, layers)
		}
	}
}
