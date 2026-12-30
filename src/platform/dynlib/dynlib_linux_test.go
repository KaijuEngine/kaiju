//go:build !android && (amd64 || arm64 || riscv64)

package dynlib

import (
	"runtime"
	"sync"
	"testing"
	"unsafe"
)

func TestPthreadCalls(t *testing.T) {
	t.Setenv("KAIJU_DYNLIB_TEST", "ok")
	l, err := Open("libc.so.6")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	env, err := l.Lookup("getenv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Lookup("no_such_kaiju_symbol"); err == nil {
		t.Fatal("unexpected symbol")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			name := []byte("KAIJU_DYNLIB_TEST\x00")
			for range 50 {
				lib, err := Open("libm.so.6")
				if err != nil {
					t.Error(err)
					return
				}
				lib.Close()
				if Call1(env, uintptr(unsafe.Pointer(&name[0]))) == 0 {
					t.Error("missing environment")
					return
				}
				runtime.Gosched()
			}
		})
	}
	wg.Wait()
}
