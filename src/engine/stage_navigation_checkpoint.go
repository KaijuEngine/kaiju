package engine

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"

	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/matrix"
)

// The agent world owns requests, motion, binding poses and pending tile edits.
// The Stage additionally owns route progression and the original enabled state
// of a volume while its entity is inactive.
type navigationCheckpoint struct {
	Stage  string
	Actors map[EntityId]navigationActorState
	Cuts   map[EntityId]navigationCutState
}

type navigationActorState struct {
	Position, Rotation, Scale matrix.Vec3
	Route                     EntityId
	Stop                      int
}

type navigationCutState struct {
	Owner           EntityId
	Pose            agents.Pose
	Enabled, Active bool
}

// Capture snapshots Stage navigation at a simulation tick boundary. The game
// saves physics, entity lifetimes, active flags and external transforms separately.
func (n *StageNavigation) Capture() ([]byte, error) {
	if err := n.Error(); err != nil {
		return nil, err
	}
	s := navigationCheckpoint{Stage: n.host.navigationStage, Actors: make(map[EntityId]navigationActorState, len(n.actors)), Cuts: make(map[EntityId]navigationCutState, len(n.cuts))}
	for id, a := range n.actors {
		t := &a.entity.Transform
		s.Actors[id] = navigationActorState{t.LocalPosition(), t.Rotation(), t.Scale(), a.route, a.stop}
	}
	for id, c := range n.cuts {
		s.Cuts[id] = navigationCutState{c.ownerID, c.pose, c.enabled, c.active}
	}
	header, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if len(header) > 32<<20 {
		return nil, fmt.Errorf("Stage navigation checkpoint header too large")
	}
	// Leave the independently checksummed world section binary.
	b := binary.LittleEndian.AppendUint32([]byte{'N', 'S', 1}, uint32(len(header)))
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(header))
	return n.world.AppendCheckpoint(append(b, header...))
}

// DecodeCheckpoint validates against the same loaded Stage, entity bindings,
// bake and resident sectors. Call the commit function once, before the next
// simulation step, only after all related game state has validated.
func (n *StageNavigation) DecodeCheckpoint(data []byte) (func(), error) {
	if err := n.Error(); err != nil {
		return nil, err
	}
	if len(data) < 11 || string(data[:3]) != "NS\x01" {
		return nil, fmt.Errorf("invalid Stage navigation checkpoint")
	}
	size := binary.LittleEndian.Uint32(data[3:])
	if size > 32<<20 || int(size) > len(data)-11 || crc32.ChecksumIEEE(data[11:11+size]) != binary.LittleEndian.Uint32(data[7:]) {
		return nil, fmt.Errorf("corrupt Stage navigation checkpoint")
	}
	var s navigationCheckpoint
	if err := json.Unmarshal(data[11:11+size], &s); err != nil {
		return nil, err
	}
	if s.Stage != n.host.navigationStage || len(s.Actors) != len(n.actors) || len(s.Cuts) != len(n.cuts) {
		return nil, fmt.Errorf("Stage navigation checkpoint bindings differ")
	}
	for id, a := range s.Actors {
		if n.actors[id] == nil || n.actors[id].entity.IsDestroyed() {
			return nil, fmt.Errorf("missing navigation agent %q", id)
		}
		if a.Route != "" {
			r, ok := n.routes[a.Route]
			if !ok || a.Stop < 0 || a.Stop >= len(r.entity.Children) {
				return nil, fmt.Errorf("missing navigation route %q or stop %d", a.Route, a.Stop)
			}
		}
	}
	for id, saved := range s.Cuts {
		if c := n.cuts[id]; c == nil || c.ownerID != saved.Owner {
			return nil, fmt.Errorf("navigation silhouette %q binding differs", id)
		}
	}
	next, err := n.world.Restored(data[11+size:])
	if err != nil {
		return nil, err
	}
	return func() {
		n.world = next
		for _, id := range n.order {
			a, saved := n.actors[id], s.Actors[id]
			a.route, a.stop = saved.Route, saved.Stop
			t := &a.entity.Transform
			t.SetRotation(saved.Rotation)
			t.SetScale(saved.Scale)
			t.SetLocalPosition(saved.Position)
		}
		for _, id := range n.order {
			if entry, ok := n.host.Physics().FindEntity(n.actors[id].entity); ok {
				entry.syncToBody()
			}
		}
		for id, saved := range s.Cuts {
			c := n.cuts[id]
			c.pose, c.active, c.enabled = saved.Pose, saved.Active, saved.Enabled
		}
	}, nil
}
