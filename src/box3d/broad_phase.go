// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import "slices"

const b3CandidateBatch = 32

type b3CandidatePair struct {
	shapeIdA int
	shapeIdB int
}

type b3PairContext struct {
	world          *b3World
	pairKeys       *b3Array[uint64]
	batch          [b3CandidateBatch]b3CandidatePair
	batchCount     int
	checkCompounds bool
}

type b3IndexPair struct {
	a, b int
}

func b3CreateBroadPhase(bp *b3BroadPhase, capacity *Capacity) {
	bp.pairSet = b3CreateSet(int32(MaxInt(32, 2*capacity.ContactCount)))

	staticCapacity := MaxInt(16, capacity.StaticShapeCount)
	bp.trees[StaticBody] = DynamicTreeCreate(staticCapacity)

	kinematicCapacity := 16
	bp.trees[KinematicBody] = DynamicTreeCreate(kinematicCapacity)

	dynamicCapacity := MaxInt(16, capacity.DynamicShapeCount)
	bp.trees[DynamicBody] = DynamicTreeCreate(dynamicCapacity)

	bp.movedSiblings = nil
	bp.crossContext = nil
}

func b3DestroyBroadPhase(bp *b3BroadPhase) {
	for i := 0; i < int(BodyTypeCount); i++ {
		DynamicTreeDestroy(&bp.trees[i])
	}

	b3DestroySet(&bp.pairSet)

	*bp = b3BroadPhase{}
}

func b3BroadPhaseCreateProxy(bp *b3BroadPhase, proxyType BodyType, aabb AABB, categoryBits uint64, shapeIndex int, forcePairCreation bool) int {
	b3Assert(0 <= proxyType && proxyType < BodyTypeCount, "valid proxyType")

	mark := proxyType != StaticBody || forcePairCreation

	proxyId := b3CreateTreeProxyInternal(&bp.trees[proxyType], aabb, categoryBits, uint64(shapeIndex), mark)
	proxyKey := b3ProxyKey(proxyId, proxyType)
	return proxyKey
}

func b3BroadPhaseDestroyProxy(bp *b3BroadPhase, proxyKey int) {
	proxyType := b3ProxyType(proxyKey)
	proxyId := b3ProxyId(proxyKey)

	b3Assert(0 <= proxyType && proxyType < BodyTypeCount, "valid proxyType")
	DynamicTreeDestroyProxy(&bp.trees[proxyType], proxyId)
}

func b3BroadPhaseMoveProxy(bp *b3BroadPhase, proxyKey int, aabb AABB) {
	proxyType := b3ProxyType(proxyKey)
	proxyId := b3ProxyId(proxyKey)

	b3DynamicTreeMoveProxyInternal(&bp.trees[proxyType], proxyId, aabb, true)
}

func b3BroadPhaseMarkProxyMovedSerial(bp *b3BroadPhase, proxyKey int) {
	proxyType := b3ProxyType(proxyKey)
	proxyId := b3ProxyId(proxyKey)
	b3DynamicTreeMarkProxyMovedSerial(&bp.trees[proxyType], proxyId)
}

func b3BroadPhaseMarkProxyMoved(bp *b3BroadPhase, proxyKey int, aabb AABB) {
	proxyType := b3ProxyType(proxyKey)
	proxyId := b3ProxyId(proxyKey)
	b3DynamicTreeMarkProxyMoved(&bp.trees[proxyType], proxyId, aabb)
}

func b3GatherMovedSiblings(tree *DynamicTree, pairIndices []int) int {
	nodes := tree.Nodes
	nodeEnd := int(tree.NodeEnd)

	count := 0

	// Skip the root.
	for pair := 2; pair < nodeEnd; pair += 2 {
		if ((nodes[pair].FlagIndex | nodes[pair+1].FlagIndex) & b3MovedNode) != 0 {
			pairIndices[count] = pair
			count++
		}
	}

	return count
}

