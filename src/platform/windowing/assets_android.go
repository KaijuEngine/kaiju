package windowing

import (
	"fmt"
	"kaijuengine.com/platform/dynlib"
	"sync"
	"unsafe"
)

type assetAPI struct{ open, close, length, read uintptr }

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
	return api, nil
})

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
