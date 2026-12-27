package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// BuildProfile captures output choices separately from the authored mesh.
// Loading copies the settings. Changing the active build never changes a saved profile.
type BuildProfile struct {
	Name                 string       `json:"name"`
	Material             string       `json:"material,omitempty"`
	Collision            bool         `json:"collision,omitempty"`
	SectionTriangleLimit int          `json:"sectionTriangleLimit,omitempty"`
	GridSize             matrix.Float `json:"gridSize,omitempty"`
	OutputChannels       string       `json:"outputChannels,omitempty"`
}

func (d *Document) BuildProfile() BuildProfile {
	return BuildProfile{Material: d.Material, Collision: d.Collision, SectionTriangleLimit: d.SectionTriangleLimit, GridSize: d.GridSize, OutputChannels: d.OutputChannels}
}

func (p BuildProfile) validate() error {
	if !validNumber(p.GridSize) || p.GridSize < 0 || p.GridSize > 1e9 || (p.GridSize > 0 && p.GridSize < .00001) {
		return errors.New("build grid must be zero or between 0.00001 and 1000000000")
	}
	if p.SectionTriangleLimit < 0 || p.SectionTriangleLimit > MaxTriangles {
		return errors.New("invalid profile triangle budget")
	}
	if strings.Count(p.OutputChannels, ",") > 3 {
		return errors.New("output channels take up to four comma-separated names for RGBA")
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
			p = d.Profiles[i]
			d.SectionTriangleLimit, d.Material, d.Collision = p.SectionTriangleLimit, p.Material, p.Collision
			d.GridSize, d.OutputChannels = p.GridSize, p.OutputChannels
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
	m.Weights = nil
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
