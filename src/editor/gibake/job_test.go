// Copyright (c) 2015-present Brent Farris. MIT License.
package gibake

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

type lostDevice struct{ closed bool }

func (*lostDevice) Trace(context.Context, []Ray, []Hit) error {
	return errors.New("device out of memory")
}
func (*lostDevice) Backend() string { return "compute" }
func (*lostDevice) Adapter() string { return "test" }
func (l *lostDevice) Close()        { l.closed = true }

func TestGIJobBackendRecovery(t *testing.T) {
	floor := testFloor(0)
	for i := range floor.Vertices {
		floor.Vertices[i].Position = floor.Vertices[i].Position.Scale(.0001)
	}
	scene := &Scene{Instances: []Instance{floor}, Sky: matrix.Vec3One()}
	var requested []string
	d := &lostDevice{}
	factory := func(_ context.Context, _ *Scene, path string) (Tracer, error) {
		requested = append(requested, path)
		if path == "hardware" {
			return nil, errors.New("ray queries unavailable")
		}
		return d, nil
	}
	cfg := lighting.BakedGI{Samples: 4, Workers: 1}
	got, err := run(t.Context(), scene, cfg, false, nil, factory)
	if err != nil {
		t.Fatal(err)
	}
	if !d.closed || !slices.Equal(requested, []string{"hardware", "compute"}) || got.Backend != "cpu" || !strings.Contains(got.Fallback, "out of memory") || !strings.Contains(got.Fallback, "queries unavailable") {
		t.Fatalf("fallback: %v %+v", requested, got)
	}
	cfg.Backend = "cpu"
	reference, err := Run(t.Context(), scene, cfg, false, nil)
	if err != nil || reference.Digest != got.Digest || reference.Fingerprint != got.Fingerprint {
		t.Fatalf("CPU restart: %v", err)
	}
	cfg.Backend = "hardware"
	requested = nil
	if got, err = run(t.Context(), scene, cfg, false, nil, factory); err == nil || got != nil || !slices.Equal(requested, []string{"hardware"}) {
		t.Fatal("forced backend silently fell back")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg.Backend = "auto"
	got, err = run(ctx, scene, cfg, false, nil, func(context.Context, *Scene, string) (Tracer, error) { cancel(); return nil, errors.New("lost device") })
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled job returned %v %v", got, err)
	}
}
