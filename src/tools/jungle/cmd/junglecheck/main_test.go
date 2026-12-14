package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/tools/jungle"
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
		"incomplete":             func(c *capture) { c.Complete = false },
		"missing frame":          func(c *capture) { c.Frames = c.Frames[:143] },
		"stale GPU sample":       func(c *capture) { c.Frames[8].GPU.Pose = 7 },
		"missing memory":         func(c *capture) { c.Frames[40].Placements.ArenaBytes = 0 },
		"duplicate leg":          func(c *capture) { c.Legs[1] = c.Legs[0] },
		"missing image":          func(c *capture) { c.Checks = c.Checks[:4] },
		"wrong image":            func(c *capture) { c.Checks[2].Image = c.Checks[3].Image },
		"missing moving capture": func(c *capture) { c.MovingPoses = []int{2, 3} },
		"duplicate moving pose":  func(c *capture) { c.MovingPoses = make([]int, 12) },
		"truncated depth captures": func(c *capture) {
			c.MovingPoses = jungle.TraversalCapturePoses("depth")[:12]
		},
		"substituted depth capture": func(c *capture) {
			c.MovingPoses = jungle.TraversalCapturePoses("depth")
			c.MovingPoses[3] = 5
		},
		"moving pose outside path": func(c *capture) {
			c.MovingPoses = []int{1, 2, 6, 15, 39, 41, 52, 62, 79, 84, 137, 144}
		},
		"visibility": func(c *capture) { c.Checks[1].Visible-- },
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

func TestMovingCaptureChecks(t *testing.T) {
	t.Run("standard", func(t *testing.T) { checkMovingCapture(t, "1", 143, 18) })
	t.Run("depth", func(t *testing.T) { checkMovingCapture(t, "depth", 136, 50) })
	t.Run("all", func(t *testing.T) { checkMovingCapture(t, "all", 3, 150) })
}

