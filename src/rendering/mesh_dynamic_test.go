package rendering

import "testing"

func TestDynamicUploadReuse(t *testing.T) {
	original := testVerts()
	m := NewDynamicMesh("stream", original, nil)
	initial := original[0]
	staging := &m.pendingVerts[0]
	update := func() {
		m.pendingVerts = m.pendingVerts[:0]
		m.SetPendingVertices(original)
	}
	if n := testing.AllocsPerRun(100, update); n != 0 {
		t.Fatalf("dynamic staging allocated %.1f times", n)
	}
	original[0].Position[0]++
	if &m.pendingVerts[0] != staging || m.pendingVerts[0] != initial {
		t.Fatal("dynamic mesh needs its own reusable snapshot")
	}
}
