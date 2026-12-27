// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestFixedFragmentLength(t *testing.T) {
	src := reuseModule(t, "pbr_opaque.frag")
	saved := slices.Clone(src)
	got := FixedFragmentLength(src, 12, 4)
	if len(got) != len(src) || !bytes.Equal(src, saved) || bytes.Equal(got, src) {
		t.Fatal("expected a separate specialized fragment module")
	}
	read := func(raw []byte) (*Module, *Interface) {
		m, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		iface, err := m.Reflect("main", Fragment)
		if err != nil {
			t.Fatal(err)
		}
		return m, iface
	}
	m, a := read(src)
	_, b := read(got)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("specialization changed the shader interface")
	}
	var buffer uint32
	for _, d := range a.Descriptors {
		if d.Set == 0 && d.Binding == 12 {
			buffer = d.ID
		}
	}
	order := binary.LittleEndian
	changes := 0
	for i := 20; i < len(src); {
		at := i
		head := order.Uint32(src[i:])
		i += 4 * int(head>>16)
		if head != 5<<16|68 || order.Uint32(src[at+12:]) != buffer {
			if !bytes.Equal(src[at:i], got[at:i]) {
				t.Fatalf("unrelated instruction changed at %d", at)
			}
			continue
		}
		c := m.defs[order.Uint32(got[at+12:])]
		if order.Uint32(got[at:]) != 4<<16|83 || order.Uint32(got[at+16:]) != 1<<16 ||
			!bytes.Equal(src[at+4:at+12], got[at+4:at+12]) ||
			c.op != opConstant || c.args[2] != 4 || c.args[0] != order.Uint32(src[at+4:]) {
			t.Fatalf("expected a typed four-word length at %d", at)
		}
		changes++
	}
	if changes == 0 || FixedFragmentLength(got, 12, 4) != nil ||
		FixedFragmentLength(src, 13, 4) != nil || FixedFragmentLength(src[:24], 12, 4) != nil ||
		FixedFragmentLength(src, 12, 987654321) != nil || FixedFragmentLength(reuseModule(t, "pbr.vert"), 12, 4) != nil {
		t.Fatal("expected unsupported variants to retain the ordinary pipeline")
	}
	if validator, err := exec.LookPath("spirv-val"); err == nil {
		file := filepath.Join(t.TempDir(), "short.spv")
		if err := os.WriteFile(file, got, 0600); err != nil {
			t.Fatal(err)
		}
		if log, err := exec.Command(validator, "--target-env", "vulkan1.0", file).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, log)
		}
	}
}
