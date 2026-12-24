package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"kaijuengine.com/rendering"
)

// Custom compute programs keep their reflected host layout. Translate once
// on the build machine, leaving the browser independent of compiler tools.
func (p *Project) webShader(path string) ([]byte, error) {
	raw, err := p.fileSystem.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s rendering.ShaderData
	if err = json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.GeometrySpv != "" || s.TessellationControlSpv != "" || s.TessellationEvaluationSpv != "" {
		return nil, fmt.Errorf("geometry and tessellation stages are unavailable in WebGPU")
	}
	if s.ComputeSpv == "" {
		return raw, nil
	}
	code, err := p.readSPV(s.ComputeSpv)
	if err != nil {
		return nil, err
	}
	wgsl, err := translateWebCompute(code)
	if err != nil {
		return nil, err
	}
	s.WGSL = wgsl
	return json.Marshal(&s)
}

func translateWebCompute(code []byte) (string, error) {
	tool := os.Getenv("KAIJU_TINT")
	if tool == "" {
		tool = "tint"
	}
	dir, err := os.MkdirTemp("", "kaiju-compute-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "compute.spv")
	if err = os.WriteFile(path, code, 0600); err != nil {
		return "", err
	}
	var diagnostics bytes.Buffer
	cmd := exec.Command(tool, "--format", "wgsl", path)
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("SPIR-V to WGSL requires Tint on PATH or KAIJU_TINT: %w %s", err, diagnostics.String())
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return "", fmt.Errorf("Tint emitted no WGSL")
	}
	return string(out), nil
}
