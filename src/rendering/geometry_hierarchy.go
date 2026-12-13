package rendering

import (
	"fmt"
	"math"
	"weak"

	"kaijuengine.com/matrix"
)

// Immutable GPU tables are shared by all placements, frame slots and views.
// The variable tail contains parent IDs and (refined ID, index count) records.
// The level directory holds ascending, contiguous group boundaries.
const (
	hierarchyBytes      = 16 << 20
	hierarchyGroupWords = 10
	geometryStatsOffset = 76
	geometryHeaderWords = geometryStatsOffset + 5 // triangles, clusters, groups, requests, occlusions
	geometryGroupWords  = 4                       // first index, output, placement stride, shared page feedback
)

type geometryHierarchyHandle struct {
	owner          *geometryBlock
	offset, levels uint32
}

type hierarchySpan struct {
	mesh        weak.Pointer[virtualMesh]
	start, size int
}

func floatWord(x matrix.Float) uint32 { return math.Float32bits(float32(x)) }

func writeVector(dst []uint32, v matrix.Vec3) {
	dst[0], dst[1], dst[2] = floatWord(v[0]), floatWord(v[1]), floatWord(v[2])
}

// A feedback entry keeps the mesh alive through the draw fence. Thus a dead
// weak pointer also means no submitted commands can still read this span.
func (c *geometryCompute) cacheHierarchy(a *virtualMesh) bool {
	if a.hierarchy.owner == c.heap && c.heap != nil {
		return true
	}
	h := a.h
	if len(h.Groups) == 0 || c.heap == nil || len(h.Groups) > len(c.nodes)/hierarchyGroupWords {
		return false
	}
	depth := 0
	size := len(h.Groups) * hierarchyGroupWords
	for i, g := range h.Groups {
		// Non-level-ordered archives can still use the CPU traversal.
		if g.Depth < depth || g.Depth > depth+1 {
			return false
		}
		depth = g.Depth
		size += len(h.Parents(i)) + 2*geometryRecordCount(g)
	}
	size += depth + 2
	start, ok := c.heap.allocate(size * 4)
	if !ok {
		live := c.spans[:0]
		for _, entry := range c.spans {
			if entry.mesh.Value() == nil {
				c.heap.release(entry.start, entry.size)
			} else {
				live = append(live, entry)
			}
		}
		c.spans = live
		start, ok = c.heap.allocate(size * 4)
		if !ok {
			return false
		}
	}
	c.spans = append(c.spans, hierarchySpan{weak.Make(a), start, size * 4})
	base := start / 4
	levels := base + len(h.Groups)*hierarchyGroupWords
	at := levels + depth + 2
	w := c.nodes
	w[levels+depth+1] = uint32(len(h.Groups))
	for i, g := range h.Groups {
		if i == 0 || h.Groups[i-1].Depth != g.Depth {
			w[levels+g.Depth] = uint32(i)
		}
		header := base + i*hierarchyGroupWords
		writeVector(w[header:], g.Center)
		w[header+3], w[header+4] = floatWord(g.Radius), floatWord(g.Error)
		parents := h.Parents(i)
		w[header+5], w[header+6] = uint32(at), uint32(len(parents))
		for _, id := range parents {
			w[at] = uint32(id)
			at++
		}
		w[header+7], w[header+8], w[header+9] = uint32(at), uint32(geometryRecordCount(g)), uint32(len(g.Clusters))
		if g.Depth == 0 {
			last := g.Clusters[len(g.Clusters)-1]
			w[at], w[at+1] = absentGeometryGroup, last.First+last.Count-g.Clusters[0].First
			at += 2
		} else {
			for _, cluster := range g.Clusters {
				w[at], w[at+1] = uint32(cluster.Refined), cluster.Count
				at += 2
			}
		}
	}
	a.hierarchy = geometryHierarchyHandle{c.heap, uint32(base), uint32(depth + 1)}
	return true
}

type geometryFeedback struct {
	mesh                 *virtualMesh
	state                *geometryDrawState
	base                 uint32
	instances            int
	expected             [4]int
	firstCount, endCount int
}

func feedbackCounts(stats GeometryStats) [4]int {
	return [4]int{stats.Triangles, stats.Clusters, stats.Groups, stats.PendingPages}
}

// Consume the previously submitted slot only after the existing swapchain
// fence. The shader reports a positive float score for missing refinements.
// Coalesce by page across placements and views in the pool's priority queue.
func (c *geometryCompute) feedback(p *geometryPool, frame int) {
	f := &c.frames[frame]
	if f.submitted {
		for _, job := range f.feedback {
			a := job.mesh
			var stats GeometryStats
			for _, block := range f.counts[job.firstCount:job.endCount] {
				stats.CompactBatches++
				stats.CompactCapacity += int(block.capacity)
				stats.CompactCommands += int(f.words[block.at])
			}
			base := job.base
			at := f.words[base+18]
			for i := range a.pages {
				status := f.words[at+3]
				if status == 1 {
					if page := &a.pages[i]; page.block != nil {
						page.last = p.frame
					}
				} else if status != 0 {
					p.request(a, i, math.Float32frombits(status))
				}
				at += geometryGroupWords
			}
			for range job.instances {
				counts := f.words[base+geometryStatsOffset : base+geometryHeaderWords]
				stats.Triangles += int(counts[0])
				stats.Clusters += int(counts[1])
				stats.Groups += int(counts[2])
				stats.PendingPages += int(counts[3])
				stats.OccludedGroups += int(counts[4])
				base += f.words[base+4]
			}
			if c.verify && feedbackCounts(stats) != job.expected {
				panic(fmt.Sprintf("Virtualized Geometry GPU triangles/clusters/groups/requests %v, CPU %v", feedbackCounts(stats), job.expected))
			}
			job.state.gpuStats = stats
		}
	}
	clear(f.feedback)
	f.feedback = f.feedback[:0]
}
