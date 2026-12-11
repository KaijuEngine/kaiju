// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func b3DestroySolverSet(world *b3World, setIndex int) {
	set := b3GetSolverSet(world, setIndex)

	set.bodySims.destroy()
	set.bodyStates.destroy()
	set.contactIndices.destroy()
	set.jointSims.destroy()
	set.islandSims.destroy()

	b3FreeId(&world.solverSetIdPool, setIndex)
	*set = b3SolverSet{setIndex: NullIndex}
}

// Wake a solver set. Does not merge islands.
// Contacts can be in several places:
// 1. non-touching contacts in the disabled set
// 2. non-touching contacts already in the awake set
// 3. touching contacts in the sleeping set
// This handles contact types 1 and 3. Type 2 doesn't need any action.
func b3WakeSolverSet(world *b3World, setIndex int) {
	b3Assert(setIndex >= b3FirstSleepingSet, "setIndex >= b3FirstSleepingSet")
	set := b3GetSolverSet(world, setIndex)
	awakeSet := b3GetSolverSet(world, b3AwakeSet)
	disabledSet := b3GetSolverSet(world, b3DisabledSet)

	bodies := world.bodies.data

	bodyCount := set.bodySims.count()
	for i := 0; i < bodyCount; i++ {
		simSrc := &set.bodySims.data[i]

		body := &bodies[simSrc.bodyId]
		b3Assert(body.setIndex == setIndex, "body.setIndex == setIndex")
		body.setIndex = b3AwakeSet
		body.localIndex = awakeSet.bodySims.count()

		// Reset sleep timer.
		body.sleepTime = 0.0

		simDst := awakeSet.bodySims.emplace()
		*simDst = *simSrc

		state := awakeSet.bodyStates.emplace()
		*state = b3IdentityBodyState
		state.flags = body.flags

		// Move non-touching contacts from disabled set to awake set.
		encodedBodySimIndex := body.localIndex
		contactKey := body.headContactKey
		for contactKey != NullIndex {
			edgeIndex := contactKey & 1
			contactId := contactKey >> 1

			contact := &world.contacts.data[contactId]
			contactKey = contact.edges[edgeIndex].nextKey

			if contact.setIndex != b3DisabledSet {
				b3Assert(contact.setIndex == b3AwakeSet || contact.setIndex == setIndex, "contact set valid")

				// If this contact is awake but not touching, fixup the body sim index here.
				if contact.setIndex == b3AwakeSet {
					b3Assert(contact.colorIndex == NullIndex, "contact.colorIndex == NullIndex")
					if edgeIndex == 0 {
						contact.encodedBodySimA = encodedBodySimIndex
					} else {
						contact.encodedBodySimB = encodedBodySimIndex
					}
				}

				continue
			}

			localIndex := contact.localIndex

			b3Assert(0 <= localIndex && localIndex < disabledSet.contactIndices.count(), "localIndex in disabledSet")
			b3Assert(disabledSet.contactIndices.data[localIndex] == contactId, "disabledSet contact match")
			b3Assert((contact.flags&b3ContactTouchingFlag) == 0 && contact.manifoldCount == 0, "contact not touching")

			contact.setIndex = b3AwakeSet
			contact.localIndex = awakeSet.contactIndices.count()
			awakeSet.contactIndices.push(contactId)

			if edgeIndex == 0 {
				contact.encodedBodySimA = encodedBodySimIndex
			} else {
				contact.encodedBodySimB = encodedBodySimIndex
			}

			movedLocalIndex := disabledSet.contactIndices.removeSwap(localIndex)
			if movedLocalIndex != NullIndex {
				movedContactIndex := disabledSet.contactIndices.data[localIndex]
				movedContact := &world.contacts.data[movedContactIndex]
				b3Assert(movedContact.localIndex == movedLocalIndex, "movedContact.localIndex == movedLocalIndex")
				movedContact.localIndex = localIndex
			}
		}
	}

	// Transfer touching contacts from sleeping set to constraint graph.
	{
		contactCount := set.contactIndices.count()
		for i := 0; i < contactCount; i++ {
			contactIndex := set.contactIndices.data[i]
			contact := &world.contacts.data[contactIndex]
			b3Assert((contact.flags&b3ContactTouchingFlag) != 0, "contact touching")
			b3Assert((contact.flags&b3SimTouchingFlag) != 0, "sim touching")
			b3Assert(contact.setIndex == setIndex, "contact.setIndex == setIndex")
			b3AddContactToGraph(world, contact)
			contact.setIndex = b3AwakeSet
		}
	}

	// Transfer joints from sleeping set to awake set.
	{
		jointCount := set.jointSims.count()
		for i := 0; i < jointCount; i++ {
			jointSim := &set.jointSims.data[i]
			joint := &world.joints.data[jointSim.jointId]
			b3Assert(joint.setIndex == setIndex, "joint.setIndex == setIndex")
			b3AddJointToGraph(world, jointSim, joint)
			joint.setIndex = b3AwakeSet
		}
	}

	// Transfer islands from sleeping set to awake set.
	{
		islandCount := set.islandSims.count()
		for i := 0; i < islandCount; i++ {
			islandSrc := &set.islandSims.data[i]
			island := &world.islands.data[islandSrc.islandId]
			island.setIndex = b3AwakeSet
			island.localIndex = awakeSet.islandSims.count()
			islandDst := awakeSet.islandSims.emplace()
			*islandDst = *islandSrc
		}
	}

	// Destroy the sleeping set.
	b3DestroySolverSet(world, setIndex)
}

