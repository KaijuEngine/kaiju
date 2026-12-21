package gilab

import (
	"testing"

	"golang.org/x/image/font"
	"kaijuengine.com/matrix"
)

func TestGuidedLightTransport(t *testing.T) {
	l := New()
	defer l.Close()
	l.Focus()
	l.Draw()
	click := func(x, y int) {
		t.Helper()
		if !l.Click(x, y) {
			t.Fatalf("no button at %d,%d", x, y)
		}
		l.Draw()
	}
	click(850, 680)
	receiver := l.picked
	if l.free || l.faces[l.origins[receiver].face].name != "Far wall" {
		t.Fatal("guide should restore the far wall selection and the cutaway")
	}
	var blockedRay int
	var stop hit
	for i, lesson := range lessons {
		if i != 0 {
			click(800, 680)
		}
		if l.guide != i+1 || l.picked != receiver || l.overlay != lesson.overlay || l.bounce != lesson.depth {
			t.Fatalf("step %d did not preserve the selected receiver or set the expected controls", i+1)
		}
		if font.MeasureString(l.fonts[15], lesson.note).Ceil() > 650 {
			t.Errorf("lesson overlaps controls: %s", lesson.title)
		}
		if l.overlay == chain {
			click(1055, 545)
			if l.hop != 2 || l.guide != i+1 {
				t.Fatal("selecting a stop lost the lesson")
			}
		}
		if l.opts.stale {
			blockedRay = l.rayIndex
			p, q := l.ray(receiver, blockedRay)
			var blocked bool
			stop, blocked = l.blocker(p, q)
			if !blocked || stop.face < l.doorStart || q.face < 0 || luminance(l.values[l.patch(q)][0]) <= 0 {
				t.Fatal("example must show a blocked connection to a lit surface")
			}
		} else if l.opts.closed {
			_, q := l.ray(receiver, l.rayIndex)
			if l.rayIndex != blockedRay || q.face != stop.face || q.pos.Subtract(stop.pos).Length() > .0001 || l.values[receiver] != (layers{}) {
				t.Fatal("corrected ray should stop at the door without lighting the far wall")
			}
		}
	}
	click(710, 680)
	if !l.opts.stale {
		t.Fatal("back should return to stale visibility")
	}
	click(875, 680)
	if l.guide != 0 || !l.opts.stale {
		t.Fatal("exit should retain the experiment")
	}
}

func TestPathStopsAndRayReplay(t *testing.T) {
	l := New()
	defer l.Close()
	l.overlay = chain
	l.Draw()
	path := l.lightPath(l.picked, bounces)
	for i, v := range path[1:] {
		if !l.Click(1015+i*40, 545) || l.hop != i+1 || l.picked != path[len(path)-1].patch {
			t.Fatal("selecting a stop changed the route")
		}
		l.Draw()
		var amount scalar
		h := l.origins[v.patch]
		if i == 0 {
			a, b := areaUV(v.sample, 64, .5, .5)
			amount = luminance(l.direct(h, a, b)) / 64
		} else {
			_, q := l.ray(v.patch, v.sample)
			if l.patch(q) != path[i].patch {
				t.Fatal("wrong source patch")
			}
			amount = luminance(l.values[path[i].patch][i-1].Multiply(l.faces[h.face].rho)) / scalar(l.opts.samples)
		}
		if v.share <= 0 || v.share > 1.00001 || matrix.Abs(amount/luminance(l.values[v.patch][i])-v.share) > .00001 {
			t.Fatalf("incorrect sample share at stop %d", i)
		}
	}
	l.Click(1050, 545)
	l.Draw()
	l.Click(1000, 685)
	if l.overlay != single || l.picked != path[2].patch || l.rayIndex != path[2].sample || l.bounce != 1 || !l.only {
		t.Fatal("inspect ray should open the first reflection at its original receiver")
	}
}
