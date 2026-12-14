// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT

package box3d

import (
	"encoding/binary"
	"math"
	"os"
	"sync/atomic"
	"unsafe"
)

const (
	b3TreeStackSize = 512

	b3MovedNode     uint32 = 1 << 30
	b3LeafNode      uint32 = 1 << 31
	b3NodeIndexMask uint32 = 0xFFFFFFFF &^ (b3MovedNode | b3LeafNode)

	// Used to indicate empty nodes. It also passes as a leaf so that internal node
	// processing will naturally skip it.
	b3EmptyNode uint32 = b3NodeIndexMask | b3LeafNode

	b3RootNode = 0
)

func b3IsLeaf(node *TreeNode) bool {
	return (node.FlagIndex & b3LeafNode) == b3LeafNode
}

func b3IsNodeMoved(node *TreeNode) bool {
	return (node.FlagIndex & b3MovedNode) == b3MovedNode
}

func b3IsEmptyNode(node *TreeNode) bool {
	return node.FlagIndex == b3EmptyNode
}

func b3GetLeftChild(node *TreeNode) int {
	return int(node.FlagIndex & b3NodeIndexMask)
}

func b3GetProxyId(node *TreeNode) int {
	return int(node.FlagIndex & b3NodeIndexMask)
}

func b3GetRootPair(nodes []TreeNode) int {
	root := &nodes[b3RootNode]
	if b3IsLeaf(root) {
		return b3RootNode
	}
	return b3GetLeftChild(root)
}

func b3MakeEmptyNode() TreeNode {
	posInf := float32(math.Inf(1))
	negInf := float32(math.Inf(-1))
	return TreeNode{
		AABB: AABB{
			LowerBound: Vec3{X: posInf, Y: posInf, Z: posInf},
			UpperBound: Vec3{X: negInf, Y: negInf, Z: negInf},
		},
		FlagIndex: b3EmptyNode,
		Height:    0,
	}
}

type b3TreeView struct {
	nodes   []TreeNode
	proxies []TreeProxy
}

func b3MakeTreeView(tree *DynamicTree) b3TreeView {
	return b3TreeView{
		nodes:   tree.Nodes,
		proxies: tree.Proxies,
	}
}

func b3HasTreeMoved(tree *DynamicTree) bool {
	return b3IsNodeMoved(&tree.Nodes[b3RootNode])
}

func b3NeedsRebuild(tree *DynamicTree) bool {
	return b3IsNodeMoved(&tree.Nodes[b3RootNode]) || !tree.DFSOrdered
}

// DynamicTreeGetUserData returns the user data stored for a proxy.
func DynamicTreeGetUserData(tree *DynamicTree, proxyId int) uint64 {
	return tree.Proxies[proxyId].UserData
}

// DynamicTreeGetAABB returns the AABB of a proxy.
func DynamicTreeGetAABB(tree *DynamicTree, proxyId int) AABB {
	return tree.Nodes[tree.Proxies[proxyId].Node].AABB
}

// The free sibling pair list is chained through the parent index of their first node. A pair comes from the
// free list when there is one and from the bump pointer otherwise. A rebuild empties the free list, so
// allocations can just bump.
func b3AllocateSiblingPair(tree *DynamicTree) int {
	// Allocate from free list.
	if tree.PairFreeList != NullIndex {
		pair := int(tree.PairFreeList)
		tree.PairFreeList = tree.Parents[pair]
		return pair
	}

	// Extend the bump allocator if needed.
	if tree.NodeEnd+2 > tree.NodeCapacity {
		oldCapacity := int(tree.NodeCapacity)
		newCapacity := oldCapacity + (oldCapacity >> 1)
		newCapacity += newCapacity & 1

		newNodes := make([]TreeNode, newCapacity)
		copy(newNodes, tree.Nodes)
		tree.Nodes = newNodes

		newParents := make([]int32, newCapacity)
		copy(newParents, tree.Parents)
		tree.Parents = newParents

		tree.NodeCapacity = int32(newCapacity)

		// The spare has to match, the rebuild allocates it again.
		tree.SwapNodes = nil
	}

	pair := int(tree.NodeEnd)
	tree.NodeEnd += 2
	return pair
}

func b3FreePair(tree *DynamicTree, pair int) {
	b3Assert((pair&1) == 0 && 2 <= pair && pair < int(tree.NodeEnd), "valid pair")
	tree.Nodes[pair] = b3MakeEmptyNode()
	tree.Nodes[pair+1] = b3MakeEmptyNode()
	tree.Parents[pair] = tree.PairFreeList
	tree.Parents[pair+1] = NullIndex
	tree.PairFreeList = int32(pair)
}

// DynamicTreeCreate constructs a dynamic tree and initializes the node and proxy pools.
func DynamicTreeCreate(proxyCapacity int) DynamicTree {
	capacity := MaxInt(proxyCapacity, 16)

	var tree DynamicTree
	tree.Version = DynamicTreeVersion

	// A tree of n proxies has 2n - 1 nodes plus the empty node beside the root
	tree.NodeCapacity = int32(2 * capacity)
	tree.Nodes = make([]TreeNode, tree.NodeCapacity)
	tree.Parents = make([]int32, tree.NodeCapacity)
	tree.PairFreeList = NullIndex

	// The root and the empty node always exist
	tree.Nodes[b3RootNode] = b3MakeEmptyNode()
	tree.Nodes[b3RootNode+1] = b3MakeEmptyNode()
	tree.Parents[b3RootNode] = NullIndex
	tree.Parents[b3RootNode+1] = NullIndex

	// This is the bump index.
	tree.NodeEnd = 2
	tree.DFSOrdered = true

	tree.ProxyCapacity = int32(capacity)
	tree.ProxyCount = 0
	tree.Proxies = make([]TreeProxy, tree.ProxyCapacity)

	// Build a linked list for the free list.
	for i := int32(0); i < tree.ProxyCapacity-1; i++ {
		tree.Proxies[i].Node = NullIndex
		tree.Proxies[i].Next = i + 1
	}

	tree.Proxies[tree.ProxyCapacity-1].Node = NullIndex
	tree.Proxies[tree.ProxyCapacity-1].Next = NullIndex
	tree.ProxyFreeList = 0

	return tree
}

// DynamicTreeDestroy releases all buffers owned by the tree.
func DynamicTreeDestroy(tree *DynamicTree) {
	*tree = DynamicTree{}
}

// Allocate a proxy from the pool. Grow the pool if necessary.
func b3AllocateProxy(tree *DynamicTree) int {
	// Expand the pool as needed.
	if tree.ProxyFreeList == NullIndex {
		b3Assert(tree.ProxyCount == tree.ProxyCapacity, "proxyCount == proxyCapacity")

		// The free list is empty. Rebuild a bigger pool.
		// A restored pool can have capacity 1, so guarantee strict growth.
		oldCapacity := int(tree.ProxyCapacity)
		tree.ProxyCapacity += int32(MaxInt(oldCapacity>>1, 1))
		newProxies := make([]TreeProxy, tree.ProxyCapacity)
		copy(newProxies, tree.Proxies)
		tree.Proxies = newProxies

		// Build a linked list for the free list.
		for i := int32(oldCapacity); i < tree.ProxyCapacity-1; i++ {
			tree.Proxies[i].Node = NullIndex
			tree.Proxies[i].Next = i + 1
		}

		tree.Proxies[tree.ProxyCapacity-1].Node = NullIndex
		tree.Proxies[tree.ProxyCapacity-1].Next = NullIndex
		tree.ProxyFreeList = int32(oldCapacity)
	}

	// Peel a proxy off the free list.
	proxyIndex := int(tree.ProxyFreeList)
	tree.ProxyFreeList = tree.Proxies[proxyIndex].Next
	tree.Proxies[proxyIndex] = TreeProxy{
		Node: NullIndex,
		Next: NullIndex,
	}
	tree.ProxyCount++
	return proxyIndex
}

// Return a proxy to the pool.
func b3FreeProxy(tree *DynamicTree, proxyId int) {
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")
	b3Assert(0 < tree.ProxyCount, "proxyCount > 0")
	tree.Proxies[proxyId].Node = NullIndex
	tree.Proxies[proxyId].Next = tree.ProxyFreeList
	tree.ProxyFreeList = int32(proxyId)
	tree.ProxyCount--
}

func b3GetNodeHeight(node *TreeNode) int {
	if b3IsLeaf(node) {
		return 0
	}
	return int(node.Height)
}

// The internal node above a children pair.
func b3MakeInternalNode(nodes []TreeNode, pair int) TreeNode {
	c1 := &nodes[pair]
	c2 := &nodes[pair+1]

	return TreeNode{
		AABB:      AABBUnion(c1.AABB, c2.AABB),
		FlagIndex: uint32(pair) | ((c1.FlagIndex | c2.FlagIndex) & b3MovedNode),
		Height:    int32(1 + MaxInt(b3GetNodeHeight(c1), b3GetNodeHeight(c2))),
	}
}

