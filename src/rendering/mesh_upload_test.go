package rendering

import (
	"bytes"
	"testing"
	"unsafe"
)

func TestMeshStagingSize(t *testing.T) {
	m := &Mesh{pendingVerts: make([]Vertex, 3), pendingIndexes: []uint32{0, 1, 2}}
	dynamic := &Mesh{dynamic: true, pendingVerts: m.pendingVerts}
	update := &Mesh{pendingVerts: m.pendingVerts, MeshId: MeshId{vertexBuffer: testBufferHandle(0), indexBuffer: testBufferHandle(1)}}
	if got := meshStagingSize([]*Mesh{m, dynamic, {}, update, m}); got != 2*(3*geometryStride+12) {
		t.Fatalf("expected two new meshes, got %d staging bytes", got)
	}
	many := make([]*Mesh, meshStagingLimit/(3*geometryStride)+1)
	for i := range many {
		many[i] = m
	}
	if got := meshStagingSize(many); got != meshStagingLimit {
		t.Fatalf("staging window grew to %d", got)
	}
}

func TestMeshStagingOffsetsIncludePackedShadowTail(t *testing.T) {
	stream := shadowStream{vertices: []shadowVertex{{alpha: 1}, {alpha: 0.5}}, indices: []uint32{1, 0, 1}}
	layout := stream.layout(3)
	verts := make([]Vertex, 3)
	verts[0].Position[0], verts[1].JointIds[2], verts[2].MorphTarget[2] = .125, -1, -10
	packed := new(deformUploadQueue).packVertices(verts)
	vertices := unsafe.Slice((*byte)(unsafe.Pointer(&packed[0])), len(packed)*geometryStride)
	indices := []byte{2, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0}
	data := make([]byte, len(vertices)+int(layout.bytes)+2*len(indices))
	b := meshUploadBatch{staging: &geometryBlock{mapped: data, capacity: len(data)}}
	first := b.stage(indices, nil, nil, shadowStream{}, shadowLayout{})
	second := b.stage(nil, verts, nil, stream, layout)
	third := b.stage(indices, nil, nil, shadowStream{}, shadowLayout{})
	if first.SrcOffset != 0 || first.Size != second.SrcOffset || second.SrcOffset+second.Size != third.SrcOffset ||
		third.SrcOffset%4 != 0 || int(third.SrcOffset+third.Size) != len(data) || b.used != len(data) {
		t.Fatalf("incorrect copy ranges: %+v %+v %+v", first, second, third)
	}
	if !bytes.Equal(data[:first.Size], indices) || !bytes.Equal(data[third.SrcOffset:], indices) ||
		!bytes.Equal(data[second.SrcOffset:][:len(vertices)], vertices) {
		t.Fatal("neighboring mesh records overwritten")
	}
	tail := data[second.SrcOffset:]
	if *(*shadowVertex)(unsafe.Pointer(&tail[layout.offset])) != stream.vertices[0] ||
		*(*[4]uint16)(unsafe.Pointer(&tail[layout.index])) != [4]uint16{1, 0, 1, 0} {
		t.Fatal("shadow data not packed relative to the vertex stream")
	}
}
