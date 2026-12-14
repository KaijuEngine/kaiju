package rendering

import (
	"slices"
	"testing"

	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestGeometryFlushShrinkDuringRetirement(t *testing.T) {
	g := &GPUDevice{}
	recorder := &recordingBufferTrashReleaser{}
	g.LogicalDevice.bufferTrash.releaser = recorder
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 3)
	p := &g.geometry
	const mib = 1 << 20
	keep := &geometryBlock{capacity: mib, mapped: make([]byte, mib)}
	p.blocks = []*geometryBlock{
		keep,
		{capacity: mib, slot: 1, mapped: make([]byte, mib), buffer: testBufferHandle(1), memory: testMemoryHandle(2)},
		{capacity: mib, slot: 2, buffer: testBufferHandle(3), memory: testMemoryHandle(4)},
	}
	p.allocated, p.deviceLocalBytes = 3*mib, mib
	p.compute.frames[1].submitted = true
	p.compute.frames[2].submitted = true
	settings := vg.Settings{MemoryBudgetMiB: 2, UploadBudgetMiB: 1, PixelError: 1}
	for i := range 2 {
		g.Painter.currentFrame = i
		settings.MemoryBudgetMiB = 2 - i
		p.beginFrame(g, settings)
		s := p.streaming
		if !s.Flushed || s.PoolBytes != (2-i)*mib || s.PoolBytes+s.RetiringBytes != 3*mib ||
			len(p.blocks) != 2-i || len(p.retiring) != i+1 || p.deviceLocalBytes != 0 || len(recorder.events) != 0 {
			t.Fatalf("shrink %d lost accounting or released too early: %+v, events %v", i, s, recorder.events)
		}
		if b, _ := p.allocate(g, 1); b != nil {
			t.Fatal("allowed a write before the last pre-shrink reader retired")
		}
		// Root-only submissions from the first cold frame still have stale
		// feedback after the second shrink. They never read the old blocks.
		p.compute.frames[i].submitted = true
	}
	a := selectionFixture(t).virtual
	p.request(a, 0, 1)
	g.Painter.currentFrame = 2
	p.beginFrame(g, settings)
	want := []string{"unmap-memory", "destroy-buffer", "free-memory", "destroy-buffer", "free-memory"}
	if !slices.Equal(recorder.events, want) || p.streaming.RetiringBytes != 0 || p.streaming.PoolBytes != mib ||
		p.flushPending != 1 || p.detailReaders != 0 || len(p.retiring) != 0 || a.pages[0].block != keep {
		t.Fatalf("last detail reader did not release excess and unblock uploads: %+v, events %v", p.streaming, recorder.events)
	}
	g.Painter.currentFrame = 0
	p.beginFrame(g, settings)
	if p.flushPending != 0 || !slices.Equal(recorder.events, want) {
		t.Fatal("later feedback duplicated a retired block release")
	}
}

func TestGeometryFlushBoundsDriverWork(t *testing.T) {
	g := &GPUDevice{}
	recorder := &recordingBufferTrashReleaser{}
	g.LogicalDevice.bufferTrash.releaser = recorder
	p := &g.geometry
	const mib = 1 << 20
	for i := range 20 {
		p.blocks = append(p.blocks, &geometryBlock{capacity: mib, slot: i, buffer: testBufferHandle(i), memory: testMemoryHandle(i)})
		p.allocated += mib
	}
	// The first shrink leaves a prefix of active slots and a partly freed
	// tail. Another shrink must not double-release or overwrite that tail.
	for i, want := range []int{14, 11, 7, 3, 0} {
		p.beginFrame(g, vg.Settings{MemoryBudgetMiB: max(1, 2-i), PixelError: 1})
		got := p.streaming
		if got.RetiringBytes != want*mib || got.PoolBytes != max(1, 2-i)*mib ||
			len(recorder.events) != 2*(20-want-len(p.blocks)) {
			t.Fatalf("step %d: %+v, driver calls %d", i, got, len(recorder.events))
		}
		if want > 0 {
			p.settings.MemoryBudgetMiB = 32
			if b, _ := p.allocate(g, mib+1); b != nil {
				t.Fatal("grew into retiring slots")
			}
		}
	}
}

func TestGeometryFlushShutdownWhileRetiring(t *testing.T) {
	g := &GPUDevice{}
	recorder := &recordingBufferTrashReleaser{}
	g.LogicalDevice.bufferTrash.releaser = recorder
	p := &g.geometry
	p.allocated, p.deviceLocalBytes = 4<<20, 4<<20
	p.blocks = []*geometryBlock{{capacity: p.allocated, buffer: testBufferHandle(1), memory: testMemoryHandle(2)}}
	p.compute.frames[1].submitted = true
	p.beginFrame(g, vg.Settings{MemoryBudgetMiB: 1, UploadBudgetMiB: 1, PixelError: 1})
	if p.streaming.PoolBytes != 0 || p.streaming.RetiringBytes != 4<<20 || len(recorder.events) != 0 {
		t.Fatalf("oversized block not detached: %+v", p.streaming)
	}
	// Device shutdown has already waited for all outstanding submissions.
	p.destroy(g)
	p.destroy(g)
	if !slices.Equal(recorder.events, []string{"destroy-buffer", "free-memory"}) {
		t.Fatalf("unexpected shutdown release sequence: %v", recorder.events)
	}
}

