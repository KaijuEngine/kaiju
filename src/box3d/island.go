// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

func b3CreateIsland(world *b3World, setIndex int) *b3Island {
	b3Assert(setIndex == b3AwakeSet || setIndex >= b3FirstSleepingSet, "valid setIndex for island")

	islandId := b3AllocId(&world.islandIdPool)

	if islandId == world.islands.count() {
		world.islands.push(b3Island{})
	} else {
		b3Assert(world.islands.data[islandId].setIndex == NullIndex, "reused island slot must be free")
	}

	set := b3GetSolverSet(world, setIndex)

	island := &world.islands.data[islandId]
	island.setIndex = setIndex
	island.localIndex = set.islandSims.count()
	island.islandId = islandId
	island.bodies = b3Array[int]{}
	island.contacts = b3Array[b3ContactLink]{}
	island.joints = b3Array[b3JointLink]{}
	island.constraintRemoveCount = 0

	islandSim := set.islandSims.emplace()
	islandSim.islandId = islandId

	return island
}

func b3DestroyIsland(world *b3World, islandId int) {
	if world.splitIslandId == islandId {
		world.splitIslandId = NullIndex
	}

	island := &world.islands.data[islandId]
	set := b3GetSolverSet(world, island.setIndex)
	{
		localIndex := island.localIndex
		lastIndex := set.islandSims.count() - 1
		b3Assert(0 <= localIndex && localIndex <= lastIndex, "valid island localIndex")
		moveIslandId := set.islandSims.data[lastIndex].islandId
		set.islandSims.data[localIndex] = set.islandSims.data[lastIndex]
		world.islands.data[moveIslandId].localIndex = localIndex
		set.islandSims.data = set.islandSims.data[:lastIndex]
	}

	island.bodies.destroy()
	island.contacts.destroy()
	island.joints.destroy()
	island.constraintRemoveCount = 0
	island.localIndex = NullIndex
	island.islandId = NullIndex
	island.setIndex = NullIndex

	b3FreeId(&world.islandIdPool, islandId)
}

func b3MergeIslands(world *b3World, islandIdA, islandIdB int) int {
	if islandIdA == islandIdB {
		return islandIdA
	}

	if islandIdA == NullIndex {
		b3Assert(islandIdB != NullIndex, "islandIdB != NullIndex")
		return islandIdB
	}

	if islandIdB == NullIndex {
		b3Assert(islandIdA != NullIndex, "islandIdA != NullIndex")
		return islandIdA
	}

	var smallIsland, bigIsland *b3Island
	{
		islandA := &world.islands.data[islandIdA]
		islandB := &world.islands.data[islandIdB]

		if islandA.bodies.count() >= islandB.bodies.count() {
			bigIsland = islandA
			smallIsland = islandB
		} else {
			bigIsland = islandB
			smallIsland = islandA
		}
	}

	bigIslandId := bigIsland.islandId
	bigIsland.bodies.reserve(bigIsland.bodies.count() + smallIsland.bodies.count())

	// Move bodies from smaller island to larger island.
	for i := 0; i < smallIsland.bodies.count(); i++ {
		bodyId := smallIsland.bodies.data[i]
		body := &world.bodies.data[bodyId]
		b3Validate(body.islandId == smallIsland.islandId, "body.islandId == smallIsland.islandId")
		body.islandId = bigIslandId
		body.islandIndex = bigIsland.bodies.count()
		bigIsland.bodies.push(bodyId)
	}

	// Migrate contacts from smaller island to larger island.
	if smallIsland.contacts.count() > 0 {
		bigIsland.contacts.reserve(bigIsland.contacts.count() + smallIsland.contacts.count())

		for i := 0; i < smallIsland.contacts.count(); i++ {
			link := smallIsland.contacts.data[i]
			contact := &world.contacts.data[link.contactId]
			contact.islandId = bigIslandId
			contact.islandIndex = bigIsland.contacts.count()
			bigIsland.contacts.push(link)
		}
	}

	// Migrate joints from smaller island to larger island.
	if smallIsland.joints.count() > 0 {
		bigIsland.joints.reserve(bigIsland.joints.count() + smallIsland.joints.count())

		for i := 0; i < smallIsland.joints.count(); i++ {
			link := smallIsland.joints.data[i]
			joint := &world.joints.data[link.jointId]
			joint.islandId = bigIslandId
			joint.islandIndex = bigIsland.joints.count()
			bigIsland.joints.push(link)
		}
	}

	// Track removed constraints.
	bigIsland.constraintRemoveCount += smallIsland.constraintRemoveCount

	b3DestroyIsland(world, smallIsland.islandId)

	b3ValidateIsland(world, bigIslandId)

	return bigIslandId
}