func b3TrySleepIsland(world *b3World, islandId int) {
	island := &world.islands.data[islandId]
	b3Assert(island.setIndex == b3AwakeSet, "island.setIndex == b3AwakeSet")

	// Cannot put an island to sleep while it has a pending split and more than one body.
	if island.constraintRemoveCount > 0 && island.bodies.count() > 1 {
		return
	}

	sleepSetId := b3AllocId(&world.solverSetIdPool)
	if sleepSetId == b3GetSolverSetCount(world) {
		world.sleepingSets.push(b3SolverSet{setIndex: NullIndex})
	}

	sleepSet := b3GetSolverSet(world, sleepSetId)
	*sleepSet = b3SolverSet{}

	awakeSet := b3GetFixedSolverSet(world, b3AwakeSet)
	disabledSet := b3GetFixedSolverSet(world, b3DisabledSet)
	b3Assert(0 <= island.localIndex && island.localIndex < awakeSet.islandSims.count(), "valid island.localIndex")

	sleepSet.setIndex = sleepSetId
	sleepSet.bodySims.reserve(island.bodies.count())
	sleepSet.contactIndices.reserve(island.contacts.count())
	sleepSet.jointSims.reserve(island.joints.count())

	// Move awake bodies to sleeping set.
	{
		for i := 0; i < island.bodies.count(); i++ {
			bodyId := island.bodies.data[i]
			body := &world.bodies.data[bodyId]
			b3Assert(body.setIndex == b3AwakeSet, "body.setIndex == b3AwakeSet")
			b3Assert(body.islandId == islandId, "body.islandId == islandId")
			b3Assert(body.islandIndex == i, "body.islandIndex == i")

			// Update the body move event to indicate this body fell asleep.
			if body.bodyMoveIndex != NullIndex {
				if body.bodyMoveIndex < world.bodyMoveEvents.count() {
					moveEvent := &world.bodyMoveEvents.data[body.bodyMoveIndex]
					if int(moveEvent.BodyId.Index1)-1 == bodyId && moveEvent.BodyId.Generation == body.generation {
						moveEvent.FellAsleep = true
					}
				}
				body.bodyMoveIndex = NullIndex
			}

			awakeBodyIndex := body.localIndex
			awakeSim := &awakeSet.bodySims.data[awakeBodyIndex]

			// Move body sim to sleep set.
			sleepBodyIndex := sleepSet.bodySims.count()
			sleepBodySim := sleepSet.bodySims.emplace()
			*sleepBodySim = *awakeSim

			movedIndex := awakeSet.bodySims.removeSwap(awakeBodyIndex)
			if movedIndex != NullIndex {
				movedSim := &awakeSet.bodySims.data[awakeBodyIndex]
				movedId := movedSim.bodyId
				movedBody := &world.bodies.data[movedId]
				b3Assert(movedBody.localIndex == movedIndex, "movedBody.localIndex == movedIndex")
				movedBody.localIndex = awakeBodyIndex

				if movedBody.islandId != islandId {
					b3RefreshBodyContactIndices(world, movedBody)
				}
			}

			// Destroy state, no need to clone.
			awakeSet.bodyStates.removeSwap(awakeBodyIndex)

			body.setIndex = sleepSetId
			body.localIndex = sleepBodyIndex

			// Move non-touching contacts to the disabled set.
			contactKey := body.headContactKey
			for contactKey != NullIndex {
				contactId := contactKey >> 1
				edgeIndex := contactKey & 1

				contact := &world.contacts.data[contactId]
				b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")

				contactKey = contact.edges[edgeIndex].nextKey

				if contact.colorIndex != NullIndex {
					b3Assert((contact.flags&b3ContactTouchingFlag) != 0, "contact touching")
					continue
				}

				if edgeIndex == 0 {
					contact.encodedBodySimA = NullIndex
				} else {
					contact.encodedBodySimB = NullIndex
				}

				otherEdgeIndex := edgeIndex ^ 1
				otherBodyId := contact.edges[otherEdgeIndex].bodyId
				otherBody := &world.bodies.data[otherBodyId]
				if otherBody.setIndex == b3AwakeSet {
					continue
				}

				localIndex := contact.localIndex
				b3Assert(awakeSet.contactIndices.data[localIndex] == contactId, "awakeSet contact match")
				b3Assert(contact.manifoldCount == 0, "contact.manifoldCount == 0")
				b3Assert((contact.flags&b3ContactTouchingFlag) == 0, "contact not touching")

				// Move the non-touching contact to the disabled set.
				contact.setIndex = b3DisabledSet
				contact.localIndex = disabledSet.contactIndices.count()
				disabledSet.contactIndices.push(contact.contactId)

				movedLocalIndex := awakeSet.contactIndices.removeSwap(localIndex)
				if movedLocalIndex != NullIndex {
					movedContactIndex := awakeSet.contactIndices.data[localIndex]
					movedContact := &world.contacts.data[movedContactIndex]
					b3Assert(movedContact.localIndex == movedLocalIndex, "movedContact.localIndex == movedLocalIndex")
					movedContact.localIndex = localIndex
				}
			}
		}
	}

	// Move touching contacts to sleeping set.
	{
		for i := 0; i < island.contacts.count(); i++ {
			contactId := island.contacts.data[i].contactId
			contact := &world.contacts.data[contactId]
			b3Assert(contact.setIndex == b3AwakeSet, "contact.setIndex == b3AwakeSet")
			b3Assert(contact.islandId == islandId, "contact.islandId == islandId")
			b3Assert(contact.islandIndex == i, "contact.islandIndex == i")
			colorIndex := contact.colorIndex
			b3Assert(0 <= colorIndex && colorIndex < GraphColorCount, "valid colorIndex")

			color := &world.constraintGraph.colors[colorIndex]

			if colorIndex != b3OverflowIndex {
				b3ClearBit(&color.bodySet, uint32(contact.edges[0].bodyId))
				b3ClearBit(&color.bodySet, uint32(contact.edges[1].bodyId))
			}

			sleepContactIndex := sleepSet.contactIndices.count()
			sleepSet.contactIndices.push(contactId)

			localIndex := contact.localIndex
			if (contact.flags&b3SimMeshContact) != 0 || colorIndex == b3OverflowIndex {
				movedLocalIndex := color.contacts.removeSwap(localIndex)
				if movedLocalIndex != NullIndex {
					movedContactId := color.contacts.data[localIndex].contactId
					movedContact := &world.contacts.data[movedContactId]
					b3Assert(movedContact.localIndex == movedLocalIndex, "movedContact.localIndex == movedLocalIndex")
					movedContact.localIndex = localIndex
				}
			} else {
				movedLocalIndex := color.convexContacts.removeSwap(localIndex)
				if movedLocalIndex != NullIndex {
					movedContactId := color.convexContacts.data[localIndex]
					movedContact := &world.contacts.data[movedContactId]
					b3Assert(movedContact.localIndex == movedLocalIndex, "movedContact.localIndex == movedLocalIndex")
					movedContact.localIndex = localIndex
				}
			}

			contact.setIndex = sleepSetId
			contact.colorIndex = NullIndex
			contact.localIndex = sleepContactIndex
			contact.encodedBodySimA = b3SleepBodySimIndex(contact.encodedBodySimA)
			contact.encodedBodySimB = b3SleepBodySimIndex(contact.encodedBodySimB)
		}
	}

	// Move joints.
	{
		for i := 0; i < island.joints.count(); i++ {
			jointId := island.joints.data[i].jointId
			joint := &world.joints.data[jointId]
			b3Assert(joint.setIndex == b3AwakeSet, "joint.setIndex == b3AwakeSet")
			b3Assert(joint.islandId == islandId, "joint.islandId == islandId")
			b3Assert(joint.islandIndex == i, "joint.islandIndex == i")
			colorIndex := joint.colorIndex
			localIndex := joint.localIndex

			b3Assert(0 <= colorIndex && colorIndex < GraphColorCount, "valid colorIndex")

			color := &world.constraintGraph.colors[colorIndex]
			awakeJointSim := &color.jointSims.data[localIndex]

			if colorIndex != b3OverflowIndex {
				b3ClearBit(&color.bodySet, uint32(joint.edges[0].bodyId))
				b3ClearBit(&color.bodySet, uint32(joint.edges[1].bodyId))
			}

			sleepJointIndex := sleepSet.jointSims.count()
			sleepJointSim := sleepSet.jointSims.emplace()
			*sleepJointSim = *awakeJointSim

			movedIndex := color.jointSims.removeSwap(localIndex)
			if movedIndex != NullIndex {
				movedJointSim := &color.jointSims.data[localIndex]
				movedId := movedJointSim.jointId
				movedJoint := &world.joints.data[movedId]
				b3Assert(movedJoint.localIndex == movedIndex, "movedJoint.localIndex == movedIndex")
				movedJoint.localIndex = localIndex
			}

			joint.setIndex = sleepSetId
			joint.colorIndex = NullIndex
			joint.localIndex = sleepJointIndex
		}
	}

	// Move island struct.
	{
		b3Assert(island.setIndex == b3AwakeSet, "island.setIndex == b3AwakeSet")

		islandIndex := island.localIndex
		sleepIsland := sleepSet.islandSims.emplace()
		sleepIsland.islandId = islandId

		movedIslandIndex := awakeSet.islandSims.removeSwap(islandIndex)
		if movedIslandIndex != NullIndex {
			movedIslandSim := &awakeSet.islandSims.data[islandIndex]
			movedIslandId := movedIslandSim.islandId
			movedIsland := &world.islands.data[movedIslandId]
			b3Assert(movedIsland.localIndex == movedIslandIndex, "movedIsland.localIndex == movedIslandIndex")
			movedIsland.localIndex = islandIndex
		}

		island.setIndex = sleepSetId
		island.localIndex = 0
	}

	if world.splitIslandId == islandId {
		world.splitIslandId = NullIndex
	}

	b3ValidateSolverSets(world)
}

