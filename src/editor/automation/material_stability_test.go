// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"bytes"
	"context"
	"image"
	"os"
	"runtime"
	"testing"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
)

// Each probe must release its worker and transient image on completion. Keep
// only the first display for comparison. Check retained Go memory separately
// from allocations in the child Vulkan process, which exits after every job.
func TestStudioRepeatedInspection(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, _ := contentProject(t)
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	f, err := StudioEvaluationFrame(s, 256, 256, "bottle", .5, "daylight", 1)
	if err != nil {
		t.Fatal(err)
	}
	job := StudioJob{Frame: f, Points: []image.Point{image.Pt(128, 128)}, Origin: "nodes/tint"}
	var ref []byte
	repeat := func() {
		result, err := RunStudioJob(t.Context(), root, s, job)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Probes) != 1 || !result.Probes[0].Hit || len(result.Probes[0].Value) != 3 {
			t.Fatal("missing bottle surface")
		}
		if ref == nil {
			ref = bytes.Clone(result.Image.Pix)
		} else if !bytes.Equal(ref, result.Image.Pix) {
			t.Fatal("identical snapshots diverged")
		}
	}
	repeat()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	workers := runtime.NumGoroutine()
	for range 8 {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := RunStudioJob(ctx, root, s, job); err == nil {
			t.Fatal("canceled job produced an image")
		}
		repeat()
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > workers+2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if after.HeapAlloc > before.HeapAlloc+(2<<20) || runtime.NumGoroutine() > workers+2 {
		t.Fatalf("replay retained resources: heap %d -> %d, goroutines %d -> %d", before.HeapAlloc, after.HeapAlloc, workers, runtime.NumGoroutine())
	}
	t.Logf("8 repeated and 8 canceled probes, retained heap %d -> %d bytes, goroutines %d -> %d", before.HeapAlloc, after.HeapAlloc, workers, runtime.NumGoroutine())
}
