// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// PublicTextureCount excludes the private page tables and physical atlases
// appended after a graph's editable sampler array.
func (d *MaterialData) PublicTextureCount() int {
	if d.Program == nil {
		return len(d.Textures)
	}
	return max(0, len(d.Textures)-2*len(d.Program.VirtualTextures))
}

// PublicTextureIDs returns asset keys suitable for Stage serialization.
// A live slot can hold an in-memory mip tail with a transient cache key.
func (m *Material) PublicTextureIDs() []string {
	root := m.SelectRoot()
	c := root.programConfig
	n := len(m.Textures)
	if c != nil && len(c.virtual) > 0 {
		n = min(n, max(0, len(root.Textures)-2*len(c.virtual)))
	}
	keys := make([]string, n)
	for i, tex := range m.Textures[:n] {
		if tex != nil {
			keys[i] = tex.Key
			if tex.stream != nil {
				keys[i] = tex.stream.key
			}
		}
	}
	if c != nil {
		for _, v := range c.virtual {
			if v.Slot >= 0 && v.Slot < n && v.Slot < len(c.textures) && m.Textures[v.Slot] == root.Textures[v.Slot] {
				keys[v.Slot] = c.textures[v.Slot].Texture
			}
		}
	}
	return keys
}
