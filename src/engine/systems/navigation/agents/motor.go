package agents

import (
	"slices"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
)

type nearbyAgent struct {
	nav.Neighbor
	shape  nav.Profile
	motion *motion
}

func agentBin(v nav.Position) [2]int {
	return [2]int{int(matrix.Floor(v[0] / 4)), int(matrix.Floor(v[2] / 4))}
}
func (w *World) advanceAgent(entry *nearbyAgent, dt float32, ticks uint8) {
	a := entry.motion
	a.steering = SteeringSample{}
	n := w
	if a.Status == nav.Arrived {
		return
	}
	r := n.mesh.Result(a.Request)
	if r.Version != a.Version && a.Velocity == (nav.Position{}) && (a.Status == nav.Pending || a.Status == nav.Blocked) {
		// A newly opened route cannot spend time the motor spent waiting.
		ticks = 1
	}
	a.Status = r.Status
	pos, p := entry.Position, entry.shape
	if len(r.Points) < 2 {
		if r.Status == nav.Ready && len(r.Points) == 1 && pos.Subtract(r.Points[0]).Length() <= max(p.Step+.05, p.Radius) {
			a.Status = nav.Arrived
		}
		a.Velocity = nav.Position{}
		return
	}
	if a.Version != r.Version || a.Waypoint < 1 || a.Waypoint >= len(r.Points) {
		a.Version = r.Version
		best := float32(1e30)
		a.Waypoint = 1
		for j := 1; j < len(r.Points); j++ {
			base := r.Points[j-1]
			d := r.Points[j].Subtract(base)
			t := max(0, min(1, pos.Subtract(base).Dot(d)/max(1e-8, d.Dot(d))))
			offset := base.Add(d.Scale(t)).Subtract(pos)
			dist := offset.Dot(offset)
			if dist < best {
				best = dist
				a.Waypoint = j
			}
		}
		if best > max(p.Radius*2, .5)*max(p.Radius*2, .5) {
			next, err := n.mesh.Request(pos, a.Goal, a.Profile)
			if err == nil {
				n.mesh.Cancel(a.Request)
				a.Request = next
				a.Version = 0
				a.Status = nav.Pending
			}
			return
		}
	}
	w.followRoute(entry, r, dt, ticks)
}

