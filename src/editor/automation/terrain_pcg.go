package automation

import (
	"errors"
	"fmt"
	"maps"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func terrainPointQuery(b *batch, a Args) (any, error) {
	var opts struct {
		Path        string
		Layer       int
		Subpriority *int
		Min, Max    matrix.Vec3
		Channels    []string
	}
	if err := validateTerrainVectors(Args{"center": a["min"], "size": a["max"]}); err != nil {
		return nil, fmt.Errorf("terrain.query bounds: %w", err)
	}
	if err := materialDecode(a, &opts); err != nil {
		return nil, err
	}
	s, err := b.terrain.read(b.doc, opts.Path)
	if err != nil {
		return nil, err
	}
	m, err := s.MeshAt(opts.Layer, 0, opts.Subpriority)
	if err != nil {
		return nil, err
	}
	rows, err := m.QueryPoints(opts.Min, opts.Max, opts.Channels)
	if err != nil {
		return nil, err
	}
	result := Args{"revision": TerrainRevision(s), "layer": opts.Layer, "min": opts.Min, "max": opts.Max, "points": rows}
	if opts.Subpriority != nil {
		result["subpriority"] = *opts.Subpriority
	}
	return result, nil
}

func terrainGenerate(b *batch, s *mt.Session, name string, a Args) (any, error) {
	if a["layer"] == nil || a["subpriority"] == nil || a["points"] == nil {
		return nil, errors.New("supply layer, subpriority and points")
	}
	// Lua represents a table with no numeric keys as an object. Only the
	// empty table is also a valid empty point array.
	if empty, ok := a["points"].(Args); ok && len(empty) == 0 {
		a = maps.Clone(a)
		a["points"] = []any{}
	}
	if name == "terrain.spawn" {
		if err := spawnTerrainModifiers(b, s, a); err != nil {
			return nil, err
		}
	} else {
		var opts struct {
			Revision, Label    string
			Layer, Subpriority int
			Min, Max           matrix.Vec3
			Points             []mt.TerrainPoint
			Strength           *matrix.Float
		}
		if err := validateTerrainVectors(Args{"center": a["min"], "size": a["max"]}); err != nil {
			return nil, fmt.Errorf("terrain.write bounds: %w", err)
		}
		rows, _ := a["points"].([]any)
		for i, raw := range rows {
			row, _ := raw.(Args)
			if err := validateTerrainVectors(Args{"center": row["source"], "position": row["position"]}); err != nil {
				return nil, fmt.Errorf("terrain point %d: %w", i+1, err)
			}
		}
		if err := materialDecode(a, &opts); err != nil {
			return nil, err
		}
		strength := matrix.Float(1)
		if opts.Strength != nil {
			strength = *opts.Strength
		}
		if err := s.WritePointsWithStrength(opts.Layer, opts.Subpriority, opts.Label, mt.PointBounds{Min: opts.Min, Max: opts.Max}, opts.Points, strength); err != nil {
			return nil, err
		}
	}
	return terrainSummary(s), nil
}

func spawnTerrainModifiers(b *batch, s *mt.Session, a Args) error {
	var opts struct {
		Revision, Label, Tool string
		Layer, Subpriority    int
		Settings              Args
		Points                []mt.SpawnPoint
	}
	rows, _ := a["points"].([]any)
	for i, raw := range rows {
		row, _ := raw.(Args)
		if row["position"] == nil || validateTerrainVectors(row) != nil {
			return fmt.Errorf("provide a valid position and transform at point %d", i+1)
		}
	}
	if err := materialDecode(a, &opts); err != nil {
		return err
	}
	if opts.Tool != "mesh" && opts.Tool != "patch" && opts.Tool != "texture" {
		return errors.New("spawn accepts patch, texture or mesh")
	}
	if len(opts.Points) == 0 {
		return s.SpawnPoints(opts.Layer, opts.Subpriority, opts.Label, mt.Operation{Tool: opts.Tool}, nil)
	}
	op, err := decodeTerrainTool(b.doc, opts.Settings, mt.DefaultOperation(opts.Tool))
	if err != nil {
		return err
	}
	if op.Tool != opts.Tool {
		return errors.New("choose the same spawn tool in settings")
	}
	return s.SpawnPoints(opts.Layer, opts.Subpriority, opts.Label, op, opts.Points)
}