func b3AddContactToIsland(world *b3World, islandId int, contact *b3Contact) {
	b3Assert(contact.islandId == NullIndex, "contact.islandId == NullIndex")
	b3Assert(contact.islandIndex == NullIndex, "contact.islandIndex == NullIndex")

	island := &world.islands.data[islandId]

	contact.islandId = islandId
	contact.islandIndex = island.contacts.count()

	link := b3ContactLink{
		contactId: contact.contactId,
		bodyIdA:   contact.edges[0].bodyId,
		bodyIdB:   contact.edges[1].bodyId,
	}
	island.contacts.push(link)

	b3ValidateIsland(world, islandId)
}

func b3LinkContact(world *b3World, contact *b3Contact) {
	b3Assert((contact.flags&b3ContactTouchingFlag) != 0, "contact touching")

	bodyIdA := contact.edges[0].bodyId
	bodyIdB := contact.edges[1].bodyId

	bodyA := &world.bodies.data[bodyIdA]
	bodyB := &world.bodies.data[bodyIdB]

	b3Assert(bodyA.setIndex != b3DisabledSet && bodyB.setIndex != b3DisabledSet, "bodies not disabled")
	b3Assert(bodyA.setIndex != b3StaticSet || bodyB.setIndex != b3StaticSet, "not both static")

	// Wake bodyB if bodyA is awake and bodyB is sleeping.
	if bodyA.setIndex == b3AwakeSet && bodyB.setIndex >= b3FirstSleepingSet {
		b3WakeSolverSet(world, bodyB.setIndex)
	}

	// Wake bodyA if bodyB is awake and bodyA is sleeping.
	if bodyB.setIndex == b3AwakeSet && bodyA.setIndex >= b3FirstSleepingSet {
		b3WakeSolverSet(world, bodyA.setIndex)
	}

	islandIdA := bodyA.islandId
	islandIdB := bodyB.islandId

	b3Assert(bodyA.setIndex != b3StaticSet || islandIdA == NullIndex, "static bodyA has null island")
	b3Assert(bodyB.setIndex != b3StaticSet || islandIdB == NullIndex, "static bodyB has null island")
	b3Assert(islandIdA != NullIndex || islandIdB != NullIndex, "at least one island valid")

	finalIslandId := b3MergeIslands(world, islandIdA, islandIdB)
	b3AddContactToIsland(world, finalIslandId, contact)
}

func b3UnlinkContact(world *b3World, contact *b3Contact) {
	b3Assert(contact.islandId != NullIndex, "contact.islandId != NullIndex")

	islandId := contact.islandId
	island := &world.islands.data[islandId]

	removeIndex := contact.islandIndex
	b3Assert(0 <= removeIndex && removeIndex < island.contacts.count(), "valid removeIndex")
	b3Assert(island.contacts.data[removeIndex].contactId == contact.contactId, "contactId match")

	movedIndex := island.contacts.removeSwap(removeIndex)
	if movedIndex != NullIndex {
		movedLink := &island.contacts.data[removeIndex]
		movedContact := &world.contacts.data[movedLink.contactId]
		b3Assert(movedContact.islandIndex == movedIndex, "movedContact.islandIndex == movedIndex")
		movedContact.islandIndex = removeIndex
	}

	contact.islandId = NullIndex
	contact.islandIndex = NullIndex
	island.constraintRemoveCount += 1

	b3ValidateIsland(world, islandId)
}

func b3AddJointToIsland(world *b3World, islandId int, joint *b3Joint) {
	b3Assert(joint.islandId == NullIndex, "joint.islandId == NullIndex")
	b3Assert(joint.islandIndex == NullIndex, "joint.islandIndex == NullIndex")

	island := &world.islands.data[islandId]

	joint.islandId = islandId
	joint.islandIndex = island.joints.count()

	link := b3JointLink{
		jointId: joint.jointId,
		bodyIdA: joint.edges[0].bodyId,
		bodyIdB: joint.edges[1].bodyId,
	}
	island.joints.push(link)

	b3ValidateIsland(world, islandId)
}

