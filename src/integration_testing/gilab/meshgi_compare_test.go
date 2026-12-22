package gilab

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"kaijuengine.com/integration_testing/gilab/meshgi"
	"kaijuengine.com/matrix"
)

// Keep mesh tessellation out of lighting identity. All triangles belong
// to one indexed scene instance with a linear diffuse color per vertex.
func meshFixture(t *testing.T, w *world, n int) *meshgi.Scene {
	t.Helper()
	points := trianglePoints(w, n)
	colors := make([]vec, len(points))
	for i, f := range w.faces {
		for j := range 6 * n * n {
			colors[i*6*n*n+j] = f.rho
		}
	}
	mesh := &meshgi.Mesh{Positions: points, Colors: colors}
	scene, err := meshgi.NewScene([]meshgi.Instance{{Mesh: mesh, Transform: matrix.Mat4Identity()}})
	if err != nil {
		t.Fatal(err)
	}
	return scene
}
func meshLight(l emitter) meshgi.Light {
	m := meshgi.Light{Position: l.center, Power: l.power, Normal: l.normal, Spot: l.spot}
	m.U[l.u] = l.width
	m.V[l.v] = l.height
	return m
}
func meshCamera(c camera) meshgi.Camera {
	return meshgi.Camera{Eye: c.position, Target: c.position.Add(c.forward), Up: c.up, Right: c.right, CenterX: c.cx, CenterY: c.cy, FovY: 2 * matrix.Atan2(c.halfHeight, scalar(1)) * 180 / math.Pi, Aspect: 2}
}
func meshProbe(w *world, h hit) meshgi.Hit {
	f := w.faces[h.face]
	v := meshgi.Hit{Position: h.pos, Albedo: f.rho}
	v.Normal[f.axis] = f.sign
	return v
}

func TestMeshComparison(t *testing.T) {
	runMeshComparison(t, "flat")
}

// TestPersistentComparison keeps Experiment 21's two baseline modes and
// changes only the third candidate. The flat ablation stays available above.
func TestPersistentComparison(t *testing.T) {
	runMeshComparison(t, "persistent")
}

// TestEnergyComparison includes all three controls on the same probe set.
func TestEnergyComparison(t *testing.T) {
	runMeshComparison(t, "energy")
}

func TestDifferentialComparison(t *testing.T) {
	runMeshComparison(t, "differential")
}

// The bypass uses the same deterministic sampling rules as Differential.
// Compare it separately to keep the five-way timing protocol unchanged.
func TestDifferentialAblation(t *testing.T) {
	runMeshComparison(t, "ablation")
}

func TestIndexedComparison(t *testing.T) { runMeshComparison(t, "indexed") }
func TestIndexedAblation(t *testing.T)   { runMeshComparison(t, "indexed-control") }

func TestSelectiveComparison(t *testing.T) {
	runMeshComparison(t, "selective")
}

func TestSelectiveAblation(t *testing.T) {
	runMeshComparison(t, "selective-control")
}

func runMeshComparison(t *testing.T, candidate string) {
	t.Helper()
	if os.Getenv("KAIJU_GI_MESH") != "1" {
		t.Skip("set KAIJU_GI_MESH=1 for the triangle GI comparison")
	}
	for _, scene := range []int{0, 2} {
		for _, traj := range []string{"forward", "reverse", "shutter", "crossing", "jittered", "eased", "reversal"} {
			t.Run(fmt.Sprintf("%s/%s", scenes[scene], traj), func(t *testing.T) { compareMesh(t, scene, traj, candidate) })
		}
	}
}

