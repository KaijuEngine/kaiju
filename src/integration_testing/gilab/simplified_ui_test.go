package gilab

import (
	"bytes"
	"encoding/csv"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSimplifiedControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(1200, 541) // Simplified
	click(286, 620)  // Rebuild the door.
	if !l.cache.simplifiedEnabled() || l.cache.localizedEnabled() || l.cache.recoveryEnabled() {
		t.Fatal("the new scene must select Simplified alone")
	}
	click(840, 680) // Measure
	m := l.study
	if !m.simplified || !m.c.simplifiedEnabled() || m.recovery || m.localized || m.hold {
		t.Fatal("Measure lost the Simplified policy")
	}
	click(1220, 30)
	if !l.study.previousConfig.simplified || !l.study.c.recoveryEnabled() || l.study.simplified {
		t.Fatal("Simplified should toggle back to Recovery")
	}
	click(1220, 30)
	click(900, 30)
	if !l.study.previousConfig.simplified || !l.study.c.localizedEnabled() || l.study.simplified {
		t.Fatal("Localized failed to replace Simplified")
	}
	click(60, 30)
	click(502, 30)  // Flashlight
	click(337, 620) // Shutter and Sweep
	click(807, 80)  // Rate
	for range 48 {
		l.Poll()
	}
	a := l.cache
	changed := 0
	for i := range a.gathered {
		id := a.slots[i].id
		d, ok := a.simplifiedChange(id)
		col := a.rateColor(id)
		if !ok || a.batchSize(i) == 0 {
			if col != raised {
				t.Fatal("no regional signal should be dim")
			}
			continue
		}
		if !(d >= -1 && d <= 1) || col != ramp(coral, raised, mint, .5+.5*d/(.05+matrix.Abs(d))) {
			t.Fatalf("wrong Rate prediction at tile %d, %g %v", id, d, col)
		}
		if d != 0 {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("missing regional predictions")
	}
	click(337, 620) // Lamp alone
	for range 48 {
		l.Poll()
	}
	click(990, 541)  // Pause
	click(396, 620)  // Stop Sweep
	click(1040, 541) // Step
	if !a.recovering() || a.recoveryState().step != 1 || a.recoveryEnabled() {
		t.Fatal("Simplified lost recovery at stop")
	}
	click(1200, 541) // Draw the stopped inspector and return to Recovery.
	if a.simplifiedEnabled() || !a.recoveryEnabled() || a.recovering() {
		t.Fatal("live toggle must return to a cold Recovery cache")
	}
}

func TestSimplifiedReplayCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := MeasureWithOptions(&buf, "replay", MeasureOptions{Simplified: true}); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 1+shotFrames*len(replayNames) {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	for _, key := range []string{"localized", "visibility", "correction", "recovery", "simplified"} {
		i := slices.Index(rows[0], key)
		if i < 0 {
			t.Fatalf("missing column %s", key)
		}
		want := "false"
		if key == "simplified" {
			want = "true"
		}
		for j, row := range rows[1:] {
			if row[i] != want {
				t.Fatalf("unexpected %s flag on update %d", key, j+1)
			}
		}
	}
}
