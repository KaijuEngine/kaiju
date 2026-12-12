package rendering

import "strings"

// Renaming an editor asset must not release GPU objects used by live drawings.
func (t *TextureCache) RenameTexture(from, to string) {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	for _, cache := range t.textures {
		if tex := cache[from]; tex != nil && cache[to] == nil {
			delete(cache, from)
			tex.Key = to
			cache[to] = tex
		}
	}
}

func (m *MeshCache) RenameMesh(from, to string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	for key, mesh := range m.meshes {
		if key != from && !strings.HasPrefix(key, from+"#mesh=") {
			continue
		}
		next := to + key[len(from):]
		if m.meshes[next] != nil {
			continue
		}
		delete(m.meshes, key)
		mesh.SetKey(next)
		m.meshes[next] = mesh
	}
}

func (m *MaterialCache) RenameMaterial(from, to string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if mat := m.materials[from]; mat != nil && m.materials[to] == nil {
		delete(m.materials, from)
		mat.mutex.Lock()
		mat.Id = to
		for _, instance := range mat.Instances {
			instance.Id = to
		}
		mat.mutex.Unlock()
		m.materials[to] = mat
	}
}
