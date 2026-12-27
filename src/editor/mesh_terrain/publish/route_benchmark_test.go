//go:build debug && editor

package publish

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/box3d"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// BenchmarkTerrainRoute exercises actual project publishing, Stage deserialization,
// distance-based drawing setup and ray queries. No render thread runs here.
// Run once per tier with -bench=BenchmarkTerrainRoute -benchtime=1x -run=^$.
func BenchmarkTerrainRoute(b *testing.B) {
	for _, tier := range []mt.BuildProfile{
		{Name: "High", StreamDistance: 2000},
		{Name: "Mid", StreamDistance: 1000},
		{Name: "Low", StreamDistance: 500},
	} {
		b.Run(tier.Name, func(b *testing.B) {
			for range b.N {
				verifyTerrainRoute(b, tier)
			}
		})
	}
}

// Replace the middle quad with the matching footprint of a true boolean
// tunnel. The strip along X=0 is level, so the expected floor is known to
// millimeter precision even where several output sections meet.
func routeDocument(b *testing.B, tier mt.BuildProfile) *mt.Session {
	const n = 257
	grid, err := mt.Grid(16000, 16000, n, n)
	if err != nil {
		b.Fatal(err)
	}
	for i, p := range grid.Positions {
		if matrix.Abs(p[0]) < 32 {
			p[0] = p[0] / matrix.Abs(p[0]) * 8
		}
		if matrix.Abs(p[2]) < 32 {
			p[2] = p[2] / matrix.Abs(p[2]) * 10
		}
		p[1] = matrix.Clamp((matrix.Abs(p[0])-100)/900, 0, 1) * (200 + 120*matrix.Sin(p[2]/370)*matrix.Cos(p[0]/490))
		grid.Positions[i] = p
	}
	center := (n * n / 2) * 6
	grid.Indices = slices.Delete(grid.Indices, center, center+6)
	s, err := mt.New("Valley", mt.Mesh{})
	if err != nil {
		b.Fatal(err)
	}
	tier.GridSize, tier.Collision, tier.Material = 1000, true, "cliff"
	tier.Apply(&s.Doc)
	for _, op := range []mt.Operation{
		{Tool: "box", Center: matrix.Vec3{0, 2, 0}, Size: matrix.Vec3{16, 8, 20}},
		{Tool: "boolean", Mode: "subtract", Center: matrix.Vec3{0, 2, 0}, Size: matrix.Vec3{6, 4, 24}},
		{Tool: "merge", Source: &grid},
	} {
		if err := s.Apply(op); err != nil {
			b.Fatal(err)
		}
	}
	return s
}

func verifyTerrainRoute(b *testing.B, tier mt.BuildProfile) {
	start := time.Now()
	root := newProject(b)
	d := openProject(b, root)
	graph, err := ms.FromPreset("vertex-toon")
	if err != nil {
		b.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{graph})
	if err != nil {
		b.Fatal(err)
	}
	if err = d.WriteStudio(b.Context(), "Content/Cliff.material", "cliff", "", raw); err != nil {
		b.Fatal(err)
	}
	s := routeDocument(b, tier)
	if err = s.Save(d.Files.Root, ""); err != nil {
		b.Fatal(err)
	}
	cookStart := time.Now()
	output, err := Publish(d, &s.Doc)
	if err != nil {
		b.Fatal(err)
	}
	publish := time.Since(cookStart)
	if output.Sections != 256 {
		b.Fatalf("got %d cells, want 256", output.Sections)
	}
	if err = d.Save(); err != nil {
		b.Fatal(err)
	}
	saved := openProject(b, root)
	b.Chdir(root)
	db, err := assets.NewDebugContentDatabase()
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("Route", nil, db)
	*host.MeshCache() = rendering.NewMeshCache(nil, db)
	*host.MaterialCache() = rendering.NewMaterialCache(nil, db)
	// A stand-in material lets the real Stage drawing path run without Vulkan.
	material := saved.Stage.Entities[0].Children[0].Material
	host.MaterialCache().AddMaterial(&rendering.Material{Id: material, Shader: rendering.NewShader(rendering.ShaderDataCompiled{Name: "basic"}), Textures: []*rendering.Texture{{Key: "solid"}}})
	host.Physics().Start()
	defer host.Physics().Destroy()
	loadStart := time.Now()
	loaded := saved.Stage.Load(host)
	load := time.Since(loadStart)
	sections := loaded.Roots[0].Children
	if len(sections) != 256 {
		b.Fatal("missing Stage sections", len(sections))
	}
	for _, e := range sections {
		if e.ShaderData() != nil {
			b.Fatal("drawing loaded before entering range")
		}
		if _, ok := host.Physics().FindEntity(e); !ok {
			b.Fatal("section lacks collision", e.Id())
		}
	}
	// Begin inside the first cell and allow initial admission to settle.
	const hz = 60
	const steps = 160 * hz
	eye := matrix.Vec3{.173, 1.75, -7999.9}
	host.PrimaryCamera().SetPosition(eye)
	warmup := 0
	for ; warmup < 64; warmup++ {
		host.OnFrameEnd.Execute()
		found := 0
		for _, e := range sections {
			if e.ShaderData() != nil {
				found++
			}
		}
		if found < (warmup+1)*4 {
			break
		}
	}
	startRoute := time.Now()
	times := make([]time.Duration, 0, steps)
	peak, totalLoaded, misses := 0, 0, 0
	var maxError matrix.Float
	for i := range steps {
		eye[2] = -7999.9 + matrix.Float(i)*100/hz
		host.PrimaryCamera().SetPosition(eye)
		tick := time.Now()
		host.OnFrameEnd.Execute()
		times = append(times, time.Since(tick))
		hit := box3d.WorldCastRayClosest(host.Physics().World(), engine.PhysicsVector(eye), box3d.Vec3{Y: -3}, box3d.DefaultQueryFilter())
		entry, ok := host.Physics().FindHit(hit)
		if !ok {
			b.Fatalf("floor collision missing at sample %d z=%g", i, eye[2])
		}
		maxError = max(maxError, matrix.Abs(matrix.Float(hit.Point.Y)))
		if draw := entry.Entity.ShaderData(); draw == nil || !draw.IsInView() {
			misses++
		}
		active := 0
		totalLoaded = 0
		for _, e := range sections {
			if draw := e.ShaderData(); draw != nil {
				totalLoaded++
				if draw.IsInView() {
					active++
				}
			}
		}
		peak = max(peak, active)
	}
	route := time.Since(startRoute)
	slices.Sort(times)
	if misses != 0 || totalLoaded >= len(sections) || peak >= totalLoaded || maxError > .001 {
		b.Fatalf("misses=%d loaded=%d peak=%d floor error=%g", misses, totalLoaded, peak, maxError)
	}
	count := verifyRouteTunnel(b, host, output.Assets, sections)
	b.Logf("tier=%s triangles=%d cells=%d VG=%d publish=%s load=%s warmup=%d samples=%d peakActive=%d loaded=%d misses=%d maxFloorError=%gm admissionCPU p50=%s p99=%s max=%s routeWall=%s total=%s",
		tier.Name, len(s.Mesh.Indices)/3, output.Sections, count, publish, load, warmup+1, steps, peak, totalLoaded, misses, maxError, times[len(times)/2], times[len(times)*99/100], times[len(times)-1], route, time.Since(start))
}

