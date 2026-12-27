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

func TestMeshDeformationSnapshot(t *testing.T) {
	for _, m := range []*Mesh{
		NewMesh("ordinary", testVerts(), nil),
		NewDynamicMesh("dynamic", testVerts(), nil),
	} {
		t.Run(m.Key(), func(t *testing.T) {
			m.captureVertexUpdate(m.pendingVerts)
			if m.deformPositions != nil {
				t.Fatal("untracked mesh retained a pose")
			}
			m.trackDeformation = true
			m.captureVertexUpdate(m.pendingVerts)
			if len(m.deformPositions) != 2 || m.geometryRevision != 2 {
				t.Fatal("missing vertex upload")
			}
			next := testVerts()
			next[1].Position[0]++
			m.SetPendingVertices(next)
			if m.deformPositions[1] != testVerts()[1].Position {
				t.Fatal("pending vertices changed the current pose")
			}
			if n := testing.AllocsPerRun(100, func() {
				m.captureVertexUpdate(m.pendingVerts)
			}); n != 0 {
				t.Fatalf("pose update allocated %.1f times", n)
			}
			m.pendingVerts[1].Position[0]++
			if m.deformPositions[1] != next[1].Position {
				t.Fatal("pose must contain the latest upload independently of staging")
			}
		})
	}
}

func TestMeshDeformationRejectedUpload(t *testing.T) {
	verts := testVerts()
	m := &Mesh{trackDeformation: true}
	m.MeshId.vertexCount = uint32(len(verts))
	m.captureVertexUpdate(verts)
	device := &GPUDevice{}
	device.UpdateMeshVertices(m, verts[:1])
	device.UpdateDynamicMeshVertices(m, verts[:1])
	if m.geometryRevision != 1 || len(m.deformPositions) != len(verts) {
		t.Fatal("rejected update changed the last uploaded pose")
	}
}

func TestMeshDeformationReload(t *testing.T) {
	cache := NewMeshCache(nil, nil)
	m := &Mesh{topologyRevision: 7, trackDeformation: true}
	m.captureVertexUpdate(testVerts())
	cache.refresh = map[*Mesh]*Mesh{m: {}}
	cache.ProcessPending()
	// In the absence of a device, simulate creation on the retained pointer.
	m.resetVertexHistory(nil)
	if m.topologyRevision != 8 || m.trackDeformation || m.deformPositions != nil {
		t.Fatal("reload reused the old geometry generation or pose")
	}
}
