// Package navigation provides ground and surface-water routing in world coordinates.
package navigation

import (
	"context"
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

const TileSize = 16
const cellSize float32 = 0.125
const cellHeight float32 = 0.03125
const meshVersion = 1
const (
	Solid uint8 = iota
	Walk
	Swim
)

type Profile struct {
	Name      string  `json:"name"`
	Radius    float32 `json:"radius"`
	Height    float32 `json:"height"`
	Step      float32 `json:"step"`
	Grade     float32 `json:"grade"`
	Speed     float32 `json:"speed"`
	SwimSpeed float32 `json:"swimSpeed,omitempty"`
}

func (p Profile) Validate() error {
	if p.Name == "" || len(p.Name) > 64 || !(p.Radius > 0 && p.Radius <= 4 && p.Height > 0 && p.Height <= 16 && p.Step >= 0 && p.Step <= p.Height && p.Grade > 0 && p.Grade <= 16 && p.Speed > 0 && p.Speed <= 128 && p.SwimSpeed >= 0 && p.SwimSpeed <= 128) {
		return fmt.Errorf("invalid navigation profile %q", p.Name)
	}
	return nil
}

type Face struct {
	Points [3]Position
	Area   uint8
	// Water faces carry the depth at each vertex. The baker clips swimming
	// surfaces against the same immersion threshold as the movement motor.
	Depth [3]float32
}
type Box struct {
	Center   Position `json:"center"`
	Rotation Position `json:"rotation"`
	Half     Position `json:"half"`
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func validPoint(v Position) bool {
	for _, x := range v {
		if !finite(x) || matrix.Abs(x) > 1e6 {
			return false
		}
	}
	return true
}
func (b Box) Valid() bool {
	return validPoint(b.Center) && validPoint(b.Rotation) && validPoint(b.Half) && b.Half[0] > 0 && b.Half[1] > 0 && b.Half[2] > 0
}

type bounds struct{ lo, hi Position }

func (b *bounds) add(p Position) {
	for i := range p {
		b.lo[i] = min(b.lo[i], p[i])
		b.hi[i] = max(b.hi[i], p[i])
	}
}

type orientedBox struct {
	Box
	axis   [3]Position
	bounds bounds
}

func (b Box) oriented() orientedBox {
	m := matrix.QuaternionFromEuler(ToVec3(b.Rotation)).ToMat4()
	o := orientedBox{Box: b}
	ext := Position{}
	for i := range 3 {
		unit := matrix.Vec3{}
		unit[i] = 1
		o.axis[i] = PositionFromVec3(m.TransformPoint(unit))
		for j := range 3 {
			ext[j] += matrix.Abs(o.axis[i][j]) * b.Half[i]
		}
	}
	o.bounds = bounds{b.Center.Subtract(ext), b.Center.Add(ext)}
	return o
}

// Intersect the swept upright character against the box planes inflated by
// the character's horizontal radius and vertical half-height.
func (b orientedBox) intersects(a, c Position, p Profile) bool {
	a[1] += p.Height * .5
	c[1] += p.Height * .5
	delta := c.Subtract(a)
	origin := a.Subtract(b.Center)
	enter, exit := float32(0), float32(1)
	for i, axis := range b.axis {
		extent := b.Half[i] + p.Radius*matrix.Sqrt(axis[0]*axis[0]+axis[2]*axis[2]) + p.Height*.5*matrix.Abs(axis[1])
		x, d := origin.Dot(axis), delta.Dot(axis)
		if matrix.Abs(d) < 1e-8 {
			if matrix.Abs(x) > extent {
				return false
			}
			continue
		}
		t, u := (-extent-x)/d, (extent-x)/d
		enter = max(enter, min(t, u))
		exit = min(exit, max(t, u))
		if enter > exit {
			return false
		}
	}
	return true
}

type Geometry struct {
	Faces []Face
	Cuts  []Box
	Links []Link
}
type GeometrySource interface{ NavigationGeometry() (Geometry, error) }
type Baker interface {
	Bake(context.Context, GeometrySource, []Profile, *Mesh) (*Mesh, error)
}
type Source Geometry

func (s Source) NavigationGeometry() (Geometry, error) { return Geometry(s), nil }

type TileCoord struct{ X, Z int32 }
type BakeGroup struct {
	Radius, Height, Step, Grade float32
	Tiles                       []BakedTile `json:"tiles"`
}
type BakedTile struct {
	TileCoord
	Fingerprint [32]byte
	Layers      []BakedLayer `json:"layers,omitempty"`
}
type BakedLayer struct {
	Origin, Limit Position
	Layer         int32
	DecodedBytes  uint32 `json:"decodedBytes,omitempty"`
	// Zlib-compressed height, area, connectivity and Detour polygon data.
	Digest [32]byte
	Data   []byte
}
type Mesh struct {
	SourceDigest [32]byte    `json:"sourceDigest"`
	Version      int         `json:"version"`
	Profiles     []Profile   `json:"profiles"`
	Groups       []BakeGroup `json:"groups"`
}

// Position and Vec2 keep Detour's float32 layout even with the F64 build tag.
type Position = matrix.Vec3T[float32]
type Vec2 = matrix.Vec2T[float32]

func PositionFromVec3(v matrix.Vec3) Position {
	return Position{float32(v[0]), float32(v[1]), float32(v[2])}
}

func ToVec3(v Position) matrix.Vec3 {
	return matrix.Vec3{matrix.Float(v[0]), matrix.Float(v[1]), matrix.Float(v[2])}
}

type RequestID uint64
type PathStatus string

const (
	Pending     PathStatus = "pending"
	Partial     PathStatus = "partial"
	Ready       PathStatus = "ready"
	Blocked     PathStatus = "blocked"
	Unreachable PathStatus = "unreachable"
	Arrived     PathStatus = "arrived"
)

var ErrUnavailable = errors.New("navigation unavailable")

type Route struct {
	Version uint64
	Status  PathStatus
	Points  []Position
	// Links lists the destination waypoint indices of off-mesh segments.
	Links []int `json:",omitempty"`
}
type Planner interface {
	Request(start, goal Position, profile string) (RequestID, error)
	Result(RequestID) Route
	Cancel(RequestID)
	Step(budget int)
}
type Silhouettes interface {
	SetSilhouette(id string, box Box, enabled bool) error
	RemoveSilhouette(id string)
}
type DebugSurface interface {
	VisitPolygons(profile string, lo, hi Position, visit func([]Position, uint8))
}
type CurrentSampler func(x, z float32) Vec2
type Steering interface {
	DesiredVelocity(position, target Position, profile Profile, current Vec2) Vec2
}
type SurfaceSteering struct{}

func (SurfaceSteering) DesiredVelocity(position, target Position, p Profile, current Vec2) Vec2 {
	d := Vec2{target[0] - position[0], target[2] - position[2]}
	if d.Length() < 1e-5 {
		return Vec2{}
	}
	d = d.Normal()
	if p.SwimSpeed <= 0 || current == (Vec2{}) {
		return d
	}
	side := Vec2{-d[1], d[0]}
	cross := float32(matrix.Clamp((current[0]*side[0]+current[1]*side[1])/p.SwimSpeed, -1, 1))
	return d.Scale(matrix.Sqrt(max(0, 1-cross*cross))).Subtract(side.Scale(cross))
}
