package windowing

import (
	"errors"
	"fmt"
	"kaijuengine.com/platform/dynlib"
	"os"
	"sync"
	"unsafe"
)

type assetAPI struct{ open, close, length, read, descriptor uintptr }

var androidAssets = sync.OnceValues(func() (assetAPI, error) {
	var api assetAPI
	lib, err := dynlib.Open("libandroid.so")
	if err != nil {
		return api, err
	}
	for name, dst := range map[string]*uintptr{"AAssetManager_open": &api.open, "AAsset_close": &api.close, "AAsset_getLength64": &api.length, "AAsset_read": &api.read} {
		*dst, err = lib.Lookup(name)
		if err != nil {
			lib.Close()
			return api, err
		}
	}
	api.descriptor, _ = lib.Lookup("AAsset_openFileDescriptor64")
	return api, nil
})

func openAndroidAssetFile(manager uintptr, path string) (*os.File, int64, int64, error) {
	api, err := androidAssets()
	if err != nil {
		return nil, 0, 0, err
	}
	if api.descriptor == 0 {
		return nil, 0, 0, errors.ErrUnsupported
	}
	if manager == 0 {
		return nil, 0, 0, fmt.Errorf("no Android asset manager for %q", path)
	}
	name := append([]byte(path), 0)
	asset := dynlib.Call3(api.open, manager, uintptr(unsafe.Pointer(&name[0])), 1)
	if asset == 0 {
		return nil, 0, 0, fmt.Errorf("cannot open application asset %q", path)
	}
	defer dynlib.Call1(api.close, asset)
	var start, length int64
	fd := int32(dynlib.Call3(api.descriptor, asset, uintptr(unsafe.Pointer(&start)), uintptr(unsafe.Pointer(&length))))
	if fd < 0 {
		return nil, 0, 0, errors.ErrUnsupported
	}
	return os.NewFile(uintptr(fd), path), start, length, nil
}

func readAndroidAsset(manager uintptr, path string) ([]byte, error) {
	api, err := androidAssets()
	if err != nil {
		return nil, err
	}
	if manager == 0 {
		return nil, fmt.Errorf("no Android asset manager for %q", path)
	}
	name := append([]byte(path), 0)
	asset := dynlib.Call3(api.open, manager, uintptr(unsafe.Pointer(&name[0])), 2)
	if asset == 0 {
		return nil, fmt.Errorf("cannot open application asset %q", path)
	}
	defer dynlib.Call1(api.close, asset)
	size := int(dynlib.Call1(api.length, asset))
	if size < 0 {
		return nil, fmt.Errorf("invalid length for asset %q", path)
	}
	data := make([]byte, size)
	for offset := 0; offset < size; {
		n := int(int32(dynlib.Call3(api.read, asset, uintptr(unsafe.Pointer(&data[offset])), uintptr(size-offset))))
		if n <= 0 {
			return nil, fmt.Errorf("short read for asset %q at %d", path, offset)
		}
		offset += n
	}
	return data, nil
}
