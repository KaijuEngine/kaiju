// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

var b3GraphColors = [GraphColorCount]HexColor{
	ColorRed, ColorOrange, ColorYellow, ColorLimeGreen, ColorSpringGreen,
	ColorAqua, ColorDodgerBlue, ColorBlueViolet, ColorMagenta, ColorDeepPink,
	ColorCrimson, ColorCoral, ColorGold, ColorGreenYellow, ColorMediumSeaGreen,
	ColorTurquoise, ColorDeepSkyBlue, ColorCornflowerBlue, ColorMediumSlateBlue, ColorMediumOrchid,
	ColorHotPink, ColorTomato, ColorKhaki, ColorSilver,
}

func b3GetGraphColor(index int) HexColor {
	b3Assert(0 <= index && index < GraphColorCount, "0 <= index && index < GraphColorCount")
	return b3GraphColors[index]
}

func b3CreateGraph(graph *b3ConstraintGraph, bodyCapacity int) {
	*graph = b3ConstraintGraph{}

	bodyCapacity = MaxInt(bodyCapacity, 8)

	// Initialize graph color bit set. No bitset for overflow color.
	for i := 0; i < b3OverflowIndex; i++ {
		color := &graph.colors[i]
		color.bodySet = b3CreateBitSet(uint32(bodyCapacity))
		b3SetBitCountAndClear(&color.bodySet, uint32(bodyCapacity))
	}
}

func b3DestroyGraph(graph *b3ConstraintGraph) {
	for i := 0; i < GraphColorCount; i++ {
		color := &graph.colors[i]

		// The bit set should never be used on the overflow color.
		b3Assert(i != b3OverflowIndex || color.bodySet.bits == nil, "overflow color has no bitset")

		b3DestroyBitSet(&color.bodySet)

		color.convexContacts.destroy()
		color.contacts.destroy()
		color.jointSims.destroy()
	}
}

// Contacts are always created as non-touching. They get cloned into the constraint
// graph once they are found to be touching.
func b3AddContactToGraph(world *b3World, contact *b3Contact) {
	b3Assert(contact.manifoldCount > 0, "contact.manifoldCount > 0")
	b3Assert((contact.flags&b3ContactTouchingFlag) != 0, "contact touching flag")

	graph := &world.constraintGraph
	colorIndex := b3OverflowIndex

	bodyIdA := contact.edges[0].bodyId
	bodyIdB := contact.edges[1].bodyId
	bodyA := &world.bodies.data[bodyIdA]
	bodyB := &world.bodies.data[bodyIdB]

	typeA := bodyA.bodyType
	typeB := bodyB.bodyType
	b3Assert(typeA == DynamicBody || typeB == DynamicBody, "at least one body is dynamic")

	if typeA == DynamicBody && typeB == DynamicBody {
		// Dynamic constraint colors cannot encroach on colors reserved for static constraints.
		for i := 0; i < b3DynamicColorCount; i++ {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdA)) || b3GetBit(&color.bodySet, uint32(bodyIdB)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdA))
			b3SetBitGrow(&color.bodySet, uint32(bodyIdB))
			colorIndex = i
			break
		}
	} else if typeA == DynamicBody {
		// Static constraint colors build from the end to get higher priority than dyn-dyn constraints.
		for i := b3OverflowIndex - 1; i >= 1; i-- {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdA)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdA))
			colorIndex = i
			break
		}
	} else if typeB == DynamicBody {
		// Static constraint colors build from the end to get higher priority than dyn-dyn constraints.
		for i := b3OverflowIndex - 1; i >= 1; i-- {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdB)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdB))
			colorIndex = i
			break
		}
	}

	isScalar := (contact.flags&b3SimMeshContact) != 0 || colorIndex == b3OverflowIndex

	color := &graph.colors[colorIndex]
	contact.colorIndex = colorIndex
	if isScalar {
		contact.localIndex = color.contacts.count()
	} else {
		contact.localIndex = color.convexContacts.count()
	}
	contact.encodedBodySimA = b3EncodeBodySimIndex(bodyA)
	contact.encodedBodySimB = b3EncodeBodySimIndex(bodyB)

	if isScalar {
		b3Assert(contact.manifoldCount <= MaxManifolds, "contact.manifoldCount <= MaxManifolds")
		spec := b3ContactSpec{
			contactId:     contact.contactId,
			manifoldStart: 0,
			manifoldCount: uint16(contact.manifoldCount),
		}
		color.contacts.push(spec)
	} else {
		color.convexContacts.push(contact.contactId)
	}
}

