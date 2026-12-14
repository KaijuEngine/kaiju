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
