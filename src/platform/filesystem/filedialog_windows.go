package filesystem

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	coCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	createShellItem  = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
)

func dialogAvailable(o DialogOptions) bool {
	return o.Mode != DialogOpenFileOrFolder && coCreateInstance.Find() == nil && createShellItem.Find() == nil
}

// COM vtable indices include the three inherited IUnknown methods.
const (
	release             = 2
	dialogShow          = 3
	setFileTypes        = 4
	setOptions          = 9
	getOptions          = 10
	setFolder           = 12
	setFileName         = 15
	setTitle            = 17
	getResult           = 20
	setDefaultExtension = 22
	getResults          = 27 // IFileOpenDialog
	getDisplayName      = 5  // IShellItem
	getCount            = 7  // IShellItemArray
	getItemAt           = 8
)

type shellObject struct{ vtable *uintptr }

//go:uintptrescapes
func (obj *shellObject) call(slot int, args ...uintptr) error {
	fn := *(*uintptr)(unsafe.Add(unsafe.Pointer(obj.vtable), uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)...)
	return shellError(hr)
}

func shellError(hr uintptr) error {
	if uint32(hr) == 0x800704c7 {
		return windows.ERROR_CANCELLED
	}
	if int32(hr) < 0 {
		return fmt.Errorf("shell dialog HRESULT 0x%08x", uint32(hr))
	}
	return nil
}

func (obj *shellObject) setString(slot int, value string) error {
	s, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return err
	}
	return obj.call(slot, uintptr(unsafe.Pointer(s)))
}

func (obj *shellObject) startIn(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	iid, err := windows.GUIDFromString("{43826D1E-E718-42EE-BC55-A1E261C37BFE}") // IShellItem
	if err != nil {
		return err
	}
	var folder *shellObject
	hr, _, _ := createShellItem.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&folder)))
	if err := shellError(hr); err != nil {
		return err
	}
	defer folder.call(release)
	return obj.call(setFolder, uintptr(unsafe.Pointer(folder)))
}

type filterSpec struct{ name, pattern *uint16 }

func windowsFilters(o DialogOptions) ([]filterSpec, error) {
	patterns := make([]string, len(o.Extensions))
	for i, e := range o.Extensions {
		patterns[i] = "*" + e.Extension
	}
	filters := []filterSpec{}
	add := func(label, pattern string) error {
		name, err := windows.UTF16PtrFromString(label)
		if err != nil {
			return err
		}
		spec, err := windows.UTF16PtrFromString(pattern)
		if err != nil {
			return err
		}
		filters = append(filters, filterSpec{name, spec})
		return nil
	}
	if err := add(o.filterName(), strings.Join(patterns, ";")); err != nil {
		return nil, err
	}
	if len(patterns) > 1 {
		for i, e := range o.Extensions {
			if e.Name != "" {
				if err := add(e.Name, patterns[i]); err != nil {
					return nil, err
				}
			}
		}
	}
	return filters, nil
}

func (obj *shellObject) configure(o DialogOptions) error {
	const (
		overwritePrompt  = 0x2
		noChangeDir      = 0x8
		pickFolders      = 0x20
		forceFileSystem  = 0x40
		allowMultiSelect = 0x200
		pathMustExist    = 0x800
		fileMustExist    = 0x1000
	)
	var flags uint32
	if err := obj.call(getOptions, uintptr(unsafe.Pointer(&flags))); err != nil {
		return err
	}
	flags |= noChangeDir | forceFileSystem | pathMustExist
	if o.Mode == DialogSaveFile {
		flags |= overwritePrompt
	} else if o.Mode == DialogOpenFolder {
		flags |= pickFolders
	} else {
		flags |= fileMustExist
	}
	if o.MultiSelect {
		flags |= allowMultiSelect
	}
	if err := obj.call(setOptions, uintptr(flags)); err != nil {
		return err
	}
	if o.StartingPath != "" {
		if err := obj.startIn(o.StartingPath); err != nil {
			return err
		}
	}
	if o.Title != "" {
		if err := obj.setString(setTitle, o.Title); err != nil {
			return err
		}
	}
	if o.FileName != "" {
		if err := obj.setString(setFileName, o.FileName); err != nil {
			return err
		}
	}
	if len(o.Extensions) > 0 {
		filters, err := windowsFilters(o)
		if err != nil {
			return err
		}
		if err := obj.call(setFileTypes, uintptr(len(filters)), uintptr(unsafe.Pointer(&filters[0]))); err != nil {
			return err
		}
		if o.Mode == DialogSaveFile && len(o.Extensions) == 1 {
			return obj.setString(setDefaultExtension, o.Extensions[0].Extension[1:])
		}
	}
	return nil
}

// path takes ownership of the returned IShellItem and its display name.
func (item *shellObject) path() (string, error) {
	defer item.call(release)
	const fileSystemPath = 0x80058000 // SIGDN_FILESYSPATH
	var name *uint16
	if err := item.call(getDisplayName, fileSystemPath, uintptr(unsafe.Pointer(&name))); err != nil {
		return "", err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(name))
	return windows.UTF16PtrToString(name), nil
}

func (obj *shellObject) selection(multi bool) ([]string, error) {
	if !multi {
		var item *shellObject
		if err := obj.call(getResult, uintptr(unsafe.Pointer(&item))); err != nil {
			return nil, err
		}
		path, err := item.path()
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	var items *shellObject
	if err := obj.call(getResults, uintptr(unsafe.Pointer(&items))); err != nil {
		return nil, err
	}
	defer items.call(release)
	var count uint32
	if err := items.call(getCount, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, err
	}
	paths := make([]string, count)
	for i := range paths {
		var item *shellObject
		if err := items.call(getItemAt, uintptr(i), uintptr(unsafe.Pointer(&item))); err != nil {
			return nil, err
		}
		path, err := item.path()
		if err != nil {
			return nil, err
		}
		paths[i] = path
	}
	return paths, nil
}

func openDialog(o DialogOptions, owner uintptr) ([]string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE means this thread already has a compatible apartment. Both
	// successful results require a matching CoUninitialize on this thread.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	defer windows.CoUninitialize()
	class, iface := "{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}", "{D57C7288-D4AD-4768-BE02-9D969532D960}"
	if o.Mode == DialogSaveFile {
		class, iface = "{C0B4E2F3-BA21-4773-8DBA-335EC946EB8B}", "{84BCCD23-5FDE-4CDB-AEA4-AF64B83D78AB}"
	}
	clsid, err := windows.GUIDFromString(class)
	if err != nil {
		return nil, err
	}
	iid, err := windows.GUIDFromString(iface)
	if err != nil {
		return nil, err
	}
	var obj *shellObject
	const inprocServer = 1
	hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, inprocServer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&obj)))
	if err := shellError(hr); err != nil {
		return nil, err
	}
	defer obj.call(release)
	if err := obj.configure(o); err != nil {
		return nil, err
	}
	if err := obj.call(dialogShow, owner); err == windows.ERROR_CANCELLED {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return obj.selection(o.MultiSelect)
}