// Merge two sleeping solver sets.
func b3MergeSolverSets(world *b3World, setId1, setId2 int) {
	b3Assert(setId1 >= b3FirstSleepingSet, "setId1 >= b3FirstSleepingSet")
	b3Assert(setId2 >= b3FirstSleepingSet, "setId2 >= b3FirstSleepingSet")
	set1 := b3GetSolverSet(world, setId1)
	set2 := b3GetSolverSet(world, setId2)

	// Move the fewest number of bodies.
	if set1.bodySims.count() < set2.bodySims.count() {
		set1, set2 = set2, set1
		setId1, setId2 = setId2, setId1
	}

	// Transfer bodies.
	{
		bodies := world.bodies.data
		bodyCount := set2.bodySims.count()
		for i := 0; i < bodyCount; i++ {
			simSrc := &set2.bodySims.data[i]

			body := &bodies[simSrc.bodyId]
			b3Assert(body.setIndex == setId2, "body.setIndex == setId2")
			body.setIndex = setId1
			body.localIndex = set1.bodySims.count()

			simDst := set1.bodySims.emplace()
			*simDst = *simSrc
		}
	}

	// Transfer contacts.
	{
		contactCount := set2.contactIndices.count()
		for i := 0; i < contactCount; i++ {
			contactIndex := set2.contactIndices.data[i]
			contact := &world.contacts.data[contactIndex]
			b3Assert(contact.setIndex == setId2, "contact.setIndex == setId2")
			contact.setIndex = setId1
			contact.localIndex = set1.contactIndices.count()
			set1.contactIndices.push(contactIndex)
		}
	}

	// Transfer joints.
	{
		jointCount := set2.jointSims.count()
		for i := 0; i < jointCount; i++ {
			jointSrc := &set2.jointSims.data[i]

			joint := &world.joints.data[jointSrc.jointId]
			b3Assert(joint.setIndex == setId2, "joint.setIndex == setId2")
			joint.setIndex = setId1
			joint.localIndex = set1.jointSims.count()

			jointDst := set1.jointSims.emplace()
			*jointDst = *jointSrc
		}
	}

	// Transfer islands.
	{
		islandCount := set2.islandSims.count()
		for i := 0; i < islandCount; i++ {
			islandSrc := &set2.islandSims.data[i]
			islandId := islandSrc.islandId

			island := &world.islands.data[islandId]
			island.setIndex = setId1
			island.localIndex = set1.islandSims.count()

			islandDst := set1.islandSims.emplace()
			*islandDst = *islandSrc
		}
	}

	// Destroy the merged set.
	b3DestroySolverSet(world, setId2)

	b3ValidateSolverSets(world)
}