func b3MakeLeafNode(aabb AABB, proxyId int, userData uint64, moved bool) TreeNode {
	flags := uint32(proxyId) | b3LeafNode
	if moved {
		flags |= b3MovedNode
	}
	return TreeNode{
		AABB:      aabb,
		FlagIndex: flags,
		Height:    int32(uint32(userData)),
	}
}

// A node landed at a new index, so tell what hangs below it.
func b3LinkChildren(tree *DynamicTree, nodeIndex int) {
	node := &tree.Nodes[nodeIndex]
	if b3IsLeaf(node) {
		tree.Proxies[b3GetProxyId(node)].Node = int32(nodeIndex)
	} else {
		pair := b3GetLeftChild(node)
		tree.Parents[pair] = int32(nodeIndex)
		tree.Parents[pair+1] = int32(nodeIndex)
	}
}

// The sweep refit visits indices from high to low, so it needs every child above its parent.
func b3IsNodeOrdered(nodes []TreeNode, nodeIndex int) bool {
	node := &nodes[nodeIndex]
	return b3IsLeaf(node) || nodeIndex < b3GetLeftChild(node)
}

// Greedy algorithm for sibling selection using the SAH.
func b3FindBestSibling(tree *DynamicTree, boxD AABB) int {
	centerD := AABBCenter(boxD)
	areaD := b3Perimeter(boxD)

	nodes := tree.Nodes
	nodeIndex := b3RootNode

	if b3IsLeaf(&nodes[nodeIndex]) {
		return nodeIndex
	}

	rootBox := nodes[nodeIndex].AABB

	// Area of current node
	areaBase := b3Perimeter(rootBox)

	// Area of inflated node
	directCost := b3Perimeter(AABBUnion(rootBox, boxD))
	inheritedCost := float32(0.0)

	bestSibling := nodeIndex
	bestCost := directCost

	// Descend the tree, following a single greedy path.
	for {
		child1 := b3GetLeftChild(&nodes[nodeIndex])
		child2 := child1 + 1

		// Cost of creating a new parent for this node and the new leaf
		cost := directCost + inheritedCost

		// Sometimes there are multiple identical costs within tolerance.
		// This breaks the ties using the centroid distance.
		if cost < bestCost {
			bestSibling = nodeIndex
			bestCost = cost
		}

		// Inheritance cost seen by children
		inheritedCost += directCost - areaBase

		leaf1 := b3IsLeaf(&nodes[child1])
		leaf2 := b3IsLeaf(&nodes[child2])

		// Cost of descending into child 1
		lowerCost1 := fltMax
		box1 := nodes[child1].AABB
		directCost1 := b3Perimeter(AABBUnion(box1, boxD))
		area1 := float32(0.0)
		if leaf1 {
			// Child 1 is a leaf
			// Cost of creating new node and increasing area of node P
			cost1 := directCost1 + inheritedCost
			if cost1 < bestCost {
				bestSibling = child1
				bestCost = cost1
			}
		} else {
			// Child 1 is an internal node
			area1 = b3Perimeter(box1)

			// Lower bound cost of inserting under child 1.
			lowerCost1 = inheritedCost + directCost1 + MinFloat(areaD-area1, 0.0)
		}

		// Cost of descending into child 2
		lowerCost2 := fltMax
		box2 := nodes[child2].AABB
		directCost2 := b3Perimeter(AABBUnion(box2, boxD))
		area2 := float32(0.0)
		if leaf2 {
			cost2 := directCost2 + inheritedCost
			if cost2 < bestCost {
				bestSibling = child2
				bestCost = cost2
			}
		} else {
			area2 = b3Perimeter(box2)
			lowerCost2 = inheritedCost + directCost2 + MinFloat(areaD-area2, 0.0)
		}

		if leaf1 && leaf2 {
			break
		}

		// Can the cost possibly be decreased?
		if bestCost <= lowerCost1 && bestCost <= lowerCost2 {
			break
		}

		if lowerCost1 == lowerCost2 && !leaf1 {
			b3Assert(lowerCost1 < fltMax, "lowerCost1 < fltMax")
			b3Assert(lowerCost2 < fltMax, "lowerCost2 < fltMax")

			// No clear choice based on lower bound surface area. This can happen when both
			// children fully contain D. Fall back to node distance.
			d1 := Sub(AABBCenter(box1), centerD)
			d2 := Sub(AABBCenter(box2), centerD)
			lowerCost1 = LengthSquared(d1)
			lowerCost2 = LengthSquared(d2)
		}

		// Descend
		if lowerCost1 < lowerCost2 && !leaf1 {
			nodeIndex = child1
			areaBase = area1
			directCost = directCost1
		} else {
			nodeIndex = child2
			areaBase = area2
			directCost = directCost2
		}
	}

	return bestSibling
}

// Swap a child of A with a grandchild under the other child.
// Example swapping B with G:
// (A (B (D E) C (F G)) -> (A (G) C (F B (D E))
func b3SwapNodes(tree *DynamicTree, iDown, iUp int) {
	nodes := tree.Nodes
	nodes[iDown], nodes[iUp] = nodes[iUp], nodes[iDown]
	b3LinkChildren(tree, iDown)
	b3LinkChildren(tree, iUp)

	if !b3IsNodeOrdered(nodes, iDown) || !b3IsNodeOrdered(nodes, iUp) {
		tree.DFSOrdered = false
	}

	// The sibling of the node that went down holds a different subtree now
	iC := iDown ^ 1
	nodes[iC] = b3MakeInternalNode(nodes, b3GetLeftChild(&nodes[iC]))
}

// Perform a left or right rotation if node A is imbalanced.
// Tree: (A (B (D E) C (F G))
func b3RotateNodes(tree *DynamicTree, iA int) {
	nodes := tree.Nodes
	A := &nodes[iA]
	b3Assert(!b3IsLeaf(A), "A is not leaf")

	iB := b3GetLeftChild(A)
	iC := iB + 1
	B := &nodes[iB]
	C := &nodes[iC]

	leafB := b3IsLeaf(B)
	leafC := b3IsLeaf(C)
	if leafB && leafC {
		return
	}

	bestDown := NullIndex
	bestUp := NullIndex
	bestDelta := float32(0.0)

	if !leafC {
		// Swap B with F or G
		iF := b3GetLeftChild(C)
		iG := iF + 1
		areaC := b3Perimeter(C.AABB)

		// B <-> F then C (B G)
		deltaBF := b3Perimeter(AABBUnion(B.AABB, nodes[iG].AABB)) - areaC
		if deltaBF < bestDelta {
			bestDown = iB
			bestUp = iF
			bestDelta = deltaBF
		}

		// B <-> G then C (F B)
		deltaBG := b3Perimeter(AABBUnion(B.AABB, nodes[iF].AABB)) - areaC
		if deltaBG < bestDelta {
			bestDown = iB
			bestUp = iG
			bestDelta = deltaBG
		}
	}

	if !leafB {
		// Swap C with D or E
		iD := b3GetLeftChild(B)
		iE := iD + 1
		areaB := b3Perimeter(B.AABB)

		// C <-> D then B (C E)
		deltaCD := b3Perimeter(AABBUnion(C.AABB, nodes[iE].AABB)) - areaB
		if deltaCD < bestDelta {
			bestDown = iC
			bestUp = iD
			bestDelta = deltaCD
		}

		// C <-> E then B (D C)
		deltaCE := b3Perimeter(AABBUnion(C.AABB, nodes[iD].AABB)) - areaB
		if deltaCE < bestDelta {
			bestDown = iC
			bestUp = iE
			bestDelta = deltaCE
		}
	}

	if bestDown != NullIndex {
		b3SwapNodes(tree, bestDown, bestUp)
	}
}

func b3InsertLeaf(tree *DynamicTree, aabb AABB, proxyId int, moved bool, shouldRotate bool) {
	proxy := &tree.Proxies[proxyId]
	leaf := b3MakeLeafNode(aabb, proxyId, proxy.UserData, moved)

	if b3IsEmptyNode(&tree.Nodes[b3RootNode]) {
		tree.Nodes[b3RootNode] = leaf
		proxy.Node = b3RootNode
		return
	}

	sibling := b3FindBestSibling(tree, aabb)

	// The sibling's position becomes the new parent. The sibling moves down into a new pair
	// beside the leaf, which puts it below its own children when it is internal.
	pair := b3AllocateSiblingPair(tree)
	nodes := tree.Nodes
	parents := tree.Parents

	nodes[pair] = nodes[sibling]
	nodes[pair+1] = leaf
	parents[pair] = int32(sibling)
	parents[pair+1] = int32(sibling)
	b3LinkChildren(tree, pair)
	proxy.Node = int32(pair + 1)

	nodes[sibling] = b3MakeInternalNode(nodes, pair)

	if !b3IsNodeOrdered(nodes, sibling) || !b3IsNodeOrdered(nodes, pair) {
		tree.DFSOrdered = false
	}

	// Walk back up the tree refitting ancestors, the root included.
	index := sibling
	for index != NullIndex {
		if shouldRotate {
			b3RotateNodes(tree, index)
		}

		nodes[index] = b3MakeInternalNode(nodes, b3GetLeftChild(&nodes[index]))
		index = int(parents[index])
	}
}

