package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestSharedCasterDrawCommand(t *testing.T) {
	base := pageFixture(t, 32)
	if err := base.packStaticSource(); err != nil {
		t.Fatal(err)
	}
	newFrame := func() *staticInstanceFrame {
		ch := &staticInstanceChunk{resident: &geometryBlock{}, template: base.packed[0]}
		f := &ch.frames[0]
		ch.latest = f
		f.chunk, f.block = ch, &geometryBlock{}
		f.batch = scene_visibility.CellBatch{Words: slices.Clone(ch.template.Words), GroupsY: 1}
		return f
	}
	leader, same, other := newFrame(), newFrame(), newFrame()
	leader.key.indexCount = 12
	at := leader.batch.CommandOffset(0)
	tail := same.batch.StaticTailOffset()
	same.batch.Words[at+1] = 99 // private count is deliberately stale
	v := staticVisibility{frame: leader, dispatched: true}
	same.followCaster(v, leader.key, []uint32{1, 2})
	if same.commandFrame() != leader || leader.follower != nil || same.chunk.latest != nil ||
		same.cachedCaster || same.batch.Words[tail] != 1 || same.batch.Words[tail+1] != 2 {
		t.Fatal("equal-size meshes must consume the same command and retain private attributes")
	}
	key := staticInstanceKey{indexCount: 21}
	other.followCaster(v, key, []uint32{55})
	if other.commandFrame() != other || other.batch.Words[at] != 21 || leader.follower != other ||
		other.follower != nil || other.batch.Words[tail] != 55 {
		t.Fatal("different mesh size must retain the private indirect command")
	}
	peer := newFrame()
	peer.followCaster(v, key, []uint32{77})
	if peer.commandFrame() != other || peer.leader != leader || peer.batch.Words[tail] != 77 || leader.follower != other {
		t.Fatal("matching followers must share a command and retain private materials")
	}
	var transfers staticPageTransfers
	transfers.counts(leader)
	if len(transfers) != 2 || transfers[0].dst != leader.block || transfers[1].dst != other.block {
		t.Fatal("expected only the leader feedback and the private command count")
	}
	if peer.commandFrame() != other {
		t.Fatal("command lost after count transfer")
	}
	peer.beginSelection()
	if peer.commandFrame() != peer {
		t.Fatal("borrowed command leaked to the next selection")
	}
	v.dispatched = false
	leader.batch.Words[at+1] = 0
	same.followCaster(v, key, []uint32{3})
	if !same.cachedCaster || same.commandFrame().batch.Words[at+1] != 0 || same.batch.Words[tail+1] != 0 {
		t.Fatal("a cached empty cut must skip the stale private count and clear old attributes")
	}
	leader.batch.Words[at+1] = 7
	if same.commandFrame().batch.Words[at+1] != 7 || same.key.indexCount != 21 || leader.follower != nil {
		t.Fatal("cached draw must use its own mesh size and the fenced leader instance count")
	}
	same.beginSelection()
	if !same.update(key, nil) || same.commandFrame() != same || same.batch.Words[at+1] != 0 {
		t.Fatal("a returning leader must regenerate the command from a cleared count")
	}
	if n := testing.AllocsPerRun(100, func() {
		same.followCaster(v, key, []uint32{3})
	}); n != 0 {
		t.Fatalf("cached shadow submission allocated %g objects", n)
	}
}

func TestShadowDrawBindings(t *testing.T) {
	var b shadowDrawBindings
	var state DrawInstanceViewState
	a, c := vk.DescriptorSet(unsafe.Pointer(new(int))), vk.DescriptorSet(unsafe.Pointer(new(int)))
	check := func(source vk.DescriptorSet, expected uint32) {
		t.Helper()
		if first := b.first(source, &state, false); first != expected {
			t.Fatalf("first descriptor %d, expected %d", first, expected)
		}
	}
	check(a, 0)
	check(a, 2)
	check(c, 1)
	state.imageInfos = make([]gpu_types.DescriptorImageInfo, 1)
	check(c, 0)
	check(c, 2)
	state.imageInfos[0].ImageView.Handle = unsafe.Pointer(new(int))
	check(c, 0)
	state.imageInfos[0].Sampler.Handle = unsafe.Pointer(new(int))
	check(c, 0)
	check(a, 1)
	check(a, 2)
	if b.first(a, &state, true) != 0 {
		t.Fatal("additional shadow descriptors must force a full bind")
	}
	check(a, 0)
	state.boundBuffers = make([]ShaderBuffer, 1)
	check(a, 0)
	state.boundBuffers = nil
	check(a, 0)
}