func checkMovingCapture(t *testing.T, mode string, changed, count int) {
	c := sample()
	c.MovingPoses = jungle.TraversalCapturePoses(mode)
	c.Frames[0].Placements.VisibilityDispatches = 4
	c.Frames[0].Placements.SharedDispatches = 2
	a, err := read(writeReport(t, c))
	if err != nil {
		t.Fatal(err)
	}
	b, err := read(writeReport(t, c))
	if err != nil {
		t.Fatal(err)
	}
	if compatible(a, sample()) == nil {
		t.Fatal("accepted mixed capture and timing runs")
	}
	b.MovingPoses[0]++
	if compatible(a, b) == nil {
		t.Fatal("accepted incompatible moving poses")
	}
	b.MovingPoses[0]--
	img := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	for _, dir := range []string{a.dir, b.dir} {
		writePNG(t, dir, "traversal-opening.png", img)
		for _, check := range c.Checks {
			writePNG(t, dir, check.Image, img)
		}
		for _, pose := range c.MovingPoses {
			writePNG(t, dir, fmt.Sprintf("traversal-moving-%03d.png", pose), img)
		}
	}
	img.Pix[0] = 255
	name := fmt.Sprintf("traversal-moving-%03d.png", changed)
	writePNG(t, b.dir, name, img)
	r, err := compare(a, b, true)
	if err != nil || len(r.Images) != count || len(r.MovingPoses) != count-6 || len(r.Failures) != 1 || r.Failures[0] != "RGB regression in "+name {
		t.Fatalf("expected one moving capture failure: %v, %v", r.Failures, err)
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

func TestFramePacing(t *testing.T) {
	if deltaP95([]float64{9}) != 0 || deltaP95([]float64{9, 1, 7}) != 8 {
		t.Fatal("deltas must follow pose order")
	}
	c := sample()
	c.Frames[3].GPU.FullCascades = 2
	c.Frames[3].GPU.Pages = 2112
	s := summarize(c.Frames)
	if s.GPUDeltaP95MS != 1 || s.WallDeltaP95MS != 1 || s.FullCascades != 2 || s.ShadowPagesUpdated != 2112 {
		t.Fatalf("unexpected pacing or raster work %+v", s)
	}
}

func TestRepeatedCPUIntervals(t *testing.T) {
	c := sample()
	for i := range c.Frames {
		f := &c.Frames[i]
		f.WallMS, f.GPU.GPUMS = 16.67, 16.67
		f.GPU.RecordMS, f.GPU.FenceMS, f.GPU.PacingMS = float64(i), .25, .5
	}
	c.Frames[0].GPU.SetupMS = 12
	c.Frames[1].WallMS = 20
	c.Frames[2].GPU.GPUMS = 18
	got := repeated([]capture{c, c, c}, leg{End: 144})
	if got.WallOver16_67MS != 3 || got.GPUOver16_67MS != 3 || got.RecordP99MS != 142 ||
		got.SetupMaxMS != 12 || got.FenceTotalMS != 36 || got.PacingTotalMS != 72 {
		t.Fatalf("incorrect CPU totals or threshold counts: %+v", got)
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

func TestRepeatedTiming(t *testing.T) {
	runs := []capture{sample(), sample(), sample()}
	for i := range runs[1].Frames {
		runs[1].Frames[i].WallMS += 2
		runs[2].Frames[i].GPU.GPUMS += 3
	}
	runs[2].Frames[138].WallMS = 300
	runs[1].Frames[139].GPU.GPUMS = 200
	all := repeated(runs, leg{"all", 0, 144})
	if all.WallP95MS != 138 || all.WallP99MS != 144 || all.WallMaxMS != 146 || all.WallWorstMS != 300 ||
		all.GPUP95MS != 137 || all.GPUP99MS != 144 || all.GPUMaxMS != 147 || all.GPUWorstMS != 200 {
		t.Fatalf("unexpected medians of run statistics %+v", all)
	}
	if all.WallPoseRange != (poseRange{2, 2, 294, 138}) || all.GPUPoseRange != (poseRange{3, 3, 60, 139}) {
		t.Fatalf("unexpected pose ranges %+v", all)
	}
	back := repeated(runs, runs[0].Legs[4])
	if back.WallPoseRange != (poseRange{2, 294, 294, 138}) || back.GPUPoseRange != (poseRange{3, 60, 60, 139}) {
		t.Fatalf("unexpected return ranges %+v", back)
	}
}

func TestTemporalPair(t *testing.T) {
	a, b := sample(), sample()
	a.TemporalAA, b.TemporalAA = true, true
	a.RasterScale, a.DetailScale = 1, 1
	b.RasterScale, b.DetailScale = .75, 1
	if compatible(a, b) == nil {
		t.Fatal("ordinary check accepted a mixed resolution pair")
	}
	for _, c := range []*capture{&a, &b} {
		c.Frames[0].Placements.VisibilityDispatches = 2
		c.Frames[0].Placements.SharedDispatches = 1
		c.dir = t.TempDir()
		img := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
		writePNG(t, c.dir, "traversal-opening.png", img)
		for _, p := range c.Checks {
			writePNG(t, c.dir, p.Image, img)
		}
		for i := range c.Frames {
			g := &c.Frames[i].GPU
			g.TemporalWidth, g.TemporalHeight = int(float32(c.Width)*c.RasterScale+.5), 1
			g.TemporalMS = .35
		}
	}
	if r, err := comparePair(a, b, true, true); err != nil || len(r.Failures) != 0 {
		t.Fatalf("bad pair %+v, %v", r.Failures, err)
	}
	b.Frames[18].GPU.TemporalWidth = a.Width
	if _, err := comparePair(a, b, true, true); err == nil {
		t.Fatal("missed native fallback")
	}
	lo, hi := image.NewRGBA(image.Rect(0, 0, 1, 1)), image.NewRGBA(image.Rect(0, 0, 1, 1))
	hi.Pix[0], hi.Pix[1], hi.Pix[2] = 5, 5, 5
	if changeRMSE(lo, hi, hi, lo) != 10 || changeRMSE(lo, hi, lo, hi) != 0 {
		t.Fatal("frame delta")
	}
}

func TestRepeatedChecks(t *testing.T) {
	fixture := func(c capture) string {
		dir := writeReport(t, c)
		img := image.NewRGBA(image.Rect(0, 0, c.Width, c.Height))
		writePNG(t, dir, "traversal-opening.png", img)
		for _, check := range c.Checks {
			writePNG(t, dir, check.Image, img)
		}
		return dir
	}
	c := sample()
	c.Frames[0].Placements.VisibilityDispatches = 4
	c.Frames[0].Placements.SharedDispatches = 2
	bases := []string{fixture(c), fixture(c)}
	candidates := []string{fixture(c)}
	if _, err := compareShadowRuns(bases[:1], candidates, true, true); err == nil {
		t.Fatal("page comparison accepted unrelated modes")
	}
	control, pages := c, c
	control.ShadowMode, pages.ShadowMode = "incremental", "persistent"
	a, b := []string{fixture(control)}, []string{fixture(pages)}
	if _, err := compareShadowRuns(a, b, true, true); err == nil {
		t.Fatal("page comparison accepted silent fallback")
	}
	pages.Frames = append([]frame(nil), c.Frames...)
	pages.Frames[0].GPU.ShadowCache = []shadowPages{{RequestedPages: 9, HitPages: 8, RasterPages: 4}, {RequestedPages: 5, HitPages: 5}}
	pages.Frames[0].GPU.ShadowMS = []float64{2, 10, 4}
	b[0] = fixture(pages)
	if _, err := compareRuns(a, b, true); err == nil {
		t.Fatal("ordinary comparison accepted mixed shadow modes")
	}
	checked, err := compareShadowRuns(a, b, true, true)
	if err != nil {
		t.Fatal(err)
	}
	turn := checked.Runs[0].Legs[0].Candidate
	if turn.GPUMeanMS != 16.5 || turn.ShadowMeanMS != .5 || turn.PageActivity == nil || turn.PageActivity.RequestedPages != 14 || turn.PageActivity.RasterPages != 4 {
		t.Fatalf("wrong turn costs %+v", turn)
	}
	pages.DriverVersion++
	if _, err := compareShadowRuns(a, []string{fixture(pages)}, true, true); err == nil {
		t.Fatal("page comparison ignored driver mismatch")
	}
	*c.Idle.TotalMallocs = 1
	candidates = append(candidates, fixture(c))
	r, err := compareRuns(bases, candidates, true)
	if err != nil || len(r.Runs) != 2 || len(r.Failures) != 1 || len(r.Runs[1].Failures) != 1 ||
		len(r.Runs[1].Images) != 6 || len(r.Legs) != 5 || r.Legs[4].Name != "return" {
		t.Fatalf("failed to check each run: %v, %v", r.Failures, err)
	}
	// Both pairs match internally, but their drivers differ.
	c.DriverVersion++
	bases[1], candidates[1] = fixture(c), fixture(c)
	if _, err := compareRuns(bases, candidates, false); err == nil {
		t.Fatal("combined results across drivers")
	}
}
