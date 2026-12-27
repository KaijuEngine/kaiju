package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// HLODLevel groups the previous level's meshes and reduces their detail.
type HLODLevel struct {
	CellSize   matrix.Float `json:"cellSize"`
	Distance   matrix.Float `json:"distance"`
	EdgeLength matrix.Float `json:"edgeLength"`
}

const MaxHLODLevels = 4

// BuildProfile captures output choices separately from the authored mesh.
// Loading copies the settings. Changing the active build never changes a saved profile.
type BuildProfile struct {
	RuntimeVirtualTexture     string       `json:"runtimeVirtualTexture,omitempty"`
	AdditionalVirtualTextures [3]string    `json:"additionalVirtualTextures,omitzero"`
	CollisionSurfaces         string       `json:"collisionSurfaces,omitempty"`
	StreamDistance            matrix.Float `json:"streamDistance,omitempty"`
	HLODDistance              matrix.Float `json:"hlodDistance,omitempty"`
	HLODCellSize              matrix.Float `json:"hlodCellSize,omitempty"`
	HLODEdgeLength            matrix.Float `json:"hlodEdgeLength,omitempty"`
	HLODLevels                []HLODLevel  `json:"hlodLevels,omitempty"`
	Name                      string       `json:"name"`
	Material                  string       `json:"material,omitempty"`
	Collision                 bool         `json:"collision,omitempty"`
	SectionTriangleLimit      int          `json:"sectionTriangleLimit,omitempty"`
	GridSize                  matrix.Float `json:"gridSize,omitempty"`
	OutputChannels            string       `json:"outputChannels,omitempty"`
	TextureChannels           string       `json:"textureChannels,omitempty"`
	ChannelTexelWidth         matrix.Float `json:"channelTexelWidth,omitempty"`
}

func (d *Document) BuildProfile() BuildProfile {
	return BuildProfile{AdditionalVirtualTextures: d.AdditionalVirtualTextures, RuntimeVirtualTexture: d.RuntimeVirtualTexture, Material: d.Material, Collision: d.Collision, SectionTriangleLimit: d.SectionTriangleLimit, GridSize: d.GridSize, OutputChannels: d.OutputChannels,
		TextureChannels: d.TextureChannels, ChannelTexelWidth: d.ChannelTexelWidth, CollisionSurfaces: d.CollisionSurfaces, StreamDistance: d.StreamDistance,
		HLODDistance: d.HLODDistance, HLODCellSize: d.HLODCellSize, HLODEdgeLength: d.HLODEdgeLength, HLODLevels: slices.Clone(d.HLODLevels)}
}

func (p BuildProfile) clone() BuildProfile {
	p.HLODLevels = slices.Clone(p.HLODLevels)
	return p
}

// AllHLODLevels includes the original level-one fields and resolves the
// automatic first cell size. Without a grid, zero groups by section.
func (p BuildProfile) AllHLODLevels() []HLODLevel {
	if p.HLODDistance == 0 {
		return nil
	}
	first := HLODLevel{CellSize: p.HLODCellSize, Distance: p.HLODDistance, EdgeLength: p.HLODEdgeLength}
	if first.CellSize == 0 {
		first.CellSize = 2 * p.GridSize
	}
	return append([]HLODLevel{first}, p.HLODLevels...)
}

// Apply loads output options without changing the source or saved profiles.
func (p BuildProfile) Apply(d *Document) {
	d.RuntimeVirtualTexture = p.RuntimeVirtualTexture
	d.AdditionalVirtualTextures = p.AdditionalVirtualTextures
	d.CollisionSurfaces, d.StreamDistance = p.CollisionSurfaces, p.StreamDistance
	d.HLODDistance, d.HLODCellSize, d.HLODEdgeLength = p.HLODDistance, p.HLODCellSize, p.HLODEdgeLength
	d.HLODLevels = slices.Clone(p.HLODLevels)
	d.SectionTriangleLimit, d.Material, d.Collision = p.SectionTriangleLimit, p.Material, p.Collision
	d.GridSize, d.OutputChannels = p.GridSize, p.OutputChannels
	d.TextureChannels, d.ChannelTexelWidth = p.TextureChannels, p.ChannelTexelWidth
}

