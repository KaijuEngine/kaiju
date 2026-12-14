// Command junglecheck compares completed built-in jungle-traversal runs.
// Keep the JSON report and all PNGs together for each run. Timing is
// reported for review, since one replay cannot establish a speedup.
// Repeat -baseline and -candidate in matching order to measure consistency.
// MovingPoses identifies diagnostic captures that perturb frame timings.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"kaijuengine.com/tools/jungle"
)

type setup struct {
	SourceSHA256, SceneSHA256, CameraSHA256, GPUName, GoVersion              string
	DriverVersion                                                            uint32
	Width, Height, PoolMiB, UploadMiB, Warmup, GOMAXPROCS                    int
	SurfacePlacements, VirtualSections, PageSize, PlacementUploadBudgetBytes int
	Validation, RenderThread, TemporalAA, ClusteredLighting                  bool
	Ranges, SplitInstances                                                   bool
	OcclusionMode, ShadowMode, PipelineStatistics                            string
}

type leg struct {
	Name       string
	Start, End int
}

type shadowPages struct {
	RequestedPages, HitPages, RasterPages, InvalidatedPages, EvictedPages int
}

type frame struct {
	Pose       int
	WallMS     float64
	Placements struct {
		ArenaBytes                             uint64
		VisibilityDispatches, SharedDispatches uint64
	}
	GPU struct {
		Pose, ShadowDispatches, FullCascades, Pages int
		GPUMS                                       float64
		ShadowMS                                    []float64
		ShadowCache                                 []shadowPages
		SetupMS, RecordMS, FenceMS, PacingMS        float64
	}
}

type checkpoint struct {
	Pose, Expected, Visible, Occluded, HoldFrames int
	Image                                         string
}

type idle struct {
	Frames                   int
	TotalMallocs, TotalBytes *uint64
	GCs                      *uint32
}

func (i *idle) clean() bool {
	return i != nil && i.Frames == 360 &&
		i.TotalMallocs != nil && *i.TotalMallocs == 0 &&
		i.TotalBytes != nil && *i.TotalBytes == 0 &&
		i.GCs != nil && *i.GCs == 0
}

type capture struct {
	setup
	Complete    bool
	Idle        *idle
	Frames      []frame
	Legs        []leg
	Checks      []checkpoint
	MovingPoses []int `json:",omitempty"`
	dir         string
}

func read(path string) (capture, error) {
	var c capture
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, "traversal-report.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	c.dir = filepath.Dir(path)
	if err = json.Unmarshal(raw, &c); err != nil {
		return c, err
	}
	// An absent setting must not match a recorded false or zero value.
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		return c, err
	}
	if err = jungle.CheckLegacySettings(fields); err != nil {
		return c, err
	}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[setup]()) {
		if v := fields[f.Name]; v == nil || string(v) == "null" {
			return c, fmt.Errorf("%s missing %s", path, f.Name)
		}
	}
	if !c.Complete || len(c.Frames) != 144 || len(c.Legs) != 5 || len(c.Checks) != 5 || c.CameraSHA256 == "" || c.SceneSHA256 == "" || c.SourceSHA256 == "" {
		return c, fmt.Errorf("%s requires a complete built-in traversal", path)
	}
	if _, diagnostic := fields["MovingPoses"]; diagnostic {
		if !slices.Equal(c.MovingPoses, jungle.TraversalCapturePoses("1")) &&
			!slices.Equal(c.MovingPoses, jungle.TraversalCapturePoses("depth")) &&
			!slices.Equal(c.MovingPoses, jungle.TraversalCapturePoses("all")) {
			return c, fmt.Errorf("%s requires a complete moving, depth or all-pose capture list", path)
		}
	}
	for i, f := range c.Frames {
		if f.Pose != i || f.GPU.Pose != i || f.WallMS <= 0 || f.GPU.GPUMS <= 0 || f.Placements.ArenaBytes == 0 {
			return c, fmt.Errorf("%s invalid sample at pose %d", path, i)
		}
	}
	next := 0
	for _, l := range c.Legs {
		if l.Start != next || l.End <= l.Start || l.End > len(c.Frames) || l.Name == "" {
			return c, fmt.Errorf("%s invalid leg %+v", path, l)
		}
		next = l.End
	}
	if next != len(c.Frames) {
		return c, fmt.Errorf("%s incomplete timing coverage", path)
	}
	// The engine settles the return first, then the midpoint of each
	// earlier leg. Never follow arbitrary paths from a benchmark report.
	for i, check := range c.Checks {
		pose := len(c.Frames) - 1
		if i > 0 {
			l := c.Legs[i-1]
			pose = (l.Start + l.End) / 2
		}
		if check.Pose != pose || check.Image != fmt.Sprintf("traversal-%03d.png", pose) || check.HoldFrames < 23 ||
			check.Expected <= 0 || check.Visible < 0 || check.Occluded < 0 || check.Visible+check.Occluded != check.Expected {
			return c, fmt.Errorf("%s invalid visibility check for pose %d", path, pose)
		}
	}
	return c, nil
}

