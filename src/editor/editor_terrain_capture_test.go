package editor

import (
	"testing"

	"kaijuengine.com/automation/session"
)

func TestTerrainCaptureOptions(t *testing.T) {
	if n, err := terrainCaptureSettle(nil); err != nil || n != 3 {
		t.Fatalf("default settle %d, %v", n, err)
	}
	for _, n := range []int{0, 3, 300} {
		if got, err := terrainCaptureSettle(session.Args{"target": "terrain", "settle": n}); err != nil || got != n {
			t.Fatalf("settle %d got %d, %v", n, got, err)
		}
	}
	for _, a := range []session.Args{{"settle": -1}, {"settle": 301}, {"settle": 2.5}, {"settle": nil}, {"width": 300}, {"variation": "other"}} {
		if _, err := terrainCaptureSettle(a); err == nil {
			t.Errorf("accepted invalid terrain capture options %v", a)
		}
	}
}