func b3RemoveLeaf(tree *DynamicTree, proxyId int) {
	nodes := tree.Nodes
	parents := tree.Parents

	leaf := int(tree.Proxies[proxyId].Node)
	b3Assert(0 <= leaf && leaf < int(tree.NodeEnd), "leaf in range")
	b3Assert(b3IsLeaf(&nodes[leaf]) && b3GetProxyId(&nodes[leaf]) == proxyId, "valid leaf proxy")

	if leaf == b3RootNode {
		nodes[b3RootNode] = b3MakeEmptyNode()
		return
	}

	// The sibling takes the parent's position and the pair is freed. This keeps the order,
	// the sibling only moves down.
	parent := int(parents[leaf])
	nodes[parent] = nodes[leaf^1]
	b3LinkChildren(tree, parent)
	b3FreePair(tree, leaf & ^1)

	// Update ancestors.
	index := int(parents[parent])
	for index != NullIndex {
		nodes[index] = b3MakeInternalNode(nodes, b3GetLeftChild(&nodes[index]))
		index = int(parents[index])
	}
}

// b3CreateTreeProxyInternal creates a proxy in the tree as a leaf node.
func b3CreateTreeProxyInternal(tree *DynamicTree, aabb AABB, categoryBits uint64, userData uint64, markMoved bool) int {
	b3Validate(IsValidAABB(aabb), "IsValidAABB(aabb)")

	proxyId := b3AllocateProxy(tree)

	proxy := &tree.Proxies[proxyId]
	proxy.CategoryBits = categoryBits
	proxy.UserData = userData

	b3InsertLeaf(tree, aabb, proxyId, markMoved, true)

	return proxyId
}

// DynamicTreeCreateProxy creates a proxy with the given AABB, category bits, and user data.
func DynamicTreeCreateProxy(tree *DynamicTree, aabb AABB, categoryBits uint64, userData uint64) int {
	return b3CreateTreeProxyInternal(tree, aabb, categoryBits, userData, false)
}

// DynamicTreeDestroyProxy destroys a proxy and removes its leaf from the tree.
func DynamicTreeDestroyProxy(tree *DynamicTree, proxyId int) {
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")

	b3RemoveLeaf(tree, proxyId)
	b3FreeProxy(tree, proxyId)
}

// DynamicTreeGetProxyCount returns the number of active proxies in the tree.
func DynamicTreeGetProxyCount(tree *DynamicTree) int {
	return int(tree.ProxyCount)
}

func b3DynamicTreeMoveProxyInternal(tree *DynamicTree, proxyId int, aabb AABB, markMoved bool) {
	b3Validate(IsValidAABB(aabb), "IsValidAABB(aabb)")
	h := Huge()
	b3Validate(aabb.UpperBound.X-aabb.LowerBound.X < h, "aabb x extent < Huge")
	b3Validate(aabb.UpperBound.Y-aabb.LowerBound.Y < h, "aabb y extent < Huge")
	b3Validate(aabb.UpperBound.Z-aabb.LowerBound.Z < h, "aabb z extent < Huge")
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")

	b3RemoveLeaf(tree, proxyId)

	b3InsertLeaf(tree, aabb, proxyId, markMoved, false)
}

// DynamicTreeMoveProxy moves a proxy to a new AABB by removing and reinserting into the tree.
func DynamicTreeMoveProxy(tree *DynamicTree, proxyId int, aabb AABB) {
	b3DynamicTreeMoveProxyInternal(tree, proxyId, aabb, false)
}

// DynamicTreeEnlargeProxy enlarges a proxy and its ancestors as necessary.
func DynamicTreeEnlargeProxy(tree *DynamicTree, proxyId int, aabb AABB) {
	b3Validate(IsValidAABB(aabb), "IsValidAABB(aabb)")
	h := Huge()
	b3Validate(aabb.UpperBound.X-aabb.LowerBound.X < h, "aabb x extent < Huge")
	b3Validate(aabb.UpperBound.Y-aabb.LowerBound.Y < h, "aabb y extent < Huge")
	b3Validate(aabb.UpperBound.Z-aabb.LowerBound.Z < h, "aabb z extent < Huge")
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")

	nodes := tree.Nodes
	parents := tree.Parents

	index := int(tree.Proxies[proxyId].Node)
	node := &nodes[index]
	b3Assert(b3IsLeaf(node), "b3IsLeaf(node)")

	// Caller must ensure this
	b3Validate(!AABBContains(node.AABB, aabb), "!AABBContains(node.AABB, aabb)")

	node.AABB = aabb
	node.FlagIndex |= b3MovedNode

	index = int(parents[index])
	for index != NullIndex {
		node = &nodes[index]
		changed := b3EnlargeAABB(&node.AABB, aabb)

		// This is marked to ensure the root is marked in this loop or the one below.
		node.FlagIndex |= b3MovedNode

		index = int(parents[index])

		if !changed {
			break
		}
	}

	// Mark all the way up to the root.
	for index != NullIndex {
		node = &nodes[index]
		if (node.FlagIndex & b3MovedNode) != 0 {
			// Early out because this ancestor was previously ascended and marked as moved.
			break
		}

		node.FlagIndex |= b3MovedNode
		index = int(parents[index])
	}
}

// DynamicTreeSetCategoryBits modifies the category bits on a proxy.
func DynamicTreeSetCategoryBits(tree *DynamicTree, proxyId int, categoryBits uint64) {
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")
	tree.Proxies[proxyId].CategoryBits = categoryBits
}

// DynamicTreeGetCategoryBits returns the category bits on a proxy.
func DynamicTreeGetCategoryBits(tree *DynamicTree, proxyId int) uint64 {
	b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")
	return tree.Proxies[proxyId].CategoryBits
}

// DynamicTreeGetHeight returns the height of the binary tree.
func DynamicTreeGetHeight(tree *DynamicTree) int {
	return b3GetNodeHeight(&tree.Nodes[b3RootNode])
}

// DynamicTreeGetAreaRatio returns the ratio of the sum of non-root internal node areas to the root area.
func DynamicTreeGetAreaRatio(tree *DynamicTree) float32 {
	if tree.ProxyCount == 0 {
		return 0.0
	}

	nodes := tree.Nodes
	rootArea := b3Perimeter(nodes[b3RootNode].AABB)
	if rootArea <= 0.0 {
		return 0.0
	}

	// Free nodes and the empty node are leaf tagged.
	internalArea := float32(0.0)
	nodeEnd := int(tree.NodeEnd)
	for i := 2; i < nodeEnd; i++ {
		if !b3IsLeaf(&nodes[i]) {
			internalArea += b3Perimeter(nodes[i].AABB)
		}
	}

	return internalArea / rootArea
}

// DynamicTreeGetRootBounds returns the bounding box that contains the entire tree.
func DynamicTreeGetRootBounds(tree *DynamicTree) AABB {
	if tree.ProxyCount == 0 {
		return AABB{LowerBound: Vec3Zero, UpperBound: Vec3Zero}
	}

	return tree.Nodes[b3RootNode].AABB
}

func b3ValidateSubtree(tree *DynamicTree, nodeIndex int, leafCount *int) int {
	b3Assert(0 <= nodeIndex && nodeIndex < int(tree.NodeEnd), "nodeIndex in range")
	node := &tree.Nodes[nodeIndex]
	b3Assert(!b3IsEmptyNode(node), "node not empty")
	b3Assert(IsValidAABB(node.AABB), "node AABB valid")

	if b3IsLeaf(node) {
		proxyId := b3GetProxyId(node)
		b3Assert(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "proxyId in range")
		b3Assert(int(tree.Proxies[proxyId].Node) == nodeIndex, "proxy points to leaf")
		b3Assert(int32(uint32(tree.Proxies[proxyId].UserData)) == node.Height, "leaf shapeIndex matches userData")
		*leafCount += 1
		return 0
	}

	pair := b3GetLeftChild(node)
	b3Assert((pair&1) == 0 && 2 <= pair && pair < int(tree.NodeEnd), "pair valid")
	b3Assert(int(tree.Parents[pair]) == nodeIndex, "left parent matches")
	b3Assert(int(tree.Parents[pair+1]) == nodeIndex, "right parent matches")
	b3Assert(!tree.DFSOrdered || nodeIndex < pair, "dfs order preserved")

	c1 := &tree.Nodes[pair]
	c2 := &tree.Nodes[pair+1]
	b3Assert(AABBContains(node.AABB, c1.AABB), "parent contains child 1")
	b3Assert(AABBContains(node.AABB, c2.AABB), "parent contains child 2")
	b3Assert(b3IsNodeMoved(node) == (b3IsNodeMoved(c1) || b3IsNodeMoved(c2)), "moved flag matches children")

	height1 := b3ValidateSubtree(tree, pair, leafCount)
	height2 := b3ValidateSubtree(tree, pair+1, leafCount)
	height := 1 + MaxInt(height1, height2)
	b3Assert(int(node.Height) == height, "node height matches")
	return height
}

