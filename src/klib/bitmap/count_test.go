package bitmap

import "testing"

func TestAssemblyCountWidths(t *testing.T) {
	for _, bits := range []Bitmap{nil, NewTrue(65537 * 8)} {
		if CountASM(bits) != Count(bits) || CountASMUsingTable(bits) != Count(bits) {
			t.Fatalf("count mismatch for %d bytes", len(bits))
		}
	}
}
