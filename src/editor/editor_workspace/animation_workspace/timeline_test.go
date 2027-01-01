package animation_workspace

import (
	"image"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
)

func newTimelineTest(t *testing.T) *Workspace {
	t.Helper()
	var tracks []animation.Track
	for i, axis := range []string{"x", "y", "z"} {
		tr := animation.Track{Property: "position", Axis: axis, Keys: []animation.Key{{}, {Time: .5, Value: 1}, {Time: 1}}}
		if i == 1 {
			tr.Target = "lid"
		}
		tracks = append(tracks, tr)
	}
	doc, err := animationdoc.NewDraft(animation.Clip{Name: "Lift", Duration: 3, Tracks: tracks, Markers: []animation.Marker{{Name: "Apex", Time: .5}}})
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{model: doc}
	w.timeline.span = 3
	return w
}

func TestTimelineGroupRetiming(t *testing.T) {
	w := newTimelineTest(t)
	lanes := new(Workspace).timelineLanes(w.model.Clip(), true)
	if len(lanes) != 3 || !slices.Equal(lanes[1].tracks, []int{0, 2}) || !slices.Equal(lanes[0].tracks, []int{0, 1, 2}) {
		t.Fatalf("pose lanes: %+v", lanes)
	}
	w.timeline.sel = timelineSelection{kind: "range", from: .5, to: 1, tracks: lanes[1].tracks}
	w.timelineRange("stretch", 1, 2)
	clip := w.model.Clip()
	if clip.Tracks[0].Keys[2].Time != 1.5 || clip.Tracks[2].Keys[2].Time != 1.5 || clip.Tracks[1].Keys[2].Time != 1 || w.timeline.sel.to != 1.5 {
		t.Fatalf("stretch leaked across targets: %+v", clip)
	}
	w.timelineRange("duplicate", 1.25, 1)
	if len(w.model.Clip().Tracks[2].Keys) != 5 || !w.model.Undo() || len(w.model.Clip().Tracks[2].Keys) != 3 {
		t.Fatal("duplicate should undo in one step")
	}
	w.timeline.sel = timelineSelection{kind: "range", from: .5, to: 1.5}
	w.timelineRange("move", .25, 1)
	if w.model.Clip().Markers[0].Time != .75 || w.model.Clip().Tracks[1].Keys[1].Time != .75 {
		t.Fatal("all-lanes selection lost markers or tracks")
	}
}

func TestTimelineTracksFoldByBinding(t *testing.T) {
	w := newTimelineTest(t)
	clip := w.model.Clip()
	expanded := new(Workspace).timelineTrackLanes(clip, nil)
	if len(expanded) != 4 || !expanded[0].header() || !expanded[1].child || expanded[2].name != "Z" || expanded[3].child || expanded[3].header() {
		t.Fatalf("expanded %+v", expanded)
	}
	collapsed := new(Workspace).timelineTrackLanes(clip, map[timelineGroup]bool{expanded[0].group: true})
	if len(collapsed) != 2 || !slices.Equal(collapsed[0].tracks, []int{0, 2}) || collapsed[1].tracks[0] != 1 {
		t.Fatalf("collapsed %+v", collapsed)
	}
	w.timeline.sel = timelineSelection{kind: "pose", from: .5, to: .5, tracks: collapsed[0].tracks}
	w.timelineRange("move", .25, 1)
	for i, tr := range w.model.Clip().Tracks {
		if moved := tr.Keys[1].Time == .75; moved != (i != 1) {
			t.Fatalf("unexpected move on %d: %+v", i, tr)
		}
	}
}

func TestTimelineExtremeSlopes(t *testing.T) {
	c := timelineCanvas{img: image.NewRGBA(image.Rect(0, 0, 200, 100)), width: 200, height: 100, top: 20, row: 20, lo: 0, hi: .01}
	if c.y(math.MaxFloat64) != 30 || c.y(-math.MaxFloat64) != 90 {
		t.Fatal("slopes escaped the curve viewport")
	}
	c.line(image.Pt(1, -1000000000), image.Pt(100, 1000000000), 0xffffff)
	if c.img.RGBAAt(100, 99).R != 255 {
		t.Fatal("line clipped incorrectly")
	}
}

func TestTimelineTangentEditIsAtomic(t *testing.T) {
	w := newTimelineTest(t)
	w.timeline.sel = timelineSelection{kind: "key", from: .5, to: .5, index: 1, tracks: []int{1}}
	k, ok := w.timelineKey()
	if !ok {
		t.Fatal("key not selected")
	}
	k.Time, k.In, k.Out = .75, 2, 3
	w.timelineSetKey(k, true, true)
	keys := w.model.Clip().Tracks[1].Keys
	if keys[0].Interpolation != "cubic" || keys[1].Interpolation != "cubic" || keys[1].In != 2 || keys[1].Out != 3 || keys[1].Time != .75 || w.time != .75 {
		t.Fatalf("tangents: %+v", keys)
	}
	if !w.model.Undo() || w.model.CanUndo() || w.model.Clip().Tracks[1].Keys[1].Time != .5 {
		t.Fatal("expected single-step undo")
	}
}

func TestTimelineZoomAndStackedHit(t *testing.T) {
	w := newTimelineTest(t)
	c := &w.timeline.canvas
	c.left, c.right, c.row = 200, 1000, 24
	x := w.timeline.x(.75)
	w.timelineZoom(.5, .75)
	if x != w.timeline.x(.75) || math.Abs(w.timeline.seconds(x)-.75) > 1e-9 {
		t.Fatal("zoom moved anchor")
	}
	for i := range 3 {
		c.hits = append(c.hits, timelineHit{point: image.Pt(x, 42), sel: timelineSelection{kind: "cue", index: i}})
	}
	for i, h := range c.hits {
		next, ok := c.hit(h.point, h.sel)
		if !ok || next.sel.index != (i+1)%3 {
			t.Fatalf("could not advance stacked cue %d", i)
		}
	}
}
