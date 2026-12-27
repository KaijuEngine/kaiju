// Package mesh_terrain edits indexed triangle meshes by replaying a stack
// of layers. Sources in operations are immutable snapshots.
package mesh_terrain

import "kaijuengine.com/matrix"

type Mesh struct {
	Positions    []matrix.Vec3             `json:"positions"`
	Indices      []uint32                  `json:"indices"`
	Normals      []matrix.Vec3             `json:"normals,omitempty"`
	NormalGroups []uint32                  `json:"normalGroups,omitempty"` // matching nonzero groups share normals at coincident positions
	UVs          []matrix.Vec2             `json:"uvs,omitempty"`
	Colors       []matrix.Color            `json:"colors,omitempty"`
	Weights      map[string][]matrix.Float `json:"weights,omitempty"`
	Sections     []int                     `json:"sections,omitempty"` // one per face, nil for a single section
	Pivot        matrix.Vec3               `json:"pivot,omitzero"`
}

type Raster struct {
	Width  int            `json:"width"`
	Height int            `json:"height"`
	Values []matrix.Float `json:"values"`
}

type Operation struct {
	Tool         string        `json:"tool"`
	Label        string        `json:"label,omitempty"`
	Hidden       bool          `json:"hidden,omitempty"`
	Center       matrix.Vec3   `json:"center,omitzero"`
	Normal       matrix.Vec3   `json:"normal,omitzero"`
	Delta        matrix.Vec3   `json:"delta,omitzero"`
	Size         matrix.Vec3   `json:"size,omitzero"`
	Rotation     matrix.Vec3   `json:"rotation,omitzero"`
	Scale        matrix.Vec3   `json:"scale,omitzero"`
	Radius       matrix.Float  `json:"radius,omitempty"`
	Strength     matrix.Float  `json:"strength,omitempty"`
	Falloff      matrix.Float  `json:"falloff,omitempty"`
	Value        matrix.Float  `json:"value,omitempty"`
	Frequency    matrix.Float  `json:"frequency,omitempty"`
	Seed         int           `json:"seed,omitempty"`
	Iterations   int           `json:"iterations,omitempty"`
	Segments     int           `json:"segments,omitempty"`
	SegmentsX    int           `json:"segmentsX,omitempty"`
	SegmentsZ    int           `json:"segmentsZ,omitempty"`
	Section      int           `json:"section,omitempty"`
	OtherSection int           `json:"otherSection,omitempty"`
	SectionsX    int           `json:"sectionsX,omitempty"`
	SectionsY    int           `json:"sectionsY,omitempty"`
	SectionsZ    int           `json:"sectionsZ,omitempty"`
	MaxTriangles int           `json:"maxTriangles,omitempty"`
	Mode         string        `json:"mode,omitempty"`
	Cutter       string        `json:"cutter,omitempty"` // built-in Boolean shape when Source is nil
	Mask         string        `json:"mask,omitempty"`
	Channel      string        `json:"channel,omitempty"`
	Color        matrix.Color  `json:"color,omitzero"`
	Points       []matrix.Vec3 `json:"points,omitempty"`
	Raster       *Raster       `json:"raster,omitempty"`
	Source       *Mesh         `json:"source,omitempty"`
	Brush        BrushOptions  `json:"brush,omitzero"`
}

type Layer struct {
	Blend      string       `json:"blend,omitempty"`
	InvertMask bool         `json:"invertMask,omitempty"`
	Name       string       `json:"name"`
	Hidden     bool         `json:"hidden,omitempty"`
	Locked     bool         `json:"locked,omitempty"`
	Opacity    matrix.Float `json:"opacity"`
	Mask       string       `json:"mask,omitempty"`
	Operations []Operation  `json:"operations,omitempty"`
	Children   []Layer      `json:"children,omitempty"`
}

type Document struct {
	ID        string    `json:"id"`
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	Material  string    `json:"material,omitempty"`
	Collision bool      `json:"collision,omitempty"`
	Base      Mesh      `json:"base"`
	Layers    []Layer   `json:"layers"`
	Foliage   []Foliage `json:"foliage,omitempty"`
}

type Session struct {
	Doc        Document
	Mesh       Mesh
	Placements []Placement
	Active     int // depth-first layer index
	Revision   uint64
	Dirty      bool
	Path       string
	history    history
	saved      [32]byte
}
