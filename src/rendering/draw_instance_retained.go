/******************************************************************************/
/* draw_instance_retained.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"sync"
	"sync/atomic"
	"unsafe"
)

// Retained capture
//
// The UI paint keeps its native instances (ordered UI instances, see
// orderedUIInstance) alive between frames and rewrites few of them per
// frame, so copying every instance every frame made rendering cost the size
// of the UI rather than what changed. A group made only of such instances,
// and of instances the UI paint replaced (SetUIPaintReplaced), which draw
// nothing, therefore keeps its captured data between frames:
//
//   - Instances report data and placement changes (MarkDataChanged) and
//     changes to which instances draw (added, destroyed, shown, hidden,
//     replaced) to their group's captureJournal.
//   - Once per frame Drawings.CaptureFrameData drains every journal
//     (beginCaptureRound), captures each view, then ends the round.
//   - A view state whose copy is current copies only the changed instances
//     (captureRetainedChanges). Anything that may change which instances
//     draw, or where their bytes live, recaptures the group for the view.
//   - The copy keeps the instances in paint order, moving them only when
//     their paint order changes (see draw_instance_paint_order.go).
//   - The render thread copies into each frame slot's mapped buffer only the
//     byte ranges that slot has not received yet (uploadTracker).
//
// Threads: instances are written and marked before the frame is captured,
// on the goroutine that owns them (the main thread for the UI paint); the
// journal's mutex orders marks against the drain. The capture runs under
// Drawings' write lock and the render thread reads the captured data and
// upload tracking under its read lock, so those are never touched by both
// at once.

// captureJournal collects what changed in a group's ordered UI instances
// since the group's last capture round.
type captureJournal struct {
	mutex      sync.Mutex
	changed    []*ShaderDataBase // marked instances, each listed once
	membership bool              // an instance was added, destroyed, shown or hidden
}

// markChanged lists s once until the next drain. dataChanged tells whether s
// is already listed.
func (j *captureJournal) markChanged(s *ShaderDataBase) {
	j.mutex.Lock()
	if !s.dataChanged {
		s.dataChanged = true
		j.changed = append(j.changed, s)
	}
	j.mutex.Unlock()
}

func (j *captureJournal) noteMembership() {
	j.mutex.Lock()
	j.membership = true
	j.mutex.Unlock()
}

// link starts reporting instance's changes to the journal. The addition
// recaptures the group, which copies the instance whole, so an earlier mark
// is dropped rather than listed.
func (j *captureJournal) link(instance DrawInstance) {
	base := instance.Base()
	j.mutex.Lock()
	base.journal, base.owner, base.dataChanged = j, instance, false
	j.membership = true
	j.mutex.Unlock()
}

// unlink stops reporting a removed instance's changes.
func (j *captureJournal) unlink(base *ShaderDataBase) {
	j.mutex.Lock()
	base.journal, base.owner = nil, nil
	j.mutex.Unlock()
}

// drain hands over the changes reported since the last drain, swapping its
// list with into (which must be empty), and clears their marks so later
// marks are reported in the next round.
func (j *captureJournal) drain(into []*ShaderDataBase) ([]*ShaderDataBase, bool) {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	for _, s := range j.changed {
		s.dataChanged = false
	}
	into, j.changed = j.changed, into
	membership := j.membership
	j.membership = false
	return into, membership
}

// captureRound is what a group's instances reported for the frame being
// captured.
type captureRound struct {
	serial     uint64 // counts rounds, to spot a view state that missed one
	active     bool
	changed    []*ShaderDataBase
	membership bool
}

// trackInstance links an instance added to the group to the group's
// journal, which also notes the addition.
func (d *DrawInstanceGroup) trackInstance(instance DrawInstance) {
	if d.journal == nil {
		d.journal = &captureJournal{}
	}
	d.journal.link(instance)
}

// untrackInstance unlinks an instance being removed from the group.
func (d *DrawInstanceGroup) untrackInstance(base *ShaderDataBase) {
	if d.journal != nil && base.journal == d.journal {
		d.journal.unlink(base)
	}
}

// instanceRetainable reports whether the group can keep instance's captured
// data until instance reports a change. An ordered UI instance reports every
// change unless it follows a transform, whose changes are not reported. Any
// other instance qualifies only while the UI paint replaces it: it draws
// nothing, and it reports being restored. (A deactivated instance does not
// qualify: its capture still updates its model from its transform.)
func (d *DrawInstanceGroup) instanceRetainable(instance DrawInstance) bool {
	base := instance.Base()
	if d.journal == nil || base.journal != d.journal {
		return false
	}
	if _, ok := instance.(orderedUIInstance); ok {
		return base.transform == nil
	}
	return base.uiPaintReplaced
}

// beginCaptureRound collects what the group's instances reported since the
// previous round. Drawings.CaptureFrameData calls it once per frame before
// capturing the group for each view, and endCaptureRound after.
func (d *DrawInstanceGroup) beginCaptureRound() {
	d.round.serial++
	d.round.active = true
	d.round.membership = false
	if d.journal != nil {
		d.round.changed, d.round.membership = d.journal.drain(d.round.changed)
	}
}

func (d *DrawInstanceGroup) endCaptureRound() {
	clear(d.round.changed)
	d.round.changed = d.round.changed[:0]
	d.round.active = false
}

// retainedCapture is what a view state keeps to update its captured data in
// place instead of capturing it again.
type retainedCapture struct {
	valid    bool
	round    uint64 // the capture round the copy is current for
	stride   int
	isolated bool
	slots    map[*ShaderDataBase]int32 // captured index of each instance
}

// retainCapture records how the capture that just finished can be updated
// in place, if the group can be retained.
func (d *DrawInstanceGroup) retainCapture(state *DrawInstanceViewState, retainable, isolated bool) {
	r := &state.retained
	r.valid = retainable && d.round.active && d.Mesh.virtual == nil
	if !r.valid {
		r.slots = nil
		return
	}
	r.round = d.round.serial
	r.stride = d.instanceSize + state.rawData.padding
	r.isolated = isolated
	if r.slots == nil {
		r.slots = make(map[*ShaderDataBase]int32, len(state.visible))
	} else {
		clear(r.slots)
	}
	for i, instance := range state.visible {
		r.slots[instance.Base()] = int32(i)
	}
}

// captureRetainedChanges brings a retained copy up to date by copying only
// the instances reported changed this round, and moving them if their paint
// order changed (restorePaintOrder). It reports false, leaving the copy to be
// captured again, when the copy is not retained or missed a round, an
// instance was added, destroyed, shown or hidden, the stride or view
// changed, or a changed instance entered or left the view.
func (d *DrawInstanceGroup) captureRetainedChanges(state *DrawInstanceViewState, view *RenderView,
	isolated bool, viewCuller ViewCuller, lights LightsForRender) bool {
	r := &state.retained
	stride := d.instanceSize + state.rawData.padding
	if !r.valid || !d.round.active || d.round.membership || r.round+1 != d.round.serial ||
		r.stride != stride || r.isolated != isolated || (viewCuller != nil && viewCuller.ViewChanged()) {
		return false
	}
	orderChanged := false
	moved := state.paint.moved[:0]
	for _, base := range d.round.changed {
		if base.journal != d.journal || base.owner == nil {
			return false
		}
		index, captured := r.slots[base]
		if d.visibleInView(base.owner, view, isolated, viewCuller) != captured {
			return false
		}
		if !captured {
			continue
		}
		base.owner.SelectLights(lights)
		// Only ordered UI instances draw in a retained group.
		ordered, ok := base.owner.(orderedUIInstance)
		if !ok {
			return false
		}
		start := int(index) * stride
		copyFromPointer(state.frameData.raw[start:start+d.instanceSize], base.DataPointer(), d.instanceSize)
		state.upload.add(start, start+stride)
		placement := ordered.UIPaintPlacement()
		if at := &state.frameData.uiOrder[index]; !placement.equal(at) {
			if comparePaintKey(&placement, at) != 0 {
				moved = append(moved, index)
			}
			*at = placement
			orderChanged = true
		} else if placement.Bounds != at.Bounds {
			at.Bounds = placement.Bounds
			state.frameData.noteUIMoved(index)
		}
	}
	state.paint.moved = moved
	if orderChanged {
		d.restorePaintOrder(state, stride)
		state.frameData.uiOrderGen = uiOrderGenerations.Add(1)
	}
	r.round = d.round.serial
	return true
}

// uiOrderGenerations numbers captured UI orders across every view state, so
// a renderer's kept order can tell a changed or replaced state from the one
// it was built from.
var uiOrderGenerations atomic.Uint64

// noteUIMoved records that the Bounds of uiOrder[index] changed. Past a
// quarter of the instances, the pass reads every bounds again instead.
func (f *DrawInstanceFrameData) noteUIMoved(index int32) {
	switch {
	case f.uiMovedAll:
	case len(f.uiMoved) >= max(64, len(f.uiOrder)/4):
		f.uiMoved = f.uiMoved[:0]
		f.uiMovedAll = true
	default:
		f.uiMoved = append(f.uiMoved, uint32(index))
	}
}

// equal reports whether two placements draw in the same runs. Bounds is
// left out: a change to it is noted (noteUIMoved), and the pass brings what
// it decides up to date (see orderedUIPass.refreshBounds).
func (p *UIPaintPlacement) equal(o *UIPaintPlacement) bool {
	return p.View == o.View && p.RootZ == o.RootZ && p.Manager == o.Manager &&
		p.Order == o.Order && p.Node == o.Node && p.Axes == o.Axes && slices.Equal(p.ExtraAxes, o.ExtraAxes)
}

// uploadTracker remembers which captured bytes each frame slot's mapped
// instance buffer lacks. The slots are drawn in turn, so a change is copied
// into each slot the next time that slot is drawn, and only the changed
// bytes are copied.
type uploadTracker struct {
	synced  [maxFramesInFlight]bool // the slot holds every captured byte but its pending ranges
	pending [maxFramesInFlight][]byteRange
}

type byteRange struct{ start, end int }

// maxPendingUploadRanges bounds the ranges a slot collects. A slot past it,
// such as one the swap chain stopped using, is rewritten whole instead.
const maxPendingUploadRanges = 512

// invalidate makes every slot copy the whole capture next time.
func (u *uploadTracker) invalidate() {
	for i := range u.synced {
		u.synced[i] = false
		u.pending[i] = u.pending[i][:0]
	}
}

// add records that the captured bytes [start, end) changed.
func (u *uploadTracker) add(start, end int) {
	for i := range u.pending {
		if !u.synced[i] {
			continue
		}
		p := u.pending[i]
		switch n := len(p); {
		case n > 0 && p[n-1].end == start:
			p[n-1].end = end
		case n == maxPendingUploadRanges:
			u.synced[i] = false
			p = p[:0]
		default:
			p = append(p, byteRange{start, end})
		}
		u.pending[i] = p
	}
}

// apply copies the captured bytes src that slot lacks into its mapped
// buffer dst.
func (u *uploadTracker) apply(slot int, dst unsafe.Pointer, src []byte) {
	if u.synced[slot] {
		for _, r := range u.pending[slot] {
			copyToPointer(unsafe.Add(dst, r.start), src[r.start:r.end])
		}
	} else {
		copyToPointer(dst, src)
	}
	u.synced[slot] = true
	u.pending[slot] = u.pending[slot][:0]
}