func b3ShouldCreatePair(world *b3World, shapeIdA, shapeIdB int) bool {
	shapeA := &world.shapes.data[shapeIdA]
	shapeB := &world.shapes.data[shapeIdB]

	bodyIdA := shapeA.bodyId
	bodyIdB := shapeB.bodyId

	// Are the shapes on the same body?
	if bodyIdA == bodyIdB {
		return false
	}

	// Sensors are handled elsewhere.
	if shapeA.sensorIndex != NullIndex || shapeB.sensorIndex != NullIndex {
		return false
	}

	if !b3ShouldShapesCollide(shapeA.filter, shapeB.filter) {
		return false
	}

	// Does a joint override collision?
	bodyA := &world.bodies.data[bodyIdA]
	bodyB := &world.bodies.data[bodyIdB]
	if !b3ShouldBodiesCollide(world, bodyA, bodyB) {
		return false
	}

	// Custom user filter.
	if (shapeA.flags&b3EnableCustomFiltering) != 0 || (shapeB.flags&b3EnableCustomFiltering) != 0 {
		customFilterFcn := world.customFilterFcn
		if customFilterFcn != nil {
			idA := ShapeId{Index1: int32(shapeIdA + 1), World0: world.worldId, Generation: shapeA.generation}
			idB := ShapeId{Index1: int32(shapeIdB + 1), World0: world.worldId, Generation: shapeB.generation}
			if !customFilterFcn(idA, idB, world.customFilterContext) {
				return false
			}
		}
	}

	return true
}

type b3CompoundPairContext struct {
	pairContext     *b3PairContext
	pairSet         *b3HashSet
	compoundShapeId int
	otherShapeId    int
}

func b3CompoundChildCallback(proxyId int, userData uint64, context any) bool {
	_ = proxyId

	compoundContext := context.(*b3CompoundPairContext)
	childIndex := int(userData)

	key := b3ShapePairKey(compoundContext.compoundShapeId, compoundContext.otherShapeId, childIndex)
	if !b3ContainsKey(compoundContext.pairSet, key) {
		compoundContext.pairContext.pairKeys.push(key)
	}

	return true
}

func b3EmitCompoundPairs(context *b3PairContext, compoundShapeId, otherShapeId int) {
	world := context.world

	compoundShape := &world.shapes.data[compoundShapeId]
	otherShape := &world.shapes.data[otherShapeId]

	otherProxyKey := otherShape.proxyKey
	b3Assert(otherProxyKey != NullIndex, "otherProxyKey != NullIndex")
	otherAABB := DynamicTreeGetAABB(&world.broadPhase.trees[b3ProxyType(otherProxyKey)], b3ProxyId(otherProxyKey))

	compoundTransform := ToRelativeTransform(b3GetBodyTransform(world, compoundShape.bodyId), PosZero)
	localAABB := AABBTransform(InvertTransform(compoundTransform), otherAABB)

	compoundContext := b3CompoundPairContext{
		pairContext:     context,
		pairSet:         &world.broadPhase.pairSet,
		compoundShapeId: compoundShapeId,
		otherShapeId:    otherShapeId,
	}

	startCount := context.pairKeys.count()

	view := b3GetCompoundTreeView(compoundShape.compound)
	b3TreeViewQuery(&view, localAABB, DefaultMaskBits, false, b3CompoundChildCallback, &compoundContext)

	if context.pairKeys.count() > startCount && !b3ShouldCreatePair(world, compoundShapeId, otherShapeId) {
		context.pairKeys.resize(startCount)
	}
}

func b3FlushCandidatePairs(context *b3PairContext) {
	world := context.world
	bp := &world.broadPhase

	count1 := context.batchCount
	context.batchCount = 0

	var plain [b3CandidateBatch]b3CandidatePair
	plainCount := 0

	if context.checkCompounds {
		shapes := world.shapes.data
		for i := 0; i < count1; i++ {
			candidate := context.batch[i]
			compoundA := shapes[candidate.shapeIdA].shapeType == CompoundShape
			compoundB := shapes[candidate.shapeIdB].shapeType == CompoundShape

			if compoundA {
				b3Assert(!compoundB, "compound vs compound not supported")
				b3EmitCompoundPairs(context, candidate.shapeIdA, candidate.shapeIdB)
			} else if compoundB {
				b3EmitCompoundPairs(context, candidate.shapeIdB, candidate.shapeIdA)
			} else {
				plain[plainCount] = candidate
				plainCount++
			}
		}
	} else {
		copy(plain[:count1], context.batch[:count1])
		plainCount = count1
	}

	var keys [b3CandidateBatch]uint64
	var hashes [b3CandidateBatch]uint32
	for i := 0; i < plainCount; i++ {
		keys[i] = b3ShapePairKey(plain[i].shapeIdA, plain[i].shapeIdB, 0)
		hashes[i] = b3KeyHash(keys[i])
	}

	// Cull existing pairs.
	var candidates [b3CandidateBatch]b3CandidatePair
	count2 := 0
	for i := 0; i < plainCount; i++ {
		if !b3ContainsHashedKey(&bp.pairSet, keys[i], hashes[i]) {
			candidates[count2] = plain[i]
			keys[count2] = keys[i]
			count2++
		}
	}

	// Filter candidates.
	for i := 0; i < count2; i++ {
		if b3ShouldCreatePair(world, candidates[i].shapeIdA, candidates[i].shapeIdB) {
			context.pairKeys.push(keys[i])
		}
	}
}

