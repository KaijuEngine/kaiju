package shadowatlas

import (
	"os"
	"os/exec"
	"testing"

	"kaijuengine.com/rendering/offscreen"
)

// Depth equality cannot detect non-deterministic slot assignment. Seed late
// hits, two invalidations and tied ages, then oversubscribe with scattered
// misses that precede all the hits in page order.
func TestParallelSlotOrder(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	cmd := exec.Command("glslc", "-O", "-DRESIDENT", "atlas.comp", "-o", "-")
	cmd.Stderr = os.Stderr
	code, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	buf, _ := stage(t, nil)
	const tick = 6
	buf[0] = tick - 1
	buf[1+(tick-2)*frameWords+side] = 240
	frame := buf[1+(tick-1)*frameWords:]
	clear(frame[:side])
	frame[side] = 248
	owners := buf[1+len(path)*frameWords:]
	ages := owners[slots:]
	table := ages[slots:]
	coarse := table[pages:]
	var expected [pages]uint32
	requestPage := func(p int) { frame[p/side] |= 1 << (p % side) }
	for i := range slots {
		p := pages - slots + i
		owners[i], ages[i] = uint32(p+1), 3
		switch p {
		case 233, 234, 238, 241, 248:
			continue
		}
		requestPage(p)
		expected[p] = uint32(i + 1)
	}
	ages[1], ages[2], ages[6], ages[9] = 4, 2, 1, 2
	// The old and new caster pages free slots 8 and 16 even though
	// page 248 is no longer requested. Remaining victims follow (age, ID).
	for i, p := range [...]int{0, 2, 15, 16, 127, 193} {
		requestPage(p)
		slot := [...]uint32{8, 16, 6, 2, 9, 1}[i]
		expected[p] = 0x80000000 | (slot + 1)
	}
	requestPage(209)
	expected[240] = 0
	if err := offscreen.Run(code, buf, 1, 1); err != nil {
		t.Fatal(err)
	}
	if got := [4]uint32(frame[side+1:]); got != [4]uint32{18, 6, 4, 2} {
		t.Fatalf("unexpected hits/fills/evictions/overflow %v", got)
	}
	for p, entry := range expected {
		if table[p] != entry {
			t.Fatalf("page %d got entry %#x, want %#x", p, table[p], entry)
		}
		if entry != 0 {
			s := entry&0x7fffffff - 1
			if owners[s] != uint32(p+1) || ages[s] != tick {
				t.Fatalf("page %d slot %d has owner %d age %d", p, s, owners[s], ages[s])
			}
		}
	}
	if coarse[209] != 4095 || coarse[240] != 4095 {
		t.Fatal("overflow failed to reset both fallback depths")
	}
}
