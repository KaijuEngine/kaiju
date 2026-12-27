package mesh_terrain_workspace

import (
	"reflect"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestWeightOnlySectionEdit(t *testing.T) {
	m, err := mt.Grid(16, 16, 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = make([]int, len(m.Indices)/3)
	for i := len(m.Sections) / 2; i < len(m.Sections); i++ {
		m.Sections[i] = 9
	}
	profile := mt.BuildProfile{TextureChannels: "soil,gravel,grass,moss,snow,wet", ChannelTexelWidth: .125}
	m.Weights = map[string][]matrix.Float{}
	for _, n := range profile.ChannelNames() {
		m.Weights[n] = make([]matrix.Float, len(m.Positions))
	}
	cook := func(prev clusterCache, reused int) clusterResult {
		t.Helper()
		r := cookClustersCached(t.Context(), m, profile, clusterOptions{}, prev)
		if r.err != nil || r.stats.Sections != 2 || r.stats.Reused != reused || len(r.pages[0]) != 2 {
			t.Fatal(r.stats, r.err)
		}
		return r
	}
	orig := m.Clone()
	first := cook(clusterCache{}, 0)
	if !reflect.DeepEqual(m.UVs, orig.UVs) || !reflect.DeepEqual(m.Weights, orig.Weights) {
		t.Fatal("preview altered source data")
	}
	cook(first.cache, 2)
	for i := 0; i < 34; i++ {
		m.Weights["wet"][i] = 1
	}
	changed := cook(first.cache, 1)
	fresh := cook(clusterCache{}, 0)
	if !reflect.DeepEqual(changed.pages, fresh.pages) || changed.pages[1][0] != first.pages[1][0] || reflect.DeepEqual(first.pages[0][1], changed.pages[0][1]) {
		t.Fatal("incremental weight maps differ from clean bake, invalidated the neighbor or retained obsolete weights")
	}
}
