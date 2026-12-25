package offscreen

import "testing"

func TestPushedWordsPreflight(t *testing.T) {
	// Deliberately invalid shaders keep this boundary check off the GPU.
	for _, c := range []struct {
		passes, words int
		valid         bool
	}{{0, 0, false}, {0, 1, false}, {2, 0, false}, {2, 3, false},
		{2, 2, true}, {2, 32, true}, {2, 64, true}, {2, 66, false}} {
		err := RunBindingsPushedWords(make([]Pass, c.passes), [][]uint32{{0}}, make([]uint32, c.words))
		want := "expected 1..32 compute push constant words per pass"
		if c.valid {
			want = "invalid SPIR-V module"
		}
		if err == nil || err.Error() != want {
			t.Errorf("%d passes, %d words: got %v, want %q", c.passes, c.words, err, want)
		}
	}
}

func TestSequencePreflight(t *testing.T) {
	// A valid header is sufficient to reach validation of the second pass.
	module := make([]byte, 20)
	copy(module, []byte{0x03, 0x02, 0x23, 0x07})
	first := Pass{SPIRV: module, GroupsX: 1, GroupsY: 1}
	for _, tc := range []struct {
		passes []Pass
		want   string
	}{
		{nil, "empty compute buffer or dispatch"},
		{[]Pass{first, {GroupsX: 1, GroupsY: 1}}, "invalid SPIR-V module"},
		{[]Pass{first, {SPIRV: module, GroupsX: 1}}, "empty compute dispatch"},
	} {
		err := RunSequence(tc.passes, []uint32{42}, func(func() error) error {
			t.Fatal("replayed an invalid sequence")
			return nil
		})
		if err == nil || err.Error() != tc.want {
			t.Fatalf("got %v, want %q", err, tc.want)
		}
	}
}
