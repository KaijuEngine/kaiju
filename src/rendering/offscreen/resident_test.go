// Copyright (c) 2015-present Brent Farris. MIT License.
package offscreen

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	c "kaijuengine.com/rendering/vulkan_const"
)

func TestResidentValidation(t *testing.T) {
	passes := []Pass{{SPIRV: []byte("bad"), GroupsX: 1, GroupsY: 1}}
	for _, at := range []int{-1, 0, 1, 2} {
		if RunResidentSequence(passes, []uint32{42}, func([]uint32, func(int) error) error {
			t.Fatal("invalid input entered replay")
			return nil
		}, at) == nil {
			t.Fatalf("accepted invalid input at %d", at)
		}
	}
}

func TestResidentReplay(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for resident replay")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	// First three inputs may be replaced. State is private, result read back.
	const shader = "#version 450\n" + `
 layout(local_size_x=1) in;
 layout(std430,set=0,binding=0) buffer Words{uint w[];};
 void main(){
  w[3]+=w[0]+w[1]+w[2];
  w[4]=w[3]+10;
 }`
	cmd := exec.Command(compiler, "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(shader)
	code, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	passes := []Pass{{code, 1, 1}, {code, 1, 1}}
	const output = 4
	initial := []uint32{1, 2, 3, 4, 5}
	for _, fallback := range []bool{false, true} {
		words := slices.Clone(initial)
		expected := slices.Clone(words)
		var expired func(int) error
		var info ResidentInfo
		replay := func(stage []uint32, submit func(int) error) error {
			expired = submit
			if !fallback {
				t.Logf("selected memory %+v", info)
				if !info.Fallback && info.DeviceFlags&uint32(c.MemoryPropertyDeviceLocalBit) == 0 {
					t.Fatal("not device-local")
				}
				if submit(-1) == nil || submit(output+1) == nil {
					t.Fatal("invalid upload prefix")
				}
			}
			// Alternate both cached command sizes, then force several replacements.
			for i, n := range []int{0, 1, 3, 1, 3, 0, 2, 1, 4, 2, 0} {
				for j := range stage {
					stage[j] = uint32(i + 10*j + 7)
				}
				copy(expected[:n], stage[:n])
				expected[3] += 2 * (expected[0] + expected[1] + expected[2])
				expected[4] = expected[3] + 10
				if err := submit(n); err != nil {
					return err
				}
				if stage[4] != expected[4] || stage[3] != uint32(i+37) {
					t.Fatalf("fallback=%t step=%d stage=%v expected result=%v", fallback, i, stage, expected[4])
				}
			}
			return nil
		}
		if fallback {
			err = mappedFallback(passes, words, output, replay)
		} else {
			err = RunResidentSequenceInfo(passes, words, replay, output, &info)
		}
		if err != nil {
			t.Fatal(err)
		}
		if !fallback && expired(0) == nil {
			t.Fatal("accepted expired submit")
		}
		if words[4] != expected[4] || !slices.Equal(words[:output], initial[:output]) {
			t.Fatal("incorrect final readback", words)
		}
	}
	words := slices.Clone(initial)
	if err := RunResidentSequence(passes, words, nil, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(words, []uint32{1, 2, 3, 16, 26}) {
		t.Fatal("single submit", words)
	}
	marker := errors.New("stop")
	calls := 0
	err = RunResidentSequence(passes, words, func(stage []uint32, submit func(int) error) error {
		calls++
		if err := submit(len(stage)); err != nil {
			return err
		}
		return marker
	}, len(words))
	if !errors.Is(err, marker) || calls != 1 {
		t.Fatalf("callback calls=%d err=%v", calls, err)
	}
}
