package jumplist

import (
	"fmt"
	"log/slog"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// COM interface IDs and method slots from ShObjIdl_core.h, ObjectArray.h
// and PropSys.h. All slots include the inherited IUnknown methods.
var (
	coCreateInstance     = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	destinationList      = guid("{77F10CF0-3DB5-4966-B520-B7C54FD35ED6}")
	customDestinations   = guid("{6332DEBF-87B5-4670-90C0-5E57B408A49E}")
	enumerableCollection = guid("{2D3468C1-36A7-43B6-AC24-D3F02FD9607A}")
	objectCollection     = guid("{5632B1A4-E38A-400A-928A-D4CD63230295}")
	objectArray          = guid("{92CA9DCD-5622-4BBA-A805-5E9F541BD8C9}")
	shellLink            = guid("{00021401-0000-0000-C000-000000000046}")
	shellLinkW           = guid("{000214F9-0000-0000-C000-000000000046}")
	propertyStore        = guid("{886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99}")
	titleKey             = propertyKey{guid("{F29F85E0-4FF9-1068-AB91-08002B27B3D9}"), 2} // PKEY_Title
	appIDKey             = propertyKey{guid("{9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}"), 5} // PKEY_AppUserModel_ID
)

func guid(s string) windows.GUID {
	id, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return id
}

const (
	queryInterface      = 0
	release             = 2
	setAppID            = 3
	beginList           = 4
	appendCategory      = 5
	addUserTasks        = 7
	commitList          = 8
	abortList           = 11
	getCount            = 3
	getAt               = 4
	addObject           = 5
	setDescription      = 7
	setWorkingDirectory = 9
	getArguments        = 10
	setArguments        = 11
	setIconLocation     = 17
	setPath             = 20
	setValue            = 6
	commitProperties    = 7
)

type object struct{ vtable *uintptr }

type methodError struct {
	slot int
	hr   uint32
}

func (e methodError) Error() string {
	return fmt.Sprintf("Jump List method %d: HRESULT %#08x", e.slot, e.hr)
}

func create(class, iid *windows.GUID) (*object, error) {
	var obj *object
	const inprocServer = 1
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(class)), 0, inprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("CoCreateInstance %s: HRESULT %#08x", class, uint32(hr))
	}
	return obj, nil
}

//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) error {
	fn := *(*uintptr)(unsafe.Add(unsafe.Pointer(o.vtable), uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 {
		return methodError{slot, uint32(hr)}
	}
	return nil
}

type propertyKey struct {
	format windows.GUID
	id     uint32
}

type stringVariant struct {
	kind     uint16
	reserved [3]uint16
	text     *uint16
	padding  uintptr
}

func (store *object) setString(key *propertyKey, text string) error {
	str, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	// PROPVARIANT with a borrowed VT_LPWSTR. SetValue copies the string.
	value := stringVariant{kind: 31, text: str}
	return store.call(setValue, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&value)))
}

type launcher struct{ exe, cwd, icon, appID string }

func (l launcher) addLink(collection *object, item entry) error {
	link, err := create(&shellLink, &shellLinkW)
	if err != nil {
		return err
	}
	defer link.call(release)
	for _, field := range []struct {
		slot  int
		value string
	}{
		{setPath, l.exe},
		{setWorkingDirectory, l.cwd},
		{setArguments, item.arguments},
		{setDescription, item.description},
	} {
		str, err := windows.UTF16PtrFromString(field.value)
		if err != nil {
			return err
		}
		if err := link.call(field.slot, uintptr(unsafe.Pointer(str))); err != nil {
			return err
		}
	}
	if err := link.call(setIconLocation, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(l.icon))), 0); err != nil {
		return err
	}
	var store *object
	if err := link.call(queryInterface, uintptr(unsafe.Pointer(&propertyStore)), uintptr(unsafe.Pointer(&store))); err != nil {
		return err
	}
	defer store.call(release)
	if err := store.setString(&titleKey, item.title); err != nil {
		return err
	}
	if l.appID != "" {
		if err := store.setString(&appIDKey, l.appID); err != nil {
			return err
		}
	}
	if err := store.call(commitProperties); err != nil {
		return err
	}
	return collection.call(addObject, uintptr(unsafe.Pointer(link)))
}

func (l launcher) appendLinks(list *object, category string, items []entry) error {
	collection, err := create(&enumerableCollection, &objectCollection)
	if err != nil {
		return err
	}
	defer collection.call(release)
	for _, item := range items {
		if err := l.addLink(collection, item); err != nil {
			return err
		}
	}
	if category == "" {
		return list.call(addUserTasks, uintptr(unsafe.Pointer(collection)))
	}
	name := windows.StringToUTF16Ptr(category)
	err = list.call(appendCategory, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(collection)))
	// Windows privacy settings can block custom categories. Keep the tasks
	// and let the caller commit the list without warning in that case.
	if err == (methodError{appendCategory, uint32(windows.E_ACCESSDENIED)}) {
		return nil
	}
	return err
}

func removedProjects(removed *object) ([]string, error) {
	var count uint32
	if err := removed.call(getCount, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	var projects []string
	for i := range count {
		var link *object
		if err := removed.call(getAt, uintptr(i), uintptr(unsafe.Pointer(&shellLinkW)), uintptr(unsafe.Pointer(&link))); err != nil {
			// Windows can also return IShellItem destinations. Kaiju uses links.
			continue
		}
		var args [32768]uint16
		err := link.call(getArguments, uintptr(unsafe.Pointer(&args[0])), uintptr(len(args)))
		link.call(release)
		if err != nil {
			return nil, err
		}
		if path := projectArgument(windows.UTF16ToString(args[:])); path != "" {
			projects = append(projects, path)
		}
	}
	return projects, nil
}

func withCOM(run func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE also requires a matching CoUninitialize.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return err
	}
	defer windows.CoUninitialize()
	return run()
}

func (l launcher) destinationList() (*object, error) {
	list, err := create(&destinationList, &customDestinations)
	if err != nil {
		return nil, err
	}
	if l.appID != "" {
		id := windows.StringToUTF16Ptr(l.appID)
		if err := list.call(setAppID, uintptr(unsafe.Pointer(id))); err != nil {
			list.call(release)
			return nil, err
		}
	}
	return list, nil
}

func (l launcher) publish(list *object, projects []entry, hidden exclusions, opened, statePath string) (bool, error) {
	var slots uint32
	var removed *object
	if err := list.call(beginList, uintptr(unsafe.Pointer(&slots)), uintptr(unsafe.Pointer(&objectArray)), uintptr(unsafe.Pointer(&removed))); err != nil {
		return false, err
	}
	defer removed.call(release)
	committed := false
	defer func() {
		if !committed {
			list.call(abortList)
		}
	}()
	if err := l.appendLinks(list, "", []entry{newWindow}); err != nil {
		return false, err
	}
	paths, err := removedProjects(removed)
	if err != nil {
		return false, err
	}
	visible, retry := hidden.filter(projects, paths, opened)
	// CommitList consumes the shell's removal history. Persist it first.
	if err := hidden.save(statePath); err != nil {
		return false, err
	}
	if len(visible) > 0 && slots > 0 {
		visible = visible[:min(int(slots), len(visible))]
		if err := l.appendLinks(list, "Recent projects", visible); err != nil {
			slog.Warn("Windows Jump List recent projects unavailable", "error", err)
		}
	}
	if err := list.call(commitList); err != nil {
		return false, err
	}
	committed = true
	return retry, nil
}
