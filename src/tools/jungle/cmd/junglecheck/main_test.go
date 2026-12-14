package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func sample() capture {
	c := capture{
		Complete: true,
		setup:    setup{SourceSHA256: "source", SceneSHA256: "scene", CameraSHA256: "path", Width: 1000, Height: 1},
		Frames:   make([]frame, 144),
		Legs:     []leg{{"turn", 0, 32}, {"canopy", 32, 72}, {"foliage", 72, 96}, {"aerial", 96, 136}, {"return", 136, 144}},
		Idle:     &idle{360, new(uint64), new(uint64), new(uint32)},
	}
	for i, f := range c.Frames {
		f.Pose, f.GPU.Pose = i, i
		f.WallMS, f.GPU.GPUMS = float64(144-i), float64(i+1)
		f.Placements.ArenaBytes = 1024
		c.Frames[i] = f
	}
	for _, pose := range []int{143, 16, 52, 84, 116} {
		c.Checks = append(c.Checks, checkpoint{pose, 100, 75, 25, 23, fmt.Sprintf("traversal-%03d.png", pose)})
	}
	return c
}

func writeReport(t *testing.T, c capture) string {
	t.Helper()
	dir := t.TempDir()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "traversal-report.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadRejectsPartialReports(t *testing.T) {
	for name, mutate := range map[string]func(*capture){
		"incomplete":       func(c *capture) { c.Complete = false },
		"missing frame":    func(c *capture) { c.Frames = c.Frames[:143] },
		"stale GPU sample": func(c *capture) { c.Frames[8].GPU.Pose = 7 },
		"missing memory":   func(c *capture) { c.Frames[40].Placements.ArenaBytes = 0 },
		"duplicate leg":    func(c *capture) { c.Legs[1] = c.Legs[0] },
		"missing image":    func(c *capture) { c.Checks = c.Checks[:4] },
		"wrong image":      func(c *capture) { c.Checks[2].Image = c.Checks[3].Image },
		"visibility":       func(c *capture) { c.Checks[1].Visible-- },
	} {
		t.Run(name, func(t *testing.T) {
			c := sample()
			mutate(&c)
			if _, err := read(writeReport(t, c)); err == nil {
				t.Fatal("accepted invalid traversal")
			}
		})
	}
}

func writePNG(t *testing.T, dir, name string, img *image.RGBA) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTraversalComparison(t *testing.T) {
	load := func() capture {
		c, err := read(writeReport(t, sample()))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a, b := load(), load()
	img := image.NewRGBA(image.Rect(0, 0, a.Width, a.Height))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	for _, c := range []capture{a, b} {
		writePNG(t, c.dir, "traversal-opening.png", img)
		for _, check := range c.Checks {
			writePNG(t, c.dir, check.Image, img)
		}
	}
	// Exactly 0.1 percent over 8 levels is allowed. Count a pixel only once.
	img.Pix[0], img.Pix[1], img.Pix[4] = 9, 9, 8
	writePNG(t, b.dir, "traversal-opening.png", img)
	b.Frames[96].Placements.ArenaBytes = (1 << 30) - 1
	b.Frames[96].Placements.VisibilityDispatches = 5
	b.Frames[96].Placements.SharedDispatches = 3
	r, err := compare(a, b, true)
	if err != nil || len(r.Failures) != 0 || len(r.Images) != 6 || r.Images[0].LargeErrors != 1 {
		t.Fatalf("%+v, %v", r, err)
	}
	if got := r.Total.Candidate; got.WallMedianMS != 72 || got.GPUP95MS != 137 || got.Over100MS != 44 || r.Legs[3].Candidate.PeakArenaBytes != (1<<30)-1 {
		t.Fatalf("unexpected timing %+v", got)
	}

	img.Pix[4] = 9
	writePNG(t, b.dir, b.Checks[4].Image, img)
	b.Frames[96].Placements.ArenaBytes = 1 << 30
	b.Frames[96].Placements.SharedDispatches = 0
	b.Idle.TotalBytes = nil
	b.Checks[0].Visible++
	b.Checks[0].Occluded--
	r, err = compare(a, b, true)
	if err != nil || len(r.Failures) != 5 {
		t.Fatalf("expected image, visibility, arena, sharing and missing idle counter failures, got %v, %v", r.Failures, err)
	}
	b.Validation = true
	if _, err = compare(a, b, false); err == nil {
		t.Fatal("accepted mismatched validation modes")
	}
}
