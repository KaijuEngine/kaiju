// Package jungle reads the versioned, offline Blender benchmark interchange.
// Keep it out of runtime builds. The interchange preserves full precision and
// material slots so later cookers can choose their own packing and LOD policy.
package jungle

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type Pose struct{ Eye, Forward, Up matrix.Vec3 }

type Camera struct {
	Name                   string
	Lens                   matrix.Float
	Width, Height          int
	Near, Far, VerticalFOV matrix.Float
	Projection             *[4][4]matrix.Float // Blender row-major, Y up
	Path                   []Pose
}

func (c Camera) projection() matrix.Mat4 {
	var p matrix.Mat4
	p.Perspective(matrix.Deg2Rad(c.VerticalFOV), matrix.Float(c.Width)/matrix.Float(c.Height), c.Near, c.Far)
	return p
}

// Check that Kaiju can reproduce the exported perspective. A shifted lens,
// an invalid pose or a corrupted path can otherwise pass every CPU/GPU check
// because both visibility implementations consume the same frustum.
func (c Camera) validate() error {
	if len(c.Path) == 0 || c.Width <= 0 || c.Height <= 0 || c.Near <= 0 || c.Far <= c.Near || c.VerticalFOV <= 0 || c.VerticalFOV >= 180 {
		return fmt.Errorf("invalid camera parameters")
	}
	if c.Projection != nil {
		p := c.projection()
		// Blender exports Y up and clip depth in [-W, W].
		p[5] = matrix.Abs(p[5])
		p[10] = 2*p[10] - p[11]
		p[14] *= 2
		for row, values := range c.Projection {
			for col, got := range values {
				want := p[col*4+row]
				if matrix.Abs(got-want) > 1e-5*max(1, matrix.Abs(want)) {
					return fmt.Errorf("incompatible camera projection at row %d column %d", row, col)
				}
			}
		}
	}
	for i, p := range c.Path {
		if matrix.Abs(p.Forward.LengthSquared()-1) > 1e-4 || matrix.Abs(p.Up.LengthSquared()-1) > 1e-4 || matrix.Abs(p.Forward.Dot(p.Up)) > 1e-4 {
			return fmt.Errorf("invalid camera basis at pose %d", i)
		}
	}
	return nil
}

func (c Camera) Frustum(frame int) geometry.Frustum {
	p := c.Path[frame%len(c.Path)]
	v := matrix.Mat4LookAt(p.Eye, p.Eye.Add(p.Forward), p.Up)
	var f geometry.Frustum
	f.ExtractPlanes(matrix.Mat4Multiply(v, c.projection()))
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
	Name, Library                string
	AlphaLinked, BackfaceCulling bool
	Nodes                        []json.RawMessage
}

type Totals struct {
	Instances, Cells, Prototypes, Triangles int
	Expanded                                int64
}

