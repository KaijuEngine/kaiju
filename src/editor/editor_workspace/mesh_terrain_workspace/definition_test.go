package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
)

func TestTerrainDefinitionControls(t *testing.T) {
	w, click, submit := inspectorControls(t)
	submit("opSegments", "4")
	click("apply")
	submit("layerPriority", "2")
	w.selectTool("heightSculpt")
	click("apply")
	submit("operationPriority", "-2")
	click("setSubpriority")
	l := w.session.Layer(1)
	if l.Priority != 2 || len(l.Operations) != 1 || l.Operations[0].Subpriority != -2 {
		t.Fatal(l, w.el("status").InnerLabel().Text())
	}
	click("profileToggle")
	submit("docGridSize", "3")
	submit("profileName", "Low")
	click("profileAdd")
	submit("buildTarget", "android")
	click("mapTarget")
	submit("definitionName", "Island")
	click("saveDefinition")
	if w.session.Doc.Definition != "Island" || len(w.session.Doc.Variants) != 1 {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
	submit("docGridSize", "5")
	click("resolveTarget")
	if w.session.Doc.GridSize != 3 {
		t.Fatal("target did not load settings")
	}
	click("unlinkDefinition")
	submit("docGridSize", "6")
	submit("definitionName", "Island")
	click("bindDefinition")
	if w.session.Doc.GridSize != 3 || w.session.Doc.Definition != "Island" {
		t.Fatal(w.el("status").InnerLabel().Text())
	}
}

func TestTerrainClustersIncremental(t *testing.T) {
	m, err := mt.Grid(16, 16, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = make([]int, len(m.Indices)/3)
	for i := range m.Sections {
		if i >= len(m.Sections)/2 {
			m.Sections[i] = 9
		}
	}
	opts := clusterOptions{enabled: true, edge: .75, minimum: 1}
	p := mt.BuildProfile{}
	cook := func(cache clusterCache, want int) clusterResult {
		t.Helper()
		r := cookClustersCached(t.Context(), m, p, opts, cache)
		if r.err != nil || r.stats.Sections != 2 || r.stats.Reused != want {
			t.Fatal(r.stats, r.err)
		}
		return r
	}
	initial := cook(clusterCache{}, 0)
	cook(initial.cache, 2)
	m.Positions[0][1] += 1
	changed := cook(initial.cache, 1)
	fresh := cook(clusterCache{}, 0)
	if !reflect.DeepEqual(changed.parts, fresh.parts) || changed.parts[1].VirtualizedGeometry != initial.parts[1].VirtualizedGeometry {
		t.Fatal("incremental VG differs from clean cook or rebuilt unchanged tree")
	}
	m.UVs[0][0] += .5
	uv := cook(changed.cache, 1)
	p.Material = "rock"
	profile := cook(uv.cache, 0)
	opts.enabled = false
	cook(profile.cache, 0)
}