func b3LinkJoint(world *b3World, joint *b3Joint) {
	bodyA := &world.bodies.data[joint.edges[0].bodyId]
	bodyB := &world.bodies.data[joint.edges[1].bodyId]

	b3Assert(bodyA.bodyType == DynamicBody || bodyB.bodyType == DynamicBody, "at least one dynamic body")

	if bodyA.setIndex == b3AwakeSet && bodyB.setIndex >= b3FirstSleepingSet {
		b3WakeSolverSet(world, bodyB.setIndex)
	} else if bodyB.setIndex == b3AwakeSet && bodyA.setIndex >= b3FirstSleepingSet {
		b3WakeSolverSet(world, bodyA.setIndex)
	}

	islandIdA := bodyA.islandId
	islandIdB := bodyB.islandId

	b3Assert(islandIdA != NullIndex || islandIdB != NullIndex, "at least one island valid")

	finalIslandId := b3MergeIslands(world, islandIdA, islandIdB)
	b3AddJointToIsland(world, finalIslandId, joint)
}

func b3UnlinkJoint(world *b3World, joint *b3Joint) {
	if joint.islandId == NullIndex {
		return
	}

	islandId := joint.islandId
	island := &world.islands.data[islandId]

	removeIndex := joint.islandIndex
	b3Assert(0 <= removeIndex && removeIndex < island.joints.count(), "valid removeIndex")
	b3Assert(island.joints.data[removeIndex].jointId == joint.jointId, "jointId match")

	movedIndex := island.joints.removeSwap(removeIndex)
	if movedIndex != NullIndex {
		movedLink := &island.joints.data[removeIndex]
		movedJoint := &world.joints.data[movedLink.jointId]
		b3Assert(movedJoint.islandIndex == movedIndex, "movedJoint.islandIndex == movedIndex")
		movedJoint.islandIndex = removeIndex
	}

	joint.islandId = NullIndex
	joint.islandIndex = NullIndex
	island.constraintRemoveCount += 1

	b3ValidateIsland(world, islandId)
}

func b3IslandFindParent(parents []int, node int) int {
	for parents[node] != node {
		grandParent := parents[parents[node]]
		parents[node] = grandParent
		node = grandParent
	}
	return node
}

func b3IslandUnion(parents, ranks []int, node1, node2 int, contactCounts, jointCounts []int) {
	root1 := b3IslandFindParent(parents, node1)
	root2 := b3IslandFindParent(parents, node2)
	if root1 != root2 {
		if ranks[root1] < ranks[root2] {
			parents[root1] = root2
			contactCounts[root2] += contactCounts[root1]
			jointCounts[root2] += jointCounts[root1]
		} else if ranks[root1] > ranks[root2] {
			parents[root2] = root1
			contactCounts[root1] += contactCounts[root2]
			jointCounts[root1] += jointCounts[root2]
		} else {
			parents[root2] = root1
			ranks[root1] += 1
			contactCounts[root1] += contactCounts[root2]
			jointCounts[root1] += jointCounts[root2]
		}
	}
}