func (w *World) followRoute(entry *nearbyAgent, r nav.Route, dt float32, ticks uint8) {
	a, p, pos := entry.motion, entry.shape, entry.Position

	tolerance := max(.025, min(.1, p.Radius*.35))
	remaining := dt * float32(ticks)
	var bias, desired, facing nav.Position
	var swim, waterSegment bool
	var speed float32
	lastWaypoint := -1
	first := true
	for remaining > 1e-6 {
		target := r.Points[a.Waypoint]
		dir := target.Subtract(pos)
		// Explicit links can cross gaps or change floor. Follow their 3D
		// segment without projecting onto the terrain underneath it.
		if slices.Contains(r.Links, a.Waypoint) {
			length := dir.Length()
			if length <= .001 {
				if a.Waypoint == len(r.Points)-1 {
					if r.Status == nav.Ready {
						a.Status = nav.Arrived
					}
					a.Velocity = nav.Position{}
					break
				}
				a.Waypoint++
				continue
			}
			step := min(1, p.Speed*remaining/length)
			next := pos.Add(dir.Scale(step))
			if !w.active(next) || !w.mesh.SegmentClear(a.Profile, pos, next) {
				a.Status, a.Velocity = nav.Blocked, nav.Position{}
				break
			}
			a.Velocity = next.Subtract(pos).Scale(1 / remaining)
			facing, pos = a.Velocity, next
			break
		}
		dir[1] = 0
		distance := dir.Length()
		if distance <= tolerance {
			if a.Waypoint == len(r.Points)-1 {
				if r.Status == nav.Ready {
					a.Status = nav.Arrived
				}
				a.Velocity = nav.Position{}
				break
			}
			// Turning before the corner can take the next step outside the corridor.
			next := r.Points[a.Waypoint+1].Subtract(pos)
			next[1] = 0
			probe := pos.Add(next.Scale(min(1, (p.Radius+.1)/max(.001, next.Length()))))
			if distance <= .001 || w.canNavigate(a.Profile, pos, probe) {
				a.Waypoint++
				continue
			}
		}
		if lastWaypoint != a.Waypoint || waterSegment {
			swim, speed, desired = w.agentSteering(pos, target, p)
			if root, ok := w.speed[a.ID]; ok && !swim && speed > 0 {
				desired, speed = desired.Scale(root/speed), root
			}
			lastWaypoint = a.Waypoint
		}
		v := desired.Add(bias)
		if first {
			v = w.avoidNeighbors(entry, desired, speed)
			bias = v.Subtract(desired)
			first = false
		}
		length := v.Length()
		if limit := max(speed, desired.Length()); length > limit && length > 0 {
			v = v.Scale(limit / length)
			length = limit
		}
		if length < .001 {
			a.Status, a.Velocity = nav.Blocked, nav.Position{}
			break
		}
		// A grant can span several waypoints. Never sweep beyond the next one.
		span := min(remaining, distance/length)
		if ticks > 1 {
			span = min(span, .5/length)
			end := pos.Add(v.Scale(span))
			waterSegment = w.options.Water != nil && (w.options.IntersectsWater == nil || w.options.IntersectsWater(pos, end))
			if waterSegment {
				span = min(span, dt)
			}
		}
		delta := v.Scale(span)
		// Detour's tile seam fallback only accepts short steps. Retry the
		// approach to an obstruction at the normal motor resolution.
		if !w.canNavigate(a.Profile, pos, pos.Add(delta)) {
			span = min(span, min(dt, .1/length))
			delta = v.Scale(span)
			if !w.canNavigate(a.Profile, pos, pos.Add(delta)) {
				a.Status, a.Velocity = nav.Blocked, nav.Position{}
				break
			}
		}
		motorTime := span
		if ticks == 1 {
			motorTime = dt
		}
		moved, blocked := w.walkAgent(entry, pos, delta, motorTime, speed, swim)
		a.Velocity = moved.Subtract(pos).Scale(1 / motorTime)
		if a.Velocity.Length() < .001 {
			a.Status, a.Velocity = nav.Blocked, nav.Position{}
			break
		}
		facing = a.Velocity
		pos = moved
		if blocked || ticks == 1 {
			break
		}
		remaining -= span
	}
	if pos == entry.Position {
		return
	}
	a.Position = pos
	// A point in the middle of a link has no supporting polygon. Replan
	// from its departure until we land, even if another cut rebuilds the
	// tile mid-crossing. advanceAgent resumes at the closest route segment.
	anchor := pos
	if slices.Contains(r.Links, a.Waypoint) && pos.Subtract(r.Points[a.Waypoint]).Length() > .001 {
		anchor = r.Points[a.Waypoint-1]
	}
	w.mesh.SetPosition(a.Request, anchor)
	a.Yaw = matrix.Atan2(facing[0], facing[2]) * float32(matrix.RadToDegVal)
	if w.options.Moved != nil {
		w.options.Moved(a.Agent)
	}
}

func (w *World) agentSteering(pos, target nav.Position, p nav.Profile) (bool, float32, nav.Position) {
	speed := p.Speed
	flow := nav.Vec2{}
	column, wet := w.sampleWater(pos[0], pos[2])
	swim := p.SwimSpeed > 0 && wet && column.Surface-column.Bed >= .73*p.Height && pos[1] < column.Surface-.55*p.Height && pos[1]+p.Height >= column.Bed
	if swim {
		speed = p.SwimSpeed
		flow = column.Current
	}
	steering := w.options.Steering.DesiredVelocity(pos, target, p, flow).Scale(speed).Add(flow)
	return swim, speed, nav.Position{steering[0], 0, steering[1]}
}

