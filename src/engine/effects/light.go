package effects

import (
	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// A light layer uses the particle clock and curves, but has no geometry.
// Register only while contributing so an idle pool never displaces scene lights.
type pointLight struct {
	layer      int
	transform  matrix.Transform
	collection *lighting.LightCollection
	base       *rendering.Light
	entry      *lighting.LightEntry
}

func (p *Pool) reserveLights(collection *lighting.LightCollection, device *rendering.GPUDevice, layers []int) {
	base := rendering.NewLight(device, nil, nil, rendering.LightTypePoint)
	base.SetAmbient(matrix.Vec3{})
	base.SetLinear(0)
	lights := make([]pointLight, len(p.slots)*len(layers))
	for i := range p.slots {
		s := &p.slots[i]
		s.lights, lights = lights[:len(layers):len(layers)], lights[len(layers):]
		for j, layer := range layers {
			l := &s.lights[j]
			l.layer, l.collection, l.base = layer, collection, &base
			l.transform.SetupRawTransform()
			// Warm the collection's pool for simultaneous bursts.
			l.entry = collection.Add(&l.transform, base)
		}
	}
	for i := range p.slots {
		p.slots[i].removeLights()
	}
}

func (l *pointLight) remove() {
	if l.entry != nil {
		l.collection.Remove(l.entry)
		l.entry.Transform = nil
		l.entry = nil
	}
}

func (s *binding) removeLights() {
	for i := range s.lights {
		s.lights[i].remove()
	}
}

func (s *binding) syncLights() {
	for i := range s.lights {
		l := &s.lights[i]
		b := &s.batches[l.layer]
		if !b.IsInView() || len(b.Sprites) == 0 || b.Sprites[0].Width <= 0 || b.Sprites[0].Color.A() <= 0 {
			l.remove()
			continue
		}
		particle := &b.Sprites[0]
		color := matrix.Vec3{matrix.Float(particle.Color.R()), matrix.Float(particle.Color.G()), matrix.Float(particle.Color.B())}
		if color == (matrix.Vec3{}) {
			l.remove()
			continue
		}
		if l.entry == nil {
			l.entry = l.collection.Add(&l.transform, *l.base)
		}
		l.transform.SetPosition(particle.Position)
		l.entry.SetPosition(particle.Position)
		l.entry.SetDiffuse(color)
		l.entry.SetSpecular(color)
		l.entry.SetIntensity(particle.Color.A())
		radius := max(float32(particle.Width), .0001)
		l.entry.SetClusterRange(radius)
		l.entry.SetQuadratic(16 / (radius * radius))
	}
}