func compareMesh(t *testing.T, index int, traj, candidate string) {
	path := newBudgetPath(t, index, traj)
	base, c := path.warm(t, SolverV1)
	scene := meshFixture(t, base.world, 1)
	cam := meshCamera(path.cam)
	steps := motionSteps
	if traj == "forward" || traj == "reverse" || traj == "crossing" || traj == "shutter" {
		steps += 96
	}
	plan := bridgePlan(t, path, steps)
	limits := make([]meshgi.Budget, steps)
	modes := []string{SolverV1, "sparse", candidate}
	tag, warmTag := "MESH22", ""
	switch candidate {
	case "energy":
		modes = []string{SolverV1, "sparse", "persistent", "energy"}
		tag, warmTag = "MESH23", "WARM23"
	case "differential":
		modes = []string{SolverV1, "sparse", "persistent", "energy", "differential"}
		tag, warmTag = "MESH24", "WARM24"
	case "indexed":
		modes = []string{SolverV1, "persistent", "energy", "differential", "selective", "indexed"}
		tag, warmTag = "MESH26", "WARM26"
	case "indexed-control":
		modes = []string{SolverV1, "selective", "bypass", "indexed"}
		tag, warmTag = "ABLATE26", "ABWARM26"
	case "selective":
		modes = []string{SolverV1, "sparse", "persistent", "energy", "differential", "selective"}
		tag, warmTag = "MESH25", "WARM25"
	case "selective-control":
		modes = []string{SolverV1, "differential", "bypass", "selective"}
		tag, warmTag = "ABLATE25", "ABWARM25"
	case "ablation":
		modes = []string{SolverV1, "bypass", "differential"}
		tag, warmTag = "ABLATE24", "ABWARM24"
	}
	for _, name := range modes {
		var solver *meshgi.Solver
		if name != SolverV1 {
			cfg := meshgi.Config{Spacing: .2, Pages: 512, Rays: 4, Width: 112, Height: 56,
				DisableHierarchy: name == "flat", Persistent: name == "persistent", Energy: name == "energy",
				Differential:                  name == "differential" || name == "bypass" && candidate == "ablation",
				Selective:                     name == "selective" || name == "bypass" && candidate == "selective-control",
				Indexed:                       name == "indexed" || name == "bypass" && candidate == "indexed-control",
				DisableDifferentialCorrection: name == "bypass"}
			start := time.Now()
			solver = meshgi.NewSolver(scene, cfg)
			var warm meshgi.Stats
			for _, pose := range []int{path.first, path.last} {
				l := meshLight(motionPose(path.o, pose).emitter())
				for range 96 {
					r := solver.Update(cam, l)
					warm.Fresh += r.Fresh
					warm.Replayed += r.Replayed
					warm.Direct += r.Direct
					warm.Discovery += r.Discovery
					warm.LightDiscovery += r.LightDiscovery
				}
			}
			if warmTag != "" {
				t.Logf("%s,%s,%s,%s,%d,%d,%d,%d,%d,%.6f", warmTag, scenes[index], traj, name, warm.Fresh, warm.Replayed, warm.Direct, warm.Discovery, warm.LightDiscovery, time.Since(start).Seconds()*1000)
			}
		}
		previous := make([]vec, len(path.refs[0]))
		for j := range steps {
			k := min(j, motionSteps-1)
			var r meshgi.Stats
			var estimate func(hit) vec
			misses := 0
			if name == SolverV1 {
				c.adaptive.fixed = plan[j]
				begin := time.Now()
				bridgeAdvance(base, c, path, j)
				r.Total = time.Since(begin)
				r.Fresh, r.Replayed, r.Direct = c.traced, c.predictive.predicted, c.directEvaluations()
				r.Resident, r.Active, r.Bytes, r.Dropped = len(c.slots), c.gathered, cacheBytes(base, c), c.dropped
				limits[j] = meshgi.Budget{Total: r.Fresh + r.Replayed, Fresh: r.Fresh}
				estimate = func(h hit) vec { return c.estimate(base, h) }
			} else {
				if path.shutters != nil {
					a := path.shutters[k]
					solver.Screen = meshgi.Screen{Axis: int(a.axis), Plane: a.plane, X: a.x, Width: a.width, Low: a.lo, High: a.hi}
				}
				r = solver.UpdateBudget(cam, meshLight(path.poses[k].emitter()), limits[j])
				if want := limits[j]; r.Fresh != want.Fresh || r.Replayed != want.Total-want.Fresh {
					t.Fatalf("%s step %d hemisphere counts differ (fresh/replay/total): got %d/%d/%d want %d/%d/%d, active %d, invalid %d",
						name, j+1, r.Fresh, r.Replayed, r.Fresh+r.Replayed, want.Fresh, want.Total-want.Fresh, want.Total, r.Active, r.Invalidated)
				}
				estimate = func(h hit) vec {
					v, ok := solver.Lookup(meshProbe(base.world, h))
					if !ok {
						misses++
						return vec{}
					}
					return v
				}
			}
			mae, change := scoreMotion(path.refs[k], previous, j == 0, estimate)
			if matrix.IsNaN(mae) || matrix.IsInf(mae, 0) || mae < 0 || matrix.IsNaN(change) || matrix.IsInf(change, 0) || change < 0 {
				t.Fatal("invalid error")
			}
			if candidate != "flat" {
				if name == "indexed" {
					t.Logf("DELTA26,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", scenes[index], traj, j+1,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
						r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs,
						r.RayChecks, r.RaySlots, r.CameraChecks, r.IndexBytes, r.IndexFallbacks)
				} else if name == "selective" {
					t.Logf("DELTA25,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", scenes[index], traj, j+1,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
						r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs)
				} else if name == "differential" {
					t.Logf("DELTA24,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d", scenes[index], traj, j+1,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped)
				}
				// scoreMotion leaves signed RGB differences in previous.
				// Reuse those to check brightness without a second lookup.
				var reference, estimateMean scalar
				for i, p := range path.refs[k] {
					reference += luminance(p.ref)
					estimateMean += luminance(p.ref.Add(previous[i]))
				}
				n := scalar(len(previous))
				t.Logf("%s,%s,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%.6f,%d,%d,%d,%d,%d,%.9f,%.9f",
					tag, scenes[index], traj, name, j+1, r.Fresh, r.Replayed, r.Direct, r.Resident, r.Active, r.Bytes, r.Dropped, r.Parents, r.Edges, r.FarEdges, r.Invalidated,
					misses, len(previous), mae, change, r.Total.Seconds()*1000, r.Discovery, r.LightDiscovery, r.Visible, r.Misses, r.Evicted, reference/n, estimateMean/n)
				continue
			}
			t.Logf("MESH,%s,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%.6f",
				scenes[index], traj, name, j+1, r.Fresh, r.Replayed, r.Direct, r.Resident, r.Active, r.Bytes, r.Dropped, r.Parents, r.Edges, r.FarEdges, r.Invalidated, misses, len(path.refs[k]), mae, change, r.Total.Seconds()*1000)
		}
	}
}
