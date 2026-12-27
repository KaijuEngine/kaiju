package automation

import (
	"errors"
	"strconv"

	"kaijuengine.com/matrix"
)

func (t *terrainDraft) trace(d *Document, a Args) (Args, error) {
	opts := struct {
		Path                    string
		Layer, Operation, Water int
		Subpriority             *int
		Origins                 [][]matrix.Float
		Direction               []matrix.Float
		Limit                   matrix.Float
		FrontOnly               bool
		Channels                []string
	}{Direction: []matrix.Float{0, -1, 0}, Limit: matrix.FloatMax}
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	if len(opts.Direction) != 3 || len(opts.Origins) < 1 || len(opts.Origins) > 4096 {
		return nil, errors.New("use 1 to 4096 local XYZ origins and an XYZ direction")
	}
	origins := make([]matrix.Vec3, len(opts.Origins))
	for i, p := range opts.Origins {
		if len(p) != 3 {
			return nil, errors.New("each origin requires three coordinates")
		}
		origins[i] = matrix.Vec3(p)
	}
	s, err := t.read(d, opts.Path)
	if err != nil {
		return nil, err
	}
	m, err := s.MeshAt(opts.Layer, opts.Operation, opts.Subpriority)
	if err != nil {
		return nil, err
	}
	if opts.Water < 0 || opts.Water > len(m.Water) {
		return nil, errors.New("choose a visible, one-based water index")
	}
	if opts.Water > 0 {
		m = &m.Water[opts.Water-1].Mesh
	}
	projections, err := m.Project(origins, matrix.Vec3(opts.Direction), opts.Limit, opts.Channels, opts.FrontOnly)
	if err != nil {
		return nil, err
	}
	profile := s.Doc.BuildProfile()
	hits := make([]Args, len(projections))
	count := 0
	for i, h := range projections {
		if !h.Hit {
			hits[i] = Args{"hit": false}
			continue
		}
		count++
		hits[i] = Args{"hit": true, "face": h.Face, "section": h.Section, "indices": h.Indices, "distance": h.Distance, "barycentric": h.Barycentric, "position": h.Position, "normal": h.Normal, "vertexNormal": h.VertexNormal, "uv": h.UV, "color": h.Color, "weights": h.Weights}
		if opts.Water == 0 && opts.Layer == 0 {
			material, err := profile.CollisionSurface(m, h.Face)
			if err != nil {
				return nil, err
			}
			// Lua numbers cannot preserve all 64 bits of a user material ID.
			hits[i]["collisionSurface"] = strconv.FormatUint(material, 10)
		}
	}
	return Args{"hits": hits, "count": count, "revision": TerrainRevision(s)}, nil
}
