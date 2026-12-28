package mesh_terrain

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

const maxPointBatch = 4096

// PointBounds preserves the original query, including empty space between
// the last vertex and the box edges. New vertices may appear there on replay.
type PointBounds struct {
	Min matrix.Vec3 `json:"min"`
	Max matrix.Vec3 `json:"max"`
}

func (b PointBounds) Valid() bool {
	return validVector(b.Min) && validVector(b.Max) && matrix.Vec3Min(b.Min, b.Max) == b.Min
}

// TerrainPoint retains a source position and vertex number because a mesh
// can contain multiple coincident vertices with different attributes.
type TerrainPoint struct {
	Vertex   int                     `json:"vertex"`
	Source   matrix.Vec3             `json:"source"`
	Position matrix.Vec3             `json:"position"`
	Normal   matrix.Vec3             `json:"normal,omitzero"`
	Weights  map[string]matrix.Float `json:"weights,omitempty"`
}

func clonePointWrites(rows []TerrainPoint) []TerrainPoint {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Weights = maps.Clone(out[i].Weights)
	}
	return out
}

// QueryPoints returns the complete inclusive 3D box, never a truncated prefix.
func (m *Mesh) QueryPoints(lo, hi matrix.Vec3, channels []string) ([]TerrainPoint, error) {
	if !(PointBounds{lo, hi}).Valid() {
		return nil, errors.New("choose finite ordered terrain point bounds")
	}
	if len(channels) > 128 {
		return nil, errors.New("choose at most 128 channels")
	}
	for i, c := range channels {
		if strings.TrimSpace(c) == "" || slices.Contains(channels[:i], c) {
			return nil, errors.New("choose distinct nonempty channel names")
		}
	}
	out := []TerrainPoint{}
	for i, p := range m.Positions {
		if p.X() < lo.X() || p.X() > hi.X() || p.Y() < lo.Y() || p.Y() > hi.Y() || p.Z() < lo.Z() || p.Z() > hi.Z() {
			continue
		}
		if len(out) == maxPointBatch {
			return nil, fmt.Errorf("select a smaller region of at most %d vertices", maxPointBatch)
		}
		row := TerrainPoint{Vertex: i + 1, Source: p, Position: p}
		if i < len(m.Normals) {
			row.Normal = m.Normals[i]
		}
		if len(channels) > 0 {
			row.Weights = make(map[string]matrix.Float, len(channels))
			for _, c := range channels {
				value := matrix.Float(0)
				if column := m.Weights[c]; i < len(column) {
					value = column[i]
				}
				row.Weights[c] = value
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func checkPointWrites(op Operation) error {
	if b := op.PointBounds; b != nil && !b.Valid() {
		return errors.New("choose finite ordered terrain point bounds")
	}
	if op.Tool != "pcgWrite" || len(op.PointWrites) == 0 || len(op.PointWrites) > maxPointBatch || op.Strength < 0 || op.Strength > 1 {
		return errors.New("PCG Write needs points and a strength in [0,1]")
	}
	last := 0
	for _, row := range op.PointWrites {
		if row.Vertex <= last || row.Vertex > MaxVertices || !validVector(row.Source) || !validVector(row.Position) || !validVector(row.Normal) {
			return errors.New("expected ordered, finite terrain points")
		}
		last = row.Vertex
		if b := op.PointBounds; b != nil && (matrix.Vec3Min(row.Source, b.Min) != b.Min || matrix.Vec3Max(row.Source, b.Max) != b.Max) {
			return errors.New("terrain source is outside the point bounds")
		}
		if len(row.Weights) > 128 {
			return errors.New("choose at most 128 weight channels")
		}
		for c, v := range row.Weights {
			if strings.TrimSpace(c) == "" || !validNumber(v) || v < 0 || v > 1 {
				return errors.New("expected named weights in [0,1]")
			}
		}
	}
	return nil
}

func applyPointWrites(m *Mesh, op Operation) error {
	for _, row := range op.PointWrites {
		i := row.Vertex - 1
		// Remeshing or moving the source can invalidate the association.
		// Leave unmatched samples dormant until their input returns.
		matched := i < len(m.Positions) && m.Positions[i] == row.Source
		if matched {
			m.Positions[i] = matrix.Vec3Lerp(row.Source, row.Position, op.Strength)
		}
		// Keep a zero-valued channel for downstream masks when every
		// sample has gone dormant.
		for c, v := range row.Weights {
			if m.Weights == nil {
				m.Weights = make(map[string][]matrix.Float)
			}
			if m.Weights[c] == nil {
				if len(m.Weights) >= 128 {
					return errors.New("too many weight channels")
				}
				m.Weights[c] = make([]matrix.Float, len(m.Positions))
			}
			if matched {
				m.Weights[c][i] = matrix.Lerp(m.Weights[c][i], v, op.Strength)
			}
		}
	}
	return nil
}

// WritePoints rechecks correspondence against the exclusive source checkpoint.
// A partial query cannot accidentally erase a previous complete write.
func (s *Session) WritePoints(layer, subpriority int, label string, lo, hi matrix.Vec3, rows []TerrainPoint) error {
	return s.WritePointsWithStrength(layer, subpriority, label, PointBounds{lo, hi}, rows, 1)
}

func (s *Session) WritePointsWithStrength(layer, subpriority int, label string, bounds PointBounds, rows []TerrainPoint, strength matrix.Float) error {
	if !validNumber(strength) || strength < 0 || strength > 1 {
		return errors.New("choose a point write strength in [0,1]")
	}
	m, err := s.MeshAt(layer, 0, &subpriority)
	if err != nil {
		return err
	}
	source, err := m.QueryPoints(bounds.Min, bounds.Max, nil)
	if err != nil {
		return err
	}
	if len(source) != len(rows) {
		return errors.New("expected all points from terrain.query")
	}
	for i, p := range source {
		if p.Vertex != rows[i].Vertex || p.Source != rows[i].Source {
			return fmt.Errorf("point %d no longer matches its terrain source", i+1)
		}
	}
	ops := []Operation{}
	if len(rows) > 0 {
		ops = append(ops, Operation{Tool: "pcgWrite", Strength: strength, PointWrites: rows, PointBounds: &bounds})
	}
	return s.ReplaceGenerated(layer, subpriority, label, ops)
}

// SpawnPoint describes a single patch, texture or mesh projection. Nil transforms
// inherit the shared projection settings.
type SpawnPoint struct {
	Position matrix.Vec3  `json:"position"`
	Rotation *matrix.Vec3 `json:"rotation,omitempty"`
	Scale    *matrix.Vec3 `json:"scale,omitempty"`
}

func (s *Session) SpawnPoints(layer, subpriority int, label string, op Operation, points []SpawnPoint) error {
	if op.Tool != "mesh" && op.Tool != "patch" && op.Tool != "texture" {
		return errors.New("select Patch, Texture or Mesh to spawn")
	}
	if len(points) == 0 {
		return s.ReplaceGenerated(layer, subpriority, label, nil)
	}
	if len(points) > maxPointBatch || op.Tool == "mesh" && !op.UsesInstanceCenters() && len(points) > 128 {
		return errors.New("spawn at most 4096 shared centers or 128 independent projections per call")
	}
	if len(op.Points) > 0 || len(op.PointWrites) > 0 || op.PCGGroup != "" {
		return errors.New("supply tool and points outside settings")
	}
	if op.Tool == "patch" || op.Tool == "texture" || op.UsesInstanceCenters() {
		if op.Tool == "texture" && !op.UsesInstanceCenters() {
			op.InstanceMode = op.Mode
		}
		op.Mode = "instances"
		for _, p := range points {
			if p.Rotation != nil || p.Scale != nil {
				return errors.New("use the shared transform for all instance centers")
			}
			op.Points = append(op.Points, p.Position)
		}
		return s.ReplaceGenerated(layer, subpriority, label, []Operation{op})
	}
	ops := make([]Operation, len(points))
	for i, p := range points {
		instance := op
		instance.Center = p.Position
		instance.Delta = op.Delta.Add(p.Position)
		if p.Rotation != nil {
			instance.Rotation = *p.Rotation
		}
		if p.Scale != nil {
			if p.Scale.X() == 0 || p.Scale.Y() == 0 || p.Scale.Z() == 0 {
				return errors.New("projection scale must be nonzero")
			}
			instance.Scale = *p.Scale
		}
		ops[i] = instance
	}
	return s.ReplaceGenerated(layer, subpriority, label, ops)
}

// ReplaceGenerated preserves hand edits and the source order of other groups.
// One generation produces at most one undo entry, including removal of a group.
func (s *Session) ReplaceGenerated(layer, subpriority int, label string, ops []Operation) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	if strings.TrimSpace(label) == "" {
		return errors.New("provide a stable terrain generator label")
	}
	plan := s.Doc.clone(false)
	refs := layerRefs(&plan)
	if layer < 1 || layer > len(refs) || refs[layer-1].locked || refs[layer-1].hidden {
		return errors.New("choose a visible unlocked terrain layer")
	}
	target := refs[layer-1].layer
	pool := existingSources(&s.Doc)
	replacements := make([]Operation, len(ops))
	for i, op := range ops {
		if op.Tool != "pcgWrite" && op.Tool != "patch" && op.Tool != "mesh" && op.Tool != "texture" {
			return errors.New("expected a point write, patch, texture or mesh projection")
		}
		op.PCGGroup, op.Subpriority, op.Label = label, subpriority, label
		if len(ops) > 1 {
			op.Label = fmt.Sprintf("%s %d", label, i+1)
		}
		op.Source = capture(&pool.meshes, op.Source, copyMesh, sameMesh)
		op.Raster = capture(&pool.rasters, op.Raster, copyRaster, sameRaster)
		replacements[i] = op.CloneSettings()
	}
	var out []Operation
	inserted := false
	for _, op := range target.Operations {
		if op.PCGGroup != label {
			out = append(out, op)
		} else if !inserted {
			out = append(out, replacements...)
			inserted = true
		}
	}
	if !inserted {
		if len(replacements) == 0 {
			return nil
		}
		out = append(out, replacements...)
	}
	if reflect.DeepEqual(out, target.Operations) {
		return nil
	}
	target.Operations = out
	return s.replace(plan, s.Active)
}
