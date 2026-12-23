//go:build gisplit

package meshgi

import (
	"os"
	"testing"
)

// A camera cut must not import energy across a wall. Reuse one graph,
// change the lamp and check each image against its own positive control.
func TestSplitGPUIsolation(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU to compiled kernels")
	}
	w, _ := cavity27(t)
	bvh := splitBVH(w)
	c, _ := pose(0)
	c.Eye = vec{0, 1.45, 1.8}
	c.Target = vec{0, 1.5, 0}
	lamp := Light{Position: vec{0, 1.5, 0}, Power: vec{9, 8, 7}}
	g := newStratified(w, DefaultConfig())
	g.Update(c, lamp, Screen{})
	for _, kind := range []string{"standard", "atlas"} {
		var table splitAtlas
		if kind == "atlas" {
			table = makeSplitAtlas(w, g)
		}
		for room := range 2 {
			c.Eye[0], c.Target[0] = scalar(room)*6.04, scalar(room)*6.04
			view := splitGBuffer(w, c, 16, kind == "atlas", false)
			var links []uint16
			if kind == "standard" {
				links = view.links(w, g, 128)
			}
			for lit := range 2 {
				lamp.Position[0] = scalar(lit) * 6.04
				d := splitBuffer(g, view, links, bvh, lamp, table)
				splitRun(t, dir, "strata", kind, d, 1)
				var count, covered int
				for j := range splitWidth * splitHeight {
					k := d[13] + uint32(2*j)
					if d[k] != 0 || d[k+1]&65535 != 0 {
						count++
					}
					if d[k+1]>>16 != 0 {
						covered++
					}
				}
				t.Logf("GPUCLOSURE,%s,%d,%d,%d,%d", kind, room, lit, covered, count)
				if covered == 0 || (room == lit) != (count > 0) {
					t.Fatal("sealed light failed", kind, room, lit, count)
				}
			}
		}
	}
}
