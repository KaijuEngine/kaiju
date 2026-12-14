package jungle

import (
	"encoding/json"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// ParseTraversal requires all three components. Unmarshalling directly into
// fixed arrays would silently truncate or zero-fill a malformed camera track.
func (c Camera) ParseTraversal(src []byte) (Camera, error) {
	var raw []struct{ Eye, Forward, Up []*matrix.Float }
	if err := json.Unmarshal(src, &raw); err != nil {
		return Camera{}, err
	}
	poses := make([]Pose, len(raw))
	for i, r := range raw {
		p := &poses[i]
		dst := [...]*matrix.Vec3{&p.Eye, &p.Forward, &p.Up}
		for j, vector := range [...][]*matrix.Float{r.Eye, r.Forward, r.Up} {
			if len(vector) != 3 || vector[0] == nil || vector[1] == nil || vector[2] == nil {
				return Camera{}, fmt.Errorf("expected three coordinates each for Eye, Forward and Up at pose %d", i)
			}
			*dst[j] = matrix.Vec3{*vector[0], *vector[1], *vector[2]}
		}
	}
	return c.WithTraversal(poses)
}

// TraversalLeg describes a half-open interval [Start, End) of camera poses.
type TraversalLeg struct {
	Name       string
	Start, End int
}

// TraversalCapturePoses selects a fixed set of diagnostic readbacks on the
// built-in route. Keep the same readback schedule on both sides of a comparison,
// even when a candidate avoids a depth change seen in the control.
func TraversalCapturePoses(mode string) []int {
	switch mode {
	case "all":
		poses := make([]int, 144)
		for i := range poses {
			poses[i] = i
		}
		return poses
	case "1":
		return []int{1, 2, 6, 15, 39, 41, 52, 62, 79, 84, 137, 143}
	case "depth":
		// Include the initial flush, the original moving captures and every
		// depth translation recorded on the Phase 7H route.
		return []int{
			0, 1, 2, 6, 8, 10, 11, 12, 13, 14, 15, 16, 17, 18, 24, 26, 27, 28, 29, 30, 31,
			32, 37, 39, 41, 42, 47, 52, 57, 62, 67,
			72, 79, 84, 85, 89, 93, 95,
			96, 111, 126,
			136, 137, 143,
		}
	}
	return nil
}

// WithTraversal validates a custom camera track in Kaiju world coordinates.
// Keep the original projection and own the poses independently of the caller.
func (c Camera) WithTraversal(poses []Pose) (Camera, error) {
	if len(poses) == 0 || len(poses) > 4096 {
		return Camera{}, fmt.Errorf("expected 1 to 4096 traversal poses, got %d", len(poses))
	}
	for i, p := range poses {
		for _, v := range [...]matrix.Vec3{p.Eye, p.Forward, p.Up} {
			if v.IsNaN() || v.IsInf(0) {
				return Camera{}, fmt.Errorf("non-finite traversal pose %d", i)
			}
		}
		// The renderer constructs its view using Eye + Forward. Very large
		// finite coordinates can round this point back onto the eye.
		if p.Eye.Add(p.Forward) == p.Eye {
			return Camera{}, fmt.Errorf("unrepresentable look direction at pose %d", i)
		}
	}
	c.Path = poses
	if err := c.validate(); err != nil {
		return Camera{}, err
	}
	c.Path = slices.Clone(poses)
	return c, nil
}

// Traversal replaces the benchmark dolly with a deterministic Jungle Ruins
// stress track. Each leg starts with a hard cut. Positions are in meters in
// the exported Y-up scene, and the authored lens and clip range stay fixed.
func (c Camera) Traversal() (Camera, []TraversalLeg) {
	opening := c.Path[0]
	c.Path = make([]Pose, 0, 144)
	var legs []TraversalLeg
	leg := func(name string, count int, sample func(t matrix.Float) Pose) {
		start := len(c.Path)
		for i := range count {
			c.Path = append(c.Path, sample(matrix.Float(i)/matrix.Float(count-1)))
		}
		legs = append(legs, TraversalLeg{name, start, len(c.Path)})
	}
	track := func(name string, count int, from, to, target matrix.Vec3) {
		leg(name, count, func(t matrix.Float) Pose {
			eye := matrix.Vec3Lerp(from, to, t)
			forward := target.Subtract(eye).Normal()
			right := forward.Cross(matrix.Vec3Up()).Normal()
			return Pose{Eye: eye, Forward: forward, Up: right.Cross(forward)}
		})
	}
	leg("turn", 32, func(t matrix.Float) Pose {
		if t == 0 || t == 1 {
			return opening
		}
		angle := matrix.Deg2Rad(360 * t)
		s, cos := matrix.Sin(angle), matrix.Cos(angle)
		yaw := func(v matrix.Vec3) matrix.Vec3 {
			return matrix.Vec3{v.X()*cos + v.Z()*s, v.Y(), v.Z()*cos - v.X()*s}
		}
		return Pose{Eye: opening.Eye, Forward: yaw(opening.Forward), Up: yaw(opening.Up)}
	})
	// Cross the x=640 cell boundary over the palms east of the pyramid.
	pyramid := matrix.Vec3{543.7, 9.5, -809.77}
	track("canopy", 40, matrix.Vec3{650, 28, -753}, matrix.Vec3{629, 23, -765}, pyramid)
	// Pass just outside the leaf bounds of the RiverForest_03 crown rooted
	// at (584.66, 0.38, -771.03), looking into the two-sided leaves.
	track("foliage", 24, matrix.Vec3{580, 8.7, -767}, matrix.Vec3{585, 8, -768}, matrix.Vec3{583, 7.9, -771.4})
	track("aerial", 40, matrix.Vec3{715, 160, -724}, matrix.Vec3{709, 158, -728}, pyramid)
	// Revisit the exact original view after pressure on distant pages.
	leg("return", 8, func(matrix.Float) Pose { return opening })
	return c, legs
}