func b3AddCandidatePair(shapeIdA, shapeIdB int, context *b3PairContext) {
	candidate := &context.batch[context.batchCount]
	candidate.shapeIdA = MinInt(shapeIdA, shapeIdB)
	candidate.shapeIdB = MaxInt(shapeIdA, shapeIdB)
	context.batchCount++
	if context.batchCount == b3CandidateBatch {
		b3FlushCandidatePairs(context)
	}
}

func b3TestPair(a, b *TreeNode) bool {
	if ((a.FlagIndex | b.FlagIndex) & b3MovedNode) == 0 {
		return false
	}
	return AABBOverlaps(a.AABB, b.AABB)
}

func b3CollideProxyAndSubtree(proxy *TreeNode, nodes []TreeNode, pair int, context *b3PairContext) {
	proxyMark := proxy.FlagIndex & b3MovedNode
	proxyAABB := proxy.AABB
	shapeId := int(proxy.Height)

	var stack [b3TreeStackSize]int
	stackCount := 0
	stack[stackCount] = pair
	stackCount++

	for stackCount > 0 {
		stackCount--
		pair = stack[stackCount]
		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]
			if ((node.FlagIndex | proxyMark) & b3MovedNode) == 0 {
				continue
			}

			if !AABBOverlaps(proxyAABB, node.AABB) {
				continue
			}

			if b3IsLeaf(node) {
				b3AddCandidatePair(shapeId, int(node.Height), context)
			} else {
				if stackCount < b3TreeStackSize {
					stack[stackCount] = b3GetLeftChild(node)
					stackCount++
				} else {
					b3Assert(stackCount < b3TreeStackSize, "tree stack overflow")
				}
			}
		}
	}
}

func b3VisitPair(arrayA, arrayB []TreeNode, nodeA, nodeB *TreeNode, stack *[b3TreeStackSize]b3IndexPair, stackCount *int, context *b3PairContext) {
	if !b3TestPair(nodeA, nodeB) {
		return
	}

	leafA := b3IsLeaf(nodeA)
	leafB := b3IsLeaf(nodeB)
	if leafA && leafB {
		b3AddCandidatePair(int(nodeA.Height), int(nodeB.Height), context)
	} else if leafA {
		b3CollideProxyAndSubtree(nodeA, arrayB, b3GetLeftChild(nodeB), context)
	} else if leafB {
		b3CollideProxyAndSubtree(nodeB, arrayA, b3GetLeftChild(nodeA), context)
	} else {
		if *stackCount < b3TreeStackSize {
			stack[*stackCount] = b3IndexPair{a: b3GetLeftChild(nodeA), b: b3GetLeftChild(nodeB)}
			*stackCount += 1
		} else {
			b3Assert(*stackCount < b3TreeStackSize, "tree stack overflow")
		}
	}
}

func b3CollideCrossPairs(arrayA, arrayB []TreeNode, subtreeA, subtreeB *TreeNode, context *b3PairContext) {
	var stack [b3TreeStackSize]b3IndexPair
	stackCount := 0

	b3VisitPair(arrayA, arrayB, subtreeA, subtreeB, &stack, &stackCount, context)

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		for i := 0; i < 2; i++ {
			for j := 0; j < 2; j++ {
				b3VisitPair(arrayA, arrayB, &arrayA[pair.a+i], &arrayB[pair.b+j], &stack, &stackCount, context)
			}
		}
	}
}

func b3SelfPairsTask(startIndex, endIndex, workerIndex int, context any) {
	world := context.(*b3World)
	bp := &world.broadPhase
	tree := &bp.trees[DynamicBody]
	nodes := tree.Nodes
	siblingIndices := bp.movedSiblings

	pairContext := b3PairContext{
		world:    world,
		pairKeys: &world.taskContexts.data[workerIndex].pairKeys,
	}

	for i := startIndex; i < endIndex; i++ {
		nodeIndex := siblingIndices[i]
		b3CollideCrossPairs(nodes, nodes, &nodes[nodeIndex], &nodes[nodeIndex+1], &pairContext)
	}

	b3FlushCandidatePairs(&pairContext)
}

