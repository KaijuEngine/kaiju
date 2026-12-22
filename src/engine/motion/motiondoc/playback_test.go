package motiondoc

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

const cueSource = `{
 "version":1,"width":320,"height":180,"duration":1,"fps":24,
 "moments":[{"id":"impact","time":0.25}],
 "events":[{"id":"A","time":0},{"id":"B","at":"impact"},{"id":"C","at":"impact"},{"id":"D","time":1}],
 "shapes":[{"type":"circle","id":"dot","radius":1}]
}`

func testPlayback(t testing.TB, source string) (*engine.Host, *Playback) {
	t.Helper()
	db := assets.NewMockDB(map[string][]byte{"root": []byte(source)})
	h := engine.NewHost("test", nil, db)
	p, err := NewPlayback(h, "root", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return h, p
}

func TestPlaybackEvents(t *testing.T) {
	for _, tc := range []struct {
		loop, ping, reverse bool
		expected            string
	}{
		{false, false, false, "ABCD"},
		{false, false, true, "DBCA"},
		{true, false, false, "ABCDABCDABC"},
		{true, false, true, "DBCADBCAD"},
		{false, true, false, "ABCDBCA"},
		{true, true, false, "ABCDBCABC"},
		{true, true, true, "DBCABCD"},
	} {
		for _, steps := range []int{1, 9, 135} {
			h, p := testPlayback(t, cueSource)
			p.SetLoop(tc.loop)
			p.SetPingPong(tc.ping)
			if tc.reverse {
				p.SetSpeed(-1)
			}
			got := ""
			for _, id := range []string{"A", "B", "C", "D"} {
				if err := p.OnEvent(id, func() { got += id }); err != nil {
					t.Fatal(err)
				}
			}
			p.Restart()
			for range steps {
				h.AdvanceSimulation(2.25 / float64(steps))
			}
			if got != tc.expected || p.Err() != nil {
				t.Fatalf("mode %+v, steps=%d got=%q time=%g err=%v", tc, steps, got, p.Time(), p.Err())
			}
		}
	}
}

func TestPlaybackSeekDeactivateAndClose(t *testing.T) {
	h, p := testPlayback(t, cueSource)
	if p.OnEvent("impact", func() {}) == nil || p.SetSpeed(0) == nil {
		t.Fatal("accepted invalid event or speed")
	}
	hits := 0
	p.OnEvent("B", func() { hits++ })
	p.SeekFrame(6)
	h.AdvanceSimulation(1)
	if p.Time() != .25 || hits != 0 || p.Playing {
		t.Fatal(p.Time(), hits)
	}
	p.Play()
	h.AdvanceSimulation(.1)
	if hits != 0 {
		t.Fatal("seek dispatched event")
	}
	p.Restart()
	p.SetActive(false)
	h.AdvanceSimulation(.5)
	if hits != 0 || p.Time() != 0 {
		t.Fatal("inactive playback advanced")
	}
	p.SetActive(true)
	h.AdvanceSimulation(.25)
	if hits != 1 {
		t.Fatal(hits)
	}
	p.Pause()
	h.AdvanceSimulation(1)
	if hits != 1 || p.Time() != .25 {
		t.Fatal("paused playback advanced")
	}
	p.Restart()
	p.SetLoop(true)
	p.OnEvent("B", func() { hits++; p.Close() })
	h.AdvanceSimulation(4)
	h.AdvanceSimulation(1)
	if hits != 2 || p.Playing || p.Set(args{}) == nil {
		t.Fatal("close from event", hits)
	}
}

func TestPlaybackTextureLifecycle(t *testing.T) {
	h, p := testPlayback(t, cueSource)
	nv, nt := len(h.RenderViews.Views()), len(h.RenderTargets.Targets())
	for range 2 {
		o, err := p.RenderToTexture(512, 256)
		if err != nil {
			t.Fatal(err)
		}
		if len(h.RenderViews.Views()) != nv+1 || len(h.RenderTargets.Targets()) != nt+1 {
			t.Fatal("new target unavailable")
		}
		if _, err := p.RenderToTexture(0, 0); err == nil {
			t.Fatal("accepted invalid size")
		}
		if resized, err := p.RenderToTexture(1024, 512); err != nil || resized != o {
			t.Fatal("resize", err)
		}
		if _, err := o.Refresh(); err != nil {
			t.Fatal(err)
		}
		p.RenderToScreen()
		if _, err := o.Refresh(); err == nil {
			t.Fatal("retained old output")
		}
		if len(h.RenderViews.Views()) != nv || len(h.RenderTargets.Targets()) != nt {
			t.Fatal("output leaked")
		}
	}
	o, err := p.RenderToTexture(128, 64)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	if _, err := o.Refresh(); err == nil {
		t.Fatal("closing playback retained target")
	}
}

const parameterSource = `{
 "version":1,"width":320,"height":180,"duration":1,
 "parameters":{
  "amount":{"type":"number","default":0.5,"min":0,"max":2},
  "tint":{"type":"color","default":"#f00"},
  "title":{"type":"text","default":"HI"},
  "span":0.5
 },
 "shapes":[
  {"type":"text","id":"label","text":{"param":"title"},"size":16,"fill":{"param":"tint"}},
  {"type":"rect","id":"box","width":30,"height":10,"x":{"param":"amount"},"stroke":{"param":"tint"}}
 ],
 "tracks":[
  {"id":"in","target":"box","property":"opacity","duration":0.25,"from":0,"to":"$amount"},
  {"id":"out","target":"box","property":"opacity","start":{"param":"span"},"duration":0.25,"from":"$amount","to":0},
  {"id":"ink","target":"box","property":"fill","keyframes":[{"time":0,"value":"#fff"},{"time":1,"value":{"param":"tint"}}]},
  {"id":"move","target":"label","property":"x","from":0,"to":{"param":"span"},"duration":1}
 ]
}`

func TestPlaybackSetAtomic(t *testing.T) {
	h, p := testPlayback(t, parameterSource)
	p.SetLoop(true)
	p.SetPingPong(true)
	p.Play()
	h.AdvanceSimulation(1.25)
	player := &p.Player
	c := p.composition.Canvas
	// A failed edit (including a channel constraint stricter than the
	// declaration) must affect neither bindings nor the rendered pose.
	before := p.Parameters()
	snapshot := c.Snapshot()
	for _, values := range []args{
		{"amount": 1.5, "tint": "#fff"},
		{"amount": .2, "tint": "no"},
		{"title": 5, "amount": .3},
		{"no_such_parameter": 42},
		{"amount": 7},
	} {
		if err := p.Set(values); err == nil || !maps.Equal(before, p.Parameters()) || !reflect.DeepEqual(snapshot, c.Snapshot()) {
			t.Fatal("failed edit applied", values, err)
		}
	}
	check := func() {
		t.Helper()
		if !p.Playing || p.Time() != .75 || player != &p.Player {
			t.Fatal("player reset")
		}
		reference, err := Load(h.AssetDatabase(), "root", p.Parameters())
		if err != nil {
			t.Fatal(err)
		}
		defer reference.Canvas.Close()
		for _, at := range []float64{0, .25, .5, .75, 1} {
			want, _ := reference.Canvas.AtTime(at)
			got, _ := p.composition.Canvas.AtTime(at)
			if !reflect.DeepEqual(want.Snapshot(), got.Snapshot()) {
				t.Fatalf("pose at %g: %v vs %v", at, got.Snapshot(), want.Snapshot())
			}
		}
	}
	if err := p.Set(args{"amount": .75, "tint": "#fff"}); err != nil || p.composition.Canvas != c {
		t.Fatal("unnecessary rebuild", err)
	}
	check()
	if err := p.Set(args{"title": "NEW", "span": .7}); err != nil {
		t.Fatal(err)
	}
	check()
	h.AdvanceSimulation(.25)
	if p.Time() != .5 {
		t.Fatal("lost return leg", p.Time())
	}
}

func TestPlaybackCachedLinks(t *testing.T) {
	data := map[string][]byte{
		"root":  []byte(`{"version":1,"width":32,"height":32,"parameters":{"size":2},"shapes":[{"id":"bar","asset":"child","type":"instance","overrides":{"r":{"param":"size"}}}]}`),
		"child": []byte(`{"version":1,"width":32,"height":32,"parameters":{"r":1},"shapes":[{"id":"dot","type":"circle","radius":{"param":"r"}}]}`),
	}
	db := assets.NewMockDB(data)
	h := engine.NewHost("test", nil, db)
	p, err := NewPlayback(h, "root", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	clear(data)
	if err := p.Set(args{"size": 5}); err != nil {
		t.Fatal(err)
	}
	if got := p.composition.Canvas.Snapshot()["bar/dot"].(args)["radius"]; got != matrix.Float(5) {
		t.Fatal("failed to update linked override", got)
	}
}

func TestPlaybackSteadyState(t *testing.T) {
	_, p := testPlayback(t, cueSource)
	p.SetLoop(true)
	p.Play()
	total := 0
	p.OnEvent("B", func() { total++ })
	if a := testing.AllocsPerRun(100, func() { p.tick(1) }); a != 0 || total != 101 {
		t.Fatalf("tick allocated %g times, hits %d", a, total)
	}
}

func TestPlaybackBudget(t *testing.T) {
	_, p := testPlayback(t, cueSource)
	p.OnEvent("A", func() { t.Fatal("dispatched a partial event batch") })
	p.SetLoop(true)
	p.Play()
	p.tick(1e5)
	if p.Err() == nil || p.Time() != 0 || p.Playing {
		t.Fatal("did not pause atomically", p.Err())
	}
}

func TestPlaybackDecimalPeriods(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		_, p := testPlayback(t, `{"version":1,"width":16,"height":16,"duration":0.1,"loop":true,
			"shapes":[],"events":[{"id":"end","time":0.1},{"id":"start","time":0},{"id":"mid","time":0.05}]}`)
		start, end, mid := 0, 0, 0
		p.OnEvent("start", func() { start++ })
		p.OnEvent("end", func() { end++ })
		p.OnEvent("mid", func() { mid++ })
		if reverse {
			p.SetSpeed(-1)
		}
		p.Restart()
		for range 600 {
			p.tick(1.0 / 60)
		}
		if reverse {
			start, end = end, start
		}
		if p.Time() != 0 || start != 101 || end != 100 || mid != 100 {
			t.Errorf("reverse %v, time=%v, events=%d %d %d", reverse, p.Time(), start, end, mid)
		}
	}
}

func TestPlaybackCallbackRebind(t *testing.T) {
	h, p := testPlayback(t, `{"version":1,"width":32,"height":32,"duration":1,
	"parameters":{"time":0.5},"shapes":[],
	"events":[{"id":"a","time":0.25},{"id":"b","time":{"param":"time"}}]}`)
	var events []string
	p.OnEvent("a", func() {
		events = append(events, "a")
		if err := p.Set(args{"time": .1}); err != nil {
			t.Fatal(err)
		}
	})
	p.OnEvent("b", func() { events = append(events, "b") })
	p.Restart()
	h.AdvanceSimulation(1)
	p.Restart()
	h.AdvanceSimulation(1)
	if !slices.Equal(events, []string{"a", "b", "b", "a"}) {
		t.Fatal(events)
	}
}

func BenchmarkPlaybackSet(b *testing.B) {
	_, p := testPlayback(b, parameterSource)
	values := args{"amount": .75, "tint": "#FFEEDD"}
	b.ReportAllocs()
	for b.Loop() {
		if err := p.Set(values); err != nil {
			b.Fatal(err)
		}
	}
}
