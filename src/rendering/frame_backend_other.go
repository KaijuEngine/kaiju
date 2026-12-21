//go:build !windows || !amd64

package rendering

import "errors"

func newD3D12(RenderingContainer, int32, int32, bool) (frameBackend, error) {
	return nil, errors.New("requires Windows amd64")
}