// DynamicTreeValidate validates all structural invariants of the tree.
func DynamicTreeValidate(tree *DynamicTree) {
	b3Assert(2 <= tree.NodeEnd && tree.NodeEnd <= tree.NodeCapacity, "nodeEnd in range")
	b3Assert((tree.NodeEnd&1) == 0, "nodeEnd even")
	b3Assert(tree.Parents[b3RootNode] == NullIndex, "root has no parent")
	b3Assert(b3IsEmptyNode(&tree.Nodes[b3RootNode+1]), "root sibling empty")

	freePairCount := 0
	pair := int(tree.PairFreeList)
	for pair != NullIndex {
		b3Assert((pair&1) == 0 && 2 <= pair && pair < int(tree.NodeEnd), "free pair valid")
		b3Assert(b3IsEmptyNode(&tree.Nodes[pair]), "free pair 0 empty")
		b3Assert(b3IsEmptyNode(&tree.Nodes[pair+1]), "free pair 1 empty")
		pair = int(tree.Parents[pair])
		freePairCount++
		b3Assert(2*freePairCount < int(tree.NodeEnd), "free pair list acyclic")
	}

	// Validate proxy free list.
	freeProxyCount := 0
	freeIndex := int(tree.ProxyFreeList)
	for freeIndex != NullIndex {
		b3Assert(0 <= freeIndex && freeIndex < int(tree.ProxyCapacity), "free proxy in range")
		b3Assert(tree.Proxies[freeIndex].Node == NullIndex, "free proxy has null node")
		freeIndex = int(tree.Proxies[freeIndex].Next)
		freeProxyCount++
	}
	b3Assert(int(tree.ProxyCount)+freeProxyCount == int(tree.ProxyCapacity), "proxy count + free == capacity")

	b3Assert(int(tree.NodeEnd) == 2*MaxInt(int(tree.ProxyCount), 1)+2*freePairCount, "nodeEnd accounts for all nodes")

	if tree.ProxyCount == 0 {
		b3Assert(b3IsEmptyNode(&tree.Nodes[b3RootNode]), "empty tree has empty root")
		return
	}

	leafCount := 0
	b3ValidateSubtree(tree, b3RootNode, &leafCount)
	b3Assert(leafCount == int(tree.ProxyCount), "leafCount == proxyCount")
}

// DynamicTreeValidateNoMoved asserts that no node in the tree has its moved flag set.
func DynamicTreeValidateNoMoved(tree *DynamicTree) {
	nodes := tree.Nodes
	nodeEnd := int(tree.NodeEnd)
	for i := 0; i < nodeEnd; i++ {
		b3Assert(!b3IsNodeMoved(&nodes[i]), "node not moved")
	}
}

// DynamicTreeGetByteCount returns the number of bytes used by this tree.
func DynamicTreeGetByteCount(tree *DynamicTree) int {
	size := int(unsafe.Sizeof(*tree))
	size += int(tree.NodeCapacity) * int(unsafe.Sizeof(TreeNode{}))
	size += int(tree.NodeCapacity) * int(unsafe.Sizeof(int32(0)))
	size += int(tree.ProxyCapacity) * int(unsafe.Sizeof(TreeProxy{}))
	if tree.SwapNodes != nil {
		size += int(tree.NodeCapacity) * int(unsafe.Sizeof(TreeNode{}))
	}

	// leafIndices
	size += int(tree.RebuildCapacity) * int(unsafe.Sizeof(int32(0)))
	// leafNodes
	size += int(tree.RebuildCapacity) * int(unsafe.Sizeof(TreeNode{}))
	// leafBoxes
	size += int(tree.RebuildCapacity) * int(unsafe.Sizeof(AABB{}))
	// leafCenters
	size += int(tree.RebuildCapacity) * int(unsafe.Sizeof(Vec3{}))
	// binIndices
	size += int(tree.RebuildCapacity) * int(unsafe.Sizeof(int32(0)))

	return size
}

func b3TestCategory(categoryBits, maskBits uint64, requireAllBits bool) bool {
	if requireAllBits {
		return (categoryBits & maskBits) == maskBits
	}
	return (categoryBits & maskBits) != 0
}

func b3LoadNodeFlags(node *TreeNode, relaxedFlags bool) uint32 {
	if relaxedFlags {
		return atomic.LoadUint32(&node.FlagIndex)
	}
	return node.FlagIndex
}

func b3QueryTreeView(view *b3TreeView, aabb AABB, maskBits uint64, requireAllBits bool,
	callback TreeQueryCallbackFcn, context any, hasProxies bool, relaxedFlags bool) TreeStats {
	var result TreeStats

	nodes := view.nodes

	rootFlags := b3LoadNodeFlags(&nodes[b3RootNode], relaxedFlags)
	if rootFlags == b3EmptyNode {
		return result
	}

	var stack [b3TreeStackSize]int
	stackCount := 0
	if (rootFlags & b3LeafNode) != 0 {
		stack[stackCount] = b3RootNode
	} else {
		stack[stackCount] = int(rootFlags & b3NodeIndexMask)
	}
	stackCount++

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		result.NodeVisits += 1

		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]
			if !b3OverlapAABBV(aabb, node.AABB) {
				continue
			}

			flags := b3LoadNodeFlags(node, relaxedFlags)
			if (flags & b3LeafNode) != 0 {
				proxyId := int(flags & b3NodeIndexMask)
				userData := uint64(uint32(node.Height))
				if hasProxies {
					proxy := &view.proxies[proxyId]
					if !b3TestCategory(proxy.CategoryBits, maskBits, requireAllBits) {
						continue
					}
					userData = proxy.UserData
				}

				proceed := callback(proxyId, userData, context)
				result.LeafVisits += 1

				if !proceed {
					return result
				}
			} else {
				if stackCount < b3TreeStackSize-1 {
					stack[stackCount] = int(flags & b3NodeIndexMask)
					stackCount++
				} else {
					b3Assert(stackCount < b3TreeStackSize-1, "tree query stack overflow")
				}
			}
		}
	}

	return result
}

func b3DistanceToNodeSqr(point Vec3, node *TreeNode) float32 {
	r := Sub(point, Clamp(point, node.AABB.LowerBound, node.AABB.UpperBound))
	return Dot(r, r)
}

type b3QueryClosestItem struct {
	nodeIndex         int
	distanceToNodeSqr float32
}

func b3QueryClosestTreeView(view *b3TreeView, point Vec3, maskBits uint64, requireAllBits bool,
	callback TreeQueryClosestCallbackFcn, context any, minDistanceSqr *float32, hasProxies bool) TreeStats {
	var result TreeStats

	if b3IsEmptyNode(&view.nodes[b3RootNode]) {
		return result
	}

	nodes := view.nodes

	minSqr := *minDistanceSqr
	var stack [b3TreeStackSize]b3QueryClosestItem
	stackCount := 0

	rootPair := b3GetRootPair(nodes)
	seed1 := b3QueryClosestItem{
		nodeIndex:         rootPair,
		distanceToNodeSqr: b3DistanceToNodeSqr(point, &nodes[rootPair]),
	}

	if rootPair == b3RootNode {
		stack[stackCount] = seed1
		stackCount++
	} else {
		seed2 := b3QueryClosestItem{
			nodeIndex:         rootPair + 1,
			distanceToNodeSqr: b3DistanceToNodeSqr(point, &nodes[rootPair+1]),
		}

		// Ensure we iterate the closest child first as we pop off the stack
		if seed2.distanceToNodeSqr < seed1.distanceToNodeSqr {
			stack[stackCount] = seed1
			stackCount++
			stack[stackCount] = seed2
			stackCount++
		} else {
			stack[stackCount] = seed2
			stackCount++
			stack[stackCount] = seed1
			stackCount++
		}
	}

	for stackCount > 0 {
		stackCount--
		item := stack[stackCount]
		node := &nodes[item.nodeIndex]
		result.NodeVisits += 1

		if item.distanceToNodeSqr >= minSqr {
			continue
		}

		if b3IsLeaf(node) {
			proxyId := b3GetProxyId(node)
			userData := uint64(uint32(node.Height))
			if hasProxies {
				proxy := &view.proxies[proxyId]
				if !b3TestCategory(proxy.CategoryBits, maskBits, requireAllBits) {
					continue
				}
				userData = proxy.UserData
			}

			// callback to user code with minimum distance squared so far and proxy id
			dd := callback(minSqr, proxyId, userData, context)

			if dd < minSqr {
				minSqr = dd
			}

			result.LeafVisits += 1
			continue
		}

		if stackCount+2 > b3TreeStackSize {
			b3Assert(stackCount+2 <= b3TreeStackSize, "tree query closest stack overflow")
			continue
		}

		pair := b3GetLeftChild(node)

		// Store the distance to node in the stack instead of recomputing after pop
		item1 := b3QueryClosestItem{
			nodeIndex:         pair,
			distanceToNodeSqr: b3DistanceToNodeSqr(point, &nodes[pair]),
		}

		item2 := b3QueryClosestItem{
			nodeIndex:         pair + 1,
			distanceToNodeSqr: b3DistanceToNodeSqr(point, &nodes[pair+1]),
		}

		// Ensure we iterate the closest child first as we pop off the stack
		if item2.distanceToNodeSqr < item1.distanceToNodeSqr {
			stack[stackCount] = item1
			stackCount++
			stack[stackCount] = item2
			stackCount++
		} else {
			stack[stackCount] = item2
			stackCount++
			stack[stackCount] = item1
			stackCount++
		}
	}

	*minDistanceSqr = minSqr

	return result
}