func b3GatherCrossSeeds(treeA, treeB *DynamicTree, seeds []b3NodePair) int {
	nodesA := treeA.Nodes
	nodesB := treeB.Nodes

	var queue [2 * b3CrossSeedCount]b3NodePair
	mask := 2*b3CrossSeedCount - 1
	head := 0
	tail := 0

	rootA := &nodesA[b3RootNode]
	rootB := &nodesB[b3RootNode]
	if b3TestPair(rootA, rootB) {
		queue[tail&mask] = b3NodePair{a: *rootA, b: *rootB}
		tail++
	}

	seedCount := 0
	for head < tail && seedCount+(tail-head)+3 < b3CrossSeedCount {
		pair := queue[head&mask]
		head++

		if b3IsLeaf(&pair.a) || b3IsLeaf(&pair.b) {
			seeds[seedCount] = pair
			seedCount++
			continue
		}

		leftA := b3GetLeftChild(&pair.a)
		leftB := b3GetLeftChild(&pair.b)

		for i := 0; i < 2; i++ {
			for j := 0; j < 2; j++ {
				if b3TestPair(&nodesA[leftA+i], &nodesB[leftB+j]) {
					queue[tail&mask] = b3NodePair{a: nodesA[leftA+i], b: nodesB[leftB+j]}
					tail++
				}
			}
		}
	}

	for head < tail {
		seeds[seedCount] = queue[head&mask]
		seedCount++
		head++
	}

	return seedCount
}

func b3CrossPairsTask(startIndex, endIndex, workerIndex int, context any) {
	crossContext := context.(*b3CrossContext)
	world := crossContext.world
	bp := &world.broadPhase
	staticNodes := bp.trees[StaticBody].Nodes
	kinematicNodes := bp.trees[KinematicBody].Nodes
	dynamicNodes := bp.trees[DynamicBody].Nodes

	pairContext := b3PairContext{
		world:    world,
		pairKeys: &world.taskContexts.data[workerIndex].pairKeys,
	}

	staticEnd := MinInt(endIndex, crossContext.staticSeedCount)

	pairContext.checkCompounds = crossContext.checkCompounds
	for i := startIndex; i < staticEnd; i++ {
		seed := crossContext.seeds[i]
		b3CollideCrossPairs(dynamicNodes, staticNodes, &seed.a, &seed.b, &pairContext)
	}
	b3FlushCandidatePairs(&pairContext)

	pairContext.checkCompounds = false
	for i := MaxInt(startIndex, crossContext.staticSeedCount); i < endIndex; i++ {
		seed := crossContext.seeds[i]
		b3CollideCrossPairs(dynamicNodes, kinematicNodes, &seed.a, &seed.b, &pairContext)
	}
	b3FlushCandidatePairs(&pairContext)
}

func b3UpdateTreesTask(context any) {
	world := context.(*b3World)
	DynamicTreeRebuild(&world.broadPhase.trees[DynamicBody], false)
	DynamicTreeRebuild(&world.broadPhase.trees[KinematicBody], false)
}