func TestGeometryFlushReusesStorageAfterLastReader(t *testing.T) {
	g := &GPUDevice{}
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 3)
	p := &g.geometry
	settings := vg.Settings{MemoryBudgetMiB: 1, UploadBudgetMiB: 1, PixelError: 1}
	p.allocated = 1 << 20
	block := &geometryBlock{capacity: p.allocated, mapped: make([]byte, p.allocated)}
	p.blocks = []*geometryBlock{block}
	a := selectionFixture(t).virtual
	root := a.pages[1]
	page := &a.pages[0]
	*page = geometryPage{block: block, size: block.capacity}
	p.resident = map[*geometryPage]struct{}{page: {}}
	g.passes.shadowCache[0].frame = 42

	// Slot 1 pins a hierarchy. Its words are intentionally absent to catch
	// any attempt to read stale feedback. Slot 2 only submitted CPU draws.
	f := &p.compute.frames[1]
	f.submitted = true
	f.feedback = []geometryFeedback{{mesh: a}}
	p.compute.frames[2].submitted = true
	g.RequestGeometryFlush()
	p.beginFrame(g, settings)
	if got := p.streaming; got != (GeometryStreamingStats{Frame: 1, Flushed: true, FlushedPages: 1, PoolBytes: block.capacity}) {
		t.Fatalf("cold detail with retained backing storage: %+v", got)
	}
	if page.block != nil || a.pages[1] != root || g.passes.shadowCache[0].frame != 0 || len(p.queue) != 0 {
		t.Fatal("flush kept stale residency or lost the pinned root")
	}
	if len(f.feedback) != 1 || f.feedback[0].mesh != a || !f.submitted {
		t.Fatal("unfenced feedback no longer pins the hierarchy")
	}
	p.request(a, 0, 1)
	g.Painter.currentFrame = 1
	p.beginFrame(g, settings)
	if len(f.feedback) != 0 || f.feedback[:1][0].mesh != nil || p.streaming.UploadedPages != 0 || len(p.queue) != 1 {
		t.Fatal("did not retire stale feedback or lost the fresh request")
	}
	if b, _ := p.allocate(g, 1); b != nil {
		t.Fatal("reused storage while a CPU draw could still read it")
	}
	g.Painter.currentFrame = 2
	p.beginFrame(g, settings)
	if page.block != block || page.offset != 0 || page.uploaded != p.frame || p.flushPending != 0 ||
		p.streaming.UploadedPages != 1 || p.streaming.UploadedBytes != page.size || p.streaming.PoolBytes != block.capacity {
		t.Fatalf("failed to re-upload into original storage: %+v", p.streaming)
	}
}

func TestGeometryFlushRepeatedAndResized(t *testing.T) {
	g := &GPUDevice{}
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 3)
	p := &g.geometry
	settings := vg.DefaultSettings()
	f := &p.compute.frames[2]
	f.submitted = true
	f.feedback = []geometryFeedback{{mesh: selectionFixture(t).virtual}}
	for i := range 2 {
		g.Painter.currentFrame = i
		g.RequestGeometryFlush()
		p.beginFrame(g, settings)
		if p.flushPending != 1<<2 || len(f.feedback) != 1 {
			t.Fatal("repeated flush dropped an unfenced slot")
		}
	}
	// Swapchain recreation waits for the device. Removed slots have no
	// future frame fence to notify us.
	g.LogicalDevice.SwapChain.Images = g.LogicalDevice.SwapChain.Images[:2]
	g.Painter.currentFrame = 0
	p.beginFrame(g, settings)
	if p.flushPending != 0 || len(f.feedback) != 0 {
		t.Fatal("removed slot continues to block detail uploads")
	}
}

func TestGeometryFlushNoAllocations(t *testing.T) {
	g := &GPUDevice{}
	p := &g.geometry
	settings := vg.DefaultSettings()
	p.blocks = []*geometryBlock{{capacity: 1024, mapped: make([]byte, 1024), free: make([]geometrySpan, 0, 1)}}
	p.allocated = 1024
	if got := testing.AllocsPerRun(100, func() {
		g.RequestGeometryFlush()
		p.compute.frames[0].submitted = true
		p.beginFrame(g, settings)
		p.beginFrame(g, settings)
	}); got != 0 {
		t.Fatalf("warmed flush and idle frame allocated %v times", got)
	}
}