func b3SplitIsland(world *b3World, baseId int) {
	baseIsland := &world.islands.data[baseId]
	b3Assert(baseIsland.constraintRemoveCount > 0, "baseIsland.constraintRemoveCount > 0")
	b3Assert(baseIsland.setIndex == b3AwakeSet, "baseIsland.setIndex == b3AwakeSet")

	b3ValidateIsland(world, baseId)

	// Cache base island slices before b3CreateIsland, which may grow world.islands.
	baseBodyIds := baseIsland.bodies.data
	baseBodyCount := len(baseBodyIds)

	baseContacts := baseIsland.contacts.data
	baseContactCount := len(baseContacts)

	baseJoints := baseIsland.joints.data
	baseJointCount := len(baseJoints)

	parents := make([]int, baseBodyCount)
	contactCounts := make([]int, baseBodyCount)
	jointCounts := make([]int, baseBodyCount)
	ranks := make([]int, baseBodyCount)
	for i := 0; i < baseBodyCount; i++ {
		parents[i] = i
	}

	bodies := world.bodies.data

	// Union over contacts, tracking per-component contact counts.
	for i := 0; i < baseContactCount; i++ {
		bodyIdA := baseContacts[i].bodyIdA
		bodyIdB := baseContacts[i].bodyIdB
		b3Validate(0 <= bodyIdA && bodyIdA < world.bodies.count(), "valid bodyIdA")
		b3Validate(0 <= bodyIdB && bodyIdB < world.bodies.count(), "valid bodyIdB")
		bodyA := &bodies[bodyIdA]
		bodyB := &bodies[bodyIdB]
		islandIndexA := bodyA.islandIndex
		islandIndexB := bodyB.islandIndex

		if islandIndexA != NullIndex && islandIndexB != NullIndex {
			b3Validate(0 <= islandIndexA && islandIndexA < baseBodyCount, "valid islandIndexA")
			b3Validate(0 <= islandIndexB && islandIndexB < baseBodyCount, "valid islandIndexB")
			b3IslandUnion(parents, ranks, islandIndexA, islandIndexB, contactCounts, jointCounts)
			root := b3IslandFindParent(parents, islandIndexA)
			contactCounts[root] += 1
		} else {
			islandIndex := islandIndexA
			if islandIndex == NullIndex {
				islandIndex = islandIndexB
			}
			root := b3IslandFindParent(parents, islandIndex)
			contactCounts[root] += 1
		}
	}

	// Union over joints, tracking per-component joint counts.
	for i := 0; i < baseJointCount; i++ {
		bodyIdA := baseJoints[i].bodyIdA
		bodyIdB := baseJoints[i].bodyIdB
		b3Validate(0 <= bodyIdA && bodyIdA < world.bodies.count(), "valid bodyIdA")
		b3Validate(0 <= bodyIdB && bodyIdB < world.bodies.count(), "valid bodyIdB")
		bodyA := &bodies[bodyIdA]
		bodyB := &bodies[bodyIdB]
		islandIndexA := bodyA.islandIndex
		islandIndexB := bodyB.islandIndex

		if islandIndexA != NullIndex && islandIndexB != NullIndex {
			b3Validate(0 <= islandIndexA && islandIndexA < baseBodyCount, "valid islandIndexA")
			b3Validate(0 <= islandIndexB && islandIndexB < baseBodyCount, "valid islandIndexB")
			b3IslandUnion(parents, ranks, islandIndexA, islandIndexB, contactCounts, jointCounts)
			root := b3IslandFindParent(parents, islandIndexA)
			jointCounts[root] += 1
		} else {
			islandIndex := islandIndexA
			if islandIndex == NullIndex {
				islandIndex = islandIndexB
			}
			root := b3IslandFindParent(parents, islandIndex)
			jointCounts[root] += 1
		}
	}

	// Flatten all parent indices and count connected components.
	componentCount := 0
	for i := 0; i < baseBodyCount; i++ {
		parents[i] = b3IslandFindParent(parents, i)
		if parents[i] == i {
			componentCount += 1
		}
	}

	// Island is still fully connected, no split needed.
	if componentCount == 1 {
		baseIsland.constraintRemoveCount = 0
		return
	}

	// Detach slices from base island before destroying it.
	baseIsland.bodies.data = nil
	baseIsland.contacts.data = nil
	baseIsland.joints.data = nil
	baseIsland = nil

	rootMap := make([]int, baseBodyCount)
	for i := 0; i < baseBodyCount; i++ {
		rootMap[i] = NullIndex
	}

	componentBodyCounts := make([]int, componentCount)
	componentContactCounts := make([]int, componentCount)
	componentJointCounts := make([]int, componentCount)
	islandCount := 0

	for i := 0; i < baseBodyCount; i++ {
		rootIndex := parents[i]
		if rootMap[rootIndex] == NullIndex {
			rootMap[rootIndex] = islandCount
			componentBodyCounts[islandCount] = 0
			componentContactCounts[islandCount] = contactCounts[rootIndex]
			componentJointCounts[islandCount] = jointCounts[rootIndex]
			islandCount += 1
		}
		componentBodyCounts[rootMap[rootIndex]] += 1
	}

	b3Assert(islandCount == componentCount, "islandCount == componentCount")

	islandIds := make([]int, islandCount)

	for i := 0; i < islandCount; i++ {
		newIsland := b3CreateIsland(world, b3AwakeSet)
		islandIds[i] = newIsland.islandId

		newIsland.bodies.reserve(componentBodyCounts[i])
		newIsland.contacts.reserve(componentContactCounts[i])
		newIsland.joints.reserve(componentJointCounts[i])
	}

	// Assign bodies to new islands.
	for i := 0; i < baseBodyCount; i++ {
		bodyId := baseBodyIds[i]
		root := b3IslandFindParent(parents, i)
		newIslandId := islandIds[rootMap[root]]

		body := &world.bodies.data[bodyId]
		newIsland := &world.islands.data[newIslandId]

		body.islandId = newIslandId
		body.islandIndex = newIsland.bodies.count()

		b3Validate(newIsland.bodies.count() < newIsland.bodies.capacity(), "bodies capacity")
		newIsland.bodies.push(bodyId)
	}

	// Assign contacts to the island of their bodies.
	for i := 0; i < baseContactCount; i++ {
		link := baseContacts[i]
		contact := &world.contacts.data[link.contactId]

		bodyA := &world.bodies.data[link.bodyIdA]
		bodyB := &world.bodies.data[link.bodyIdB]
		targetIslandId := bodyA.islandId
		if targetIslandId == NullIndex {
			targetIslandId = bodyB.islandId
		}

		targetIsland := &world.islands.data[targetIslandId]
		contact.islandId = targetIslandId
		contact.islandIndex = targetIsland.contacts.count()

		b3Validate(targetIsland.contacts.count() < targetIsland.contacts.capacity(), "contacts capacity")
		targetIsland.contacts.push(link)
	}

	// Assign joints to the island of their bodies.
	for i := 0; i < baseJointCount; i++ {
		link := baseJoints[i]
		joint := &world.joints.data[link.jointId]

		bodyA := &world.bodies.data[link.bodyIdA]
		bodyB := &world.bodies.data[link.bodyIdB]
		targetIslandId := bodyA.islandId
		if targetIslandId == NullIndex {
			targetIslandId = bodyB.islandId
		}

		targetIsland := &world.islands.data[targetIslandId]
		joint.islandId = targetIslandId
		joint.islandIndex = targetIsland.joints.count()

		b3Validate(targetIsland.joints.count() < targetIsland.joints.capacity(), "joints capacity")
		targetIsland.joints.push(link)
	}

	// Destroy the base island.
	b3DestroyIsland(world, baseId)
}

