//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/binary"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/textures"
)

// Mirror surfaceTransfer.pack on ordinary host memory. Existing stationary
// zero slots are preserved. No driver mapping, copy, recording or fence.
func attributionPack(dst []byte, taps []uint32, values []matrix.Vec3) bool {
	if len(taps) != len(values) {
		return false
	}
	for i, rgb := range values {
		if taps[i] >= uint32(len(dst)/8) {
			return false
		}
		offset := int(taps[i]) * 8
		for k, v := range rgb {
			h, ok := textures.PackHalf(float32(v))
			if !ok || v < 0 {
				return false
			}
			binary.LittleEndian.PutUint16(dst[offset+2*k:], h)
		}
	}
	return true
}

func measureTransferStages(t *testing.T, scene, mode string, field *firsthit.Transfer, replay *transferReplay) {
	t.Helper()
	const warm, measured = 32, 120
	var lamps [warm + measured][1]incident.Source
	for i := range lamps {
		lamp, power := visibleLamp(scene, i+2)
		if power <= 0 || i > 0 && lamp == lamps[i-1][0] {
			t.Fatal("expected active motion", i)
		}
		lamps[i][0] = lamp
	}
	var taps []uint32
	var dst []byte
	if replay != nil {
		taps = make([]uint32, len(replay.query))
		for at, id := range replay.index {
			if id != 0 {
				taps[id-1] = uint32(at)
			}
		}
		dst = make([]byte, 8*len(replay.index))
	}
	t.Logf("fixture %s %s donors=%d sites=%d links=%d publication=%d B", scene, mode, field.Donors(), len(taps), field.EdgeCount(), len(dst))
	var clock, split chrono.HighResolutionTimer
	var times [measured][7]float64
	// Separate contiguous motion replays avoid timing a second lookup
	// immediately after the exact same lamp warmed the first one.
	for pass := range 2 {
		runtime.GC()
		started := time.Now().UTC()
		for i := range lamps {
			lights := lamps[i][:]
			var values []matrix.Vec3
			var err error
			var stages [3]float64
			clock.Start()
			if pass == 0 {
				var changed bool
				values, changed, err = field.Update(lights)
				if !changed {
					t.Fatal("missing update", i, err)
				}
			} else {
				stages, values, err = field.AttributionStages(lights, &split)
			}
			update := clock.Stop() * 1000
			if err != nil {
				t.Fatal(err)
			}
			if replay != nil && !attributionPack(dst, taps, values) {
				t.Fatal("pack")
			}
			total := clock.Stop() * 1000
			if i < warm {
				continue
			}
			row := &times[i-warm]
			if pass == 0 {
				row[0], row[1], row[2] = update, total-update, total
			} else {
				row[3], row[4], row[5], row[6] = stages[0], stages[1], stages[2], total
			}
		}
		t.Logf("interval %s %s %s %s to %s", scene, mode, [2]string{"normal", "split"}[pass], started.Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano))
	}
	// Separate untimed parity pass, comparing all components, donor
	// radiance and published bytes. No retained per-frame snapshots.
	want := make([]matrix.Vec3, len(taps))
	direct := make([]matrix.Vec3, field.Donors())
	other := make([]byte, len(dst))
	for i := range lamps {
		lights := lamps[i][:]
		v, changed, err := field.Update(lights)
		if err != nil || !changed || len(v) != len(want) || !attributionPack(dst, taps, v) {
			t.Fatal("control", i, err)
		}
		copy(want, v)
		copy(direct, field.AttributionSignals())
		_, got, err := field.AttributionStages(lights, &split)
		if err != nil || !slices.Equal(want, got) || !slices.Equal(direct, field.AttributionSignals()) ||
			!attributionPack(other, taps, got) || !slices.Equal(dst, other) {
			t.Fatal("stage mismatch", i, err)
		}
	}
	t.Logf("verified %s %s %d active lamps. Raw ms tick update pack normalTotal relight reduce gather splitTotal", scene, mode, len(lamps))
	for i, v := range times {
		t.Logf("%s %s %d %.6f %.6f %.6f %.6f %.6f %.6f %.6f", scene, mode, 34+i, v[0], v[1], v[2], v[3], v[4], v[5], v[6])
	}
	for k, label := range []string{"Update", "Pack", "NormalTotal", "Relight", "Reduce", "Gather", "SplitTotal"} {
		if replay == nil && k != 0 && k != 3 {
			continue
		}
		var values [measured]float64
		var sum float64
		for i, v := range times {
			values[i] = v[k]
			sum += v[k]
		}
		slices.Sort(values[:])
		t.Logf("summary %s %s %s ms mean %.5f median %.5f p95 %.5f max %.5f", scene, mode, label, sum/measured, (values[59]+values[60])/2, values[113], values[119])
	}
}

func TestTransferCPUAttribution(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	t.Setenv("KAIJU_GI_REGION_TRUTH", "")
	t.Setenv("KAIJU_GI_INTERIOR", "")
	t.Logf("CPU screen %s %s/%s GOMAXPROCS=%d, 4 transfer workers. Ticks 2-33 warm, 34-153 measured. No GPU or scene recording.", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))
	for _, name := range []string{"nocturne", "gallery"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			materials := firstMaterials(donors)
			for _, mode := range []string{"transfer1", "shared"} {
				t.Setenv("KAIJU_GI_WEIGHTED", mode)
				replay := newTransferReplay(t, parts)
				solver := firsthit.NewTransfer
				if mode == "shared" {
					solver = firsthit.NewSharedTransfer
				}
				field, err := solver(faces, materials, replay.query, 32)
				if err != nil {
					t.Fatal(err)
				}
				measureTransferStages(t, name, mode, field, replay)
				if mode == "transfer1" {
					l, err := BuildCompact(parts, 512, 256, 4)
					if err != nil {
						t.Fatal(err)
					}
					points := exposedBasis(t, parts, l, 65535, true)
					direct, err := field.AttributionDonors(points, materials)
					if err != nil {
						t.Fatal(err)
					}
					measureTransferStages(t, name, "exposed-direct", direct, nil)
				}
			}
		})
	}
}
