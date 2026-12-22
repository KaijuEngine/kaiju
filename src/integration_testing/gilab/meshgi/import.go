package meshgi

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"

	"kaijuengine.com/matrix"
)

// The engine's full glTF loader depends on platform file dialogs. Keep
// the standalone Android measurement tool limited to the static geometry
// subset needed here. No image decoding, animation or GPU dependencies.
type glbDocument struct {
	Scene  int
	Scenes []struct{ Nodes []int }
	Nodes  []struct {
		Name               string
		Mesh, Skin         *int
		Matrix             *matrix.Mat4
		Rotation           *matrix.Vec4
		Scale, Translation *matrix.Vec3
		Children           []int
	}
	Meshes []struct {
		Name       string
		Primitives []glbPrimitive
	}
	Materials []struct {
		PBRMetallicRoughness struct{ BaseColorFactor *matrix.Vec4 }
	}
	Accessors []struct {
		BufferView                       *int
		ByteOffset, Count, ComponentType int
		Type                             string
		Normalized                       bool
		Sparse                           json.RawMessage
	}
	BufferViews []struct{ Buffer, ByteOffset, ByteLength, ByteStride int }
	Buffers     []struct {
		ByteLength int
		URI        string
	}
	bin []byte
}

type glbPrimitive struct {
	Attributes              map[string]int
	Indices, Material, Mode *int
}

func glbChunk(buf []byte, kind string) ([]byte, []byte, error) {
	if len(buf) < 8 || string(buf[4:8]) != kind {
		return nil, nil, fmt.Errorf("meshgi: expected GLB chunk %q", kind)
	}
	n := int(binary.LittleEndian.Uint32(buf))
	if n < 0 || n > len(buf)-8 || n%4 != 0 {
		return nil, nil, errors.New("meshgi: invalid GLB chunk length")
	}
	return buf[8 : 8+n], buf[8+n:], nil
}

// LoadGLB reads a static GLB 2 scene with one embedded buffer and opaque,
// two-sided triangles. Textures are ignored. Material base color factors
// and normalized vertex colors are combined in linear RGB.
func LoadGLB(path string) ([]Instance, error) {
	buf, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseGLB(buf)
}

func parseGLB(buf []byte) ([]Instance, error) {
	if len(buf) < 12 || string(buf[:4]) != "glTF" || binary.LittleEndian.Uint32(buf[4:]) != 2 || int(binary.LittleEndian.Uint32(buf[8:])) != len(buf) {
		return nil, errors.New("meshgi: expected GLB 2")
	}
	meta, rest, err := glbChunk(buf[12:], "JSON")
	if err != nil {
		return nil, err
	}
	var g glbDocument
	if err = json.Unmarshal(meta, &g); err != nil {
		return nil, err
	}
	g.bin, _, err = glbChunk(rest, "BIN\x00")
	if err != nil {
		return nil, err
	}
	if len(g.Buffers) != 1 || g.Buffers[0].URI != "" || g.Buffers[0].ByteLength <= 0 || g.Buffers[0].ByteLength > len(g.bin) {
		return nil, errors.New("meshgi: expected single embedded buffer")
	}
	g.bin = g.bin[:g.Buffers[0].ByteLength]
	if g.Scene < 0 || g.Scene >= len(g.Scenes) {
		return nil, errors.New("meshgi: missing GLB scene")
	}
	var out []Instance
	loaded := make([][]*Mesh, len(g.Meshes))
	seen := make([]bool, len(g.Nodes))
	var walk func(int, matrix.Mat4) error
	walk = func(i int, parent matrix.Mat4) error {
		if i < 0 || i >= len(g.Nodes) || seen[i] {
			return fmt.Errorf("meshgi: invalid or repeated node %d", i)
		}
		seen[i] = true
		n := g.Nodes[i]
		if n.Skin != nil {
			return fmt.Errorf("meshgi: skinned node %d", i)
		}
		local := matrix.Mat4Identity()
		if n.Matrix != nil {
			local = *n.Matrix
		} else {
			if n.Rotation != nil {
				local = matrix.QuaternionFromXYZW(*n.Rotation).ToMat4()
			}
			if n.Scale != nil {
				local.Scale(*n.Scale)
			}
			if n.Translation != nil {
				local.SetTranslation(*n.Translation)
			}
		}
		world := matrix.Mat4Multiply(local, parent)
		if n.Mesh != nil {
			k := *n.Mesh
			if k < 0 || k >= len(g.Meshes) {
				return fmt.Errorf("meshgi: invalid mesh %d", k)
			}
			if loaded[k] == nil {
				for j, p := range g.Meshes[k].Primitives {
					m, err := g.decodePrimitive(p)
					if err != nil {
						return fmt.Errorf("meshgi: mesh %d primitive %d: %w", k, j, err)
					}
					m.Name = g.Meshes[k].Name
					if m.Name == "" {
						m.Name = n.Name
					}
					loaded[k] = append(loaded[k], m)
				}
			}
			for _, m := range loaded[k] {
				out = append(out, Instance{Mesh: m, Transform: world})
			}
		}
		for _, k := range n.Children {
			if err := walk(k, world); err != nil {
				return err
			}
		}
		return nil
	}
	for _, i := range g.Scenes[g.Scene].Nodes {
		if err := walk(i, matrix.Mat4Identity()); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("meshgi: no triangle meshes")
	}
	return out, nil
}

