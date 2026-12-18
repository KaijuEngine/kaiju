package jumplist

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDelveIdentity(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"kaiju.exe", "__debug_bin.exe", "other.exe123", "__debug_bin.exe123.txt"} {
		if id := debugID(name, dir); id != "" {
			t.Errorf("unexpected identity for %q: %s", name, id)
		}
	}
	id := debugID("__debug_bin.exe123", dir)
	if id == "" || id != debugID("__debug_bin.exe456", dir) || id != debugID("__debug_bin.exe123.exe", dir) {
		t.Fatal("Delve and taskbar launches must share one identity across builds")
	}
	if id == debugID("__debug_bin.exe123", t.TempDir()) {
		t.Fatal("different checkouts must not share a debug identity")
	}
}

// Run the test in a fresh process so Windows sees Delve's actual filename.
// The unique working directory keeps the test separate from real editor lists.
func TestDelveJumpList(t *testing.T) {
	if os.Getenv("KAIJU_TEST_JUMPLIST") != "1" {
		t.Skip("set KAIJU_TEST_JUMPLIST=1 to exercise the Windows shell")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	numbered := filepath.Join(dir, "__debug_bin.exe2649325252")
	if err := os.Link(exe, numbered); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(numbered, "-test.run=^TestDelveChild$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "KAIJU_JUMPLIST_CHILD="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestDelveChild(t *testing.T) {
	dir := os.Getenv("KAIJU_JUMPLIST_CHILD")
	if dir == "" {
		t.Skip("only run as a subprocess of TestDelveJumpList")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := ConfigureProcess(); err != nil {
		t.Fatal(err)
	}
	get := windows.NewLazySystemDLL("shell32.dll").NewProc("GetCurrentProcessExplicitAppUserModelID")
	var id *uint16
	hr, _, _ := get.Call(uintptr(unsafe.Pointer(&id)))
	if int32(hr) < 0 || id == nil {
		t.Fatalf("get process AppID: %#x", hr)
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(id))
	if got := windows.UTF16PtrToString(id); got != debugID(exe, dir) {
		t.Fatalf("unexpected process AppID %q", got)
	}
	if filepath.Ext(exe) == ".exe" {
		if err := os.WriteFile(filepath.Join(dir, "started"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	defer func() {
		if err := withCOM(func() error {
			list, err := create(&destinationList, &customDestinations)
			if err != nil {
				return err
			}
			defer list.call(release)
			const deleteList = 10
			return list.call(deleteList, uintptr(unsafe.Pointer(id)))
		}); err != nil {
			t.Error(err)
		}
	}()
	path := testProject(t, "My Project")
	history := func(string) ([]string, error) { return []string{path}, nil }
	loadIcon := func() ([]byte, error) { return nil, os.ErrNotExist }
	if err := Update(dir, exe, dir, "", history, loadIcon); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "jumplist", debugID(exe, dir), filepath.Base(exe)+".exe")
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
	if err := windows.ShellExecute(0, nil, windows.StringToUTF16Ptr(target),
		windows.StringToUTF16Ptr("-test.run=^TestDelveChild$"), windows.StringToUTF16Ptr(dir), windows.SW_HIDE); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("Windows did not launch the cached editor")
}