func b3BeginPairs(world *b3World) bool {
	bp := &world.broadPhase

	needUpdate := b3HasTreeMoved(&bp.trees[StaticBody])
	needUpdate = needUpdate || b3NeedsRebuild(&bp.trees[KinematicBody])
	needUpdate = needUpdate || b3NeedsRebuild(&bp.trees[DynamicBody])

	if !needUpdate {
		return false
	}

	for i := 0; i < world.workerCount; i++ {
		world.taskContexts.data[i].pairKeys.clear()
	}

	dynamicTree := &bp.trees[DynamicBody]
	pairCapacity := MaxInt(int(dynamicTree.NodeEnd)/2, 1)
	if cap(bp.movedSiblings) < pairCapacity {
		bp.movedSiblings = make([]int, pairCapacity)
	} else {
		bp.movedSiblings = bp.movedSiblings[:pairCapacity]
	}
	dynamicMoveCount := b3GatherMovedSiblings(dynamicTree, bp.movedSiblings)

	if bp.crossContext == nil {
		bp.crossContext = &b3CrossContext{}
	}
	crossContext := bp.crossContext

	staticSeedCount := b3GatherCrossSeeds(dynamicTree, &bp.trees[StaticBody], crossContext.seeds[:b3CrossSeedCount])
	b3Assert(staticSeedCount <= b3CrossSeedCount, "staticSeedCount <= b3CrossSeedCount")
	kinematicSeedCount := b3GatherCrossSeeds(dynamicTree, &bp.trees[KinematicBody], crossContext.seeds[staticSeedCount:])
	b3Assert(kinematicSeedCount <= b3CrossSeedCount, "kinematicSeedCount <= b3CrossSeedCount")

	crossContext.world = world
	crossContext.staticSeedCount = staticSeedCount
	crossContext.crossMoveCount = staticSeedCount + kinematicSeedCount
	crossContext.dynamicMoveCount = dynamicMoveCount
	crossContext.checkCompounds = world.compoundShapeCount > 0

	b3StageParallelFor(world, TaskPairs, b3CrossPairsTask, crossContext.crossMoveCount, 1, crossContext)

	return true
}

func b3StageSelfPairs(world *b3World) {
	b3StageParallelFor(world, TaskPairs, b3SelfPairsTask, world.broadPhase.crossContext.dynamicMoveCount, 64, world)
}

func b3EndPairs(world *b3World) {
	bp := &world.broadPhase
	bp.crossContext = nil

	b3DynamicTreeClearMoved(&bp.trees[StaticBody])

	// Update stale trees.
	b3StageDeferredTask(world.stepContext, TaskTreeRebuild, b3UpdateTreesTask, world)

	pairCount := 0
	for i := 0; i < world.workerCount; i++ {
		pairCount += world.taskContexts.data[i].pairKeys.count()
	}

	pairKeys := make([]uint64, pairCount)
	keyCount := 0
	for i := 0; i < world.workerCount; i++ {
		workerKeys := world.taskContexts.data[i].pairKeys.data
		if len(workerKeys) > 0 {
			copy(pairKeys[keyCount:], workerKeys)
			keyCount += len(workerKeys)
		}
	}

	b3Assert(keyCount == pairCount, "keyCount == pairCount")

	slices.Sort(pairKeys)

	for i := 0; i < keyCount; i++ {
		key := pairKeys[i]

		duplicate := i > 0 && key == pairKeys[i-1]
		b3Validate(!duplicate, "duplicate broadphase pair key")
		if duplicate {
			continue
		}

		shapeIdA := int((key >> (64 - ShapePower)) & ShapeMask)
		shapeIdB := int((key >> (64 - 2*ShapePower)) & ShapeMask)
		childIndex := int(key & ChildMask)

		shapeA := &world.shapes.data[shapeIdA]
		shapeB := &world.shapes.data[shapeIdB]

		b3CreateContact(world, shapeA, shapeB, childIndex)
	}

	bp.movedSiblings = bp.movedSiblings[:0]

	b3ValidateSolverSets(world)
}

func b3BroadPhaseTestOverlap(bp *b3BroadPhase, proxyKeyA, proxyKeyB int) bool {
	typeIndexA := b3ProxyType(proxyKeyA)
	proxyIdA := b3ProxyId(proxyKeyA)
	typeIndexB := b3ProxyType(proxyKeyB)
	proxyIdB := b3ProxyId(proxyKeyB)

	aabbA := DynamicTreeGetAABB(&bp.trees[typeIndexA], proxyIdA)
	aabbB := DynamicTreeGetAABB(&bp.trees[typeIndexB], proxyIdB)
	return AABBOverlaps(aabbA, aabbB)
}

func b3BroadPhaseGetShapeIndex(bp *b3BroadPhase, proxyKey int) int {
	typeIndex := b3ProxyType(proxyKey)
	proxyId := b3ProxyId(proxyKey)
	return int(DynamicTreeGetUserData(&bp.trees[typeIndex], proxyId))
}

func b3ValidateBroadPhase(bp *b3BroadPhase) {
	DynamicTreeValidate(&bp.trees[DynamicBody])
	DynamicTreeValidate(&bp.trees[KinematicBody])
}

func b3ValidateNoMoved(bp *b3BroadPhase) {
	if !b3ValidationEnabled {
		return
	}
	for j := 0; j < int(BodyTypeCount); j++ {
		DynamicTreeValidateNoMoved(&bp.trees[j])
	}
}