// b3RayCastTreeView traverses the tree for a ray cast.
func b3RayCastTreeView(view *b3TreeView, input *RayCastInput, maskBits uint64, requireAllBits bool,
	callback TreeRayCastCallbackFcn, context any, hasProxies bool, relaxedFlags bool, subInput *RayCastInput) TreeStats {
	var result TreeStats

	nodes := view.nodes

	rootFlags := b3LoadNodeFlags(&nodes[b3RootNode], relaxedFlags)
	if rootFlags == b3EmptyNode {
		return result
	}

	p1 := input.Origin
	d := input.Translation

	maxFraction := input.MaxFraction

	p2 := MulAdd(p1, maxFraction, d)

	// Build a bounding box for the segment.
	segmentAABB := AABB{LowerBound: Min(p1, p2), UpperBound: Max(p1, p2)}

	var stack [b3TreeStackSize]int
	stackCount := 0
	if (rootFlags & b3LeafNode) != 0 {
		stack[stackCount] = b3RootNode
	} else {
		stack[stackCount] = int(rootFlags & b3NodeIndexMask)
	}
	stackCount++

	// A callback can retain its input. Only private, synchronous callbacks
	// may supply reusable storage for it.
	if subInput == nil {
		subInput = new(RayCastInput)
	}
	*subInput = *input

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		result.NodeVisits += 1

		var hit [2]*TreeNode
		var isLeaf [2]bool
		var index [2]int
		hitCount := 0
		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]

			if !b3OverlapAABBV(segmentAABB, node.AABB) {
				continue
			}

			nodeAABB := node.AABB
			if !b3TestBoundsRayOverlap(nodeAABB.LowerBound, nodeAABB.UpperBound, p1, d) {
				continue
			}

			flags := b3LoadNodeFlags(node, relaxedFlags)
			isLeaf[hitCount] = (flags & b3LeafNode) != 0
			index[hitCount] = int(flags & b3NodeIndexMask)
			hit[hitCount] = node
			hitCount += 1
		}

		if hitCount == 2 && !isLeaf[0] && !isLeaf[1] {
			center1 := AABBCenter(hit[0].AABB)
			center2 := AABBCenter(hit[1].AABB)
			d1 := DistanceSquared(center1, p1)
			d2 := DistanceSquared(center2, p1)

			// Want to push the closest one last. Both have the same isLeaf, so they don't swap.
			if d1 < d2 {
				hit[0], hit[1] = hit[1], hit[0]
				index[0], index[1] = index[1], index[0]
			}
		}

		for i := 0; i < hitCount; i++ {
			if isLeaf[i] {
				proxyId := index[i]
				userData := uint64(uint32(hit[i].Height))
				if hasProxies {
					proxy := &view.proxies[proxyId]
					if !b3TestCategory(proxy.CategoryBits, maskBits, requireAllBits) {
						continue
					}
					userData = proxy.UserData
				}

				subInput.MaxFraction = maxFraction

				value := callback(subInput, proxyId, userData, context)
				result.LeafVisits += 1

				// The user may return -1 to indicate this shape should be skipped

				if value == 0.0 {
					// The client has terminated the ray cast.
					return result
				}

				if 0.0 < value && value <= maxFraction {
					// Update segment bounding box.
					maxFraction = value
					p2 = MulAdd(p1, maxFraction, d)
					segmentAABB.LowerBound = Min(p1, p2)
					segmentAABB.UpperBound = Max(p1, p2)
				}
			} else {
				if stackCount < b3TreeStackSize-1 {
					stack[stackCount] = index[i]
					stackCount++
				} else {
					b3Assert(stackCount < b3TreeStackSize-1, "tree ray cast stack overflow")
				}
			}
		}
	}

	return result
}

// Follows structure of ray cast with small tweaks to handle a swept box.
func b3BoxCastTreeView(view *b3TreeView, input *BoxCastInput, maskBits uint64, requireAllBits bool,
	callback TreeBoxCastCallbackFcn, context any, hasProxies bool, relaxedFlags bool) TreeStats {
	var result TreeStats

	nodes := view.nodes

	rootFlags := b3LoadNodeFlags(&nodes[b3RootNode], relaxedFlags)
	if rootFlags == b3EmptyNode {
		return result
	}

	// The caller folds the shape radius and the world origin into the box
	originAABB := input.Box

	p1 := AABBCenter(originAABB)
	extension := AABBExtents(originAABB)

	d := input.Translation

	maxFraction := input.MaxFraction

	// Build total box for the cast
	t := MulSV(maxFraction, input.Translation)
	totalAABB := AABB{
		LowerBound: Min(originAABB.LowerBound, Add(originAABB.LowerBound, t)),
		UpperBound: Max(originAABB.UpperBound, Add(originAABB.UpperBound, t)),
	}

	var stack [b3TreeStackSize]int
	stackCount := 0
	if (rootFlags & b3LeafNode) != 0 {
		stack[stackCount] = b3RootNode
	} else {
		stack[stackCount] = int(rootFlags & b3NodeIndexMask)
	}
	stackCount++

	subInput := *input

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		result.NodeVisits += 1

		var hit [2]*TreeNode
		var isLeaf [2]bool
		var index [2]int
		hitCount := 0
		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]

			if !b3OverlapAABBV(totalAABB, node.AABB) {
				continue
			}

			// radius extension is added to the node in this case
			nodeAABB := node.AABB
			lower := b3SubV(nodeAABB.LowerBound, extension)
			upper := b3AddV(nodeAABB.UpperBound, extension)
			if !b3TestBoundsRayOverlap(lower, upper, p1, d) {
				continue
			}

			flags := b3LoadNodeFlags(node, relaxedFlags)
			isLeaf[hitCount] = (flags & b3LeafNode) != 0
			index[hitCount] = int(flags & b3NodeIndexMask)
			hit[hitCount] = node
			hitCount += 1
		}

		if hitCount == 2 && !isLeaf[0] && !isLeaf[1] {
			center1 := AABBCenter(hit[0].AABB)
			center2 := AABBCenter(hit[1].AABB)
			d1 := DistanceSquared(center1, p1)
			d2 := DistanceSquared(center2, p1)

			// Want to push the closest one last. Both have the same isLeaf, so they don't swap.
			if d1 < d2 {
				hit[0], hit[1] = hit[1], hit[0]
				index[0], index[1] = index[1], index[0]
			}
		}

		for i := 0; i < hitCount; i++ {
			if isLeaf[i] {
				proxyId := index[i]
				userData := uint64(uint32(hit[i].Height))
				if hasProxies {
					proxy := &view.proxies[proxyId]
					if !b3TestCategory(proxy.CategoryBits, maskBits, requireAllBits) {
						continue
					}
					userData = proxy.UserData
				}

				subInput.MaxFraction = maxFraction

				value := callback(&subInput, proxyId, userData, context)
				result.LeafVisits += 1

				if value == 0.0 {
					// The client has terminated the cast.
					return result
				}

				if 0.0 < value && value < maxFraction {
					maxFraction = value
					t = MulSV(maxFraction, input.Translation)
					totalAABB.LowerBound = Min(originAABB.LowerBound, Add(originAABB.LowerBound, t))
					totalAABB.UpperBound = Max(originAABB.UpperBound, Add(originAABB.UpperBound, t))
				}
			} else {
				if stackCount < b3TreeStackSize-1 {
					stack[stackCount] = index[i]
					stackCount++
				} else {
					b3Assert(stackCount < b3TreeStackSize-1, "tree box cast stack overflow")
				}
			}
		}
	}

	return result
}

func b3QueryDynamicTree(tree *DynamicTree, aabb AABB, maskBits uint64, requireAllBits bool,
	callback TreeQueryCallbackFcn, context any, relaxedFlags bool) TreeStats {
	if tree.ProxyCount == 0 {
		return TreeStats{}
	}

	view := b3MakeTreeView(tree)
	return b3QueryTreeView(&view, aabb, maskBits, requireAllBits, callback, context, true, relaxedFlags)
}

// DynamicTreeQuery queries an AABB for overlapping proxies.
func DynamicTreeQuery(tree *DynamicTree, aabb AABB, maskBits uint64, requireAllBits bool,
	callback TreeQueryCallbackFcn, context any) TreeStats {
	return b3QueryDynamicTree(tree, aabb, maskBits, requireAllBits, callback, context, false)
}

