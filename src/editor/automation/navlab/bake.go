package navlab

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/editor/project/navcook"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
)

type geometry struct {
	Floor      []float32
	Faces      json.RawMessage
	Cuts       []nav.Box
	Links      []nav.Link
	Profiles   []nav.Profile
	Current    nav.Vec2
	SectorSize int
	Sectors    []coord
}

type bake struct {
	stageID           string
	input             *navcook.Input
	mesh              *nav.Mesh
	graph             *nav.RegionGraph
	size              int
	water             []nav.Face
	current           nav.Vec2
	resident, scratch int64
	tiles, layers     int
}

func (s *Simulation) build(ctx context.Context, o options) (*Simulation, error) {
	if o.SectorSize < 1 || o.SectorSize%nav.TileSize != 0 {
		return nil, fmt.Errorf("sectorSize must be a positive multiple of %d", nav.TileSize)
	}
	if len(o.Profiles) == 0 {
		o.Profiles = []nav.Profile{{Name: "human", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2, SwimSpeed: 1.4}}
	}
	asset := &bake{size: o.SectorSize, current: o.Current}
	src := nav.Source{Cuts: o.Cuts, Links: o.Links}
	if v := o.Floor; v != nil {
		if !(v[0] < v[2] && v[1] < v[3]) {
			return nil, fmt.Errorf("invalid floor bounds")
		}
		a, b, c, d := nav.Position{v[0], v[4], v[1]}, nav.Position{v[2], v[4], v[1]}, nav.Position{v[2], v[4], v[3]}, nav.Position{v[0], v[4], v[3]}
		src.Faces = []nav.Face{{Area: nav.Walk, Points: [3]nav.Position{a, c, b}}, {Area: nav.Walk, Points: [3]nav.Position{a, d, c}}}
	}
	if len(o.Faces) > 0 {
		var faces []struct {
			Points [][]float32
			Depth  []float32
			Area   string
		}
		if err := json.Unmarshal(o.Faces, &faces); err != nil {
			return nil, err
		}
		for i, f := range faces {
			if len(f.Points) != 3 {
				return nil, fmt.Errorf("face %d requires three points", i)
			}
			var face nav.Face
			for j, p := range f.Points {
				if len(p) != 3 {
					return nil, fmt.Errorf("face %d requires 3D points", i)
				}
				face.Points[j] = nav.Position(p)
			}
			switch f.Area {
			case "walk", "":
				face.Area = nav.Walk
			case "solid":
				face.Area = nav.Solid
			case "swim":
				if len(f.Depth) != 3 {
					return nil, fmt.Errorf("swim face %d requires three depths", i)
				}
				face.Area, face.Depth = nav.Swim, [3]float32(f.Depth)
				asset.water = append(asset.water, face)
			default:
				return nil, fmt.Errorf("unknown area %q", f.Area)
			}
			src.Faces = append(src.Faces, face)
		}
	}
	if len(src.Faces) == 0 {
		return nil, fmt.Errorf("supply floor or faces to bake")
	}
	// Bound the expanded raster workload as well as the serialized input. One
	// triangle can cover a million tiles despite fitting in one line of Lua.
	var work float64
	for _, f := range src.Faces {
		a, b, c := f.Points[0], f.Points[1], f.Points[2]
		size := func(i int) float64 { return float64(max(a[i], b[i], c[i])-min(a[i], b[i], c[i]))/nav.TileSize + 2 }
		work += size(0) * size(2)
	}
	if work*float64(len(o.Profiles)) > 100000 {
		return nil, fmt.Errorf("navigation bake exceeds session geometry budget")
	}
	var previous *nav.Mesh
	if s.bake != nil {
		previous = s.mesh
	}
	mesh, err := (nav.TerrainBaker{}).Bake(ctx, src, o.Profiles, previous)
	if err != nil {
		return nil, err
	}
	if len(o.Links) > 0 {
		r, err := nav.Open(mesh, nil)
		if err != nil {
			return nil, err
		}
		if err = r.ValidateLinks(o.Links); err != nil {
			return nil, err
		}
	}
	return asset.install(mesh, o.Sectors)
}

func (asset *bake) install(mesh *nav.Mesh, sectors []coord) (*Simulation, error) {
	var err error
	asset.mesh = mesh
	asset.resident, asset.scratch, err = mesh.ContentCost()
	if err != nil {
		return nil, err
	}
	for _, g := range mesh.Groups {
		asset.tiles += len(g.Tiles)
		for _, t := range g.Tiles {
			asset.layers += len(t.Layers)
		}
	}
	return asset.open(sectors)
}

func (b *bake) local(sectors []coord) (*nav.WorldMesh, error) {
	mesh := b.mesh
	if sectors != nil {
		mesh = mesh.Detail(b.graph, sectors)
	}
	var flow nav.CurrentSampler
	if b.input != nil {
		flow = b.input.Water.Flow
	} else if b.current != (nav.Vec2{}) {
		flow = func(x, z float32) nav.Vec2 { return b.current }
	}
	return nav.Open(mesh, flow)
}