func verifyRouteTunnel(b *testing.B, host *engine.Host, ids []string, sections []*engine.Entity) int {
	var source nav.Source
	var parts []mt.Mesh
	for index, id := range ids {
		product, err := km.ReadMesh(id, host)
		if err != nil {
			b.Fatal(err)
		}
		h := product.VirtualizedGeometry
		if h == nil {
			b.Fatal("missing VG hierarchy", id)
		}
		m := mt.Mesh{Positions: make([]matrix.Vec3, len(product.Verts))}
		world := sections[index].Transform.WorldMatrix()
		for i, v := range product.Verts {
			m.Positions[i] = world.TransformPoint(v.Position)
		}
		all := func(int) bool { return true }
		h.Cut(make([]bool, len(h.Groups)), all, all, func(int) {}, func(i, j int) {
			c := h.Groups[i].Clusters[j]
			m.Indices = append(m.Indices, h.Indices[c.First:c.First+c.Count]...)
		})
		// Only bake the tunnel footprint. Baking the entire landscape at
		// pedestrian voxel resolution is outside this verifier.
		for i := 0; i < len(m.Indices); i += 3 {
			a, c, d := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
			if max(a.Abs().LongestAxisValue(), c.Abs().LongestAxisValue(), d.Abs().LongestAxisValue()) > 10.01 {
				continue
			}
			face := nav.Face{Points: [3]nav.Position{nav.PositionFromVec3(a), nav.PositionFromVec3(c), nav.PositionFromVec3(d)}, Area: nav.Solid}
			if c.Subtract(a).Cross(d.Subtract(a)).Y() > 0 {
				face.Area = nav.Walk
			}
			source.Faces = append(source.Faces, face)
		}
		parts = append(parts, m)
	}
	for _, probe := range []struct {
		origin, delta matrix.Vec3
		want          matrix.Float
	}{
		{matrix.Vec3{.173, 1.75, .25}, matrix.Vec3{0, -3, 0}, 1.75},
		{matrix.Vec3{.173, 1.75, .25}, matrix.Vec3{0, 4, 0}, 2.25},
		{matrix.Vec3{.173, 9, .25}, matrix.Vec3{0, -6, 0}, 3},
		{matrix.Vec3{.173, 1.75, -12}, matrix.Vec3{0, 0, 24}, -1},
	} {
		d := probe.delta.Length()
		vg := tunnelDistance(geometry.Ray{Origin: probe.origin, Direction: probe.delta.Normal()}, d, parts)
		ray := box3d.WorldCastRayClosest(host.Physics().World(), engine.PhysicsVector(probe.origin), engine.PhysicsVector(probe.delta), box3d.DefaultQueryFilter())
		hit := matrix.Float(-1)
		if ray.Hit {
			hit = matrix.Float(ray.Fraction) * d
		}
		if matrix.Abs(hit-probe.want) > .001 || matrix.Abs(vg-probe.want) > .001 {
			b.Fatalf("tunnel probe %+v VG=%g collision=%g", probe, vg, hit)
		}
	}
	profile := nav.Profile{Name: "walker", Radius: .25, Height: 1.8, Step: .3, Grade: 1, Speed: 4}
	baked, err := (nav.TerrainBaker{}).Bake(b.Context(), source, []nav.Profile{profile}, nil)
	if err != nil {
		b.Fatal(err)
	}
	world, err := nav.Open(baked, nil)
	if err != nil {
		b.Fatal(err)
	}
	for _, y := range []float32{0, 6} {
		a, z := nav.Position{.173, y, -8}, nav.Position{.173, y, 8}
		if !world.ConstrainStep(profile.Name, a, z) {
			b.Fatalf("no clear navigation corridor at height %g", y)
		}
	}
	if world.ConstrainStep(profile.Name, nav.Position{.173, 0, .25}, nav.Position{.173, 6, .25}) {
		b.Fatal("navigation leaked through tunnel roof")
	}
	return len(parts)
}