// ChannelNames is the material slot order. Do not sort by the channels that
// happen to be present on a section. Absent channels must read as zero.
func (p BuildProfile) ChannelNames() []string {
	if p.TextureChannels == "" {
		return nil
	}
	names := strings.Split(p.TextureChannels, ",")
	for i := range names {
		names[i] = strings.TrimSpace(names[i])
	}
	return names
}

func (p BuildProfile) RVTTargets() [4]string {
	return [4]string{p.RuntimeVirtualTexture, p.AdditionalVirtualTextures[0], p.AdditionalVirtualTextures[1], p.AdditionalVirtualTextures[2]}
}

func validateRVTTargets(ids [4]string) error {
	for i, id := range ids {
		if id != "" && (len(id) > 256 || strings.ContainsAny(id, ",@") || ids[0] == "" || slices.Contains(ids[:i], id)) {
			return errors.New("select a primary runtime virtual texture and unique additional RVT assets")
		}
	}
	return nil
}

func (p BuildProfile) validate() error {
	if err := validateRVTTargets(p.RVTTargets()); err != nil {
		return err
	}
	if !validNumber(p.StreamDistance) || p.StreamDistance < 0 {
		return errors.New("stream distance must be finite and non-negative")
	}
	if !validNumber(p.HLODDistance) || p.HLODDistance < 0 || !validNumber(p.HLODCellSize) || p.HLODCellSize < 0 ||
		!validNumber(p.HLODEdgeLength) || p.HLODEdgeLength < 0 {
		return errors.New("HLOD distance, cell size and edge length must be finite and non-negative")
	}
	if p.StreamDistance > 0 && p.HLODDistance >= p.StreamDistance {
		return errors.New("set HLOD distance below stream distance or set stream distance to zero")
	}
	if !validNumber(p.GridSize) || p.GridSize < 0 || p.GridSize > 1e9 || (p.GridSize > 0 && p.GridSize < .00001) {
		return errors.New("build grid must be zero or between 0.00001 and 1000000000")
	}
	if len(p.HLODLevels) >= MaxHLODLevels {
		return fmt.Errorf("at most %d HLOD levels are supported including level 1", MaxHLODLevels)
	}
	if len(p.HLODLevels) > 0 {
		if p.HLODDistance == 0 {
			return errors.New("set HLOD distance above zero before adding more levels")
		}
		levels := p.AllHLODLevels()
		for i, level := range levels[1:] {
			if !validNumber(level.Distance) || level.Distance <= levels[i].Distance || (p.StreamDistance > 0 && level.Distance >= p.StreamDistance) {
				return fmt.Errorf("HLOD level %d distance must exceed level %d and stay below any stream distance", i+2, i+1)
			}
			if !validNumber(level.CellSize) || level.CellSize <= levels[i].CellSize {
				return fmt.Errorf("HLOD level %d cell size must exceed %g", i+2, levels[i].CellSize)
			}
			if !validNumber(level.EdgeLength) || level.EdgeLength <= 0 {
				return fmt.Errorf("HLOD level %d needs a positive edge length", i+2)
			}
		}
	}
	if p.SectionTriangleLimit < 0 || p.SectionTriangleLimit > MaxTriangles {
		return errors.New("invalid profile triangle budget")
	}
	if strings.Count(p.OutputChannels, ",") > 3 {
		return errors.New("output channels take up to four comma-separated names for RGBA")
	}
	if _, err := p.MeshSurfaces(); err != nil {
		return err
	}
	if !validNumber(p.ChannelTexelWidth) || p.ChannelTexelWidth < 0 {
		return errors.New("channel texel width must be non-negative")
	}
	if strings.Count(p.TextureChannels, ",") >= 24 {
		return errors.New("terrain weight textures support up to 24 channels")
	}
	names := p.ChannelNames()
	for i, name := range names {
		if name == "" || len(name) > 128 || slices.Contains(names[:i], name) {
			return fmt.Errorf("expected unique nonempty texture channel names up to 128 bytes, got %q", name)
		}
	}
	return nil
}
func (d *Document) checkBuildProfiles() error {
	if len(d.Profiles) > 64 {
		return errors.New("at most 64 terrain build profiles are supported")
	}
	for i, p := range d.Profiles {
		if strings.TrimSpace(p.Name) != p.Name || p.Name == "" || len(p.Name) > 128 {
			return errors.New("give the build profile a name up to 128 bytes")
		}
		for _, other := range d.Profiles[:i] {
			if strings.EqualFold(p.Name, other.Name) {
				return fmt.Errorf("duplicate build profile %q", p.Name)
			}
		}
		if err := p.validate(); err != nil {
			return fmt.Errorf("profile %q: %w", p.Name, err)
		}
	}
	return d.BuildProfile().validate()
}

