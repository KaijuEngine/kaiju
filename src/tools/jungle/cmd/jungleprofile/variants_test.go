package main

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sourceRoot(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func shaderSource(t *testing.T) string {
	t.Helper()
	s, err := readSource(filepath.Join(sourceRoot(t), renderer, "src/pbr.frag"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestShaderPreservesCoverage(t *testing.T) {
	s := shaderSource(t)
	shaders, err := shaderVariants(s)
	if err != nil {
		t.Fatal(err)
	}
	start, end := strings.Index(s, "void main()"), strings.Index(s, cutout)
	if start < 0 || end < start {
		t.Fatal("missing masked shader entry or cutout")
	}
	prefix := s[start : end+len(cutout)]
	for _, name := range foliageProbes {
		t.Run(name, func(t *testing.T) {
			shader := shaders[name]
			if !strings.Contains(shader, prefix) || strings.Count(shader, "discard;") != 1 ||
				!strings.Contains(shader, "processGBuffer(") || !strings.Contains(shader, "processFinalColor(") {
				t.Fatal("coverage or outputs changed")
			}
		})
	}
}

func TestShaderDetectsSourceDrift(t *testing.T) {
	s := shaderSource(t)
	for _, anchor := range []string{"alpha < 0.5", "textures[2]", "vec3 V ="} {
		if _, err := shaderVariants(strings.ReplaceAll(s, anchor, "changed")); err == nil {
			t.Errorf("accepted changed %q", anchor)
		}
	}
	if _, err := shaderVariants(s + cutout); err == nil {
		t.Error("accepted ambiguous cutout")
	}
}

func TestRejectUnsafeOutput(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, renderer, "spv"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(src, renderer, "spv"), filepath.Join(src, renderer, "missing", "nested")} {
		if err := compileShaders(src, dir); err == nil || !strings.Contains(err.Error(), "outside") {
			t.Fatalf("unsafe output %s: %v", dir, err)
		}
	}
	if err := compileShaders(src, t.TempDir()); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected refusal to overwrite: %v", err)
	}
	if err := buildGeometry(src, filepath.Join(src, "build-probes"), nil); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("unsafe overlay output: %v", err)
	}
}

func TestOptimizedShaderSamples(t *testing.T) {
	for _, tool := range []string{"glslc", "spirv-val", "spirv-dis"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("Vulkan SDK tool %s missing", tool)
		}
	}
	out := filepath.Join(t.TempDir(), "probes")
	if err := compileShaders(sourceRoot(t), out); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		grad, lod int
	}{
		{"control", 3, 0}, {"coarse", 0, 3}, {"material", 3, 0}, {"coverage", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asm, err := exec.Command("spirv-dis", filepath.Join(out, tc.name+".spv")).Output()
			if err != nil {
				t.Fatal(err)
			}
			before, after, ok := bytes.Cut(asm, []byte("OpKill"))
			if !ok || bytes.Contains(after, []byte("OpKill")) || bytes.Contains(asm, []byte("EarlyFragmentTests")) ||
				bytes.Count(before, []byte("OpImageSampleImplicitLod")) != 1 {
				t.Fatal("optimized shader changed alpha test")
			}
			if bytes.Count(after, []byte(" Grad ")) != tc.grad || bytes.Count(after, []byte(" Lod ")) != tc.lod {
				t.Fatalf("expected %d gradient and %d coarse samples", tc.grad, tc.lod)
			}
			if (tc.name == "coverage" || tc.name == "material") && bytes.Count(after, []byte("OpImageSample")) != tc.grad {
				t.Fatal("unexpected samples after alpha test")
			}
		})
	}
}

func TestGeometryProbeIsolation(t *testing.T) {
	variants, err := geometryVariants(sourceRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(variants) != len(geometryBuilds) {
		t.Fatal("unexpected build count")
	}
	for _, name := range geometryBuilds {
		files, ok := variants[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		if name == "cut" || name == "cutattrib" {
			if len(files) != 0 {
				t.Errorf("%s changes production sources", name)
			}
			continue
		}
		if files[schedule] == "" || strings.Contains(files[schedule], "s.revision == k.revision") {
			t.Errorf("%s did not restore previous schedule", name)
		}
		if name == "control" || name == "attrib" {
			if len(files) != 1 || files[schedule] != variants["control"][schedule] {
				t.Errorf("wrong %s overlay", name)
			}
			continue
		}
		file := drawFile
		if name == "discard" {
			file = pipeline
		}
		if len(files) != 2 || !strings.Contains(files[file], `renderPass.construction.Name == "opaque" && shader.data.Fragment == "pbr_masked.frag.spv"`) {
			t.Errorf("wrong scope for %s", name)
		}
	}
	if !strings.Contains(variants["discard"][pipeline], "rasterizer.RasterizerDiscardEnable = boolToVkBool(true)") {
		t.Error("discard inactive")
	}
	tiny := variants["tiny"][drawFile]
	a, b, c := strings.Index(tiny, "&tinyProbeViewport"), strings.Index(tiny, draw), strings.Index(tiny, "&renderPass.activeSecondaryCommand().viewport")
	if !strings.Contains(tiny, "\nvar tinyProbeViewport = vk.Viewport{Width: 0.25") || a < 0 || a >= b || b >= c {
		t.Error("viewport must be static and restored after the draw")
	}
}

func TestSeparateAttributionBuild(t *testing.T) {
	src, out := sourceRoot(t), filepath.Join(t.TempDir(), "build")
	var built []string
	err := buildGeometry(src, out, func(cmd *exec.Cmd) error {
		if cmd.Dir != src || cmd.Args[1] != "build" {
			t.Fatalf("unexpected command %v", cmd)
		}
		name := strings.TrimSuffix(filepath.Base(cmd.Args[slices.Index(cmd.Args, "-o")+1]), ".exe")
		built = append(built, name)
		if strings.Contains(cmd.Args[2], "jungleprofile") != (name == "attrib" || name == "cutattrib") {
			t.Errorf("wrong tags for %s", name)
		}
		var overlay struct{ Replace map[string]string }
		if err := readJSON(strings.TrimPrefix(cmd.Args[3], "-overlay="), &overlay); err != nil {
			return err
		}
		_, old := overlay.Replace[filepath.Join(src, "rendering", schedule)]
		if old != (name != "cut" && name != "cutattrib") {
			t.Errorf("unexpected schedule for %s", name)
		}
		for _, path := range overlay.Replace {
			if filepath.Dir(path) != out {
				t.Fatalf("probe outside scratch directory: %s", path)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), path, nil, 0); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(built, []string{"control", "tiny", "discard", "skip", "cut", "attrib", "cutattrib"}) {
		t.Errorf("built %v", built)
	}
}