// Reopening a bake never mutates the graph referenced by the previous session.
func (b bake) open(sectors []coord) (*Simulation, error) {
	if sectors != nil && b.graph == nil {
		g, err := nav.CookRegionGraph(b.mesh, b.size)
		if err != nil {
			return nil, err
		}
		b.graph = g
	}
	local, err := b.local(sectors)
	if err != nil {
		return nil, err
	}
	var runtime nav.Runtime = local
	if sectors != nil {
		runtime = nav.OpenStream(local, b.graph, sectors)
	}
	var opts agents.Options
	if b.input != nil {
		opts.Water = b.input.Water.Sample
	} else if len(b.water) > 0 {
		opts.Water = b.sample
	}
	w, err := agents.New(runtime, opts)
	if err != nil {
		return nil, err
	}
	s := &Simulation{bake: &b, sectors: sectors, world: w, ids: ids{map[nav.RequestID]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}}
	if b.input != nil {
		if err := s.bindStage(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Sample the same water triangles used for the bake, interpolating surface
// elevation and depth so sloping shorelines also work for the movement motor.
func (b *bake) sample(x, z float32) (agents.Water, bool) {
	for _, f := range b.water {
		p := f.Points[0]
		a, c := f.Points[1].Subtract(p), f.Points[2].Subtract(p)
		d := a[0]*c[2] - a[2]*c[0]
		if d == 0 {
			continue
		}
		u, v := ((x-p[0])*c[2]-(z-p[2])*c[0])/d, ((z-p[2])*a[0]-(x-p[0])*a[2])/d
		if u < 0 || v < 0 || u+v > 1 {
			continue
		}
		y := p[1] + u*a[1] + v*c[1]
		depth := (1-u-v)*f.Depth[0] + u*f.Depth[1] + v*f.Depth[2]
		return agents.Water{Surface: y, Bed: y - depth, Current: b.current}, true
	}
	return agents.Water{}, false
}

func (s *Simulation) summary() args {
	if s.world == nil {
		return args{"open": false}
	}
	w := s.world.Runtime()
	r := args{"open": true, "sourceDigest": fmt.Sprintf("%x", s.mesh.SourceDigest), "profiles": s.mesh.Profiles, "tiles": s.tiles, "layers": s.layers,
		"groups": len(s.mesh.Groups), "residentBytes": s.resident, "scratchBytes": s.scratch, "runtimeBytes": w.(interface{ ContentBytes() int64 }).ContentBytes(),
		"revision": s.detail().Revision, "pendingLayers": s.detail().PendingLayers(), "checkpoint": s.saved != nil,
		"requests": slices.Sorted(maps.Keys(s.requests)), "agents": slices.Sorted(maps.Keys(s.movers)), "silhouettes": slices.Sorted(maps.Keys(s.boxes)),
		"owners": slices.Sorted(maps.Keys(s.owners)), "walkways": w.(nav.WaterWalkways).WaterWalkways(), "sectorSize": s.size, "streaming": s.sectors != nil}
	if stream, ok := w.(*nav.StreamRuntime); ok {
		r["sectors"] = s.sectors
		r["needed"] = stream.NearbyDetail(func(k coord) bool { return slices.Contains(s.sectors, k) })
	}
	if s.input != nil {
		r["stage"], r["defaultProfile"] = s.stageID, s.input.DefaultProfile
	}
	return r
}

func areaName(area uint8) string {
	switch area {
	case nav.Walk:
		return "walk"
	case nav.Swim:
		return "swim"
	}
	return "solid"
}

func (s *Simulation) page(key string, o options) (args, error) {
	rows := []any{}
	total := 0
	take := func() bool { total++; return total > o.Offset && len(rows) < o.Limit }
	switch key {
	case "polygons":
		for i := range o.Min {
			if o.Min[i] > o.Max[i] {
				return nil, fmt.Errorf("invalid polygon bounds")
			}
		}
		s.world.Runtime().VisitPolygons(o.Profile, o.Min, o.Max, func(poly []nav.Position, area uint8) {
			if take() {
				rows = append(rows, args{"points": slices.Clone(poly), "area": areaName(area)})
			}
		})
	case "regions":
		if s.sectors == nil {
			return nil, fmt.Errorf("pass sectors to navigation.open or navigation.bake first")
		}
		for _, region := range s.graph.Profiles[o.Profile] {
			if take() {
				rows = append(rows, region)
			}
		}
	case "tiles":
		for i, g := range s.mesh.Groups {
			for _, tile := range g.Tiles {
				if take() {
					resident := s.sectors == nil || slices.Contains(s.sectors, s.graph.Sector(nav.Position{float32(tile.X) * nav.TileSize, 0, float32(tile.Z) * nav.TileSize}))
					rows = append(rows, args{"group": i, "x": tile.X, "z": tile.Z, "layers": len(tile.Layers), "resident": resident, "fingerprint": fmt.Sprintf("%x", tile.Fingerprint)})
				}
			}
		}
	}
	return args{key: rows, "total": total, "offset": o.Offset}, nil
}
