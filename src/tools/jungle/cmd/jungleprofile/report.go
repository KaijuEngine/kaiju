package main

import (
	"fmt"
	"log"
	"path/filepath"
	"slices"

	"kaijuengine.com/rendering"
	"kaijuengine.com/tools/jungle"
)

type counts = rendering.GPUInvocationCounts
type statistics = rendering.GPUPipelineStatistics

type configuration struct {
	SceneSHA256, SourceSHA256, GPUName, GoVersion                                                        string
	DriverVersion                                                                                        uint32
	GOMAXPROCS, Warmup, PoolMiB, UploadMiB                                                               int
	OcclusionMode, ShadowMode                                                                            string
	GrassShadowLOD, ReceiverCulling, RenderThread, ClusteredLighting, TemporalAA, SplitInstances, Ranges bool
	SurfacePlacements, VirtualSections, PageSize, PlacementUploadBudgetBytes                             int
}

type report struct {
	configuration
	CameraSHA256, PipelineStatistics string
	Width, Height                    int
	Complete                         bool
	Validation                       *bool
	PacingBudgetMS                   *float64
	MovingPoses                      []int
	ReturnImage                      struct{ Pixels int }
	Idle                             struct {
		Frames                        int
		MedianMS                      float64
		TotalMallocs, TotalBytes, GCs *uint64
	}
	Checks []struct{ Pose, Expected, Visible, Occluded int }
	Legs   []jungle.TraversalLeg
	Frames []frame
}

type frame struct {
	Pose, Staged int
	WallMS       float64
	Streaming    rendering.GeometryStreamingStats
	Placements   rendering.StaticPageStats
	GPU          gpuFrame
}

type gpuFrame struct {
	Pose, FullCascades, Pages, ShadowDispatches int
	GPUMS, WallMS, RecordMS, FenceMS, OpaqueMS  float64
	ShadowMS                                    [3]float64
	Statistics                                  *statistics
	OpaqueStages                                *struct{ PrepareMS, VirtualMS, EarlyMS, DepthMS, CullMS, LateMS float64 }
}

func (g gpuFrame) shadows() float64 { return g.ShadowMS[0] + g.ShadowMS[1] + g.ShadowMS[2] }

func readReport(dir string, j job) (*report, error) {
	r := new(report)
	if err := readJSON(filepath.Join(dir, "traversal-report.json"), r); err != nil {
		return nil, err
	}
	if err := r.validate(j); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return r, nil
}

func (r *report) validate(j job) error {
	mode := "disabled"
	if j.stats() {
		mode = "enabled"
	}
	zero := func(x *uint64) bool { return x != nil && *x == 0 }
	if !r.Complete || len(r.Frames) != 144 || len(r.Checks) != 5 || len(r.MovingPoses) != 0 ||
		fmt.Sprintf("%dx%d", r.Width, r.Height) != j.size || r.ReturnImage.Pixels != r.Width*r.Height ||
		r.OcclusionMode != "adaptive" || r.ShadowMode != "incremental" || !r.TemporalAA || !r.GrassShadowLOD || !r.ReceiverCulling ||
		r.Validation == nil || *r.Validation || r.PacingBudgetMS == nil || *r.PacingBudgetMS != 0 || r.PipelineStatistics != mode ||
		r.CameraSHA256 == "" || r.SceneSHA256 == "" || r.SourceSHA256 == "" {
		return fmt.Errorf("incomplete traversal or invalid configuration")
	}
	if r.Idle.Frames != 360 || !zero(r.Idle.TotalMallocs) || !zero(r.Idle.TotalBytes) || !zero(r.Idle.GCs) {
		return fmt.Errorf("expected 360 idle frames with zero allocations, bytes and GCs")
	}
	end := 0
	for _, leg := range r.Legs {
		if leg.Start != end || leg.End <= end || leg.End > len(r.Frames) {
			return fmt.Errorf("invalid leg %s", leg.Name)
		}
		end = leg.End
	}
	if end != len(r.Frames) || len(r.Legs) != 5 {
		return fmt.Errorf("incomplete leg coverage")
	}
	for _, c := range r.Checks {
		if c.Expected <= 0 || c.Visible < 0 || c.Occluded < 0 || c.Expected != c.Visible+c.Occluded {
			return fmt.Errorf("visibility mismatch at pose %d", c.Pose)
		}
	}
	for i, f := range r.Frames {
		g := f.GPU
		s := g.Statistics
		if f.Pose != i || g.Pose != i || g.GPUMS <= 0 || f.WallMS <= 0 || g.OpaqueMS <= 0 ||
			(s != nil) != j.stats() || s != nil && (!s.Supported || s.Queries <= 0 || s.Dropped != 0) {
			return fmt.Errorf("invalid GPU sample at pose %d", i)
		}
	}
	return nil
}

// Timestamps and fragment counts can vary. Compare submitted work instead.
func sameWorkload(a, b *report, geometry bool) bool {
	if a.CameraSHA256 != b.CameraSHA256 || !slices.Equal(a.Legs, b.Legs) {
		return false
	}
	return slices.EqualFunc(a.Frames, b.Frames, func(x, y frame) bool {
		if geometry {
			// A cut changes camera dispatches. Profiling can grow the readback arena.
			x.Placements.VisibilityDispatches, y.Placements.VisibilityDispatches = 0, 0
			x.Placements.SharedDispatches, y.Placements.SharedDispatches = 0, 0
			x.Placements.ArenaBytes, y.Placements.ArenaBytes = 0, 0
		}
		return x.Staged == y.Staged && x.Streaming == y.Streaming && x.Placements == y.Placements &&
			x.GPU.FullCascades == y.GPU.FullCascades && x.GPU.Pages == y.GPU.Pages && x.GPU.ShadowDispatches == y.GPU.ShadowDispatches
	})
}

