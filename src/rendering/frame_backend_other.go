//go:build !windows || !amd64

package rendering

import "errors"

type frameInputs struct{}

func (*Shader) setFrameProgram([]byte, []byte) error {
	return errors.New("D3D12 requires Windows amd64")
}

func newD3D12(RenderingContainer, int32, int32, bool, bool) (frameBackend, error) {
	return nil, errors.New("requires Windows amd64")
}