func b3DynamicTreeQueryRelaxed(tree *DynamicTree, aabb AABB, maskBits uint64, requireAllBits bool,
	callback TreeQueryCallbackFcn, context any) TreeStats {
	return b3QueryDynamicTree(tree, aabb, maskBits, requireAllBits, callback, context, true)
}

// DynamicTreeQueryClosest queries the tree for the closest proxy to a point.
func DynamicTreeQueryClosest(tree *DynamicTree, point Vec3, maskBits uint64, requireAllBits bool,
	callback TreeQueryClosestCallbackFcn, context any, minDistanceSqr *float32) TreeStats {
	if tree.ProxyCount == 0 {
		return TreeStats{}
	}

	view := b3MakeTreeView(tree)
	return b3QueryClosestTreeView(&view, point, maskBits, requireAllBits, callback, context, minDistanceSqr, true)
}

func b3RayCastDynamicTree(tree *DynamicTree, input *RayCastInput, maskBits uint64, requireAllBits bool,
	callback TreeRayCastCallbackFcn, context any, relaxedFlags bool, subInput *RayCastInput) TreeStats {
	if tree.ProxyCount == 0 {
		return TreeStats{}
	}

	view := b3MakeTreeView(tree)
	return b3RayCastTreeView(&view, input, maskBits, requireAllBits, callback, context, true, relaxedFlags, subInput)
}

// DynamicTreeRayCast casts a ray against proxies in the tree.
func DynamicTreeRayCast(tree *DynamicTree, input *RayCastInput, maskBits uint64, requireAllBits bool,
	callback TreeRayCastCallbackFcn, context any) TreeStats {
	return b3RayCastDynamicTree(tree, input, maskBits, requireAllBits, callback, context, false, nil)
}

func b3DynamicTreeRayCastRelaxed(tree *DynamicTree, input *RayCastInput, maskBits uint64, requireAllBits bool,
	callback TreeRayCastCallbackFcn, context any) TreeStats {
	return b3RayCastDynamicTree(tree, input, maskBits, requireAllBits, callback, context, true, nil)
}

func b3BoxCastDynamicTree(tree *DynamicTree, input *BoxCastInput, maskBits uint64, requireAllBits bool,
	callback TreeBoxCastCallbackFcn, context any, relaxedFlags bool) TreeStats {
	if tree.ProxyCount == 0 {
		return TreeStats{}
	}

	view := b3MakeTreeView(tree)
	return b3BoxCastTreeView(&view, input, maskBits, requireAllBits, callback, context, true, relaxedFlags)
}

// DynamicTreeBoxCast sweeps an AABB through the tree.
func DynamicTreeBoxCast(tree *DynamicTree, input *BoxCastInput, maskBits uint64, requireAllBits bool,
	callback TreeBoxCastCallbackFcn, context any) TreeStats {
	return b3BoxCastDynamicTree(tree, input, maskBits, requireAllBits, callback, context, false)
}

func b3DynamicTreeBoxCastRelaxed(tree *DynamicTree, input *BoxCastInput, maskBits uint64, requireAllBits bool,
	callback TreeBoxCastCallbackFcn, context any) TreeStats {
	return b3BoxCastDynamicTree(tree, input, maskBits, requireAllBits, callback, context, true)
}

func b3TreeViewQuery(view *b3TreeView, aabb AABB, maskBits uint64, requireAllBits bool,
	callback TreeQueryCallbackFcn, context any) TreeStats {
	return b3QueryTreeView(view, aabb, maskBits, requireAllBits, callback, context, view.proxies != nil, false)
}

func b3TreeViewQueryClosest(view *b3TreeView, point Vec3, maskBits uint64, requireAllBits bool,
	callback TreeQueryClosestCallbackFcn, context any, minDistanceSqr *float32) TreeStats {
	return b3QueryClosestTreeView(view, point, maskBits, requireAllBits, callback, context, minDistanceSqr, view.proxies != nil)
}

func b3TreeViewRayCast(view *b3TreeView, input *RayCastInput, maskBits uint64, requireAllBits bool,
	callback TreeRayCastCallbackFcn, context any) TreeStats {
	return b3RayCastTreeView(view, input, maskBits, requireAllBits, callback, context, view.proxies != nil, false, nil)
}

func b3TreeViewBoxCast(view *b3TreeView, input *BoxCastInput, maskBits uint64, requireAllBits bool,
	callback TreeBoxCastCallbackFcn, context any) TreeStats {
	return b3BoxCastTreeView(view, input, maskBits, requireAllBits, callback, context, view.proxies != nil, false)
}

// Median split heuristic (B3_TREE_HEURISTIC == 0).
func b3PartitionMid(indices []int32, centers []Vec3, count int) int {
	// Handle trivial case
	if count <= 2 {
		return count / 2
	}

	lowerBound := centers[0]
	upperBound := centers[0]

	for i := 1; i < count; i++ {
		lowerBound = Min(lowerBound, centers[i])
		upperBound = Max(upperBound, centers[i])
	}

	d := Sub(upperBound, lowerBound)
	c := MulSV(0.5, Add(lowerBound, upperBound))

	// Partition longest axis using the Hoare partition scheme
	i1 := 0
	i2 := count
	if d.X >= d.Y && d.X >= d.Z {
		pivot := c.X

		for i1 < i2 {
			for i1 < i2 && centers[i1].X < pivot {
				i1 += 1
			}

			for i1 < i2 && centers[i2-1].X >= pivot {
				i2 -= 1
			}

			if i1 < i2 {
				indices[i1], indices[i2-1] = indices[i2-1], indices[i1]
				centers[i1], centers[i2-1] = centers[i2-1], centers[i1]
				i1 += 1
				i2 -= 1
			}
		}
	} else if d.Y >= d.Z {
		pivot := c.Y

		for i1 < i2 {
			for i1 < i2 && centers[i1].Y < pivot {
				i1 += 1
			}

			for i1 < i2 && centers[i2-1].Y >= pivot {
				i2 -= 1
			}

			if i1 < i2 {
				indices[i1], indices[i2-1] = indices[i2-1], indices[i1]
				centers[i1], centers[i2-1] = centers[i2-1], centers[i1]
				i1 += 1
				i2 -= 1
			}
		}
	} else {
		pivot := c.Z

		for i1 < i2 {
			for i1 < i2 && centers[i1].Z < pivot {
				i1 += 1
			}

			for i1 < i2 && centers[i2-1].Z >= pivot {
				i2 -= 1
			}

			if i1 < i2 {
				indices[i1], indices[i2-1] = indices[i2-1], indices[i1]
				centers[i1], centers[i2-1] = centers[i2-1], centers[i1]
				i1 += 1
				i2 -= 1
			}
		}
	}
	b3Assert(i1 == i2, "i1 == i2")

	if i1 > 0 && i1 < count {
		return i1
	}

	return count / 2
}

// Temporary data used to track the rebuild of a tree node.
type b3RebuildItem struct {
	// Where this node is written and the pair its children go in.
	nodeIndex  int
	pair       int
	childCount int

	// Leaf indices
	startIndex int
	splitIndex int
	endIndex   int
}

type b3CopyItem struct {
	oldPair  int
	newIndex int
}

// Bump allocate a pair of sibling nodes. Returns index to the first one.
func b3BumpPair(tree *DynamicTree, parent int) int {
	pair := int(tree.NodeEnd)
	b3Assert(pair+2 <= int(tree.NodeCapacity), "pair + 2 <= nodeCapacity")
	tree.NodeEnd += 2
	tree.Parents[pair] = int32(parent)
	tree.Parents[pair+1] = int32(parent)
	return pair
}

func b3SetLeftChild(node *TreeNode, pair int) {
	node.FlagIndex = (node.FlagIndex &^ b3NodeIndexMask) | uint32(pair)
}

