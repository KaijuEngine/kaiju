package rendering

import "testing"

// Draw preparation repeatedly resolves the same texture set and submits
// instances with different parameter values to a single mesh group.
func BenchmarkMaterialTextureHit(b *testing.B) {
	m := &Material{}
	textures := []*Texture{{}, {}, {}, {}}
	first := m.CreateInstance(textures)
	b.ReportAllocs()
	for b.Loop() {
		if m.CreateInstance(textures) != first {
			b.Fatal("cache miss")
		}
	}
}
