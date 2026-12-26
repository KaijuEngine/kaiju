package jumplist

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func testProject(t *testing.T, parent string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), parent, "Kaiju 世界")
	if err := os.MkdirAll(filepath.Join(path, "database"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "database", "project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProjectEntries(t *testing.T) {
	a, b := testProject(t, "First folder"), testProject(t, "Second")
	items := projectEntries([]string{a, "", t.TempDir(), strings.ToUpper(a), b})
	if len(items) != 2 || !strings.Contains(items[0].title, "First folder") || !strings.Contains(items[1].title, "Second") {
		t.Fatalf("duplicate labels or wrong order: %+v", items)
	}
	for i, want := range []string{a, b} {
		if got := projectArgument(items[i].arguments); got != want || items[i].description != want {
			t.Errorf("argument round-trip: %q, want %q", got, want)
		}
	}
	if items := projectEntries([]string{a}); len(items) != 1 || items[0].title != filepath.Base(a) {
		t.Fatalf("single project: %+v", items)
	}
	if len(projectEntries(nil)) != 0 || newWindow.arguments != "-jumplist" || projectArgument(newWindow.arguments) != "" {
		t.Fatal("expected just a picker task without a project")
	}
}

func TestRemoveAndReopen(t *testing.T) {
	a, b := testProject(t, "One"), testProject(t, "Two")
	items := projectEntries([]string{a, b})
	hidden := make(exclusions)
	visible, retry := hidden.filter(items, []string{strings.ToUpper(a)}, "")
	if retry || !slices.Equal(visible, items[1:]) {
		t.Fatalf("unexpected removal: %v, %v", visible, retry)
	}
	state := filepath.Join(t.TempDir(), "hidden.json")
	if err := hidden.save(state); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	hidden = nil
	if err := json.Unmarshal(data, &hidden); err != nil {
		t.Fatal(err)
	}
	if visible, retry := hidden.filter(items, nil, b); retry || !slices.Equal(visible, items[1:]) {
		t.Fatal("removal did not survive restart")
	}
	if visible, retry := hidden.filter(items, nil, a); retry || !slices.Equal(visible, items) {
		t.Fatal("reopening did not clear the exclusion")
	}
	if visible, retry := hidden.filter(items, []string{a}, a); !retry || !slices.Equal(visible, items[1:]) {
		t.Fatal("must acknowledge pending shell removal before re-adding")
	}
	if visible, retry := hidden.filter(items, nil, a); retry || !slices.Equal(visible, items) {
		t.Fatal("second transaction did not restore reopened project")
	}
}

func TestProjectWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class := windows.StringToUTF16Ptr("STATIC")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 1, 1, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal(err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	path := testProject(t, "One")
	clear, err := MarkWindow(hwnd, path)
	if err != nil {
		t.Fatal(err)
	}
	if got := projectWindow(strings.ToUpper(path)); got != hwnd || projectWindow(testProject(t, "Two")) != 0 {
		t.Errorf("project window = %x, want %x and no match for a different path", got, hwnd)
	}
	clear()
	if projectWindow(path) != 0 {
		t.Error("stale project marker after close")
	}
}

func TestIcon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "editor.ico")
	err := cacheIcon(path, func() ([]byte, error) {
		var buf bytes.Buffer
		err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 512, 512)))
		return buf.Bytes(), err
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 22 || int(binary.LittleEndian.Uint32(data[14:])) != len(data)-22 {
		t.Fatalf("invalid ICO header: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(data[22:])); err != nil {
		t.Fatal(err)
	}
}

func TestShellLinks(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := testProject(t, "My Project")
	l := launcher{exe, filepath.Dir(exe), exe, ""}
	err = withCOM(func() error {
		collection, err := create(&enumerableCollection, &objectCollection)
		if err != nil {
			return err
		}
		defer collection.call(release)
		for _, item := range append([]entry{newWindow}, projectEntries([]string{path})...) {
			if err := l.addLink(collection, item); err != nil {
				return err
			}
		}
		var link, store *object
		if err := collection.call(getAt, 0, uintptr(unsafe.Pointer(&shellLinkW)), uintptr(unsafe.Pointer(&link))); err != nil {
			return err
		}
		defer link.call(release)
		if err := link.call(queryInterface, uintptr(unsafe.Pointer(&propertyStore)), uintptr(unsafe.Pointer(&store))); err != nil {
			return err
		}
		defer store.call(release)
		const getValue = 5
		var title stringVariant
		if err := store.call(getValue, uintptr(unsafe.Pointer(&titleKey)), uintptr(unsafe.Pointer(&title))); err != nil {
			return err
		}
		defer windows.NewLazySystemDLL("ole32.dll").NewProc("PropVariantClear").Call(uintptr(unsafe.Pointer(&title)))
		if title.kind != 31 || title.text == nil || windows.UTF16PtrToString(title.text) != "New window" {
			t.Error("incorrect task title")
		}
		paths, err := removedProjects(collection)
		if err == nil && !slices.Equal(paths, []string{path}) {
			t.Errorf("projects read from actual shell links: %v", paths)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestJumpListCategoryPrivacy(t *testing.T) {
	// Stub just the destination list calls, without changing Windows privacy
	// settings or publishing anything to the user's taskbar.
	var methods [addUserTasks + 1]uintptr
	methods[appendCategory] = windows.NewCallback(func(list, name, collection uintptr) uintptr {
		return uintptr(windows.E_ACCESSDENIED)
	})
	methods[addUserTasks] = windows.NewCallback(func(list, collection uintptr) uintptr {
		return uintptr(windows.E_ACCESSDENIED)
	})
	list := &object{vtable: &methods[0]}
	if err := withCOM(func() error {
		l := launcher{}
		if err := l.appendLinks(list, "Recent projects", nil); err != nil {
			t.Errorf("privacy denial would trigger a warning: %v", err)
		}
		// Other interfaces also use slot 5, including IObjectCollection.AddObject.
		// The generic COM dispatcher must still report the original failure.
		if err := list.call(appendCategory, 0, 0); err == nil || err.Error() != "Jump List method 5: HRESULT 0x80070005" {
			t.Errorf("lost COM error details: %v", err)
		}
		if err := l.appendLinks(list, "", nil); err == nil {
			t.Error("ignored access denial for user tasks")
		}
		methods[appendCategory] = windows.NewCallback(func(list, name, collection uintptr) uintptr {
			return uintptr(windows.E_FAIL)
		})
		if err := l.appendLinks(list, "Recent projects", nil); err == nil {
			t.Error("ignored unexpected category error")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Opt in on a Windows desktop to test real shell commits. Use an isolated
// identity so this never touches the editor's own tasks, pins or removals.
func TestPublishJumpList(t *testing.T) {
	if os.Getenv("KAIJU_TEST_JUMPLIST") != "1" {
		t.Skip("set KAIJU_TEST_JUMPLIST=1 to exercise the Windows shell")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(t.TempDir(), "hidden.json")
	items := projectEntries([]string{testProject(t, "Folder with spaces")})
	l := launcher{exe, filepath.Dir(exe), exe, "Kaiju.Editor.JumpListTest." + rand.Text()}
	err = withCOM(func() error {
		list, err := l.destinationList()
		if err != nil {
			return err
		}
		defer list.call(release)
		const deleteList = 10
		id := windows.StringToUTF16Ptr(l.appID)
		defer func() {
			if err := list.call(deleteList, uintptr(unsafe.Pointer(id))); err != nil {
				t.Error(err)
			}
		}()
		for _, projects := range [][]entry{nil, items} {
			if _, err := l.publish(list, projects, make(exclusions), "", state); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
