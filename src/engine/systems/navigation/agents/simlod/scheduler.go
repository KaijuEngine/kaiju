// Package simlod schedules periodic work on a game's authoritative fixed clock.
package simlod

import (
	"math"

	nav "kaijuengine.com/engine/systems/navigation"
)

// NearestXZSquared measures horizontal distance to the observers in one world.
// Games with vertical or nonspatial priorities can supply their own metric to Step.
func NearestXZSquared(position nav.Position, observers []nav.Position) float32 {
	nearest := float32(math.MaxFloat32)
	for _, p := range observers {
		x, z := p[0]-position[0], p[2]-position[2]
		nearest = min(nearest, x*x+z*z)
	}
	return nearest
}

type Tier uint8

const (
	Sleeping Tier = iota
	Near
	Medium
	Far
)

// Each boundary uses separate inward and outward radii to prevent oscillation.
type Boundary struct{ Enter, Leave float32 }

// Policy defines horizontal or game-selected distance bands in world units.
// Set increasing enter radii, leave radii at least as large as their enter
// radii, and fixed-tick intervals increasing from near (one) to far.
type Policy struct {
	Near, Medium                Boundary
	MediumInterval, FarInterval uint8
}

func (p Policy) Interval(t Tier) uint8 {
	switch t {
	case Medium:
		return max(1, p.MediumInterval)
	case Far:
		return max(1, p.FarInterval)
	default:
		return 1
	}
}

// State is all the per-actor history needed to reproduce the schedule.
type State struct {
	Tier    Tier
	Pending uint8
}

// Offset hashes an actor's stable ID once at registration, identically on all peers.
func Offset(id string) uint32 {
	h := uint32(2166136261)
	for i := range len(id) {
		h = (h ^ uint32(id[i])) * 16777619
	}
	return h
}

// Step returns elapsed eligible ticks on a due tick, or zero between updates.
// The caller owns the area clock and chooses its distance metric and observers.
func (p Policy) Step(s *State, tick uint64, offset uint32, distanceSquared float32, eligible, fullRate bool) uint8 {
	if !eligible {
		*s = State{}
		return 0
	}
	previous := s.Tier
	near, medium := p.Near.Enter, p.Medium.Enter
	if previous == Near {
		near = p.Near.Leave
	}
	if previous == Near || previous == Medium {
		medium = p.Medium.Leave
	}
	switch {
	case fullRate || distanceSquared <= near*near:
		s.Tier = Near
	case distanceSquared <= medium*medium:
		s.Tier = Medium
	default:
		s.Tier = Far
	}
	interval := p.Interval(s.Tier)
	elapsed := s.Pending + 1
	if previous == Sleeping || s.Tier < previous || elapsed >= interval || (tick+uint64(offset))%uint64(interval) == 0 {
		s.Pending = 0
		return elapsed
	}
	s.Pending = elapsed
	return 0
}
