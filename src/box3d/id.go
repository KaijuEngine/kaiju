// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

// WorldId references a world instance. Zero value is null.
type WorldId struct {
	Index1     uint16
	Generation uint16
}

// BodyId references a body instance. Zero value is null.
type BodyId struct {
	Index1     int32
	World0     uint16
	Generation uint16
}

// ShapeId references a shape instance. Zero value is null.
type ShapeId struct {
	Index1     int32
	World0     uint16
	Generation uint16
}

// JointId references a joint instance. Zero value is null.
type JointId struct {
	Index1     int32
	World0     uint16
	Generation uint16
}

// ContactId references a contact instance. Zero value is null.
type ContactId struct {
	Index1     int32
	World0     uint16
	Padding    int16
	Generation uint32
}

// Null IDs.
var (
	NullWorldId   = WorldId{}
	NullBodyId    = BodyId{}
	NullShapeId   = ShapeId{}
	NullJointId   = JointId{}
	NullContactId = ContactId{}
)

// IsNull reports whether an ID is null (Index1 == 0).
func (id WorldId) IsNull() bool   { return id.Index1 == 0 }
func (id BodyId) IsNull() bool    { return id.Index1 == 0 }
func (id ShapeId) IsNull() bool   { return id.Index1 == 0 }
func (id JointId) IsNull() bool   { return id.Index1 == 0 }
func (id ContactId) IsNull() bool { return id.Index1 == 0 }

// IsNonNull reports whether an ID is non-null.
func (id WorldId) IsNonNull() bool   { return id.Index1 != 0 }
func (id BodyId) IsNonNull() bool    { return id.Index1 != 0 }
func (id ShapeId) IsNonNull() bool   { return id.Index1 != 0 }
func (id JointId) IsNonNull() bool   { return id.Index1 != 0 }
func (id ContactId) IsNonNull() bool { return id.Index1 != 0 }

// StoreWorldId packs a WorldId into a uint32.
func StoreWorldId(id WorldId) uint32 {
	return (uint32(id.Index1) << 16) | uint32(id.Generation)
}

// LoadWorldId unpacks a uint32 into a WorldId.
func LoadWorldId(x uint32) WorldId {
	return WorldId{Index1: uint16(x >> 16), Generation: uint16(x)}
}

// StoreBodyId packs a BodyId into a uint64.
func StoreBodyId(id BodyId) uint64 {
	return (uint64(uint32(id.Index1)) << 32) | (uint64(id.World0) << 16) | uint64(id.Generation)
}

// LoadBodyId unpacks a uint64 into a BodyId.
func LoadBodyId(x uint64) BodyId {
	return BodyId{Index1: int32(x >> 32), World0: uint16(x >> 16), Generation: uint16(x)}
}

// StoreShapeId packs a ShapeId into a uint64.
func StoreShapeId(id ShapeId) uint64 {
	return (uint64(uint32(id.Index1)) << 32) | (uint64(id.World0) << 16) | uint64(id.Generation)
}

// LoadShapeId unpacks a uint64 into a ShapeId.
func LoadShapeId(x uint64) ShapeId {
	return ShapeId{Index1: int32(x >> 32), World0: uint16(x >> 16), Generation: uint16(x)}
}

// StoreJointId packs a JointId into a uint64.
func StoreJointId(id JointId) uint64 {
	return (uint64(uint32(id.Index1)) << 32) | (uint64(id.World0) << 16) | uint64(id.Generation)
}

// LoadJointId unpacks a uint64 into a JointId.
func LoadJointId(x uint64) JointId {
	return JointId{Index1: int32(x >> 32), World0: uint16(x >> 16), Generation: uint16(x)}
}

// StoreContactId packs a ContactId into three uint32 values.
func StoreContactId(id ContactId) [3]uint32 {
	return [3]uint32{uint32(id.Index1), uint32(id.World0), id.Generation}
}

// LoadContactId unpacks three uint32 values into a ContactId.
func LoadContactId(values [3]uint32) ContactId {
	return ContactId{
		Index1:     int32(values[0]),
		World0:     uint16(values[1]),
		Padding:    0,
		Generation: values[2],
	}
}