// Copy a retained subtree from the old array into the rebuilt DFS array using
// a bump allocator.
func b3CopySubtree(tree *DynamicTree, node TreeNode, newIndex int) {
	oldNodes := tree.Nodes
	newNodes := tree.SwapNodes
	proxies := tree.Proxies

	if b3IsLeaf(&node) {
		newNodes[newIndex] = node
		proxies[b3GetProxyId(&node)].Node = int32(newIndex)
		return
	}

	var stack [b3TreeStackSize]b3CopyItem
	stackCount := 0

	oldPair := b3GetLeftChild(&node)
	newPair := b3BumpPair(tree, newIndex)
	b3SetLeftChild(&node, newPair)

	// Copy the subtree root. This can be a left or right sibling (even or odd).
	newNodes[newIndex] = node

	for {
		pair := newNodes[newPair : newPair+2]

		// Copy the siblings.
		pair[0] = oldNodes[oldPair]
		pair[1] = oldNodes[oldPair+1]

		if b3IsLeaf(&pair[1]) {
			// Hook up proxy on right sibling.
			proxyId := b3GetProxyId(&pair[1])
			proxies[proxyId].Node = int32(newPair + 1)
		} else {
			// Push the left child of the right sibling.
			if stackCount < b3TreeStackSize {
				leftChild := b3GetLeftChild(&pair[1])
				stack[stackCount] = b3CopyItem{oldPair: leftChild, newIndex: newPair + 1}
				stackCount++
			} else {
				b3Assert(stackCount < b3TreeStackSize, "copy subtree stack overflow")
			}
		}

		if !b3IsLeaf(&pair[0]) {
			// Descend into left subtree.
			leftIndex := newPair
			oldPair = b3GetLeftChild(&pair[0])
			newPair = b3BumpPair(tree, leftIndex)
			b3SetLeftChild(&newNodes[leftIndex], newPair)
			continue
		}

		// Hook up proxy on left sibling.
		proxies[b3GetProxyId(&pair[0])].Node = int32(newPair)

		if stackCount == 0 {
			break
		}

		// Descend a right subtree that was previously pushed.
		stackCount--
		item := stack[stackCount]
		oldPair = item.oldPair
		newPair = b3BumpPair(tree, item.newIndex)
		b3SetLeftChild(&newNodes[item.newIndex], newPair)
	}
}

func b3PlaceLeaf(tree *DynamicTree, leaf TreeNode, newIndex int) {
	if b3IsLeaf(&leaf) {
		tree.SwapNodes[newIndex] = leaf
		tree.Proxies[b3GetProxyId(&leaf)].Node = int32(newIndex)
	} else {
		b3CopySubtree(tree, leaf, newIndex)
	}
}

func b3BuildTree(tree *DynamicTree, leafCount int) {
	nodes := tree.SwapNodes
	leaves := tree.LeafNodes
	leafIndices := tree.LeafIndices
	leafCenters := tree.LeafCenters

	// Bump allocation into the swap nodes.
	tree.NodeEnd = 2
	nodes[b3RootNode+1] = b3MakeEmptyNode()
	tree.Parents[b3RootNode] = NullIndex
	tree.Parents[b3RootNode+1] = NullIndex

	if leafCount == 1 {
		b3PlaceLeaf(tree, leaves[leafIndices[0]], b3RootNode)
		return
	}

	var stack [b3TreeStackSize]b3RebuildItem
	top := 0

	stack[0].nodeIndex = b3RootNode
	stack[0].pair = b3BumpPair(tree, b3RootNode)
	stack[0].childCount = -1
	stack[0].startIndex = 0
	stack[0].endIndex = leafCount
	stack[0].splitIndex = b3PartitionMid(leafIndices, leafCenters, leafCount)

	for {
		item := &stack[top]
		item.childCount += 1

		if item.childCount == 2 {
			// Both children written, so the parent node can be finalized.
			nodes[item.nodeIndex] = b3MakeInternalNode(nodes, item.pair)
			if top == 0 {
				break
			}

			top -= 1
			continue
		}

		slot := item.childCount
		var startIndex, endIndex int
		if slot == 0 {
			startIndex = item.startIndex
			endIndex = item.splitIndex
		} else {
			startIndex = item.splitIndex
			endIndex = item.endIndex
		}
		count := endIndex - startIndex
		b3Assert(count > 0, "count > 0")

		nodeIndex := item.pair + slot
		if count == 1 {
			b3PlaceLeaf(tree, leaves[leafIndices[startIndex]], nodeIndex)
			continue
		}

		b3Assert(top < b3TreeStackSize-1, "rebuild stack overflow")

		top += 1
		newItem := &stack[top]
		newItem.nodeIndex = nodeIndex
		newItem.pair = b3BumpPair(tree, nodeIndex)
		newItem.childCount = -1
		newItem.startIndex = startIndex
		newItem.endIndex = endIndex
		newItem.splitIndex = startIndex + b3PartitionMid(leafIndices[startIndex:], leafCenters[startIndex:], count)
	}
}

// DynamicTreeRebuild rebuilds the stale parts of the tree and puts the entire tree into DFS order.
// Returns the number of boxes sorted.
func DynamicTreeRebuild(tree *DynamicTree, fullBuild bool) int {
	proxyCount := int(tree.ProxyCount)
	if proxyCount == 0 {
		return 0
	}

	// An unordered tree is rebuilt even when nothing moved, the sweep refit needs the order
	nodes := tree.Nodes
	root := &nodes[b3RootNode]
	if !fullBuild && !b3IsNodeMoved(root) && tree.DFSOrdered {
		return 0
	}

	if tree.SwapNodes == nil {
		tree.SwapNodes = make([]TreeNode, tree.NodeCapacity)
	}

	if proxyCount > int(tree.RebuildCapacity) {
		newCapacity := proxyCount + proxyCount/2

		tree.LeafIndices = make([]int32, newCapacity)
		tree.LeafNodes = make([]TreeNode, newCapacity)
		tree.LeafCenters = make([]Vec3, newCapacity)
		tree.RebuildCapacity = int32(newCapacity)
	}

	leafIndices := tree.LeafIndices
	leaves := tree.LeafNodes
	leafCenters := tree.LeafCenters

	// Gather build leaves. A marked internal node is descended and abandoned in the old array.
	// Everything else is a build leaf, kept subtrees included. A leaf root, or an unmarked root
	// on an unordered array, is the one build leaf.
	leafCount := 0
	var stack [b3TreeStackSize]int
	stackCount := 0
	if !b3IsLeaf(root) && (fullBuild || b3IsNodeMoved(root)) {
		stack[stackCount] = b3GetLeftChild(root)
		stackCount++
	} else {
		node := *root
		if !fullBuild {
			node.FlagIndex &^= b3MovedNode
		}
		leafIndices[0] = 0
		leaves[0] = node
		leafCenters[0] = AABBCenter(node.AABB)
		leafCount = 1
	}

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		for i := 0; i < 2; i++ {
			node := nodes[pair+i]
			if !b3IsLeaf(&node) && (fullBuild || b3IsNodeMoved(&node)) {
				b3Assert(stackCount < b3TreeStackSize, "rebuild gather stack overflow")
				stack[stackCount] = b3GetLeftChild(&node)
				stackCount++
				continue
			}

			if !fullBuild {
				node.FlagIndex &^= b3MovedNode
			}
			leafIndices[leafCount] = int32(leafCount)
			leaves[leafCount] = node
			leafCenters[leafCount] = AABBCenter(node.AABB)
			leafCount += 1
		}
	}

	b3Assert(0 < leafCount && leafCount <= proxyCount, "0 < leafCount <= proxyCount")

	b3BuildTree(tree, leafCount)

	// The spare is now the tree and the old array is the spare. The build is dense, so the
	// stale tail of the old array sits above the end and is never read.
	tree.Nodes, tree.SwapNodes = tree.SwapNodes, tree.Nodes
	tree.PairFreeList = NullIndex
	tree.DFSOrdered = true

	if b3ValidationEnabled {
		DynamicTreeValidate(tree)
		if !fullBuild {
			DynamicTreeValidateNoMoved(tree)
		}
	}

	return leafCount
}

// b3DynamicTreeMarkProxyMovedSerial sets the moved flag on the ancestors of the proxy. Serial use case.
func b3DynamicTreeMarkProxyMovedSerial(tree *DynamicTree, proxyId int) {
	b3Validate(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")

	nodes := tree.Nodes
	parents := tree.Parents

	index := int(tree.Proxies[proxyId].Node)
	b3Validate(0 <= index && index < int(tree.NodeEnd), "index in range")
	b3Validate(b3IsLeaf(&nodes[index]), "b3IsLeaf")

	for index != NullIndex {
		nodes[index].FlagIndex |= b3MovedNode
		index = int(parents[index])
	}
}

// b3DynamicTreeMarkProxyMoved updates a proxy AABB and flags the ancestors as moved. Thread-safe using atomics.
func b3DynamicTreeMarkProxyMoved(tree *DynamicTree, proxyId int, aabb AABB) {
	b3Validate(0 <= proxyId && proxyId < int(tree.ProxyCapacity), "valid proxyId")

	nodes := tree.Nodes
	parents := tree.Parents

	index := int(tree.Proxies[proxyId].Node)
	b3Validate(0 <= index && index < int(tree.NodeEnd), "index in range")

	node := &nodes[index]
	b3Validate(b3IsLeaf(node), "b3IsLeaf")
	b3Validate(!AABBContains(node.AABB, aabb), "!AABBContains")

	// This is not raced since it is the leaf.
	node.AABB = aabb
	node.FlagIndex |= b3MovedNode

	index = int(parents[index])
	for index != NullIndex {
		node = &nodes[index]

		// Read first to avoid the FetchOr if possible.
		if (atomic.LoadUint32(&node.FlagIndex) & b3MovedNode) != 0 {
			break
		}

		previousFlags := atomic.OrUint32(&node.FlagIndex, b3MovedNode)
		if (previousFlags & b3MovedNode) != 0 {
			// Ancestor already visited.
			break
		}

		index = int(parents[index])
	}
}

// b3DynamicTreeClearMoved clears the moved flags from the entire tree.
func b3DynamicTreeClearMoved(tree *DynamicTree) {
	nodes := tree.Nodes

	root := &nodes[b3RootNode]
	if !b3IsNodeMoved(root) {
		return
	}

	atomic.StoreUint32(&root.FlagIndex, root.FlagIndex&^b3MovedNode)
	if b3IsLeaf(root) {
		return
	}

	var stack [b3TreeStackSize]int
	stackCount := 0
	stack[stackCount] = b3GetLeftChild(root)
	stackCount++

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]
			if (node.FlagIndex & b3MovedNode) != 0 {
				atomic.StoreUint32(&node.FlagIndex, node.FlagIndex&^b3MovedNode)
				if !b3IsLeaf(node) {
					if stackCount < b3TreeStackSize {
						stack[stackCount] = b3GetLeftChild(node)
						stackCount++
					} else {
						// Bad stuff will happen if the moved flags don't get cleared.
						b3Assert(stackCount < b3TreeStackSize, "clear moved stack overflow")
					}
				}
			}
		}
	}
}

