package gilab

import (
	"bytes"
	"encoding/csv"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestStudySamples(t *testing.T) {
	for _, n := range []int{1, 2, 4, 8, 16, 32} {
		o := settings{scene: 1, size: .4}
		a, c := newSurface(o, n)
		b, plain := newSurface(o, n)
		d := monitor(a, c)
		c.discover(a, nil, true)
		plain.discover(b, nil, true)
		for range 4 {
			c.advance(a, -1)
			plain.advance(b, -1)
			if !slices.Equal(a.values, b.values) {
				t.Fatal("monitor changed the transport")
			}
			var sent, received scalar
			for _, p := range c.slots {
				tile := d.tiles[p.id]
				fresh := luminance(p.fresh.sum(bounces, false).Subtract(p.fresh[0]))
				if matrix.Abs(fresh-tile.received) > 2e-6 || tile.variance < 0 || tile.peakRay > tile.received {
					t.Fatalf("ray accounting at %d: %v vs %v", p.id, fresh, tile)
				}
			}
			for _, tile := range d.tiles {
				sent += tile.sent
				received += tile.received
			}
			if matrix.Abs(sent-received) > .0001*sent || d.positive+d.escapes > c.traced || d.misses > d.lookups {
				t.Fatalf("inconsistent batch: %v %v", sent, received)
			}
		}
		if d.maxDeviation <= 0 || d.maxSent <= 0 {
			t.Fatal("empty maps")
		}
	}
}

func TestStudySwitch(t *testing.T) {
	if testing.Short() {
		t.Skip("full light cycle")
	}
	m := newStudy(studyConfig{kind: response, rays: 4})
	for m.next() {
	}
	if !m.paused || m.c.frame != m.length() || m.target <= 0 {
		t.Fatal("did not keep warm history")
	}
	for i, set := range m.crossings {
		start := warmup + i*transition
		for j, f := range set {
			threshold := []scalar{.5, .9, .99}[j]
			if f <= 0 || m.series[start+f-1].progress < threshold {
				t.Fatalf("threshold %d not reached: %v", j, set)
			}
			for _, row := range m.series[start : start+f-1] {
				if row.progress >= threshold {
					t.Fatal("reported a later crossing")
				}
			}
		}
	}
	t.Log("first crossings", m.crossings)
}

func TestStudyPressure(t *testing.T) {
	m := newStudy(studyConfig{kind: scaling, columns: 12, rays: 4})
	for range 12 {
		m.next()
	}
	r := m.series[len(m.series)-1]
	if r.slots <= cacheCapacity || r.active != cacheCapacity || r.dropped == 0 || r.misses == 0 || r.bytes <= 0 || r.scratch <= 0 {
		t.Fatalf("pressure fixture did not exercise the limit: %+v", r)
	}
}

func TestStudyReplayCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := Measure(&buf, "replay"); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 1+shotFrames*len(replayNames) {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	for i, row := range rows[1:] {
		if row[1] != replayNames[i/shotFrames] || row[28] == "" || row[9] != "" {
			t.Fatalf("bad replay record %v", row)
		}
	}
	if rows[1][29] == "" || rows[1+shotFrames][29] != "" || rows[1+shotFrames*2][30] == "" {
		t.Fatal("unexpected graph rebuild")
	}
}

func TestStudyControls(t *testing.T) {
	l := NewSurfaceLab()
	defer l.Close()
	saved := l.cache
	click := func(x, y int) {
		t.Helper()
		l.Draw()
		if !l.Click(x, y) {
			t.Fatalf("missing control at %d,%d", x, y)
		}
	}
	click(840, 680)
	click(1045, 129)
	if !l.Measuring() || l.Poll() || len(l.study.series) != 1 {
		t.Fatal("pause")
	}
	first := l.study.series[0].mae
	for i, x := range []int{188, 302, 434} {
		click(x, 82)
		if l.study.mode != i+1 {
			t.Fatal("map selection")
		}
	}
	click(500, 259)
	click(1099, 129)
	if l.study.c.frame != 2 || !l.study.paused {
		t.Fatal("step")
	}
	click(987, 129)
	if l.study.series[0].mae != first {
		t.Fatal("not reproducible")
	}
	click(1204, 129)
	if l.study.rays != 8 {
		t.Fatal("ray selection")
	}
	click(60, 30)
	if l.Measuring() || l.cache != saved || l.cache.frame != 1 {
		t.Fatal("did not restore live lab")
	}
}
