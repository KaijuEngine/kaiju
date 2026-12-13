// Package jungle reads the versioned, offline Blender benchmark interchange.
// Keep it out of runtime builds. The interchange preserves full precision and
// material slots so later cookers can choose their own packing and LOD policy.
package jungle

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type Pose struct{ Eye, Forward, Up matrix.Vec3 }

type Camera struct {
	Width, Height          int
	Near, Far, VerticalFOV matrix.Float
	Path                   []Pose
}

func (c Camera) Frustum(frame int) geometry.Frustum {
	p := c.Path[frame%len(c.Path)]
	v := matrix.Mat4LookAt(p.Eye, p.Eye.Add(p.Forward), p.Up)
	var projection matrix.Mat4
	projection.Perspective(matrix.Deg2Rad(c.VerticalFOV), matrix.Float(c.Width)/matrix.Float(c.Height), c.Near, c.Far)
	var f geometry.Frustum
	f.ExtractPlanes(matrix.Mat4Multiply(v, projection))
	return f
}

type Section struct{ Slot, Material, Triangles int }

type Mesh struct {
	Name                           string
	Offset                         int64
	Corners, Triangles, Placements int
	UVLayers                       []string
	Sections                       []Section
	Low, High                      matrix.Vec3
}

type Material struct {
	Name                         string
	AlphaLinked, BackfaceCulling bool
	Nodes                        []json.RawMessage
}

type Totals struct {
	Instances, Cells, Prototypes, Triangles int
	Expanded                                int64
}

type Scene struct {
	Version      int
	SourceSHA256 string
	SHA256       map[string]string
	Camera       Camera
	Sky          []json.RawMessage
	Meshes       []Mesh
	Materials    []Material
	Totals       Totals
	CellSize     int
	root         string
}

func Open(root string) (*Scene, error) {
	data, err := os.ReadFile(filepath.Join(root, "scene.json"))
	if err != nil {
		return nil, err
	}
	s := &Scene{root: root}
	if err = json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	c := s.Camera
	if s.Version != 1 || len(c.Path) == 0 || c.Width <= 0 || c.Height <= 0 || c.Near <= 0 || c.Far <= c.Near || c.VerticalFOV <= 0 || c.VerticalFOV >= 180 || s.CellSize <= 0 {
		return nil, fmt.Errorf("unsupported scene version or invalid camera/cell size")
	}
	t := Totals{Cells: s.Totals.Cells, Prototypes: len(s.Meshes)}
	var offset int64
	for i, m := range s.Meshes {
		if m.Offset != offset || m.Corners < 0 || m.Triangles < 0 || (m.Corners == 0) != (m.Triangles == 0) || m.Placements <= 0 || len(m.UVLayers) > 8 {
			return nil, fmt.Errorf("invalid mesh %d (%s)", i, m.Name)
		}
		n := 0
		for _, sec := range m.Sections {
			if sec.Triangles <= 0 || sec.Material < -1 || sec.Material >= len(s.Materials) {
				return nil, fmt.Errorf("invalid section in %s", m.Name)
			}
			n += sec.Triangles
		}
		if n != m.Triangles {
			return nil, fmt.Errorf("section triangle mismatch in %s", m.Name)
		}
		offset += int64(m.Corners)*m.stride() + int64(m.Triangles)*12
		t.Instances += m.Placements
		t.Triangles += m.Triangles
		t.Expanded += int64(m.Placements) * int64(m.Triangles)
	}
	if t != s.Totals || t.Instances == 0 || t.Cells < 1 || t.Cells > t.Instances {
		return nil, fmt.Errorf("invalid scene totals %+v", t)
	}
	for name, size := range map[string]int64{"cells.bin": int64(t.Cells) * 40, "instances.bin": int64(t.Instances) * 52, "meshes.bin": offset} {
		stat, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		if stat.Size() != size {
			return nil, fmt.Errorf("%s size %d, expected %d", name, stat.Size(), size)
		}
	}
	return s, nil
}

// Verify checks the entire interchange, outside the timed frame loop.
func (s *Scene) Verify() error {
	for _, m := range s.Materials {
		for _, raw := range m.Nodes {
			var node struct{ Path string }
			if err := json.Unmarshal(raw, &node); err != nil {
				return err
			}
			if node.Path == "" {
				continue
			}
			if !filepath.IsLocal(node.Path) {
				return fmt.Errorf("non-local texture path in %s", m.Name)
			}
			info, err := os.Stat(filepath.Join(s.root, node.Path))
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("invalid texture %s", node.Path)
			}
		}
	}
	for _, name := range []string{"cells.bin", "instances.bin", "meshes.bin"} {
		f, err := os.Open(filepath.Join(s.root, name))
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", h.Sum(nil)) != s.SHA256[name] {
			return fmt.Errorf("checksum failed for %s", name)
		}
	}
	return nil
}

func (m Mesh) stride() int64 { return int64(24 + len(m.UVLayers)*8) }
func number(b []byte) matrix.Float {
	return matrix.Float(math.Float32frombits(binary.LittleEndian.Uint32(b)))
}
func vec(b []byte) matrix.Vec3 { return matrix.Vec3{number(b), number(b[4:]), number(b[8:])} }

// Geometry converts corner data into Kaiju's indexed vertices. Weld only
// identical attributes, retaining split normals and seams in the render UV.
func (s *Scene) Geometry(id int) ([]vg.Vertex, []uint32, error) {
	if id < 0 || id >= len(s.Meshes) {
		return nil, nil, fmt.Errorf("invalid prototype %d", id)
	}
	m := s.Meshes[id]
	f, err := os.Open(filepath.Join(s.root, "meshes.bin"))
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	stride := m.stride()
	size := int64(m.Corners) * stride
	data := make([]byte, size+int64(m.Triangles)*12)
	if _, err = f.ReadAt(data, m.Offset); err != nil {
		return nil, nil, err
	}
	type corner struct {
		pos, normal matrix.Vec3
		uv          matrix.Vec2
	}
	lookup := make(map[corner]uint32)
	var verts []vg.Vertex
	indices := make([]uint32, m.Triangles*3)
	for i := range indices {
		idx := int64(binary.LittleEndian.Uint32(data[size+int64(i)*4:]))
		if idx >= int64(m.Corners) {
			return nil, nil, fmt.Errorf("corner %d outside %s", idx, m.Name)
		}
		b := data[idx*stride:]
		k := corner{pos: vec(b), normal: vec(b[12:])}
		if stride > 24 {
			k.uv = matrix.Vec2{number(b[24:]), 1 - number(b[28:])}
		}
		j, ok := lookup[k]
		if !ok {
			j = uint32(len(verts))
			lookup[k] = j
			verts = append(verts, vg.Vertex{Position: k.pos, Normal: k.normal, UV0: k.uv, Color: matrix.ColorWhite()})
		}
		indices[i] = j
	}
	return verts, indices, nil
}
