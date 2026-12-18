package animation_workspace

import (
	"kaijuengine.com/engine/systems/sequence"
	"testing"
)

func TestExtractPreservesPoseAndReusesTarget(t *testing.T) {
	d := sequence.Document{Root: "main", Clips: []sequence.Clip{{ID: "main", Name: "Main", Mode: "once", Duration: 1, Speed: 1, Tracks: []sequence.Track{{Target: "A", Property: "sprite.opacity", Keys: []sequence.Key{{Time: 0, Value: 0}, {Time: 1, Value: 1}}}}}}}
	if err := extract(&d, 0, 0); err != nil {
		t.Fatal(err)
	}
	ch := d.Clips[0].Children[0]
	ch.Target = "B"
	d.Clips[0].Children = append(d.Clips[0].Children, ch)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	got := d.Sample(.5)
	if len(got) != 2 || got[0].Value != .5 || got[1].Value != .5 || got[0].Target != "A" || got[1].Target != "B" {
		t.Fatal(got)
	}
}

func TestEditBezierKeys(t *testing.T) {
	track := sequence.Track{Property: "transform.position"}
	k := func(time float64) sequence.Key { return sequence.Key{Time: time, Value: []any{time, 0, 0}} }
	for _, time := range []float64{1, 0, 2} {
		if err := putKey(&track, k(time), false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	bezier := k(0)
	bezier.Interpolation = "bezier"
	if err := putKey(&track, bezier, false, "[0,2,0]", "[1,2,0]"); err != nil {
		t.Fatal(err)
	}
	if track.Keys[1].In == nil || track.Keys[1].Time != 1 || len(track.Keys) != 3 {
		t.Fatal(track)
	}
	if err := putKey(&track, k(1), false, "", ""); err != nil || track.Keys[1].In == nil {
		t.Fatal("lost tangent")
	}
	if err := putKey(&track, k(1), true, "", ""); err != nil || track.Keys[0].Out != nil {
		t.Fatal("orphaned tangent")
	}
	if keyValue("sprite.region", "123") != "123" {
		t.Fatal("numeric region ID changed type")
	}
}
