package rendering

import (
	"testing"
	"time"
)

func TestFramePacingBudget(t *testing.T) {
	g := new(GPUDevice)
	p := &g.pacing
	if p.remaining(0) != 0 {
		t.Fatal("pacing must be opt-in")
	}
	g.SetFramePacingBudget(9 * time.Millisecond)
	if p.remaining(4*time.Millisecond) != 5*time.Millisecond || p.remaining(10*time.Millisecond) != 0 {
		t.Fatal("only the remaining interval may be spent on the next fence")
	}
	// A single image must never wait on its own submission here.
	g.LogicalDevice.SwapChain.Images = make([]TextureId, 1)
	if n := testing.AllocsPerRun(100, g.paceAfterPresent); n != 0 {
		t.Fatalf("pacing clock allocated %g times", n)
	}
	g.SetFramePacingBudget(-1)
	if p.remaining(0) != 0 {
		t.Fatal("negative intervals must not become unsigned timeouts")
	}
}