func maskedCamera(s *statistics) counts { return s.EarlyMasked.Add(s.LateMasked) }
func solidCamera(s *statistics) counts  { return s.EarlySolid.Add(s.LateSolid) }

// This route has masked foliage at every pose. Old resolution captures did
// not request precise occlusion. Keep their invocation counters usable.
func missingSamples(r *report, required bool) ([]int, error) {
	var missing []int
	for _, f := range r.Frames {
		s := f.GPU.Statistics
		if !s.PreciseOcclusion && required {
			return nil, fmt.Errorf("precise occlusion unavailable")
		}
		c := maskedCamera(s)
		if !s.PreciseOcclusion || c.SamplesPassed == 0 || c.Fragment == 0 {
			missing = append(missing, f.Pose)
		}
	}
	return missing, nil
}

func invocationColumns() []string {
	var cols []string
	for _, surface := range []string{"Solid", "Masked"} {
		for _, stage := range []string{"Vertex", "Clipping", "Fragment", "SamplesPassed"} {
			cols = append(cols, "Camera"+surface+stage, "Shadow"+surface+stage)
		}
	}
	return cols
}

func counterRows(r *report, j job) ([][]any, error) {
	missing, err := missingSamples(r, j.probe != "")
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 && (j.probe != "" || len(missing) != len(r.Frames)) {
		log.Printf("%s: rejecting occlusion counts for the entire run, missing samples at poses %v", j.name(), missing)
	}
	rows := make([][]any, len(r.Frames))
	for i, f := range r.Frames {
		s := f.GPU.Statistics
		for _, pair := range [][2]counts{{solidCamera(s), s.ShadowSolid}, {maskedCamera(s), s.ShadowMasked}} {
			a, b := pair[0], pair[1]
			rows[i] = append(rows[i], a.Vertex, b.Vertex, a.Clipping, b.Clipping, a.Fragment, b.Fragment)
			if len(missing) > 0 {
				rows[i] = append(rows[i], "", "")
			} else {
				rows[i] = append(rows[i], a.SamplesPassed, b.SamplesPassed)
			}
		}
	}
	return rows, nil
}

func checkCounters(name string, r, control *report) error {
	if name != "base" && name != "spatial" && !slices.Contains(geometryBuilds, name) {
		return fmt.Errorf("unknown probe %s", name)
	}
	if len(r.Frames) == 0 || control != nil && len(control.Frames) != len(r.Frames) {
		return fmt.Errorf("inconsistent capture length for %s", name)
	}
	var shadow uint64
	for i, f := range r.Frames {
		s := f.GPU.Statistics
		shadow += s.ShadowMasked.Fragment
		c := maskedCamera(s)
		valid := c.InputPrimitives > 0 && c.Vertex > 0
		switch name {
		case "skip":
			valid = c.InputPrimitives == 0 && c.Vertex == 0 && c.Clipping == 0 && c.Fragment == 0
		case "discard":
			valid = valid && c.Clipping == 0 && c.Fragment == 0
		case "tiny":
			valid = valid && c.Clipping > 0 && c.Fragment == 0
		default:
			valid = valid && c.Clipping > 0 && c.Fragment > 0
		}
		if !valid {
			return fmt.Errorf("%s: unexpected masked counters at pose %d: %+v", name, f.Pose, c)
		}
		if control == nil {
			continue
		}
		ref := control.Frames[i]
		if ref.Pose != f.Pose {
			return fmt.Errorf("control pose mismatch at %d", i)
		}
		b := ref.GPU.Statistics
		// A camera cut can change both camera classes. Skipping or splitting
		// foliage affects only masked draws. Shadows must always match.
		if s.ShadowMasked.InputPrimitives != b.ShadowMasked.InputPrimitives || s.ShadowSolid.InputPrimitives != b.ShadowSolid.InputPrimitives {
			return fmt.Errorf("%s: shadow inputs changed at pose %d", name, f.Pose)
		}
		if name == "cut" || name == "cutattrib" {
			continue
		}
		if s.EarlySolid.InputPrimitives != b.EarlySolid.InputPrimitives || s.LateSolid.InputPrimitives != b.LateSolid.InputPrimitives {
			return fmt.Errorf("%s: solid inputs changed at pose %d", name, f.Pose)
		}
		if name == "spatial" {
			// Frustum refinement may omit inputs only when the GPU would
			// clip them away. Check each pose before averaging the route.
			ref := maskedCamera(b)
			if c.InputPrimitives > ref.InputPrimitives || c.Clipping != ref.Clipping {
				return fmt.Errorf("spatial: extra masked inputs or changed clipping output at pose %d", f.Pose)
			}
			continue
		}
		if name != "skip" && (s.EarlyMasked.InputPrimitives != b.EarlyMasked.InputPrimitives || s.LateMasked.InputPrimitives != b.LateMasked.InputPrimitives) {
			return fmt.Errorf("%s: masked inputs changed at pose %d", name, f.Pose)
		}
		if name == "tiny" && (s.EarlyMasked.Clipping != b.EarlyMasked.Clipping || s.LateMasked.Clipping != b.LateMasked.Clipping) {
			return fmt.Errorf("tiny: clipping changed at pose %d", f.Pose)
		}
	}
	if shadow == 0 {
		return fmt.Errorf("%s: missing masked shadow draws", name)
	}
	return nil
}