func b3DynamicTreeGatherMovedProxies(tree *DynamicTree, proxyIds []int) int {
	nodes := tree.Nodes
	root := &nodes[b3RootNode]
	if !b3IsNodeMoved(root) {
		return 0
	}

	if b3IsLeaf(root) {
		proxyIds[0] = b3GetProxyId(root)
		return 1
	}

	count := 0
	var stack [b3TreeStackSize]int
	stackCount := 0
	stack[stackCount] = b3GetLeftChild(root)
	stackCount++

	for stackCount > 0 {
		stackCount--
		pair := stack[stackCount]
		for i := 0; i < 2; i++ {
			node := &nodes[pair+i]
			if !b3IsNodeMoved(node) {
				continue
			}

			if b3IsLeaf(node) {
				proxyIds[count] = b3GetProxyId(node)
				count++
			} else {
				if stackCount < b3TreeStackSize {
					stack[stackCount] = b3GetLeftChild(node)
					stackCount++
				} else {
					b3Assert(stackCount < b3TreeStackSize, "gather moved stack overflow")
				}
			}
		}
	}

	return count
}

// Slow refit for unit tests.
func b3RefitSubtree(nodes []TreeNode, rootIndex int) {
	root := &nodes[rootIndex]
	if b3IsLeaf(root) || !b3IsNodeMoved(root) {
		return
	}

	// Negative entries indicate deferred unions. A parent is pushed before its children so the
	// LIFO order guarantees both children are finished when the union runs.
	var stack [b3TreeStackSize]int
	stackCount := 0
	// ^0 == -1
	stack[stackCount] = ^rootIndex
	stackCount++
	stack[stackCount] = b3GetLeftChild(root)
	stackCount++
	stack[stackCount] = b3GetLeftChild(root) + 1
	stackCount++

	for stackCount > 0 {
		stackCount--
		item := stack[stackCount]
		if item < 0 {
			node := &nodes[^item]
			pair := b3GetLeftChild(node)
			node.AABB = AABBUnion(nodes[pair].AABB, nodes[pair+1].AABB)
			continue
		}

		node := &nodes[item]
		if b3IsLeaf(node) || !b3IsNodeMoved(node) {
			continue
		}

		if stackCount+3 <= b3TreeStackSize {
			pair := b3GetLeftChild(node)
			stack[stackCount] = ^item
			stackCount++
			stack[stackCount] = pair
			stackCount++
			stack[stackCount] = pair + 1
			stackCount++
		} else {
			b3Assert(stackCount+3 <= b3TreeStackSize, "refit subtree stack overflow")
		}
	}
}

func b3DynamicTreeRefit(tree *DynamicTree) {
	if !b3HasTreeMoved(tree) {
		return
	}

	nodes := tree.Nodes

	if !tree.DFSOrdered {
		// This only happens in unit tests.
		b3RefitSubtree(nodes, b3RootNode)
		return
	}

	for pair := int(tree.NodeEnd) - 2; pair >= 0; pair -= 2 {
		flags1 := nodes[pair].FlagIndex
		flags2 := nodes[pair+1].FlagIndex

		// Did either move?
		if ((flags1 | flags2) & b3MovedNode) == 0 {
			continue
		}

		// Is the node internal and moved?
		refit1 := (flags1 & (b3LeafNode | b3MovedNode)) == b3MovedNode
		refit2 := (flags2 & (b3LeafNode | b3MovedNode)) == b3MovedNode

		if refit1 {
			children1 := int(flags1 & b3NodeIndexMask)
			nodes[pair].AABB = AABBUnion(nodes[children1].AABB, nodes[children1+1].AABB)
		}
		if refit2 {
			children2 := int(flags2 & b3NodeIndexMask)
			nodes[pair+1].AABB = AABBUnion(nodes[children2].AABB, nodes[children2+1].AABB)
		}
	}
}

type b3DynamicTreeFileHeader struct {
	Version       uint64
	NodeEnd       int32
	NodeCapacity  int32
	PairFreeList  int32
	ProxyCount    int32
	ProxyCapacity int32
	ProxyFreeList int32
	DFSOrdered    uint8
	Padding       [3]uint8
}

// DynamicTreeSave saves this tree to a file for debugging.
func DynamicTreeSave(tree *DynamicTree, fileName string) {
	if tree.Nodes == nil || tree.Parents == nil || tree.Proxies == nil {
		return
	}

	file, err := os.Create(fileName)
	if err != nil {
		return
	}
	defer file.Close()

	dfs := uint8(0)
	if tree.DFSOrdered {
		dfs = 1
	}

	hdr := b3DynamicTreeFileHeader{
		Version:       tree.Version,
		NodeEnd:       tree.NodeEnd,
		NodeCapacity:  tree.NodeEnd,
		PairFreeList:  tree.PairFreeList,
		ProxyCount:    tree.ProxyCount,
		ProxyCapacity: tree.ProxyCapacity,
		ProxyFreeList: tree.ProxyFreeList,
		DFSOrdered:    dfs,
	}

	if err := binary.Write(file, binary.LittleEndian, &hdr); err != nil {
		return
	}

	if tree.NodeEnd > 0 {
		if err := binary.Write(file, binary.LittleEndian, tree.Nodes[:tree.NodeEnd]); err != nil {
			return
		}
		if err := binary.Write(file, binary.LittleEndian, tree.Parents[:tree.NodeEnd]); err != nil {
			return
		}
	}

	if tree.ProxyCapacity > 0 {
		if err := binary.Write(file, binary.LittleEndian, tree.Proxies[:tree.ProxyCapacity]); err != nil {
			return
		}
	}
}

// DynamicTreeLoad loads a previously saved tree from a file and applies scale to non-empty node bounds.
func DynamicTreeLoad(fileName string, scale float32) DynamicTree {
	var tree DynamicTree

	file, err := os.Open(fileName)
	if err != nil {
		return tree
	}
	defer file.Close()

	var hdr b3DynamicTreeFileHeader
	if err := binary.Read(file, binary.LittleEndian, &hdr); err != nil {
		return tree
	}

	if hdr.Version != DynamicTreeVersion {
		return tree
	}

	tree.Version = hdr.Version
	tree.NodeEnd = hdr.NodeEnd
	tree.NodeCapacity = hdr.NodeCapacity
	tree.PairFreeList = hdr.PairFreeList
	tree.ProxyCount = hdr.ProxyCount
	tree.ProxyCapacity = hdr.ProxyCapacity
	tree.ProxyFreeList = hdr.ProxyFreeList
	tree.DFSOrdered = hdr.DFSOrdered != 0

	ok := tree.NodeCapacity >= 2 && tree.ProxyCapacity >= 1 && (tree.NodeEnd&1) == 0 && tree.NodeEnd >= 2 &&
		tree.NodeEnd <= tree.NodeCapacity

	if ok {
		tree.Nodes = make([]TreeNode, tree.NodeCapacity)
		tree.Parents = make([]int32, tree.NodeCapacity)
		tree.Proxies = make([]TreeProxy, tree.ProxyCapacity)

		if err := binary.Read(file, binary.LittleEndian, tree.Nodes); err != nil {
			ok = false
		}
		if ok {
			if err := binary.Read(file, binary.LittleEndian, tree.Parents); err != nil {
				ok = false
			}
		}
		if ok {
			if err := binary.Read(file, binary.LittleEndian, tree.Proxies); err != nil {
				ok = false
			}
		}
	}

	if !ok {
		return DynamicTree{}
	}

	// An empty node has infinite bounds, so the scale has to skip it.
	for i := int32(0); i < tree.NodeEnd; i++ {
		node := &tree.Nodes[i]
		if b3IsEmptyNode(node) {
			continue
		}

		node.AABB.LowerBound = MulSV(scale, node.AABB.LowerBound)
		node.AABB.UpperBound = MulSV(scale, node.AABB.UpperBound)
	}

	return tree
}
