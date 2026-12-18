package visual2d

import "slices"

func (r *Rig) Clone() *Rig {
	if r == nil {
		return nil
	}
	c := *r
	c.Meshes = slices.Clone(r.Meshes)
	for i := range c.Meshes {
		m := &c.Meshes[i]
		m.Vertices = slices.Clone(m.Vertices)
		m.Triangles = slices.Clone(m.Triangles)
		m.Weights = slices.Clone(m.Weights)
		for j, row := range m.Weights {
			m.Weights[j] = slices.Clone(row)
		}
	}
	c.Bones = slices.Clone(r.Bones)
	for i, b := range c.Bones {
		if b.Limits != nil {
			v := *b.Limits
			c.Bones[i].Limits = &v
		}
	}
	c.Attachments = slices.Clone(r.Attachments)
	c.IK = slices.Clone(r.IK)
	c.Parameters = slices.Clone(r.Parameters)
	c.Clips = slices.Clone(r.Clips)
	for i := range c.Clips {
		clip := &c.Clips[i]
		clip.Bones = slices.Clone(clip.Bones)
		for j, t := range clip.Bones {
			clip.Bones[j].Keys = slices.Clone(t.Keys)
		}
		clip.Vertices = slices.Clone(clip.Vertices)
		for j, t := range clip.Vertices {
			clip.Vertices[j].Keys = slices.Clone(t.Keys)
		}
	}
	c.Poses = slices.Clone(r.Poses)
	for i, p := range c.Poses {
		c.Poses[i].Bones = slices.Clone(p.Bones)
		c.Poses[i].Vertices = slices.Clone(p.Vertices)
	}
	return &c
}
