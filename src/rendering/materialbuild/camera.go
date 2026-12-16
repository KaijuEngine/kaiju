package materialbuild

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

// BuildCameraEffect only compiles generated source from a checked graph.
func BuildCameraEffect(ctx context.Context, doc materials.Document) (*lighting.CameraProgram, error) {
	p, err := materials.Compile(doc)
	if err != nil {
		return nil, err
	}
	src, err := p.Emit(materials.CameraGLSL{})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "glslc", "-O", "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = bytes.NewBufferString(src[0].Code)
	code, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("Camera Effect: %s", exit.Stderr)
		}
		return nil, err
	}
	program := &lighting.CameraProgram{Version: rendering.CameraProgramVersion, Code: code, SHA256: fmt.Sprintf("%x", sha256.Sum256(code)), History: p.CameraHistory()}
	return program, rendering.ValidateCameraProgram(program)
}
