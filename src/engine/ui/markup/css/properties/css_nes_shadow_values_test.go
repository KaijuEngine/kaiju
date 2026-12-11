package properties

import (
	"os"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
)

func TestNESShadowDefaultColor(t *testing.T) {
	shadows, err := paintShadows(style.ParseValues(`-4px 0,4px 0 red,0 2px currentColor`), style.LengthContext{FontSize: 16}, matrix.ColorBlue())
	if err != nil {
		t.Fatal(err)
	}
	if len(shadows) != 3 || !shadows[0].CurrentColor || shadows[1].CurrentColor || !shadows[2].CurrentColor {
		t.Fatal("omitted/currentColor shadows lost live inherited color source")
	}
}
func TestNESShadowCorpusCompiles(t *testing.T) {
	b, err := os.ReadFile("../testdata/nes.min.css")
	if err != nil {
		t.Fatal(err)
	}
	s := style.StyleSheet{}
	s.Add(string(b), style.OriginAuthor, "")
	maximum := 0
	declarations := 0
	for _, g := range s.Groups {
		for _, r := range g.Rules {
			if r.Property != "box-shadow" {
				continue
			}
			shadows, err := paintShadows(r.Values, style.LengthContext{FontSize: 16}, matrix.ColorBlack())
			if err != nil {
				t.Fatalf("shadow declaration: %v", err)
			}
			declarations++
			if len(shadows) > maximum {
				maximum = len(shadows)
			}
		}
	}
	if maximum != 401 {
		t.Fatalf("largest art has %d shadows, want 401", maximum)
	}
	t.Logf("compiled %d declaration occurrences; largest %d", declarations, maximum)
}

type paintTestWindow struct{}

func (paintTestWindow) Width() int                 { return 900 }
func (paintTestWindow) Height() int                { return 700 }
func (paintTestWindow) DotsPerMillimeter() float64 { return 96 / 25.4 }

// Use the shipped smartphone rule so the cache and cold raster measurements
// continue to characterize the actual workload when the stylesheet changes.
func BenchmarkNESSmartphoneShadow(b *testing.B) {
	data, err := os.ReadFile("../testdata/nes.min.css")
	if err != nil {
		b.Fatal(err)
	}
	sheet := style.StyleSheet{}
	sheet.Add(string(data), style.OriginAuthor, "")
	var largest []paint.Shadow
	for _, group := range sheet.Groups {
		for _, rule := range group.Rules {
			if rule.Property != "box-shadow" {
				continue
			}
			shadows, err := paintShadows(rule.Values, style.LengthContext{FontSize: 16}, matrix.ColorBlack())
			if err != nil {
				b.Fatal(err)
			}
			if len(shadows) > len(largest) {
				largest = shadows
			}
		}
	}
	if len(largest) != 401 {
		b.Fatalf("expected 401 shadows, got %d", len(largest))
	}
	b.Run("raster", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := paint.RasterShadows(largest, 2, 2, matrix.Vec4{}, false); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("shared-cache", func(b *testing.B) {
		var cache paint.EffectCache
		if _, err := cache.Shadows(largest, 2, 2, matrix.Vec4{}, false); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			if _, err := cache.Shadows(largest, 2, 2, matrix.Vec4{}, false); err != nil {
				b.Fatal(err)
			}
		}
	})
}
