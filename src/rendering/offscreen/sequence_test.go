package offscreen

import "testing"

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
