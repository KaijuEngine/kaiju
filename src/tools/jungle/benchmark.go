package jungle

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

// OpenBenchmark checks the authored Jungle Ruins 1.0.1b workload before any
// CPU or GPU benchmark. Open remains available for other camera paths and
// fixtures. Verify additionally hashes all assets outside the timed loop.
func OpenBenchmark(root string) (*Scene, error) {
	s, err := Open(root)
	if err != nil {
		return nil, err
	}
	// The viewport-only dependency graph loses most of the scatter. Pin the
	// census independently of the exporter and the generated manifest.
	want := Totals{Instances: 8653286, Prototypes: 342, Triangles: 15756794, Expanded: 1105655509989, Cells: 87909}
	if s.Totals != want || len(s.Materials) != 317 || s.CellSize != 32 ||
		!strings.HasPrefix(s.Blender, "5.3.") || s.SourceSHA256 != "f6b44e81af0515161eb9e2a5cf6f7c24bb82beda439fb8e82c4e5ad479881bee" {
		return nil, fmt.Errorf("unexpected Jungle Ruins dataset %+v from Blender %q, archive %q", s.Totals, s.Blender, s.SourceSHA256)
	}
	for _, m := range s.Meshes {
		for _, section := range m.Sections {
			if section.Material < 0 {
				return nil, fmt.Errorf("missing material on %s slot %d", m.Name, section.Slot)
			}
		}
	}
	if err := s.Camera.validateBenchmarkPath(); err != nil {
		return nil, err
	}
	if _, err := s.SunDirection(); err != nil {
		return nil, err
	}
	return s, nil
}

// A repeated opening pose can otherwise pass both visibility checks and
// report a misleadingly cheap moving-camera interval.
func (c Camera) validateBenchmarkPath() error {
	if c.Projection == nil || c.Width != 1920 || c.Height != 1080 || c.Lens != 50 ||
		matrix.Abs(c.Near-.1) > 1e-6 || c.Far != 1000 || matrix.Abs(c.VerticalFOV-22.895193) > 1e-4 || len(c.Path) != 120 {
		return fmt.Errorf("expected the authored Jungle Ruins camera and 120 poses")
	}
	eye := matrix.Vec3{572.5, 1.385, -766.5}
	forward := matrix.Vec3{-.62588316, -.011344384, -.77983433}
	up := matrix.Vec3{-.007100716, .99993563, -.008847309}
	right := forward.Cross(up)
	for i, pose := range c.Path {
		angle := 2 * math.Pi * matrix.Float(i) / matrix.Float(len(c.Path))
		target := eye.Add(right.Scale(2 * matrix.Sin(angle))).Add(forward.Scale(1 - matrix.Cos(angle)))
		if pose.Eye.Distance(target) > .0002 || pose.Forward.Distance(forward) > 1e-5 || pose.Up.Distance(up) > 1e-5 {
			return fmt.Errorf("unexpected Jungle Ruins camera pose %d", i)
		}
	}
	return nil
}

// SunDirection returns the direction of incoming sunlight in Kaiju's Y-up
// coordinates. The file contains three sky textures. Follow the active world
// output instead of relying on their order or Blender-assigned names.
func (s *Scene) SunDirection() (matrix.Vec3, error) {
	type worldNode struct {
		materialNode
		SkyType   string        `json:"sky_type"`
		SunDisc   bool          `json:"sun_disc"`
		Elevation *matrix.Float `json:"sun_elevation"`
		Rotation  *matrix.Float `json:"sun_rotation"`
	}
	nodes := make(map[string]worldNode, len(s.Sky))
	var output worldNode
	for _, raw := range s.Sky {
		var n worldNode
		if err := json.Unmarshal(raw, &n); err != nil {
			return matrix.Vec3{}, err
		}
		if _, ok := nodes[n.Name]; ok || n.Name == "" {
			return matrix.Vec3{}, fmt.Errorf("invalid world node name %q", n.Name)
		}
		nodes[n.Name] = n
		if n.Type == "OUTPUT_WORLD" && n.Active {
			output = n
		}
	}
	link := func(n worldNode, socket, port string) worldNode {
		var edge struct{ Node, Output string }
		if json.Unmarshal(n.Inputs[socket], &edge) != nil || edge.Output != port {
			return worldNode{}
		}
		return nodes[edge.Node]
	}
	bg := link(output, "Surface", "Background")
	sky := link(bg, "Color", "Color")
	if bg.Type != "BACKGROUND" || sky.Type != "TEX_SKY" || sky.SkyType != "SINGLE_SCATTERING" ||
		!sky.SunDisc || sky.Elevation == nil || sky.Rotation == nil {
		return matrix.Vec3{}, fmt.Errorf("expected an active single-scattering sky with a sun disc")
	}
	// Blender's azimuth starts at +Y toward +X. Transform (x,y,z) to
	// (x,z,-y) and negate the vector pointing at the sun.
	el, az := *sky.Elevation, *sky.Rotation
	r := matrix.Cos(el)
	return matrix.Vec3{-r * matrix.Sin(az), -matrix.Sin(el), r * matrix.Cos(az)}, nil
}
