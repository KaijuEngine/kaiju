package stages_test

import (
	"fmt"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func hlodChain(t *testing.T, edit func(int, *response.SpatialMesh)) (*engine.Host, stages.Stage) {
	t.Helper()
	h, stage := hlodStage(t, 8, "far")
	for i := range stage.Entities[0].Children {
		part := &stage.Entities[0].Children[i]
		b := response.SpatialMesh{Radius: 1, Distance: 80, HLODSource: response.HLODSourceKey("detail", nil)}
		for level := 1; level <= 4; level++ {
			members := 1 << (level - 1)
			b.SetHLODLevel(level, fmt.Sprintf("region%d", i/members), matrix.Float(10*level), members, nil)
		}
		if edit != nil {
			edit(i, &b)
		}
		part.DataBinding[0].Fields = b.HLODFields()
		part.RawDataBinding[0] = b
	}
	return h, stage
}

func visibleCuts(t *testing.T, sections []*engine.Entity) [5]int {
	t.Helper()
	var counts [5]int
	for _, e := range sections {
		if sd := e.ShaderData(); sd != nil && sd.IsInView() {
			counts[0]++
		}
		for level := 1; level <= 4; level++ {
			proxy := e.NamedData(stages.HLODProxyLevelKey(level))
			if len(proxy) > 1 {
				t.Fatal("duplicated proxy", level)
			}
			if len(proxy) > 0 && proxy[0].(rendering.DrawInstance).IsInView() {
				counts[level]++
			}
		}
	}
	return counts
}

func TestTerrainHLODTreeTransitions(t *testing.T) {
	h, stage := hlodChain(t, nil)
	list := stage.Load(h).EntitiesById["parent"].Children
	tick := func(x matrix.Float, want [5]int) {
		t.Helper()
		h.PrimaryCamera().SetPosition(matrix.Vec3{100 + x, 0, 0})
		h.OnFrameEnd.Execute()
		if got := visibleCuts(t, list); got != want {
			t.Fatalf("camera %.1f, got %v, want %v", x, got, want)
		}
	}
	tick(50, [5]int{4: 1})
	tick(37, [5]int{3: 2})
	tick(42, [5]int{3: 2}) // departure threshold carries 10% hysteresis
	tick(46, [5]int{4: 1})
	tick(25, [5]int{2: 4})
	tick(15, [5]int{1: 4, 2: 2}) // first two regions ready, remaining parents held
	tick(15, [5]int{1: 8})
	tick(50, [5]int{4: 1})
	tick(2, [5]int{4: 1}) // a four-draw budget cannot admit eight details
	tick(2, [5]int{8})
	tick(15, [5]int{1: 8})
	tick(25, [5]int{2: 4})
	tick(35, [5]int{3: 2})
	tick(50, [5]int{4: 1})
	tick(85, [5]int{4: 1})
	tick(91, [5]int{})
	tick(82, [5]int{})
	tick(80, [5]int{4: 1})
	list[0].Transform.SetPosition(matrix.Vec3{0, 1, 0})
	tick(50, [5]int{1: 2, 2: 1, 3: 1}) // only compatible descendants represent moved group
	list[0].Transform.SetPosition(matrix.Vec3{})
	tick(50, [5]int{4: 1})
	restore := list[3].ShaderData().Base().HideForVirtualTexture()
	tick(50, [5]int{1: 1, 2: 1, 3: 1})
	restore()
	tick(50, [5]int{4: 1})
}

func TestTerrainHLODTreeFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(int, *response.SpatialMesh)
		x    matrix.Float
		want [5]int
	}{
		{"missing parent asset", func(_ int, b *response.SpatialMesh) { b.HLOD4Mesh = "missing" }, 50, [5]int{3: 2}},
		{"one missing child", func(i int, b *response.SpatialMesh) {
			if i < 4 {
				b.HLOD3Mesh = "missing"
			}
		}, 35, [5]int{2: 2, 3: 1}},
		{"sparse detail", func(i int, b *response.SpatialMesh) {
			if i < 4 {
				b.SetHLODLevel(1, "", 0, 0, nil)
			}
		}, 15, [5]int{4, 4}},
		{"sparse parent", func(i int, b *response.SpatialMesh) {
			if i < 4 {
				b.SetHLODLevel(3, "", 0, 0, nil)
			}
		}, 50, [5]int{4: 1}},
		{"stale member", func(i int, b *response.SpatialMesh) {
			if i == 1 {
				b.HLODSource = "replaced"
			}
		}, 50, [5]int{1, 1, 1, 1}},
		{"crossing regions", func(i int, b *response.SpatialMesh) {
			b.HLOD3Mesh = "region0"
			if i%2 == 1 {
				b.HLOD3Mesh = "region1"
			}
		}, 35, [5]int{2: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, stage := hlodChain(t, tc.edit)
			list := stage.Load(h).EntitiesById["parent"].Children
			h.PrimaryCamera().SetPosition(matrix.Vec3{100 + tc.x, 0, 0})
			for range 3 {
				h.OnFrameEnd.Execute()
			}
			if got := visibleCuts(t, list); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
