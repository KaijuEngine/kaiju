package nescase

import (
	"errors"
	"testing"
)

func TestNESNativePointerSupported(t *testing.T) {
	if e := NativeSupport(Case{DPR: 1, Actions: []Action{{Op: "hover", Target: "primary"}}}); e != nil {
		t.Fatal(e)
	}
}
func TestNESUnsupportedIsBlockedNotPass(t *testing.T) {
	for _, c := range []Case{{DPR: 1, Actions: []Action{{Op: "unrecognized"}}}} {
		var blocked *UnsupportedError
		if e := NativeSupport(c); !errors.As(e, &blocked) {
			t.Errorf("unsupported contract not BLOCKED: %v", e)
		}
	}
	if e := NativeSupport(Case{DPR: 1}); e != nil {
		t.Fatal(e)
	}
}