func (w *World) avoidNeighbors(entry *nearbyAgent, desired nav.Position, speed float32) nav.Position {
	n, p, pos, a := w, entry.shape, entry.Position, entry.motion
	neighbors := n.neighbors[:0]
	radius := p.Radius + n.maxRadius + 1
	lo, hi := agentBin(nav.Position{pos[0] - radius, 0, pos[2] - radius}), agentBin(nav.Position{pos[0] + radius, 0, pos[2] + radius})
	var distances [16]float32
	farthest := 0
	for z := lo[1]; z <= hi[1]; z++ {
		for x := lo[0]; x <= hi[0]; x++ {
			for _, idx := range n.bins[[2]int{x, z}] {
				other := &n.frame[idx]
				if w.options.Neighbor != nil && !w.options.Neighbor(a.ID, other.motion.ID) {
					continue
				}
				if other == entry {
					continue
				}
				d := other.Position.Subtract(pos)
				limit := p.Radius + other.Radius + 1
				d2 := d[0]*d[0] + d[2]*d[2]
				if d2 >= limit*limit || pos[1]+p.Height <= other.Position[1] || other.Position[1]+other.shape.Height <= pos[1] {
					continue
				}
				if len(neighbors) < len(distances) {
					k := len(neighbors)
					distances[k] = d2
					if d2 > distances[farthest] {
						farthest = k
					}
					neighbors = append(neighbors, other.Neighbor)
				} else if d2 < distances[farthest] {
					neighbors[farthest] = other.Neighbor
					distances[farthest] = d2
					for j, v := range distances {
						if v > distances[farthest] {
							farthest = j
						}
					}
				}
			}
		}
	}
	n.neighbors = neighbors
	v := w.options.Avoidance.Velocity(pos, a.Velocity, desired, p.Radius, max(speed, desired.Length()), neighbors)
	a.steering = SteeringSample{Desired: desired, Avoided: v, Neighbors: len(neighbors)}
	return v
}

func (w *World) canNavigate(profile string, from, to nav.Position) bool {
	return w.active(to) && w.mesh.ConstrainStep(profile, from, to)
}

func (w *World) walkAgent(entry *nearbyAgent, pos, delta nav.Position, dt, speed float32, swim bool) (nav.Position, bool) {
	n, p := w, entry.shape
	if w.options.Collision == nil || w.options.UseCollision != nil && !w.options.UseCollision(entry.motion.ID) {
		moved := pos.Add(delta)
		if q, ok := w.mesh.(nav.Projector); ok {
			projected, found := q.Project(p.Name, moved)
			if !found {
				return pos, true
			}
			moved[1] = projected[1]
		}
		return moved, false
	}
	local := w.options.Collision(entry.motion.ID, pos, p.Radius+delta.Length()+.25)
	if local == nil {
		return pos, true
	}
	step := p.Step
	if swim {
		step = 0
	}
	moved, blocked := local.Walk(pos, delta, p.Radius, p.Height, step)
	if swim && blocked && local.Floor(pos, p.Radius, pos[1]+p.Step) >= pos[1]-p.Step {
		moved, blocked = local.Walk(pos, delta, p.Radius, p.Height, p.Step)
	}
	if swim {
		next, _ := w.sampleWater(moved[0], moved[2])
		moved, _ = local.Vertical(moved, max(-2*dt, min(2*dt, next.Surface-.74*p.Height-moved[1])), p.Radius, p.Height)
	} else {
		moved, _ = local.Vertical(moved, -max(p.Step, speed*dt*p.Grade), p.Radius, p.Height)
	}
	if !w.active(moved) || !n.mesh.SegmentClear(entry.motion.Profile, pos, moved) {
		moved = pos
	}
	return moved, blocked
}
