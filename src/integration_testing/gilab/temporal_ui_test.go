package gilab

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strconv"
	"testing"
)

func TestTemporalControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	check := func(c *surfaceCache, temporal, speed bool) {
		t.Helper()
		if c.hold == nil || (c.temporal != nil) != temporal || c.hold.speedResponse != speed || c.events != nil || c.schedule != nil {
			t.Fatalf("expected Hold with temporal=%t speed=%t", temporal, speed)
		}
	}
	click(1078, 680) // Ranked
	click(1078, 648)
	click(286, 620) // Door rebuild
	check(l.cache, true, false)
	click(840, 680)
	check(l.study.c, true, false)
	click(672, 30)
	check(l.study.c, false, true)
	if !l.study.speed || l.study.hold || l.study.temporal || !l.study.previousConfig.temporal {
		t.Fatal("missing Temporal comparison")
	}
	click(736, 30)
	check(l.study.c, true, false)
	if !l.study.temporal || l.study.speed || !l.study.previousConfig.speed {
		t.Fatal("missing Speed comparison")
	}
	click(615, 30)
	if l.study.temporal || l.study.c.temporal != nil || !l.study.ranked || !l.study.c.schedule.ranked {
		t.Fatal("switching to Ranked retained temporal prediction")
	}
	click(70, 30)
	click(395, 620) // Sweep
	for range 48 {
		l.Poll()
	}
	if !l.cache.temporal.active {
		t.Fatal("sweep did not enable prediction")
	}
	click(807, 80)
	a := l.cache
	fresh, paired := 0, 0
	for i := range a.gathered {
		ink := a.rateColor(a.slots[i].id)
		if a.predictive.tiles[i].reused == 0 {
			if ink != amber {
				t.Fatal("fresh receiver displayed a stale correction")
			}
			fresh++
		} else if ink != raised && ink != amber {
			paired++
		}
	}
	if fresh == 0 || paired == 0 {
		t.Fatal("missing fresh or changed receivers")
	}
	click(807, 80)
	click(1078, 648)
	check(l.cache, false, true)
	click(840, 680)
	check(l.study.c, false, true)
	click(672, 30)
	check(l.study.c, false, false)
	click(70, 30)
	click(130, 680)
	check(l.cache, false, false)
	click(1078, 648)
	click(556, 680)
	if l.cache.temporal != nil || l.cache.hold != nil || l.cache.spatial != nil {
		t.Fatal("temporal reconstruction requires spatial sampling")
	}
}

func TestTemporalExport(t *testing.T) {
	for _, options := range []MeasureOptions{{Speed: true}, {Temporal: true}, {Confidence: true}, {Localized: true}, {Guided: true}, {Visibility: true}, {Correction: true}} {
		var buf bytes.Buffer
		if err := MeasureWithOptions(&buf, "replay", options); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(&buf).ReadAll()
		if err != nil || len(rows) != 1+shotFrames*len(replayNames) {
			t.Fatalf("replay rows %d, error %v", len(rows), err)
		}
		for key, expected := range map[string]bool{
			"speed": options.Speed, "temporal": options.Temporal, "confidence": options.Confidence,
			"localized": options.Localized, "guided": options.Guided, "visibility": options.Visibility, "correction": options.Correction,
			"hold": false, "ranked": false, "uniform": false, "events": false,
			"predictive": true, "selective_direct": true,
		} {
			col := slices.Index(rows[0], key)
			for i, row := range rows[1:] {
				if col < 0 || row[col] != strconv.FormatBool(expected) {
					t.Fatalf("update %d expected %s=%t", i+1, key, expected)
				}
			}
		}
	}
}
