// Package navdebug turns a navigation snapshot into world-space primitives.
// Call Visit and Renderer.Update on the owner thread of the simulation.
package navdebug

import (
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/matrix"
)

type Options struct {
	Visible      bool    `json:"visible"`
	XRay         bool    `json:"xRay"`
	Profile      string  `json:"profile"`
	Walk         bool    `json:"walk"`
	Swim         bool    `json:"swim"`
	Edges        bool    `json:"edges"`
	Tiles        bool    `json:"tiles"`
	Regions      bool    `json:"regions"`
	Portals      bool    `json:"portals"`
	Cuts         bool    `json:"cuts"`
	Silhouettes  bool    `json:"silhouettes"`
	Dirty        bool    `json:"dirty"`
	Paths        bool    `json:"paths"`
	Agents       bool    `json:"agents"`
	Clearance    bool    `json:"clearance"`
	Avoidance    bool    `json:"avoidance"`
	Nodes        bool    `json:"nodes"`
	Heightfield  bool    `json:"heightfield"`
	Compact      bool    `json:"compact"`
	Contours     bool    `json:"contours"`
	Detail       bool    `json:"detail"`
	TileCache    bool    `json:"tileCache"`
	BVTree       bool    `json:"bvTree"`
	Connectivity bool    `json:"connectivity"`
	Sectors      bool    `json:"sectors"`
	MinY         float32 `json:"minY"`
	MaxY         float32 `json:"maxY"`
}

func DefaultOptions() Options {
	return Options{Visible: true, Walk: true, Swim: true, Edges: true, Cuts: true, Silhouettes: true, Dirty: true, Paths: true, Agents: true}
}

type Frame struct {
	Options     Options
	Runtime     nav.Runtime
	Search      nav.Runtime // optional isolated path probe
	World       *agents.World
	Cuts        []nav.Box
	Links       []nav.Link
	Agents      []agents.Agent
	Silhouettes []agents.Silhouette
	Source      *nav.Source
	Probe       *nav.Route
	Routes      []nav.BakedPath
	Start, Goal *nav.Position
	SectorSize  int
	Sectors     []worldstream.Coord
}

// Primitive is a filled triangle or, with positive Width, a line from A to B
// of the requested pixel width. All points use world coordinates.
type Primitive struct {
	A, B, C nav.Position
	Color   matrix.Color
	Width   float32
}