type Scene struct {
	Version                int
	SourceSHA256           string
	SHA256                 map[string]string
	Blender, ViewTransform string
	Frame                  int
	Units, Exposure        matrix.Float
	ReferenceImages        []string
	Credits                string
	AssetSHA256            map[string]string
	LinearSHA256           map[string]string
	Camera                 Camera
	Sky                    []json.RawMessage
	Meshes                 []Mesh
	Materials              []Material
	Totals                 Totals
	CellSize               int
	root                   string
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
	if s.Version != 1 || s.CellSize <= 0 || s.Frame != 0 || (s.Blender != "" && s.Units != 1) {
		return nil, fmt.Errorf("unsupported scene version, frame, units or cell size")
	}
	if err := s.Camera.validate(); err != nil {
		return nil, err
	}
	// Earlier Blender exports unpacked the references without listing them.
	if s.Blender != "" && s.AssetSHA256 == nil && len(s.ReferenceImages) == 0 {
		names, err := os.ReadDir(filepath.Join(root, "JungleRuins"))
		if err != nil {
			return nil, err
		}
		for _, entry := range names {
			if ok, _ := filepath.Match("Render_*.png", entry.Name()); ok {
				s.ReferenceImages = append(s.ReferenceImages, "JungleRuins/"+entry.Name())
			}
		}
		s.Credits = "JungleRuins/credits_license.txt"
	}
	t := Totals{Cells: s.Totals.Cells, Prototypes: len(s.Meshes)}
	var offset int64
	for i, m := range s.Meshes {
		if m.Offset != offset || m.Corners < 0 || m.Triangles < 0 || (m.Corners == 0) != (m.Triangles == 0) || m.Placements <= 0 || len(m.UVLayers) > 8 {
			return nil, fmt.Errorf("invalid mesh %d (%s)", i, m.Name)
		}
		for axis := range m.Low {
			if m.Low[axis] > m.High[axis] {
				return nil, fmt.Errorf("inverted bounds in %s", m.Name)
			}
		}
		n, lastSlot := 0, -1
		for _, sec := range m.Sections {
			if sec.Slot <= lastSlot || sec.Triangles <= 0 || sec.Material < -1 || sec.Material >= len(s.Materials) {
				return nil, fmt.Errorf("invalid section in %s", m.Name)
			}
			lastSlot = sec.Slot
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
	if s.SourceSHA256 != "" {
		sha, err := hex.DecodeString(s.SourceSHA256)
		if err != nil || len(sha) != sha256.Size {
			return fmt.Errorf("invalid source digest")
		}
		marker, err := os.ReadFile(filepath.Join(s.root, "source.sha256"))
		if err != nil {
			return err
		}
		if string(marker) != s.SourceSHA256 {
			return fmt.Errorf("source digest does not match extraction marker")
		}
	}
	// Existing version-one datasets predate asset hashes. Still require every
	// referenced texture to exist, including images used by the world shader.
	assets := make(map[string]struct{})
	if s.AssetSHA256 != nil || s.Blender != "" {
		if s.Credits == "" || len(s.ReferenceImages) == 0 {
			return fmt.Errorf("missing credits or reference images")
		}
		assets[s.Credits] = struct{}{}
		for _, path := range s.ReferenceImages {
			assets[path] = struct{}{}
		}
	}
	addImages := func(nodes []json.RawMessage) error {
		for _, raw := range nodes {
			var node struct{ Path string }
			if err := json.Unmarshal(raw, &node); err != nil {
				return err
			}
			if node.Path != "" {
				assets[node.Path] = struct{}{}
			}
		}
		return nil
	}
	if err := addImages(s.Sky); err != nil {
		return err
	}
	for _, m := range s.Materials {
		if err := addImages(m.Nodes); err != nil {
			return err
		}
	}
	if s.AssetSHA256 != nil && len(s.AssetSHA256) != len(assets) {
		return fmt.Errorf("asset inventory has %d hashes for %d assets", len(s.AssetSHA256), len(assets))
	}
	linear := 0
	for name := range assets {
		if !filepath.IsLocal(name) {
			return fmt.Errorf("non-local asset path %q", name)
		}
		// Older exports allowed the caller to bake EXRs separately. New
		// manifests also identify the renderer's linear PNG sidecars.
		if s.LinearSHA256 != nil && strings.HasSuffix(name, ".exr") {
			png := path.Join("linear", strings.TrimSuffix(name, ".exr")+".png")
			if err := s.verifyFile(png, s.LinearSHA256[png]); err != nil {
				return err
			}
			linear++
		}
		if s.AssetSHA256 != nil {
			if err := s.verifyFile(name, s.AssetSHA256[name]); err != nil {
				return err
			}
		} else {
			info, err := os.Stat(filepath.Join(s.root, name))
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("invalid texture %s", name)
			}
		}
	}
	if len(s.LinearSHA256) != linear {
		return fmt.Errorf("linear inventory has %d hashes for %d assets", len(s.LinearSHA256), linear)
	}
	for _, name := range []string{"cells.bin", "instances.bin", "meshes.bin"} {
		if err := s.verifyFile(name, s.SHA256[name]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scene) verifyFile(name, digest string) error {
	f, err := os.Open(filepath.Join(s.root, name))
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if n == 0 || fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return fmt.Errorf("checksum failed for %s", name)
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