func b3SplitIslandTask(context any) {
	ticks := GetTicks()
	world := context.(*b3World)

	b3Assert(world.splitIslandId != NullIndex, "world.splitIslandId != NullIndex")

	b3SplitIsland(world, world.splitIslandId)

	world.splitIslandId = NullIndex
	world.profile.SplitIslands += GetMilliseconds(ticks)
}

func b3ValidateIsland(world *b3World, islandId int) {
	if !b3ValidationEnabled || islandId == NullIndex {
		return
	}

	island := &world.islands.data[islandId]
	b3Assert(island.islandId == islandId, "island.islandId == islandId")
	b3Assert(island.setIndex != NullIndex, "island.setIndex != NullIndex")

	{
		b3Assert(island.bodies.count() > 0, "island.bodies.count() > 0")
		b3Assert(island.bodies.count() <= b3GetIdCount(&world.bodyIdPool), "island bodies <= total bodies")

		for i := 0; i < island.bodies.count(); i++ {
			body := &world.bodies.data[island.bodies.data[i]]
			b3Assert(body.islandId == islandId, "body.islandId == islandId")
			b3Assert(body.islandIndex == i, "body.islandIndex == i")
			b3Assert(body.setIndex == island.setIndex, "body.setIndex == island.setIndex")
		}
	}

	if island.contacts.count() > 0 {
		b3Assert(island.contacts.count() <= b3GetIdCount(&world.contactIdPool), "island contacts <= total contacts")

		for i := 0; i < island.contacts.count(); i++ {
			link := &island.contacts.data[i]
			contact := &world.contacts.data[link.contactId]
			b3Assert(contact.setIndex == island.setIndex, "contact.setIndex == island.setIndex")
			b3Assert(contact.islandId == islandId, "contact.islandId == islandId")
			b3Assert(contact.islandIndex == i, "contact.islandIndex == i")
		}
	}

	if island.joints.count() > 0 {
		b3Assert(island.joints.count() <= b3GetIdCount(&world.jointIdPool), "island joints <= total joints")

		for i := 0; i < island.joints.count(); i++ {
			link := &island.joints.data[i]
			joint := &world.joints.data[link.jointId]
			b3Assert(joint.setIndex == island.setIndex, "joint.setIndex == island.setIndex")
			b3Assert(joint.islandId == islandId, "joint.islandId == islandId")
			b3Assert(joint.islandIndex == i, "joint.islandIndex == i")
		}
	}
}
