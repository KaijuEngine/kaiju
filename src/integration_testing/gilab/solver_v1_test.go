//go:build amd64 && !F64

package gilab

import (
	"testing"

	"kaijuengine.com/matrix"
)

// Pin the float32 desktop reference independently of the other policies.
// Keep this small test in the ordinary suite. It includes the four stopped
// updates before sample counts start depending on the choice of filter.
func TestSolverV1(t *testing.T) {
	path := newBudgetPath(t, 0, "shutter")
	s, c := path.warm(t, SolverV1)
	if !c.visibilityEnabled() || c.rays != 4 || bounces != 5 {
		t.Fatal("solver v1 requires Visibility with four rays and five bounces")
	}
	type checkpoint struct {
		fresh, cached, direct int
		mae, change           scalar
	}
	want := map[int]checkpoint{
		1:  {1560, 11816, 6538, .003497105, 0},
		8:  {1612, 11764, 6515, .003266244, .001341548},
		16: {1988, 11388, 6714, .003580853, .001587373},
		24: {1700, 11676, 6500, .003868898, .001168133},
		32: {1524, 11852, 6160, .004880621, .001429860},
		33: {1524, 11852, 6158, .004718594, .001375599},
		36: {1512, 11864, 6138, .004184977, .001094728},
	}
	previous := make([]vec, len(path.refs[0]))
	for j := range 36 {
		k := min(j, motionSteps-1)
		path.pose(s, c, k)
		if j >= motionSteps {
			c.sweep = 0
		}
		for i := range c.slots {
			c.slots[i].last = c.frame
		}
		advanceMotionPose(s, c, path.poses[k])
		c.prepare(s, bounces, false, false)
		mae, change := scoreMotion(path.refs[k], previous, j == 0, func(h hit) vec { return c.estimate(s, h) })
		if w, ok := want[j+1]; ok {
			got := checkpoint{c.traced, c.predictive.predicted, c.directEvaluations(), mae, change}
			if got.fresh != w.fresh || got.cached != w.cached || got.direct != w.direct ||
				!(matrix.Abs(mae-w.mae) < 1e-7 && matrix.Abs(change-w.change) < 1e-7) {
				t.Fatalf("solver v1 changed at update %d: got %+v, want %+v", j+1, got, w)
			}
		}
	}
}
