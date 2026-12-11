// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT
//
// 1:1 port of test/test_dynamic_tree.c

package box3d

import (
	"path/filepath"
	"slices"
	"testing"
)

const testTreeProxyCount = 300

var treeTestSeed uint32 = 12345

func treeNextRandom() uint32 {
	treeTestSeed = 1664525*treeTestSeed + 1013904223
	return treeTestSeed
}

func treeRandomFloat(lo, hi float32) float32 {
	t := float32(treeNextRandom()>>8) / float32(1<<24)
	return lo + t*(hi-lo)
}

func treeRandomBox(extent, size float32) AABB {
	center := Vec3{treeRandomFloat(-extent, extent), treeRandomFloat(-extent, extent), treeRandomFloat(-extent, extent)}
	half := Vec3{treeRandomFloat(0.1, size), treeRandomFloat(0.1, size), treeRandomFloat(0.1, size)}
	return AABB{LowerBound: Sub(center, half), UpperBound: Add(center, half)}
}

type treeHitSet struct {
	ids   [testTreeProxyCount]int
	count int
	bad   bool
}

func treeCollectCallback(proxyId int, userData uint64, context any) bool {
	set := context.(*treeHitSet)
	if set.count >= testTreeProxyCount || int(userData) < 0 || int(userData) >= testTreeProxyCount {
		set.bad = true
		return false
	}

	_ = proxyId
	set.ids[set.count] = int(userData)
	set.count += 1
	return true
}

func treeSameSet(t *testing.T, a, b *treeHitSet) {
	t.Helper()
	p1Ensure(t, !a.bad, "a.bad == false")
	p1Ensure(t, !b.bad, "b.bad == false")
	p1Ensure(t, a.count == b.count, "hit set count mismatch")
	slices.Sort(a.ids[:a.count])
	slices.Sort(b.ids[:b.count])
	for i := 0; i < a.count; i++ {
		p1Ensure(t, a.ids[i] == b.ids[i], "hit set element mismatch")
	}
}

type treeLeafRootHit struct {
	count    int
	proxyId  int
	userData uint64
}

func treeLeafRootCallback(proxyId int, userData uint64, context any) bool {
	hit := context.(*treeLeafRootHit)
	hit.count += 1
	hit.proxyId = proxyId
	hit.userData = userData
	return true
}

func treeRayCastCollectCallback(input *RayCastInput, proxyId int, userData uint64, context any) float32 {
	_ = input
	_ = proxyId
	set := context.(*treeHitSet)
	if set.count >= testTreeProxyCount || int(userData) < 0 || int(userData) >= testTreeProxyCount {
		set.bad = true
		return 0.0
	}

	set.ids[set.count] = int(userData)
	set.count += 1
	return -1.0
}

func treeBoxCastCollectCallback(input *BoxCastInput, proxyId int, userData uint64, context any) float32 {
	_ = input
	_ = proxyId
	set := context.(*treeHitSet)
	if set.count >= testTreeProxyCount || int(userData) < 0 || int(userData) >= testTreeProxyCount {
		set.bad = true
		return 0.0
	}

	set.ids[set.count] = int(userData)
	set.count += 1
	return -1.0
}

type treeClosestResult struct {
	boxes []AABB
	point Vec3
	bad   bool
}

func treeDistanceToBoxSqr(point Vec3, box AABB) float32 {
	r := Sub(point, Clamp(point, box.LowerBound, box.UpperBound))
	return Dot(r, r)
}

func treeClosestCollectCallback(distanceSqrMin float32, proxyId int, userData uint64, context any) float32 {
	result := context.(*treeClosestResult)
	if int(userData) != proxyId {
		result.bad = true
		return distanceSqrMin
	}

	d := treeDistanceToBoxSqr(result.point, result.boxes[proxyId])
	if d < distanceSqrMin {
		return d
	}
	return distanceSqrMin
}

