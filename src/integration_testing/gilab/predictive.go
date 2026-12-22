package gilab

import (
	"time"

	"kaijuengine.com/matrix"
)

// Each receiver remembers a consecutive window of geometry-only R2 hits.
// Values are original virtual patch IDs + 1 (zero for escapes), never slot IDs,
// lighting, or view-dependent aliases. A geometry rebuild drops the window.
const transportWindow = 32

type predictiveTile struct {
	links          [transportWindow]uint16
	next, replay   uint32
	stored, reused int
}

type predictiveCache struct {
	tiles     []predictiveTile
	predicted int
	until     int
}

func (c *surfaceCache) enablePredictive(s *solution) {
	if c.spatial == nil {
		c.enableSpatial(s)
	}
	start := time.Now()
	c.predictive = &predictiveCache{tiles: make([]predictiveTile, cap(c.slots))}
	s.buildTime += time.Since(start)
}

func (t *predictiveTile) remember(id int) {
	// A larger virtual address cannot fit. End the consecutive run
	// rather than letting a truncated ID refer to an unrelated face.
	if id >= 1<<16-1 {
		t.stored = 0
		t.next++
		return
	}
	t.links[t.next%transportWindow] = uint16(id + 1)
	t.next++
	t.stored = min(transportWindow, t.stored+1)
}

// Reuse a rotating subset during relighting. Keep at least a quarter
// of the batch fresh to correct the patch-center approximation. At one
// sample per update, stagger that correction across receivers.
func (t *predictiveTile) plan(id, frame, count int) {
	fresh := (count + 3) / 4
	if count == 1 && (frame+id)%4 != 0 {
		fresh = 0
	}
	t.reused = min(t.stored, count-fresh)
	t.replay = t.next - uint32(t.stored) + uint32((frame*max(1, t.reused-fresh)+id)%(t.stored-t.reused+1))
}

// Relight the surface once, then share those direct estimates across
// all cached paths landing there. The barrier before gather keeps the
// incident field immutable while receivers read it.
func (a *predictiveCache) prepare(s *solution, c *surfaceCache, count int) {
	a.predicted = 0
	if count == 0 {
		return
	}
	if c.frame > 1 && s.light != c.adaptive.previous {
		a.until = c.frame + bounces - 1
	}
	if c.frame > a.until {
		return
	}
	parallel(count, func(i int) {
		p := &c.slots[i]
		h := s.origins[p.id]
		d := s.transport.area(h, min(4, c.rays), uint32(p.id+1)*2654435769+uint32(c.frame))
		p.fresh[0] = s.transport.boundDirect(h, d)
	})
}

// Bound temporal lag using the displacement of the light. Don't infer a
// change from the difference between a precise hit and a patch center.
func correctPrediction(p *surfacePatch, t *adaptiveTile, shift scalar) {
	if p.age == 0 {
		return
	}
	t.change = shift / (1 + shift)
	t.weight[0] = 0
	for n := 2; n <= bounces; n++ {
		t.weight[n] = min(t.weight[n], scalar(t.rays))
	}
}

// A diffuse patch illuminated by the lab's single area source cannot
// reflect more direct radiance than a full hemisphere of that source.
// Bound near-field outliers before sharing them across many receivers.
func (w *world) boundDirect(h hit, direct vec) vec {
	return matrix.Vec3Min(direct, w.light.power.Multiply(w.faces[h.face].rho))
}