type glbStream struct {
	data                     []byte
	count, stride, component int
}

func (g *glbDocument) stream(id int, semantic string) (glbStream, error) {
	var r glbStream
	if id < 0 || id >= len(g.Accessors) {
		return r, fmt.Errorf("invalid %s accessor", semantic)
	}
	a := g.Accessors[id]
	if a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(g.BufferViews) || len(a.Sparse) != 0 {
		return r, fmt.Errorf("missing or sparse %s data", semantic)
	}
	v := g.BufferViews[*a.BufferView]
	if v.Buffer != 0 || v.ByteOffset < 0 || v.ByteLength <= 0 || v.ByteLength > len(g.bin)-v.ByteOffset || a.ByteOffset < 0 || a.ByteOffset >= v.ByteLength || a.Count <= 0 {
		return r, fmt.Errorf("invalid %s range", semantic)
	}
	r.data = g.bin[v.ByteOffset+a.ByteOffset : v.ByteOffset+v.ByteLength]
	r.count = a.Count
	r.component = map[int]int{5121: 1, 5123: 2, 5125: 4, 5126: 4}[a.ComponentType]
	width := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[a.Type]
	valid := width == 3 && a.ComponentType == 5126 && !a.Normalized
	switch semantic {
	case "indices":
		valid = width == 1 && a.ComponentType != 5126 && !a.Normalized
	case "COLOR_0":
		valid = (width == 3 || width == 4) && (a.ComponentType == 5126 && !a.Normalized || r.component <= 2 && a.Normalized)
	}
	if !valid || r.component == 0 {
		return r, fmt.Errorf("unsupported %s format", semantic)
	}
	size := width * r.component
	r.stride = v.ByteStride
	if r.stride == 0 {
		r.stride = size
	}
	if r.stride < size || len(r.data) < size || r.count-1 > (len(r.data)-size)/r.stride {
		return r, fmt.Errorf("truncated %s data", semantic)
	}
	return r, nil
}

func (s glbStream) read(i, j int) uint32 {
	p := s.data[i*s.stride+j*s.component:]
	switch s.component {
	case 1:
		return uint32(p[0])
	case 2:
		return uint32(binary.LittleEndian.Uint16(p))
	default:
		return binary.LittleEndian.Uint32(p)
	}
}

func (g *glbDocument) decodePrimitive(p glbPrimitive) (*Mesh, error) {
	if p.Mode != nil && *p.Mode != 4 {
		return nil, errors.New("expected triangles")
	}
	m := &Mesh{Albedo: matrix.Vec3One()}
	if p.Material != nil {
		k := *p.Material
		if k < 0 || k >= len(g.Materials) {
			return nil, fmt.Errorf("invalid material %d", k)
		}
		if base := g.Materials[k].PBRMetallicRoughness.BaseColorFactor; base != nil {
			m.Albedo = base.AsVec3()
		}
	}
	for _, key := range []string{"POSITION", "NORMAL", "COLOR_0"} {
		id, ok := p.Attributes[key]
		if !ok {
			if key == "POSITION" {
				return nil, errors.New("missing POSITION")
			}
			continue
		}
		s, err := g.stream(id, key)
		if err != nil {
			return nil, err
		}
		if key != "POSITION" && s.count != len(m.Positions) {
			return nil, errors.New("attribute count mismatch")
		}
		values := make([]matrix.Vec3, s.count)
		for i := range values {
			for k := range 3 {
				value := s.read(i, k)
				switch s.component {
				case 1:
					values[i][k] = matrix.Float(value) / 255
				case 2:
					values[i][k] = matrix.Float(value) / 65535
				case 4:
					values[i][k] = matrix.Float(math.Float32frombits(value))
				}
			}
			if values[i].IsNaN() || values[i].IsInf(0) {
				return nil, fmt.Errorf("non-finite %s", key)
			}
		}
		switch key {
		case "POSITION":
			m.Positions = values
		case "NORMAL":
			m.Normals = values
		case "COLOR_0":
			var sum matrix.Vec3
			for i := range values {
				values[i] = values[i].Multiply(m.Albedo)
				sum.AddAssign(values[i])
			}
			m.Colors = values
			m.Albedo = sum.Scale(1 / matrix.Float(len(values)))
		}
	}
	count := len(m.Positions)
	if p.Indices != nil {
		s, err := g.stream(*p.Indices, "indices")
		if err != nil {
			return nil, err
		}
		m.Indices = make([]uint32, s.count)
		for i := range m.Indices {
			m.Indices[i] = s.read(i, 0)
			if uint64(m.Indices[i]) >= uint64(len(m.Positions)) {
				return nil, errors.New("index outside positions")
			}
		}
		count = s.count
	}
	if count%3 != 0 {
		return nil, errors.New("incomplete triangle")
	}
	return m, nil
}