func TestDynamicTree(t *testing.T) {
	t.Run("TreeLeafRoot", func(t *testing.T) {
		tree := DynamicTreeCreate(16)

		box := AABB{LowerBound: Vec3{-1.0, -1.0, -1.0}, UpperBound: Vec3{1.0, 1.0, 1.0}}
		proxyId := DynamicTreeCreateProxy(&tree, box, DefaultCategoryBits, 7)

		DynamicTreeValidate(&tree)
		p1Ensure(t, DynamicTreeGetProxyCount(&tree) == 1, "proxyCount == 1")
		p1Ensure(t, DynamicTreeGetHeight(&tree) == 0, "height == 0")
		p1Ensure(t, DynamicTreeGetAreaRatio(&tree) == 0.0, "areaRatio == 0")
		p1Ensure(t, DynamicTreeGetUserData(&tree, proxyId) == 7, "userData == 7")

		var hit treeLeafRootHit
		hitBox := AABB{LowerBound: Vec3{0.5, 0.5, 0.5}, UpperBound: Vec3{2.0, 2.0, 2.0}}
		DynamicTreeQuery(&tree, hitBox, DefaultMaskBits, false, treeLeafRootCallback, &hit)
		p1Ensure(t, hit.count == 1, "hit.count == 1")
		p1Ensure(t, hit.proxyId == proxyId, "hit.proxyId == proxyId")
		p1Ensure(t, hit.userData == 7, "hit.userData == 7")

		hit.count = 0
		missBox := AABB{LowerBound: Vec3{4.0, 4.0, 4.0}, UpperBound: Vec3{5.0, 5.0, 5.0}}
		DynamicTreeQuery(&tree, missBox, DefaultMaskBits, false, treeLeafRootCallback, &hit)
		p1Ensure(t, hit.count == 0, "missBox hit.count == 0")

		// The rebuild has one build leaf and the refit has nothing above it
		DynamicTreeRebuild(&tree, true)
		DynamicTreeValidate(&tree)
		b3DynamicTreeRefit(&tree)
		DynamicTreeValidate(&tree)
		p1Ensure(t, DynamicTreeGetProxyCount(&tree) == 1, "proxyCount == 1 after rebuild")

		grown := AABBInflate(box, 1.0)
		DynamicTreeEnlargeProxy(&tree, proxyId, grown)
		p1Ensure(t, AABBContains(DynamicTreeGetAABB(&tree, proxyId), grown), "enlarged contains grown")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeQueryBruteForce", func(t *testing.T) {
		treeTestSeed = 12345

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var proxies [testTreeProxyCount]int

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(6.0, 1.5)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
			p1Ensure(t, proxies[i] == i, "proxies[i] == i")
		}

		DynamicTreeValidate(&tree)
		p1Ensure(t, DynamicTreeGetProxyCount(&tree) == testTreeProxyCount, "proxyCount == 300")

		totalHits := 0
		for round := 0; round < 200; round++ {
			queryBox := treeRandomBox(7.0, 3.0)

			var treeHits treeHitSet
			DynamicTreeQuery(&tree, queryBox, DefaultMaskBits, false, treeCollectCallback, &treeHits)

			var bruteHits treeHitSet
			for i := 0; i < testTreeProxyCount; i++ {
				if AABBOverlaps(boxes[i], queryBox) {
					bruteHits.ids[bruteHits.count] = i
					bruteHits.count += 1
				}
			}

			treeSameSet(t, &treeHits, &bruteHits)
			totalHits += treeHits.count
		}

		p1Ensure(t, totalHits > 1000, "totalHits > 1000")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeCategoryFilter", func(t *testing.T) {
		treeTestSeed = 99

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var bits [testTreeProxyCount]uint64
		var proxies [testTreeProxyCount]int

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(8.0, 0.6)
			bits[i] = uint64(1) << (i % 3)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], bits[i], uint64(i))
			p1Ensure(t, DynamicTreeGetCategoryBits(&tree, proxies[i]) == bits[i], "category bits match")
		}

		queryBox := AABB{LowerBound: Vec3{-8.0, -8.0, -8.0}, UpperBound: Vec3{8.0, 8.0, 8.0}}

		masks := [3]uint64{0x1, 0x3, 0x2}
		requireAlls := [3]bool{false, false, true}

		for pass := 0; pass < 3; pass++ {
			mask := masks[pass]
			requireAll := requireAlls[pass]

			var treeHits treeHitSet
			DynamicTreeQuery(&tree, queryBox, mask, requireAll, treeCollectCallback, &treeHits)

			var bruteHits treeHitSet
			for i := 0; i < testTreeProxyCount; i++ {
				var accept bool
				if requireAll {
					accept = (bits[i] & mask) == mask
				} else {
					accept = (bits[i] & mask) != 0
				}
				if accept && AABBOverlaps(boxes[i], queryBox) {
					bruteHits.ids[bruteHits.count] = i
					bruteHits.count += 1
				}
			}

			treeSameSet(t, &treeHits, &bruteHits)
			p1Ensure(t, treeHits.count > testTreeProxyCount/4, "treeHits.count > PROXY_COUNT/4")
		}

		// requireAll with two bits can never match a single bit proxy
		var noHits treeHitSet
		DynamicTreeQuery(&tree, queryBox, 0x5, true, treeCollectCallback, &noHits)
		p1Ensure(t, noHits.count == 0, "noHits.count == 0")

		// Changing the bits has to change the filter without touching the structure
		DynamicTreeSetCategoryBits(&tree, proxies[0], 0x8)
		p1Ensure(t, DynamicTreeGetCategoryBits(&tree, proxies[0]) == 0x8, "updated category bits")
		DynamicTreeValidate(&tree)

		var oneHit treeHitSet
		DynamicTreeQuery(&tree, queryBox, 0x8, false, treeCollectCallback, &oneHit)
		p1Ensure(t, oneHit.count == 1, "oneHit.count == 1")
		p1Ensure(t, oneHit.ids[0] == 0, "oneHit.ids[0] == 0")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeMoveRefitRebuild", func(t *testing.T) {
		treeTestSeed = 777

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var proxies [testTreeProxyCount]int

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(6.0, 1.0)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
		}

		DynamicTreeRebuild(&tree, true)
		DynamicTreeValidate(&tree)
		p1Ensure(t, tree.DFSOrdered, "tree.DFSOrdered")

		totalHits := 0
		for round := 0; round < 8; round++ {
			// Half the proxies move, half grow in place
			for i := 0; i < testTreeProxyCount; i++ {
				if (i & 1) == 0 {
					boxes[i] = treeRandomBox(6.0, 1.0)
					DynamicTreeMoveProxy(&tree, proxies[i], boxes[i])
				} else {
					grown := AABBInflate(boxes[i], 0.35)
					boxes[i] = grown
					DynamicTreeEnlargeProxy(&tree, proxies[i], grown)
				}
			}

			b3DynamicTreeRefit(&tree)
			DynamicTreeValidate(&tree)

			DynamicTreeRebuild(&tree, false)
			DynamicTreeValidate(&tree)
			DynamicTreeValidateNoMoved(&tree)
			p1Ensure(t, tree.DFSOrdered, "tree.DFSOrdered after partial rebuild")

			// Every stored box must still be inside its leaf and inside the root
			rootBounds := DynamicTreeGetRootBounds(&tree)
			for i := 0; i < testTreeProxyCount; i++ {
				p1Ensure(t, AABBContains(DynamicTreeGetAABB(&tree, proxies[i]), boxes[i]), "leaf contains box")
				p1Ensure(t, AABBContains(rootBounds, boxes[i]), "root contains box")
				p1Ensure(t, int(DynamicTreeGetUserData(&tree, proxies[i])) == i, "userData matches")
			}

			queryBox := treeRandomBox(7.0, 3.0)

			var treeHits treeHitSet
			DynamicTreeQuery(&tree, queryBox, DefaultMaskBits, false, treeCollectCallback, &treeHits)

			var bruteHits treeHitSet
			for i := 0; i < testTreeProxyCount; i++ {
				if AABBOverlaps(boxes[i], queryBox) {
					bruteHits.ids[bruteHits.count] = i
					bruteHits.count += 1
				}
			}

			treeSameSet(t, &treeHits, &bruteHits)
			totalHits += treeHits.count
		}

		p1Ensure(t, totalHits > 50, "totalHits > 50")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeDestroyScrambled", func(t *testing.T) {
		treeTestSeed = 4242

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var proxies [testTreeProxyCount]int
		var alive [testTreeProxyCount]bool

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(10.0, 0.8)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
			alive[i] = true
		}

		for i := 0; i < testTreeProxyCount; i += 3 {
			DynamicTreeDestroyProxy(&tree, proxies[i])
			alive[i] = false
		}

		DynamicTreeValidate(&tree)

		// Re-create into the holes
		for i := 0; i < testTreeProxyCount; i += 3 {
			boxes[i] = treeRandomBox(10.0, 0.8)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
			alive[i] = true
		}

		DynamicTreeValidate(&tree)
		p1Ensure(t, DynamicTreeGetProxyCount(&tree) == testTreeProxyCount, "proxyCount == 300")

		// The user data has to have followed each proxy through the churn
		for i := 0; i < testTreeProxyCount; i++ {
			p1Ensure(t, alive[i], "alive[i]")
			p1Ensure(t, int(DynamicTreeGetUserData(&tree, proxies[i])) == i, "userData preserved")
			p1Ensure(t, AABBContains(DynamicTreeGetAABB(&tree, proxies[i]), boxes[i]), "leaf contains box")
		}

		queryBox := AABB{LowerBound: Vec3{-10.0, -10.0, -10.0}, UpperBound: Vec3{10.0, 10.0, 10.0}}
		var treeHits treeHitSet
		DynamicTreeQuery(&tree, queryBox, DefaultMaskBits, false, treeCollectCallback, &treeHits)

		var bruteHits treeHitSet
		for i := 0; i < testTreeProxyCount; i++ {
			if AABBOverlaps(boxes[i], queryBox) {
				bruteHits.ids[bruteHits.count] = i
				bruteHits.count += 1
			}
		}

		treeSameSet(t, &treeHits, &bruteHits)
		p1Ensure(t, treeHits.count == testTreeProxyCount, "all proxies hit")

		// Empty the tree
		for i := 0; i < testTreeProxyCount; i++ {
			DynamicTreeDestroyProxy(&tree, proxies[i])
		}

		DynamicTreeValidate(&tree)
		p1Ensure(t, DynamicTreeGetProxyCount(&tree) == 0, "empty tree proxyCount == 0")
		p1Ensure(t, DynamicTreeGetHeight(&tree) == 0, "empty tree height == 0")

		// Queries on an empty tree must be silent
		var emptyHits treeHitSet
		DynamicTreeQuery(&tree, queryBox, DefaultMaskBits, false, treeCollectCallback, &emptyHits)
		p1Ensure(t, emptyHits.count == 0, "empty tree hits == 0")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeCastBruteForce", func(t *testing.T) {
		treeTestSeed = 31337

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var proxies [testTreeProxyCount]int

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(6.0, 1.0)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
		}

		DynamicTreeRebuild(&tree, true)
		DynamicTreeValidate(&tree)

		totalCrossings := 0
		for round := 0; round < 100; round++ {
			origin := Vec3{treeRandomFloat(-8.0, 8.0), treeRandomFloat(-8.0, 8.0), treeRandomFloat(-8.0, 8.0)}
			translation := Vec3{treeRandomFloat(-16.0, 16.0), treeRandomFloat(-16.0, 16.0), treeRandomFloat(-16.0, 16.0)}

			rayInput := RayCastInput{Origin: origin, Translation: translation, MaxFraction: 1.0}

			var treeHits treeHitSet
			DynamicTreeRayCast(&tree, &rayInput, DefaultMaskBits, false, treeRayCastCollectCallback, &treeHits)
			p1Ensure(t, !treeHits.bad, "treeHits.bad == false")

			// The tree may report a superset because it tests the node box, not the shape. Every
			// proxy the segment actually crosses has to be in there.
			p2 := MulAdd(origin, 1.0, translation)
			for i := 0; i < testTreeProxyCount; i++ {
				var minFraction, maxFraction float32
				if !b3RayCastAABB(boxes[i], origin, p2, &minFraction, &maxFraction) {
					continue
				}

				found := false
				for j := 0; j < treeHits.count; j++ {
					if treeHits.ids[j] == i {
						found = true
						break
					}
				}

				p1Ensure(t, found, "ray crossing proxy reported by tree")
				totalCrossings += 1
			}

			// Every reported proxy has to at least overlap the segment box
			segmentBox := AABB{LowerBound: Min(origin, p2), UpperBound: Max(origin, p2)}
			for j := 0; j < treeHits.count; j++ {
				p1Ensure(t, AABBOverlaps(boxes[treeHits.ids[j]], segmentBox), "reported proxy overlaps segmentBox")
			}

			// A zero extent box cast has to reach the same proxies as the ray
			castBox := AABB{LowerBound: origin, UpperBound: origin}
			boxInput := BoxCastInput{Box: castBox, Translation: translation, MaxFraction: 1.0}

			var boxHits treeHitSet
			DynamicTreeBoxCast(&tree, &boxInput, DefaultMaskBits, false, treeBoxCastCollectCallback, &boxHits)
			p1Ensure(t, !boxHits.bad, "boxHits.bad == false")

			for j := 0; j < treeHits.count; j++ {
				found := false
				for k := 0; k < boxHits.count; k++ {
					if boxHits.ids[k] == treeHits.ids[j] {
						found = true
						break
					}
				}

				p1Ensure(t, found, "box cast reaches all ray hits")
			}
		}

		p1Ensure(t, totalCrossings > 100, "totalCrossings > 100")

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeQueryClosest", func(t *testing.T) {
		treeTestSeed = 5150

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(6.0, 0.9)
			proxyId := DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
			p1Ensure(t, proxyId == i, "proxyId == i")
		}

		for round := 0; round < 100; round++ {
			point := Vec3{treeRandomFloat(-8.0, 8.0), treeRandomFloat(-8.0, 8.0), treeRandomFloat(-8.0, 8.0)}

			bruteBest := fltMax
			for i := 0; i < testTreeProxyCount; i++ {
				d := treeDistanceToBoxSqr(point, boxes[i])
				if d < bruteBest {
					bruteBest = d
				}
			}

			result := treeClosestResult{boxes: boxes[:], point: point}
			minDistanceSqr := fltMax
			DynamicTreeQueryClosest(&tree, point, DefaultMaskBits, false, treeClosestCollectCallback, &result, &minDistanceSqr)

			p1Ensure(t, !result.bad, "result.bad == false")
			p1Ensure(t, minDistanceSqr == bruteBest, "minDistanceSqr == bruteBest")
		}

		DynamicTreeDestroy(&tree)
	})

	t.Run("TreeSaveLoadRoundtrip", func(t *testing.T) {
		treeTestSeed = 4242

		tree := DynamicTreeCreate(16)

		var boxes [testTreeProxyCount]AABB
		var proxies [testTreeProxyCount]int

		for i := 0; i < testTreeProxyCount; i++ {
			boxes[i] = treeRandomBox(6.0, 1.0)
			proxies[i] = DynamicTreeCreateProxy(&tree, boxes[i], DefaultCategoryBits, uint64(i))
		}

		// Destroy a few so the pair free list is populated and the node tail is stale
		for i := 0; i < testTreeProxyCount; i += 37 {
			DynamicTreeDestroyProxy(&tree, proxies[i])
		}

		DynamicTreeRebuild(&tree, true)
		DynamicTreeValidate(&tree)

		treePath := filepath.Join(t.TempDir(), "test_dynamic_tree_roundtrip.dat")
		DynamicTreeSave(&tree, treePath)

		loaded := DynamicTreeLoad(treePath, 1.0)

		p1Ensure(t, loaded.Nodes != nil, "loaded.Nodes != nil")
		p1Ensure(t, loaded.NodeEnd == tree.NodeEnd, "loaded.NodeEnd == tree.NodeEnd")
		p1Ensure(t, loaded.NodeCapacity == tree.NodeEnd, "loaded.NodeCapacity == tree.NodeEnd")
		p1Ensure(t, DynamicTreeGetProxyCount(&loaded) == DynamicTreeGetProxyCount(&tree), "proxyCount matches")
		p1Ensure(t, slices.Equal(loaded.Nodes[:tree.NodeEnd], tree.Nodes[:tree.NodeEnd]), "nodes identical")
		p1Ensure(t, slices.Equal(loaded.Parents[:tree.NodeEnd], tree.Parents[:tree.NodeEnd]), "parents identical")
		DynamicTreeValidate(&loaded)

		DynamicTreeDestroy(&loaded)
		DynamicTreeDestroy(&tree)
	})
}
