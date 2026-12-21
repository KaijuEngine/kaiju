package agents

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"slices"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents/simlod"
)

type metadata struct {
	Owners    map[string]owner
	Bindings  map[string]binding
	Tick      uint64
	Observers []nav.Position
	Speed     map[string]float32
	Count     int
}

func (w *World) Capture() ([]byte, error) { return w.AppendCheckpoint(nil) }

// AppendCheckpoint writes a deterministic snapshot to caller-owned storage.
// Keep per-agent motion and the potentially large planner payload binary.
// Cosmetic interpolation is deliberately excluded from simulation rollback.
func (w *World) AppendCheckpoint(b []byte) ([]byte, error) {
	header, err := json.Marshal(metadata{w.owners, w.bindings, w.tick, w.observers, w.speed, len(w.order)})
	if err != nil {
		return nil, err
	}
	start := len(b)
	b = slices.Grow(b, max(w.captureSize, len(header)+len(w.order)*96+16))
	b = append(b, 'N', 'A', 2)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(header)))
	b = append(b, header...)
	for _, id := range w.order {
		a := w.agents[id]
		for _, s := range [...]string{id, a.Profile, string(a.Status)} {
			b = binary.AppendUvarint(b, uint64(len(s)))
			b = append(b, s...)
		}
		for _, v := range [...]nav.Position{a.Position, a.Goal, a.Velocity} {
			for _, x := range v {
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(x))
			}
		}
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(a.Yaw))
		b = binary.LittleEndian.AppendUint64(b, uint64(a.Request))
		b = binary.LittleEndian.AppendUint64(b, a.Version)
		b = binary.LittleEndian.AppendUint32(b, uint32(a.Waypoint))
		b = append(b, byte(a.Clock.Tier), a.Clock.Pending)
	}
	if writer, ok := w.mesh.(interface{ AppendCheckpoint([]byte) ([]byte, error) }); ok {
		b, err = writer.AppendCheckpoint(b)
	} else {
		var mesh []byte
		mesh, err = w.mesh.Capture()
		b = append(b, mesh...)
	}
	if err != nil {
		return nil, err
	}
	b = binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
	w.captureSize = len(b) - start
	return b, nil
}

func readText(r *bytes.Reader) (string, error) {
	n, err := binary.ReadUvarint(r)
	if err != nil || n == 0 || n > 1024 || n > uint64(r.Len()) {
		return "", fmt.Errorf("invalid navigation string length")
	}
	b := make([]byte, int(n))
	_, err = io.ReadFull(r, b)
	return string(b), err
}

func readMotion(r *bytes.Reader) (*motion, error) {
	id, err := readText(r)
	if err != nil {
		return nil, err
	}
	profile, err := readText(r)
	if err != nil {
		return nil, err
	}
	status, err := readText(r)
	if err != nil {
		return nil, err
	}
	a := &motion{Agent: Agent{ID: id, Profile: profile, Status: nav.PathStatus(status)}, phase: simlod.Offset(id)}
	switch a.Status {
	case nav.Pending, nav.Partial, nav.Ready, nav.Blocked, nav.Unreachable, nav.Arrived:
	default:
		return nil, fmt.Errorf("invalid navigation status")
	}
	var data struct {
		Position, Goal, Velocity nav.Position
		Yaw                      float32
		Request                  nav.RequestID
		Version                  uint64
		Waypoint                 uint32
		Clock                    simlod.State
	}
	if err := binary.Read(r, binary.LittleEndian, &data); err != nil {
		return nil, err
	}
	a.Position, a.Goal, a.Velocity, a.Yaw = data.Position, data.Goal, data.Velocity, data.Yaw
	a.Request, a.Version, a.Waypoint, a.Clock = data.Request, data.Version, int(data.Waypoint), data.Clock
	if a.Request == 0 || a.Waypoint < 0 || !validPosition(a.Position) || !validPosition(a.Goal) || !validPosition(a.Velocity) || !(a.Yaw >= -180.01 && a.Yaw <= 180.01) {
		return nil, fmt.Errorf("invalid navigation motion for %q", id)
	}
	return a, nil
}

// Restored validates the entire checkpoint before exposing a new World.
// Callers can commit it after any other simulation subsystems validate.
func (w *World) Restored(data []byte) (*World, error) {
	if len(data) < 12 || len(data) > 32<<20 || !bytes.HasPrefix(data, []byte{'N', 'A', 2}) {
		return nil, fmt.Errorf("invalid navigation agent checkpoint")
	}
	end := len(data) - 4
	if crc32.ChecksumIEEE(data[:end]) != binary.LittleEndian.Uint32(data[end:]) {
		return nil, fmt.Errorf("navigation agent checkpoint checksum mismatch")
	}
	data = data[:end]
	size := int(binary.LittleEndian.Uint32(data[3:]))
	if size < 0 || size >= len(data)-7 {
		return nil, fmt.Errorf("invalid navigation agent header length")
	}
	var h metadata
	if err := json.Unmarshal(data[7:7+size], &h); err != nil {
		return nil, err
	}
	data = data[7+size:]
	if h.Count < 0 || h.Count > len(data)/62 || h.Speed == nil || h.Owners == nil || h.Bindings == nil {
		return nil, fmt.Errorf("invalid navigation agent header")
	}
	next, err := New(w.mesh, w.options)
	if err != nil {
		return nil, err
	}
	next.tick, next.observers, next.speed = h.Tick, h.Observers, h.Speed
	next.bindings, next.owners = h.Bindings, h.Owners
	for id, b := range h.Bindings {
		o, ok := h.Owners[b.Owner]
		if id == "" || len(id) > 128 || b.Owner != "" && !ok {
			return nil, fmt.Errorf("invalid checkpoint binding %q", id)
		}
		if box, on := b.box(o); on && !box.Valid() {
			return nil, fmt.Errorf("invalid checkpoint box %q", id)
		}
		next.indexBinding(id, b.Owner)
	}
	r := bytes.NewReader(data)
	requests := map[nav.RequestID]bool{}
	for range h.Count {
		a, err := readMotion(r)
		if err != nil {
			return nil, err
		}
		if _, ok := w.mesh.Profile(a.Profile); !ok || next.agents[a.ID] != nil || requests[a.Request] || a.Clock.Tier > simlod.Far || a.Clock.Pending >= next.options.Cadence.Interval(a.Clock.Tier) {
			return nil, fmt.Errorf("invalid agent %q in navigation checkpoint", a.ID)
		}
		requests[a.Request] = true
		next.agents[a.ID] = a
		next.order = append(next.order, a.ID)
	}
	for id, speed := range h.Speed {
		if err := next.SetSpeed(id, speed); err != nil {
			return nil, err
		}
	}
	if r.Len() == 0 || !slices.IsSorted(next.order) {
		return nil, fmt.Errorf("invalid navigation checkpoint payload")
	}
	next.mesh, err = w.mesh.Restored(data[len(data)-r.Len():])
	if err != nil {
		return nil, err
	}
	return next, nil
}
