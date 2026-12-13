package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// Wall intervals are the common measurement. The two engines use different
// material and shadow pipelines, so do not calculate an overall speedup.
type wallStats struct {
	Frames                 int
	MedianMS, P95MS, P99MS float64
}

type pyramidPair struct {
	GPUName, GoVersion, GodotVersion             string
	KaijuValidation                              bool
	GodotValidationErrors                        int
	KaijuIdle, KaijuOrbit, GodotIdle, GodotOrbit wallStats
	OriginalVsGodot, VirtualVsGodot              silhouette
}

type silhouette struct {
	KaijuPixels, GodotPixels, MaskDifferences int
	ForegroundRMSE                            float64
}

func comparePyramid(kaiju, godot string) (pyramidPair, error) {
	var pair pyramidPair
	var k struct {
		SourceSHA256, GPUName, GoVersion                  string
		PipelineStatistics                                string
		Validation, Mailbox, VerifyGeometry, DepthPyramid bool
		Width, Height, Sections, Warmup                   int
		Idle, Orbit                                       wallStats
		IdleGeometry, OrbitGeometry                       struct{ SourceTriangles int }
	}
	var g struct {
		SourceSHA256, GPU, Engine, Model                                           string
		Mailbox, TAA                                                               bool
		Width, Height, Sections, Warmup, VisiblePrimitives, ShadowPrimitives, MSAA int
		Idle, Orbit                                                                wallStats
	}
	read := func(path string, v any) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, v)
	}
	if err := read(filepath.Join(kaiju, "pyramid.json"), &k); err != nil {
		return pair, err
	}
	if k.PipelineStatistics != "" && k.PipelineStatistics != "disabled" {
		return pair, fmt.Errorf("use timing captures with KAIJU_GPU_STATS=0")
	}
	if err := read(filepath.Join(godot, "godot-pyramid.json"), &g); err != nil {
		return pair, err
	}
	if k.SourceSHA256 == "" || k.SourceSHA256 != g.SourceSHA256 || k.GPUName == "" || k.GPUName != g.GPU ||
		k.Width != 1280 || k.Height != 720 || g.Width != k.Width || g.Height != k.Height ||
		!k.Mailbox || !g.Mailbox || k.VerifyGeometry || k.DepthPyramid || g.TAA || g.MSAA != 0 ||
		k.Warmup != 120 || g.Warmup != k.Warmup || k.Sections != 19 || g.Sections != k.Sections ||
		g.Model != "Pyramid_EmitterShell" || g.VisiblePrimitives != 303580 || g.ShadowPrimitives < g.VisiblePrimitives ||
		k.IdleGeometry.SourceTriangles != g.VisiblePrimitives || k.OrbitGeometry.SourceTriangles != g.VisiblePrimitives {
		return pair, fmt.Errorf("pyramid source, device, workload or presentation mismatch")
	}
	for _, w := range []wallStats{k.Idle, k.Orbit, g.Idle, g.Orbit} {
		if w.Frames != 360 || w.MedianMS <= 0 || w.P95MS < w.MedianMS || w.P99MS < w.P95MS {
			return pair, fmt.Errorf("incomplete pyramid wall timings")
		}
	}
	pair.GPUName, pair.GoVersion, pair.GodotVersion = k.GPUName, k.GoVersion, g.Engine
	pair.KaijuValidation = k.Validation
	// Godot can exit successfully despite a Vulkan validation error.
	// Keep the image diagnostics, but flag the capture explicitly.
	logData, err := os.ReadFile(filepath.Join(godot, "godot.log"))
	if err != nil {
		return pair, err
	}
	pair.GodotValidationErrors = bytes.Count(logData, []byte("ERROR: VALIDATION"))
	pair.KaijuIdle, pair.KaijuOrbit, pair.GodotIdle, pair.GodotOrbit = k.Idle, k.Orbit, g.Idle, g.Orbit
	ref, err := readCapture(filepath.Join(godot, "godot-pyramid.png"))
	if err != nil {
		return pair, err
	}
	for name, result := range map[string]*silhouette{"pyramid-original.png": &pair.OriginalVsGodot, "pyramid.png": &pair.VirtualVsGodot} {
		img, err := readCapture(filepath.Join(kaiju, name))
		if err != nil {
			return pair, err
		}
		*result = compareMasks(img, ref)
		if result.KaijuPixels+result.GodotPixels <= result.MaskDifferences {
			return pair, fmt.Errorf("no shared foreground for %s", name)
		}
	}
	return pair, nil
}

func readCapture(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if img.Bounds() != image.Rect(0, 0, 1280, 720) {
		return nil, fmt.Errorf("unexpected capture bounds %s", path)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, image.Point{}, draw.Src)
	return out, nil
}

// Both opening views clear to a solid color. Ignore the distinct background
// colors and report brightness errors only on the intersection of the masks.
func compareMasks(a, b *image.NRGBA) silhouette {
	var s silhouette
	var sum, shared int64
	foreground := func(p []byte, i int) bool {
		for c := range 3 {
			if d := int(p[i+c]) - int(p[c]); d < -4 || d > 4 {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(a.Pix); i += 4 {
		left, right := foreground(a.Pix, i), foreground(b.Pix, i)
		if left {
			s.KaijuPixels++
		}
		if right {
			s.GodotPixels++
		}
		if left != right {
			s.MaskDifferences++
		}
		if left && right {
			shared++
			for c := range 3 {
				d := int64(a.Pix[i+c]) - int64(b.Pix[i+c])
				sum += d * d
			}
		}
	}
	if shared > 0 {
		s.ForegroundRMSE = math.Sqrt(float64(sum) / float64(3*shared))
	}
	return s
}
