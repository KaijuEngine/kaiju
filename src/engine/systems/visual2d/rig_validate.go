package visual2d

import (
	"errors"
	"fmt"

	"kaijuengine.com/matrix"
)

// A prepared evaluator shares immutable authored data. It can be used
// concurrently across playback instances. Prepare again after editing a rig.
type RigEvaluator struct {
	rig        *Rig
	bones      map[string]int
	order      []int
	clips      map[string]*RigClip
	poses      map[string]*RigPose
	parameters map[string]bool
}

type vertexRef struct {
	mesh  string
	index int
}

// Validate additionally verifies the stable document bindings and local UV
// bounds. External texture sizes are checked when the layer image is loaded.
func (r *Rig) Validate(doc SpriteDocument) error {
	if r == nil {
		return nil
	}
	if _, err := r.Prepare(); err != nil {
		return err
	}
	layers := make(map[string]string, len(doc.Layers))
	for _, l := range doc.Layers {
		layers[l.ID] = l.Region
	}
	sizes := make(map[string]matrix.Vec2, len(doc.Regions))
	for _, reg := range doc.Regions {
		sizes[reg.ID] = matrix.Vec2{matrix.Float(reg.Source[2]), matrix.Float(reg.Source[3])}
	}
	for _, m := range r.Meshes {
		region := m.Region
		if m.Layer != "" {
			var ok bool
			region, ok = layers[m.Layer]
			if !ok {
				return fmt.Errorf("mesh %q references missing layer %q", m.ID, m.Layer)
			}
			if region == "" {
				continue
			}
		}
		size, ok := sizes[region]
		if !ok {
			return fmt.Errorf("mesh %q references missing region %q", m.ID, region)
		}
		if err := m.ValidateSize(size); err != nil {
			return err
		}
	}
	return nil
}

// ValidateLayerSizes checks the external images that are unavailable when
// decoding a standalone .sprite. Include hidden layers and alternate poses.
// The caller supplies either existing texture sizes or planned import sizes.
func (r *Rig) ValidateLayerSizes(doc SpriteDocument, size func(texture string) (matrix.Vec2i, error)) error {
	if r == nil || len(r.Meshes) == 0 {
		return nil
	}
	textures := make(map[string]string, len(doc.Layers))
	for _, layer := range doc.Layers {
		textures[layer.ID] = layer.Texture
	}
	for _, mesh := range r.Meshes {
		if mesh.Layer == "" {
			continue
		}
		id, ok := textures[mesh.Layer]
		if !ok {
			return fmt.Errorf("mesh %q references missing layer %q", mesh.ID, mesh.Layer)
		}
		if id == "" {
			continue
		}
		dims, err := size(id)
		if err != nil {
			return fmt.Errorf("layer %q texture %q: %w", mesh.Layer, id, err)
		}
		if err := mesh.ValidateSize(matrix.Vec2FromArray(dims)); err != nil {
			return fmt.Errorf("layer %q texture %q: %w", mesh.Layer, id, err)
		}
	}
	return nil
}

func validTime(t float64) bool { return t >= 0 && !matrix.IsInf(t, 0) }

