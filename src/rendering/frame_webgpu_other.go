//go:build !js

package rendering

import "errors"

func newWebGPU(RenderingContainer) (frameBackend, error) {
	return nil, errors.New("WebGPU requires a js/wasm browser build")
}