func b3TransferBody(world *b3World, targetSet, sourceSet *b3SolverSet, body *b3Body) {
	b3Assert(body.headContactKey == NullIndex, "body.headContactKey == NullIndex")

	if targetSet == sourceSet {
		return
	}

	sourceIndex := body.localIndex
	sourceSim := &sourceSet.bodySims.data[sourceIndex]

	targetIndex := targetSet.bodySims.count()
	targetSim := targetSet.bodySims.emplace()
	*targetSim = *sourceSim

	// Clear transient body flags.
	body.flags &^= b3BodyTransientFlags
	targetSim.flags &^= (b3IsFast | b3BodyTransientFlags)

	// Remove body sim from solver set that owns it.
	movedIndex := sourceSet.bodySims.removeSwap(sourceIndex)
	if movedIndex != NullIndex {
		movedSim := &sourceSet.bodySims.data[sourceIndex]
		movedId := movedSim.bodyId
		movedBody := &world.bodies.data[movedId]
		b3Assert(movedBody.localIndex == movedIndex, "movedBody.localIndex == movedIndex")
		movedBody.localIndex = sourceIndex
		b3RefreshBodyContactIndices(world, movedBody)
	}

	if sourceSet.setIndex == b3AwakeSet {
		sourceSet.bodyStates.removeSwap(sourceIndex)
	} else if targetSet.setIndex == b3AwakeSet {
		state := targetSet.bodyStates.emplace()
		*state = b3IdentityBodyState
		state.flags = body.flags
	}

	body.setIndex = targetSet.setIndex
	body.localIndex = targetIndex
}