func (r *Rig) Prepare() (*RigEvaluator, error) {
	if r == nil {
		return nil, errors.New("missing sprite rig")
	}
	if len(r.Bones) > MaxRigBones || len(r.IK) > MaxRigBones {
		return nil, fmt.Errorf("expected at most %d bones and IK constraints", MaxRigBones)
	}
	e := &RigEvaluator{rig: r, bones: make(map[string]int, len(r.Bones)), clips: make(map[string]*RigClip, len(r.Clips)), poses: make(map[string]*RigPose, len(r.Poses)), parameters: make(map[string]bool, len(r.Parameters))}
	for i, b := range r.Bones {
		if _, ok := e.bones[b.ID]; ok || !ValidID(b.ID) {
			return nil, fmt.Errorf("invalid or duplicate bone ID %q", b.ID)
		}
		if !finitePoint(b.Pivot) || !finitePoint(b.End) || b.Pivot == b.End || !finite(b.Pivot.Distance(b.End)) {
			return nil, fmt.Errorf("invalid segment for bone %q", b.ID)
		}
		if l := b.Limits; l != nil && (!finite(l[0]) || !finite(l[1]) || l[0] > l[1]) {
			return nil, fmt.Errorf("invalid rotation limits for bone %q", b.ID)
		}
		e.bones[b.ID] = i
	}
	mark := make([]uint8, len(r.Bones))
	var visit func(int) error
	visit = func(i int) error {
		b := r.Bones[i]
		switch mark[i] {
		case 1:
			return fmt.Errorf("cycle in bone hierarchy at %q", b.ID)
		case 2:
			return nil
		}
		mark[i] = 1
		if b.Parent != "" {
			p, ok := e.bones[b.Parent]
			if !ok {
				return fmt.Errorf("bone %q references missing parent %q", b.ID, b.Parent)
			}
			if err := visit(p); err != nil {
				return err
			}
		}
		mark[i] = 2
		e.order = append(e.order, i)
		return nil
	}
	for i := range r.Bones {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	attachments := map[string]bool{}
	for _, a := range r.Attachments {
		if _, ok := e.bones[a.Bone]; !ok || !ValidID(a.ID) || attachments[a.ID] || !finitePoint(a.Position) {
			return nil, fmt.Errorf("invalid attachment %q on bone %q", a.ID, a.Bone)
		}
		attachments[a.ID] = true
	}
	for _, ik := range r.IK {
		i, ok := e.bones[ik.Bone]
		if !ok || !(ik.Weight >= 0 && ik.Weight <= 1) || !finitePoint(ik.Target) || (ik.Chain != 1 && ik.Chain != 2) {
			return nil, fmt.Errorf("invalid IK constraint for bone %q", ik.Bone)
		}
		root := ik.Bone
		if ik.Chain == 2 {
			parent := r.Bones[i].Parent
			if parent == "" || r.Bones[e.bones[parent]].Pivot == r.Bones[i].Pivot {
				return nil, fmt.Errorf("two-bone IK on %q needs a distinct parent pivot", ik.Bone)
			}
			root = parent
		}
		for b := ik.TargetBone; b != ""; {
			j, ok := e.bones[b]
			if !ok || b == root {
				return nil, fmt.Errorf("invalid IK target bone %q for %q", ik.TargetBone, ik.Bone)
			}
			b = r.Bones[j].Parent
		}
	}
	vertices := make(map[string]int, len(r.Meshes))
	layers, regions := map[string]bool{}, map[string]bool{}
	for _, m := range r.Meshes {
		if !ValidID(m.ID) || vertices[m.ID] != 0 || !finitePoint(m.Origin) {
			return nil, fmt.Errorf("invalid or duplicate mesh ID or origin %q", m.ID)
		}
		if (m.Layer == "") == (m.Region == "") || m.Layer != "" && (!ValidID(m.Layer) || layers[m.Layer]) || m.Region != "" && (!ValidID(m.Region) || regions[m.Region]) {
			return nil, fmt.Errorf("mesh %q needs exactly one unique region or layer binding", m.ID)
		}
		if m.Layer != "" {
			layers[m.Layer] = true
		} else {
			regions[m.Region] = true
		}
		if err := m.checkTriangles(m.Triangles); err != nil {
			return nil, fmt.Errorf("mesh %q: %w", m.ID, err)
		}
		for i, p := range m.Vertices {
			if !finitePoint(p) || p[0] < 0 || p[1] < 0 {
				return nil, fmt.Errorf("invalid mesh %q vertex %d", m.ID, i)
			}
		}
		if len(m.Weights) != 0 && len(m.Weights) != len(m.Vertices) {
			return nil, fmt.Errorf("mesh %q weight rows must match vertices", m.ID)
		}
		for i, row := range m.Weights {
			if len(row) > MaxBoneWeights {
				return nil, fmt.Errorf("too many weights on mesh %q vertex %d", m.ID, i)
			}
			var sum matrix.Float
			for j, w := range row {
				if _, ok := e.bones[w.Bone]; !ok || !(w.Weight > 0 && w.Weight <= 1) {
					return nil, fmt.Errorf("invalid weight for bone %q on mesh %q vertex %d", w.Bone, m.ID, i)
				}
				for _, prev := range row[:j] {
					if prev.Bone == w.Bone {
						return nil, fmt.Errorf("duplicate weight for bone %q on mesh %q vertex %d", w.Bone, m.ID, i)
					}
				}
				sum += w.Weight
			}
			if len(row) > 0 && matrix.Abs(sum-1) > .0001 {
				return nil, fmt.Errorf("weights on mesh %q vertex %d must sum to 1", m.ID, i)
			}
		}
		vertices[m.ID] = len(m.Vertices)
	}
	if err := e.validateAnimation(vertices); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *RigEvaluator) validateAnimation(vertices map[string]int) error {
	r := e.rig
	for i := range r.Clips {
		c := &r.Clips[i]
		if !ValidID(c.ID) || e.clips[c.ID] != nil || !validTime(c.Duration) || c.Duration == 0 {
			return fmt.Errorf("invalid or duplicate rig clip %q or duration", c.ID)
		}
		e.clips[c.ID] = c
		seenBones := map[string]bool{}
		for _, t := range c.Bones {
			if _, ok := e.bones[t.Bone]; !ok || seenBones[t.Bone] || len(t.Keys) == 0 {
				return fmt.Errorf("invalid bone track %q in clip %q", t.Bone, c.ID)
			}
			seenBones[t.Bone] = true
			prev := -1.0
			for _, k := range t.Keys {
				if !validTime(k.Time) || k.Time <= prev || k.Time > c.Duration || !finite(k.Rotation) || !finitePoint(k.Offset) {
					return fmt.Errorf("invalid or unordered key in clip %q bone %q", c.ID, t.Bone)
				}
				prev = k.Time
			}
		}
		seenVertices := map[vertexRef]bool{}
		for _, t := range c.Vertices {
			v := vertexRef{t.Mesh, t.Vertex}
			if t.Vertex < 0 || t.Vertex >= vertices[t.Mesh] || seenVertices[v] || len(t.Keys) == 0 {
				return fmt.Errorf("invalid vertex track %q[%d] in clip %q", t.Mesh, t.Vertex, c.ID)
			}
			seenVertices[v] = true
			prev := -1.0
			for _, k := range t.Keys {
				if !validTime(k.Time) || k.Time <= prev || k.Time > c.Duration || !finitePoint(k.Offset) {
					return fmt.Errorf("invalid or unordered vertex key in clip %q mesh %q", c.ID, t.Mesh)
				}
				prev = k.Time
			}
		}
	}
	for i := range r.Poses {
		p := &r.Poses[i]
		if !ValidID(p.ID) || e.poses[p.ID] != nil {
			return fmt.Errorf("invalid or duplicate pose ID %q", p.ID)
		}
		e.poses[p.ID] = p
		seenBones := map[string]bool{}
		for _, d := range p.Bones {
			if _, ok := e.bones[d.Bone]; !ok || seenBones[d.Bone] || !finite(d.Rotation) || !finitePoint(d.Offset) {
				return fmt.Errorf("invalid bone %q in pose %q", d.Bone, p.ID)
			}
			seenBones[d.Bone] = true
		}
		seenVertices := map[vertexRef]bool{}
		for _, d := range p.Vertices {
			v := vertexRef{d.Mesh, d.Vertex}
			if d.Vertex < 0 || d.Vertex >= vertices[d.Mesh] || seenVertices[v] || !finitePoint(d.Offset) {
				return fmt.Errorf("invalid vertex %q[%d] in pose %q", d.Mesh, d.Vertex, p.ID)
			}
			seenVertices[v] = true
		}
	}
	for _, p := range r.Parameters {
		if !ValidID(p.ID) || e.parameters[p.ID] || e.poses[p.Pose] == nil || !finite(p.Default) {
			return fmt.Errorf("invalid parameter %q or pose %q", p.ID, p.Pose)
		}
		e.parameters[p.ID] = true
	}
	return nil
}