func b3RemoveContactFromGraph(world *b3World, bodyIdA, bodyIdB, colorIndex, localIndex int, meshContact bool) {
	graph := &world.constraintGraph

	b3Assert(0 <= colorIndex && colorIndex < GraphColorCount, "valid colorIndex")
	color := &graph.colors[colorIndex]

	if colorIndex != b3OverflowIndex {
		// This might clear a bit for a static body, but this has no effect.
		b3ClearBit(&color.bodySet, uint32(bodyIdA))
		b3ClearBit(&color.bodySet, uint32(bodyIdB))
	}

	if meshContact || colorIndex == b3OverflowIndex {
		movedIndex := color.contacts.removeSwap(localIndex)
		if movedIndex != NullIndex {
			movedContactId := color.contacts.data[localIndex].contactId
			movedContact := &world.contacts.data[movedContactId]
			b3Assert(movedContact.setIndex == b3AwakeSet, "movedContact.setIndex == b3AwakeSet")
			b3Assert(movedContact.colorIndex == colorIndex, "movedContact.colorIndex == colorIndex")
			b3Assert(movedContact.localIndex == movedIndex, "movedContact.localIndex == movedIndex")
			movedContact.localIndex = localIndex
		}
	} else {
		movedIndex := color.convexContacts.removeSwap(localIndex)
		if movedIndex != NullIndex {
			movedContactId := color.convexContacts.data[localIndex]
			movedContact := &world.contacts.data[movedContactId]
			b3Assert(movedContact.setIndex == b3AwakeSet, "movedContact.setIndex == b3AwakeSet")
			b3Assert(movedContact.colorIndex == colorIndex, "movedContact.colorIndex == colorIndex")
			b3Assert(movedContact.localIndex == movedIndex, "movedContact.localIndex == movedIndex")
			b3Assert((movedContact.flags&b3SimMeshContact) == 0, "not mesh contact")
			movedContact.localIndex = localIndex
		}
	}
}

func b3AssignJointColor(graph *b3ConstraintGraph, bodyIdA, bodyIdB int, typeA, typeB BodyType) int {
	b3Assert(typeA == DynamicBody || typeB == DynamicBody, "at least one body is dynamic")

	if typeA == DynamicBody && typeB == DynamicBody {
		for i := 0; i < b3DynamicColorCount; i++ {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdA)) || b3GetBit(&color.bodySet, uint32(bodyIdB)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdA))
			b3SetBitGrow(&color.bodySet, uint32(bodyIdB))
			return i
		}
	} else if typeA == DynamicBody {
		for i := b3OverflowIndex - 1; i >= 1; i-- {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdA)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdA))
			return i
		}
	} else if typeB == DynamicBody {
		for i := b3OverflowIndex - 1; i >= 1; i-- {
			color := &graph.colors[i]
			if b3GetBit(&color.bodySet, uint32(bodyIdB)) {
				continue
			}

			b3SetBitGrow(&color.bodySet, uint32(bodyIdB))
			return i
		}
	}

	return b3OverflowIndex
}

func b3CreateJointInGraph(world *b3World, joint *b3Joint) *b3JointSim {
	graph := &world.constraintGraph

	bodyIdA := joint.edges[0].bodyId
	bodyIdB := joint.edges[1].bodyId
	bodyA := &world.bodies.data[bodyIdA]
	bodyB := &world.bodies.data[bodyIdB]

	colorIndex := b3AssignJointColor(graph, bodyIdA, bodyIdB, bodyA.bodyType, bodyB.bodyType)

	jointSim := graph.colors[colorIndex].jointSims.emplace()
	*jointSim = b3JointSim{}

	joint.colorIndex = colorIndex
	joint.localIndex = graph.colors[colorIndex].jointSims.count() - 1
	return jointSim
}

func b3AddJointToGraph(world *b3World, jointSim *b3JointSim, joint *b3Joint) {
	jointDst := b3CreateJointInGraph(world, joint)
	*jointDst = *jointSim
}

func b3RemoveJointFromGraph(world *b3World, bodyIdA, bodyIdB, colorIndex, localIndex int) {
	graph := &world.constraintGraph

	b3Assert(0 <= colorIndex && colorIndex < GraphColorCount, "valid colorIndex")
	color := &graph.colors[colorIndex]

	if colorIndex != b3OverflowIndex {
		// May clear static bodies, no effect.
		b3ClearBit(&color.bodySet, uint32(bodyIdA))
		b3ClearBit(&color.bodySet, uint32(bodyIdB))
	}

	movedIndex := color.jointSims.removeSwap(localIndex)
	if movedIndex != NullIndex {
		movedJointSim := &color.jointSims.data[localIndex]
		movedId := movedJointSim.jointId
		movedJoint := &world.joints.data[movedId]
		b3Assert(movedJoint.setIndex == b3AwakeSet, "movedJoint.setIndex == b3AwakeSet")
		b3Assert(movedJoint.colorIndex == colorIndex, "movedJoint.colorIndex == colorIndex")
		b3Assert(movedJoint.localIndex == movedIndex, "movedJoint.localIndex == movedIndex")
		movedJoint.localIndex = localIndex
	}
}