func b3TransferJoint(world *b3World, targetSet, sourceSet *b3SolverSet, joint *b3Joint) {
	if targetSet == sourceSet {
		return
	}

	localIndex := joint.localIndex
	colorIndex := joint.colorIndex

	// Retrieve source.
	var sourceSim *b3JointSim
	if sourceSet.setIndex == b3AwakeSet {
		b3Assert(0 <= colorIndex && colorIndex < GraphColorCount, "valid colorIndex")
		color := &world.constraintGraph.colors[colorIndex]
		sourceSim = &color.jointSims.data[localIndex]
	} else {
		b3Assert(colorIndex == NullIndex, "colorIndex == NullIndex")
		sourceSim = &sourceSet.jointSims.data[localIndex]
	}

	// Copy value before modifying arrays.
	sourceSimCopy := *sourceSim

	// Create target and copy. Fix joint.
	if targetSet.setIndex == b3AwakeSet {
		b3AddJointToGraph(world, &sourceSimCopy, joint)
		joint.setIndex = b3AwakeSet
	} else {
		joint.setIndex = targetSet.setIndex
		joint.localIndex = targetSet.jointSims.count()
		joint.colorIndex = NullIndex

		targetSim := targetSet.jointSims.emplace()
		*targetSim = sourceSimCopy
	}

	// Destroy source.
	if sourceSet.setIndex == b3AwakeSet {
		b3RemoveJointFromGraph(world, joint.edges[0].bodyId, joint.edges[1].bodyId, colorIndex, localIndex)
	} else {
		movedIndex := sourceSet.jointSims.removeSwap(localIndex)
		if movedIndex != NullIndex {
			movedJointSim := &sourceSet.jointSims.data[localIndex]
			movedId := movedJointSim.jointId
			movedJoint := &world.joints.data[movedId]
			movedJoint.localIndex = localIndex
		}
	}
}
