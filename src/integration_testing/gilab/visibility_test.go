package gilab

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Keep the original two-scene benchmark intact. These four fixtures
// were excluded from calibration.
func TestVisibilitySceneHoldout(t *testing.T) {
	if os.Getenv("KAIJU_GI_VISIBILITY_HOLDOUT") != "1" {
		t.Skip("set KAIJU_GI_VISIBILITY_HOLDOUT=1 to test shutter motion on other scenes")
	}
	for _, scene := range []int{1, 3, 4, 6} {
		for _, path := range []string{"shutter", "crossing"} {
			t.Run(scenes[scene]+"/"+path, func(t *testing.T) {
				measureEqualBudget(t, scene, path)
			})
		}
	}
}

func TestVisibilitySignedEnergy(t *testing.T) {
	c := &surfaceCache{slots: make([]surfacePatch, 1)}
	p := &c.slots[0]
	p.history[0] = vec{100, 100, 100}
	p.history[1] = vec{1, 2, 3}
	rho := vec{.75, .5, .25}
	var e visibilitySample
	e.cross(c, 0, true, rho, false)
	want := luminance(vec{.75, 1, .75})
	if e.net != -1 || e.late != -want {
		t.Fatalf("closing ray should lose only reflected first bounce, got %+v", e)
	}
	e.cross(c, 0, false, rho, false)
	if e.net != 0 || e.late != 0 {
		t.Fatal("symmetric reopening did not cancel")
	}
	e.cross(c, -1, false, rho, false)
	e.cross(c, 0, false, rho, true)
	if e.net != 2 || e.late != 0 {
		t.Fatal("covered or missing donors supplied energy")
	}
}

func TestVisibilityProjection(t *testing.T) {
	// A -> B -> C, each link transporting half of its donor's light.
	// The replayed B paths were blocked even though A is still bright.
	const n = 16
	g := newVisibilityCache(3, 2*n)
	v := g.visibility
	l := localizedCache{guided: g, regions: make([]lightRegion, 3),
		field: make([]fluxPair, 3), next: make([]fluxPair, 3),
		transfer: []scalar{0, .5, 0, 0, 0, .5, 0, 0, 0}}
	for i := range n {
		v.samples[i] = visibilitySample{direct: fluxPair{2, 2}}
		v.samples[n+i] = visibilitySample{region: 1, replayed: true, first: fluxPair{1, 0}}
	}
	var tr temporalCache
	tr.configure(.2)
	v.project(&l, &tr, 2*n)
	if l.next[1].old != 1 || l.next[1].now != .6 || l.field[2].old != .5 || l.field[2].now != .3 {
		t.Fatalf("unexpected propagated fields %v %v", l.next, l.field)
	}
	if g.filters[0].change != 0 || g.filters[1].change >= 0 || g.filters[2].change >= 0 {
		t.Fatalf("incorrect correction direction %+v", g.filters)
	}
	// Exclude stale scratch after a fresh batch, then after eviction.
	for i := range n {
		v.samples[n+i].replayed = false
	}
	for _, count := range []int{2 * n, n} {
		v.project(&l, &tr, count)
		if g.filters[1].change != 0 || g.filters[2].change != 0 {
			t.Fatal("retained an unobserved visibility change")
		}
	}
}

func TestVisibilityResponseBounds(t *testing.T) {
	var tr temporalCache
	tr.configure(.2)
	f := fluxPair{.1, .1}
	loss, gain := visibilityFilter(f, f, -10, &tr), visibilityFilter(f, f, 10, &tr)
	if loss.change >= 0 || gain.change <= 0 || loss.old >= gain.old {
		t.Fatal("edge correction ignored")
	}
	for _, r := range []regionFilter{loss, gain, visibilityFilter(fluxPair{}, fluxPair{}, 0, &tr)} {
		if !(r.old >= 0 && r.resolved >= 0 && r.fresh >= 0 && r.change >= -1 && r.change <= 1) {
			t.Fatalf("invalid history weights %+v", r)
		}
	}
}

func TestVisibilityMotion(t *testing.T) {
	o, cam := (studyConfig{scene: 2}).pose(0)
	o.size = .4
	s, c := newSurface(o, 4)
	b, base := newSurface(o, 4)
	s.camera, b.camera = cam, cam
	c.enableVisibility(s)
	base.enableTemporal(b)
	if cacheBytes(s, c)-cacheBytes(b, base) != c.localized.bytes() {
		t.Fatal("visibility storage accounting")
	}
	hits := motionHits(s.world)
	c.discover(s, hits, false)
	base.discover(b, hits, false)
	for range 48 {
		c.advance(s, -1)
		base.advance(b, -1)
	}
	var opened, blocked, late bool
	for j := 0; j <= 16; j++ {
		a := movingShutter(o.scene, -1+scalar(j)/8)
		s.shutter, s.transport.shutter, b.shutter, b.transport.shutter = a, a, a, a
		c.advance(s, -1)
		base.advance(b, -1)
		if c.traced != base.traced || c.predictive.predicted != base.predictive.predicted || c.directEvaluations() != base.directEvaluations() {
			t.Fatalf("ray budget changed at %d", j)
		}
		for i := range c.gathered {
			p := &c.slots[i]
			d, ok := c.visibilityChange(p.id)
			if !ok {
				continue
			}
			opened = opened || d > 0
			blocked = blocked || d < 0
			late = late || c.localized.guided.visibility.samples[i].late != 0
			for _, layer := range p.history {
				for _, x := range layer {
					if !(x >= 0) || matrix.IsInf(x, 0) {
						t.Fatal("invalid lighting")
					}
				}
			}
		}
	}
	if !opened || !blocked || !late {
		t.Fatal("motion did not exercise visibility correction")
	}
	c.discover(s, hits, false)
	if _, ok := c.visibilityChange(c.slots[0].id); ok {
		t.Fatal("retained evidence after rediscovery")
	}
	s.light.power = vec{}
	s.transport.light = s.light
	c.advance(s, -1)
	for _, p := range c.slots {
		if p.history != (layers{}) {
			t.Fatal("power loss retained lighting")
		}
	}
}

func TestVisibilityFallback(t *testing.T) {
	s, c := newSurface(settings{scene: 2, size: .4, columns: 6}, 4)
	c.enableVisibility(s)
	if !c.visibilityEnabled() || c.localized.bytes() != 0 {
		t.Fatal("fragmented topology allocated regional storage")
	}
	if _, ok := c.visibilityChange(0); ok {
		t.Fatal("fallback showed a regional measurement")
	}
}
