package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"kaijuengine.com/tools/jungle"
)

// Rotate policies through every position. In the four-way experiment the
// 0, 1, 3, 2 order also balances immediate predecessors within rounds.
func (e experiment) launchOrder() []string {
	modes := e.modes()
	positions := []int{0, 1, 2}
	if e == vegetation {
		positions = []int{0, 1, 3, 2}
	}
	var order []string
	for i := range modes {
		for _, j := range positions {
			order = append(order, modes[(i+j)%len(modes)])
		}
	}
	return order
}

func (e experiment) capture(exe, dir, scene string) ([]string, error) {
	if scene == "" {
		return nil, fmt.Errorf("set KAIJU_JUNGLE to the extracted scene directory")
	}
	for _, path := range []*string{&exe, &dir, &scene} {
		abs, err := filepath.Abs(*path)
		if err != nil {
			return nil, err
		}
		*path = abs
	}
	s, err := jungle.OpenBenchmark(scene)
	if err != nil {
		return nil, err
	}
	if err := s.Verify(); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0755); err != nil {
		return nil, fmt.Errorf("use a new output directory: %w", err)
	}
	var paths []string
	for i, mode := range e.launchOrder() {
		name := fmt.Sprintf("%02d-%s", i+1, mode)
		log.Printf("running %s", name)
		if err := e.launch(exe, dir, scene, mode, name); err != nil {
			return nil, fmt.Errorf("%s (see %s): %w", name, filepath.Join(dir, name+".log"), err)
		}
		path := filepath.Join(dir, name+".json")
		if err := os.Rename(filepath.Join(dir, "scene-report.json"), path); err != nil {
			return nil, err
		}
		if err := os.Rename(filepath.Join(dir, "scene.png"), filepath.Join(dir, name+".png")); err != nil {
			return nil, err
		}
		r, err := readReport(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		got, err := e.mode(r)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if got != mode {
			return nil, fmt.Errorf("%s: expected %s policy %q, got %q", name, e, mode, got)
		}
		log.Printf("%s GPU median idle %.3f ms, moving %.3f ms", name, r.IdleGPU.MedianMS, r.PathGPU.MedianMS)
		paths = append(paths, path)
	}
	return paths, nil
}

func (e experiment) launch(exe, dir, scene, mode, name string) error {
	out, err := os.Create(filepath.Join(dir, name+".log"))
	if err != nil {
		return err
	}
	defer out.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-integrationtest=jungle-scene")
	cmd.Dir = filepath.Dir(exe)
	cmd.Stdout, cmd.Stderr = out, out
	// Keep all other rendering options fixed, even in a shell previously
	// used for image validation, profiling or a history experiment.
	cmd.Env = append(cmd.Environ(), "KAIJU_JUNGLE="+scene, "KAIJU_JUNGLE_OUTPUT="+dir,
		"KAIJU_JUNGLE_PROFILE=", "KAIJU_JUNGLE_OPAQUE_CHECK=", "KAIJU_JUNGLE_SHADOW_CHECK=0",
		"KAIJU_GPU_STATS=0", "KAIJU_VERIFY_GEOMETRY=0", "KAIJU_HIZ=0", "KAIJU_HIZ_STATIC=0",
		"KAIJU_JUNGLE_REQUIRE_ZERO=1", "KAIJU_JUNGLE_RANGES=1", "KAIJU_STATIC_SPLIT=1",
		"KAIJU_JUNGLE_SKY=1", "KAIJU_JUNGLE_INDIRECT=1", "KAIJU_JUNGLE_CLUSTERED=1",
		"KAIJU_JUNGLE_TAA=1", "KAIJU_JUNGLE_SHADOWS=incremental")
	cmd.Env = append(cmd.Env, e.policyEnv(mode)...)
	return cmd.Run()
}

func (e experiment) policyEnv(mode string) []string {
	current, prepass, shading, ordering := "adaptive", "off", "0", "0"
	switch e {
	case occlusion:
		current = map[string]string{"off": "0", "current": "1", "adaptive": "adaptive"}[mode]
	case masked:
		prepass = mode
	case vegetation:
		if mode == "shading" || mode == "both" {
			shading = "1"
		}
		if mode == "ordering" || mode == "both" {
			ordering = "1"
		}
	}
	return []string{"KAIJU_HIZ_CURRENT=" + current, "KAIJU_MASKED_PREPASS=" + prepass,
		"KAIJU_MASKED_SHADING=" + shading, "KAIJU_VEGETATION_ORDER=" + ordering}
}