func (s *Session) EditBuildProfile(action, name string) error {
	name = strings.TrimSpace(name)
	return s.Edit(func(d *Document) error {
		i := slices.IndexFunc(d.Profiles, func(p BuildProfile) bool { return strings.EqualFold(p.Name, name) })
		if i < 0 && action != "add" {
			return fmt.Errorf("unknown build profile %q", name)
		}
		p := d.BuildProfile()
		p.Name = name
		switch action {
		case "add":
			d.Profiles = append(d.Profiles, p)
		case "update":
			d.Profiles[i] = p
		case "load":
			d.Profiles[i].Apply(d)
		case "delete":
			d.Profiles = slices.Delete(d.Profiles, i, i+1)
		default:
			return errors.New("choose add, load, update or delete for a build profile")
		}
		return nil
	})
}

// Prepare applies output-only changes on a copy before cooking virtual
// geometry. Faces are assigned to cells by centroid so edges stay exactly
// coincident, with authored section IDs preserved on each first cell.
func (p BuildProfile) Prepare(m Mesh) (Mesh, error) {
	m, err := p.PrepareColors(m)
	if err != nil {
		return Mesh{}, err
	}
	if p.TextureChannels == "" {
		m.Weights = nil
	}
	return p.partition(m)
}

// PrepareColors shares compiled vertex colors with the shaded preview.
// Diagnostic views and the editable source retain their original colors.
func (p BuildProfile) PrepareColors(m Mesh) (Mesh, error) {
	if err := p.validate(); err != nil {
		return Mesh{}, err
	}
	if p.OutputChannels != "" {
		m.Colors = slices.Clone(m.Colors)
		if len(m.Colors) == 0 {
			m.Colors = make([]matrix.Color, len(m.Positions))
			for i := range m.Colors {
				m.Colors[i] = matrix.ColorWhite()
			}
		}
		for k, raw := range strings.Split(p.OutputChannels, ",") {
			channel := strings.TrimSpace(raw)
			if channel == "" {
				continue
			}
			weights, ok := m.Weights[channel]
			if !ok || len(weights) != len(m.Colors) {
				return Mesh{}, fmt.Errorf("missing build weight channel %q", channel)
			}
			for i, w := range weights {
				m.Colors[i][k] = float32(matrix.Clamp(w, 0, 1))
			}
		}
	}
	return m, nil
}

func (p BuildProfile) partition(m Mesh) (Mesh, error) {
	if p.GridSize == 0 || len(m.Indices) == 0 {
		return m, nil
	}
	original := m.Sections
	m.Sections = make([]int, len(m.Indices)/3)
	used := make(map[int]bool)
	for _, id := range original {
		used[id] = true
	}
	if len(original) == 0 {
		used[0] = true
	}
	type cell struct {
		section int
		x, z    matrix.Float
	}
	cells := make(map[cell]int)
	seen := make(map[int]bool)
	next := 0
	for i := range m.Sections {
		id := 0
		if len(original) > 0 {
			id = original[i]
		}
		t := m.Indices[i*3 : i*3+3]
		c := m.Positions[t[0]].Add(m.Positions[t[1]]).Add(m.Positions[t[2]]).Shrink(3 * p.GridSize)
		if !validVector(c) {
			return Mesh{}, errors.New("coordinates too large for the build grid")
		}
		key := cell{id, matrix.Floor(c[0]), matrix.Floor(c[2])}
		assigned, ok := cells[key]
		if !ok {
			if len(cells) >= MaxSections {
				return Mesh{}, fmt.Errorf("build grid exceeds %d sections, increase cell size", MaxSections)
			}
			assigned = id
			if seen[id] {
				for used[next] {
					next++
				}
				assigned = next
				used[next] = true
			}
			seen[id] = true
			cells[key] = assigned
		}
		m.Sections[i] = assigned
	}
	return m, nil
}