type timing struct {
	GPUMeanMS, ShadowMeanMS                                    float64
	PageActivity                                               *shadowPages `json:",omitempty"`
	WallOver16_67MS, GPUOver16_67MS                            int
	RecordP99MS, SetupMaxMS, FenceTotalMS, PacingTotalMS       float64
	WallTotalMS, WallMedianMS, WallP95MS, WallP99MS, WallMaxMS float64
	GPUMedianMS, GPUP95MS, GPUP99MS, GPUMaxMS                  float64
	Over100MS, ShadowDispatches                                int
	FullCascades, ShadowPagesUpdated                           int
	WallDeltaP95MS, GPUDeltaP95MS                              float64
	PeakArenaBytes                                             uint64
	// Phase 7E did not record paged dispatch counts.
	VisibilityDispatches uint64 `json:",omitempty"`
	SharedDispatches     uint64 `json:",omitempty"`
}

func summarize(frames []frame) timing {
	var t timing
	n := len(frames)
	wall, gpu, record := make([]float64, n), make([]float64, n), make([]float64, n)
	for i, f := range frames {
		if f.WallMS > 16.67 {
			t.WallOver16_67MS++
		}
		if f.GPU.GPUMS > 16.67 {
			t.GPUOver16_67MS++
		}
		record[i] = f.GPU.RecordMS
		t.SetupMaxMS = max(t.SetupMaxMS, f.GPU.SetupMS)
		t.FenceTotalMS += f.GPU.FenceMS
		t.PacingTotalMS += f.GPU.PacingMS
		wall[i], gpu[i] = f.WallMS, f.GPU.GPUMS
		t.PeakArenaBytes = max(t.PeakArenaBytes, f.Placements.ArenaBytes)
		t.VisibilityDispatches += f.Placements.VisibilityDispatches
		t.SharedDispatches += f.Placements.SharedDispatches
		t.WallTotalMS += f.WallMS
		t.GPUMeanMS += f.GPU.GPUMS
		for _, ms := range f.GPU.ShadowMS {
			t.ShadowMeanMS += ms
		}
		for _, c := range f.GPU.ShadowCache {
			if c.RequestedPages == 0 {
				continue
			}
			if t.PageActivity == nil {
				t.PageActivity = new(shadowPages)
			}
			p := t.PageActivity
			p.RequestedPages += c.RequestedPages
			p.HitPages += c.HitPages
			p.RasterPages += c.RasterPages
			p.InvalidatedPages += c.InvalidatedPages
			p.EvictedPages += c.EvictedPages
		}
		t.ShadowDispatches += f.GPU.ShadowDispatches
		t.FullCascades += f.GPU.FullCascades
		t.ShadowPagesUpdated += f.GPU.Pages
		if f.WallMS > 100 {
			t.Over100MS++
		}
	}
	t.GPUMeanMS /= float64(n)
	t.ShadowMeanMS /= float64(n)
	t.WallDeltaP95MS, t.GPUDeltaP95MS = deltaP95(wall), deltaP95(gpu)
	slices.Sort(wall)
	slices.Sort(gpu)
	slices.Sort(record)
	t.RecordP99MS = record[(99*n-1)/100]
	t.WallMedianMS, t.WallP95MS, t.WallMaxMS = wall[(n-1)/2], wall[(95*n-1)/100], wall[n-1]
	t.GPUMedianMS, t.GPUP95MS, t.GPUMaxMS = gpu[(n-1)/2], gpu[(95*n-1)/100], gpu[n-1]
	t.WallP99MS, t.GPUP99MS = wall[(99*n-1)/100], gpu[(99*n-1)/100]
	return t
}

// Adjacent-frame deltas reveal changes in pacing within a run even when
// the timings at any one pose are consistent across launches.
func deltaP95(times []float64) float64 {
	if len(times) < 2 {
		return 0
	}
	deltas := make([]float64, len(times)-1)
	for i := range deltas {
		deltas[i] = math.Abs(times[i+1] - times[i])
	}
	slices.Sort(deltas)
	return deltas[(95*len(deltas)-1)/100]
}

type diff struct {
	Image                         string
	Pixels, LargeErrors, MaxError int
	RMSE                          float64
}

func (c *capture) image(name string) (*image.RGBA, error) {
	path := filepath.Join(c.dir, name)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if src.Bounds().Empty() || src.Bounds() != image.Rect(0, 0, c.Width, c.Height) {
		return nil, fmt.Errorf("unexpected image dimensions in %s", path)
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Rect, src, image.Point{}, draw.Src)
	return img, nil
}

