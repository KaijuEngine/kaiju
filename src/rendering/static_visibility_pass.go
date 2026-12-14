package rendering

// StaticSection.Place shares the selection itself, not just the placements.
// Each list belongs to exactly one prototype chunk, detail band and camera
// or shadow selection. Early and late jobs have different occlusion inputs.
// Keep the map key small; a full staticInstanceKey would be heap allocated.
type staticVisibilityKey struct {
	list *staticLeafList
	late bool
}

type staticVisibility struct {
	frame      *staticInstanceFrame
	history    *depthFrame
	dispatched bool
}

type staticVisibilityPass map[staticVisibilityKey]staticVisibility

// A follower may consume the leader's count without updating its own.
// Another slot can restore the chunk's output for this same cut before
// we lead again, so clearing chunk.latest alone cannot certify this slot.
func (f *staticInstanceFrame) beginSelection() {
	if f.leader != nil {
		f.key = staticInstanceKey{}
		f.leader, f.sharedCommand = nil, nil
	}
}

func (p staticVisibilityPass) lookup(ch *staticInstanceChunk, history *depthFrame, key staticInstanceKey) staticVisibility {
	v := p[staticVisibilityKey{ch.pages.list, key.late}]
	if f := v.frame; f != nil && f.chunk != ch && f.chunk.pages.src == ch.pages.src && v.history == history {
		// Only the mesh index count may differ. In particular, never share
		// across frusta, disjoint shadow strips or different detail cuts.
		key.indexCount = f.key.indexCount
		if key == f.key {
			return v
		}
	}
	return staticVisibility{}
}

func (p *staticVisibilityPass) remember(f *staticInstanceFrame, history *depthFrame, dispatched bool) {
	if *p == nil {
		*p = make(staticVisibilityPass)
	}
	(*p)[staticVisibilityKey{f.chunk.pages.list, f.key.late}] = staticVisibility{f, history, dispatched}
}

func (f *staticInstanceFrame) follow(v staticVisibility, key staticInstanceKey) {
	f.leader = v.frame
	// A follower might become the first section of a later pass. Require
	// a fresh leaf selection and dispatch before using its private output.
	f.chunk.latest = nil
	f.key = key
	at := f.batch.CommandOffset(0)
	f.batch.Words[at] = key.indexCount
	if v.dispatched {
		// Copy all section counts alongside the leader's ordinary readback.
		f.follower, v.frame.follower = v.frame.follower, f
	} else {
		// The leader reused its last result. This slot's fence has made that
		// result visible, even for a section joining the group this frame.
		copy(f.batch.Words[at+1:at+6], v.frame.batch.Words[at+1:at+6])
	}
}

// Paged casters draw with independently bound mesh buffers and zero first
// index, vertex offset and first instance. For matching index counts the
// complete GPU command can therefore be shared. A cached draw needs only
// the leader's fenced instance count, even when the mesh sizes differ.
func (f *staticInstanceFrame) followCaster(v staticVisibility, key staticInstanceKey, tail []uint32) {
	f.cachedCaster = !v.dispatched
	f.leader, f.key = v.frame, key
	f.chunk.latest = nil // A future leader must regenerate its own stream.
	b := &f.chunk.template
	dst := f.batch.Words[b.StaticTailOffset() : b.Words[1]-16]
	copy(dst[:len(tail)], tail)
	clear(dst[len(tail):])
	if f.commandFrame() != f {
		return
	}
	// Several detail sections can have the same mesh size even when the
	// first section differs. The copy list contains only private commands.
	// Bound the search so many unique sizes cannot cause quadratic work.
	cmd := v.frame.follower
	for i := 0; i < 4 && cmd != nil; i++ {
		if cmd.key.indexCount == key.indexCount {
			f.sharedCommand = cmd
			return
		}
		cmd = cmd.follower
	}
	f.batch.Words[b.CommandOffset(0)] = key.indexCount
	f.follower, v.frame.follower = v.frame.follower, f
}

func (f *staticInstanceFrame) commandFrame() *staticInstanceFrame {
	if l := f.leader; l != nil && (f.cachedCaster || f.key.indexCount == l.key.indexCount) {
		return l
	}
	if f.sharedCommand != nil {
		return f.sharedCommand
	}
	return f
}
