package nescase

import "testing"

func TestNESGalleryUsesPortableClientViewports(t *testing.T) {
	m, e := Load("../html/nes/manifest.json")
	if e != nil {
		t.Fatal(e)
	}
	for _, c := range m.Cases {
		if c.Height > 900 {
			t.Errorf("%s asks for a native client taller than the portable 900px capture viewport: %d", c.ID, c.Height)
		}
	}
}