// Match compareJungleOpaque, ignoring alpha and counting a large error
// only once per pixel even when all three channels exceed eight levels.
func compareRGB(name string, a, b *image.RGBA) diff {
	d := diff{Image: name, Pixels: len(a.Pix) / 4}
	var sum uint64
	for i := 0; i < len(a.Pix); i += 4 {
		peak := 0
		for k := range 3 {
			v := int(a.Pix[i+k]) - int(b.Pix[i+k])
			sum += uint64(v * v)
			peak = max(peak, v, -v)
		}
		d.MaxError = max(d.MaxError, peak)
		if peak > 8 {
			d.LargeErrors++
		}
	}
	d.RMSE = math.Sqrt(float64(sum) / float64(d.Pixels*3))
	return d
}

type pair struct {
	Name                string
	Baseline, Candidate timing
}

type result struct {
	MovingPoses []int `json:",omitempty"`
	Total       pair
	Legs        []pair
	Images      []diff
	Idle        *idle
	Failures    []string
}

func compatible(a, b capture) error {
	if a.setup != b.setup {
		base, next := reflect.ValueOf(a.setup), reflect.ValueOf(b.setup)
		for i := 0; i < base.NumField(); i++ {
			if !base.Field(i).Equal(next.Field(i)) {
				return fmt.Errorf("incompatible %s: baseline %v, candidate %v",
					base.Type().Field(i).Name, base.Field(i), next.Field(i))
			}
		}
	}
	if !slices.Equal(a.Legs, b.Legs) {
		return fmt.Errorf("incompatible camera legs")
	}
	if !slices.Equal(a.MovingPoses, b.MovingPoses) {
		return fmt.Errorf("incompatible moving capture poses")
	}
	return nil
}

func compare(a, b capture, requireZero bool) (result, error) {
	var r result
	if err := compatible(a, b); err != nil {
		return r, err
	}
	r.Total = pair{"all", summarize(a.Frames), summarize(b.Frames)}
	for _, l := range a.Legs {
		r.Legs = append(r.Legs, pair{l.Name, summarize(a.Frames[l.Start:l.End]), summarize(b.Frames[l.Start:l.End])})
	}
	if r.Total.Candidate.PeakArenaBytes >= 1<<30 {
		r.Failures = append(r.Failures, "placement arena reached or exceeded 1 GiB")
	}
	if r.Total.Candidate.VisibilityDispatches == 0 || r.Total.Candidate.SharedDispatches == 0 {
		r.Failures = append(r.Failures, "no evidence of shared placement visibility")
	}
	r.Idle = b.Idle
	r.MovingPoses = b.MovingPoses
	if requireZero && !b.Idle.clean() {
		r.Failures = append(r.Failures, "require 360 idle frames with zero allocations, bytes and GCs")
	}
	names := []string{"traversal-opening.png"}
	for i, c := range a.Checks {
		if c.Expected != b.Checks[i].Expected {
			return r, fmt.Errorf("source visibility mismatch at pose %d", c.Pose)
		}
		if c.Visible != b.Checks[i].Visible || c.Occluded != b.Checks[i].Occluded {
			r.Failures = append(r.Failures, fmt.Sprintf("visible or occluded section count changed at pose %d", c.Pose))
		}
		names = append(names, c.Image)
	}
	for _, pose := range b.MovingPoses {
		names = append(names, fmt.Sprintf("traversal-moving-%03d.png", pose))
	}
	for _, name := range names {
		ref, err := a.image(name)
		if err != nil {
			return r, err
		}
		got, err := b.image(name)
		if err != nil {
			return r, err
		}
		d := compareRGB(name, ref, got)
		r.Images = append(r.Images, d)
		if d.RMSE > 1 || d.LargeErrors*1000 > d.Pixels {
			r.Failures = append(r.Failures, "RGB regression in "+name)
		}
	}
	return r, nil
}

func main() {
	var bases, candidates []string
	flag.Func("baseline", "baseline traversal report or directory (repeat for each run)", func(s string) error {
		bases = append(bases, s)
		return nil
	})
	flag.Func("candidate", "candidate traversal report or directory (repeat in baseline order)", func(s string) error {
		candidates = append(candidates, s)
		return nil
	})
	zero := flag.Bool("require-zero", false, "require a clean 360-frame idle interval in the candidate")
	pages := flag.Bool("shadow-pages", false, "compare incremental control to persistent shadow pages")
	out := flag.String("out", "", "optional comparison JSON path")
	flag.Parse()
	if len(bases) == 0 || len(bases) != len(candidates) || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	r, err := compareShadowRuns(bases, candidates, *zero, *pages)
	if err != nil {
		log.Fatal(err)
	}
	var report any = r
	if len(r.Runs) == 1 {
		report = r.Runs[0].result
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
	if *out != "" {
		if err := os.WriteFile(*out, data, 0644); err != nil {
			log.Fatal(err)
		}
	}
	if len(r.Failures) > 0 {
		os.Exit(1)
	}
}
