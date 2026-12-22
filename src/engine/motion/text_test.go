package motion

import (
	"bytes"
	"encoding/binary"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// A minimal, deterministic Kaiju font with a 2x2 atlas. Each letter occupies
// its top-left quadrant and advances a half em. Spaces advance a quarter em.
func testTextAssets(t *testing.T) *assets.MockDatabase {
	t.Helper()
	var buf bytes.Buffer
	write := func(v any) {
		if err := binary.Write(&buf, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	write([3]int32{4, 2, 2})
	write([6]float32{1, 1.25, .75, -.25, 0, 0})
	for _, r := range "Aé_ " {
		write(r)
		advance := float32(.5)
		if r == ' ' {
			advance = .25
		}
		if r == 'A' {
			write([9]float32{advance, 0, .75, .5, -.25, 0, 2, 1, 1})
		} else {
			write([9]float32{advance, 0, -.25, .5, .75, 0, 1, 1, 2})
		}
	}
	return assets.NewMockDB(map[string][]byte{
		"OpenSans-Regular.bin": buf.Bytes(), "OpenSans-Regular.png": samplePNG(t),
		"Sample-Bold.bin": buf.Bytes(), "Sample-Bold.png": samplePNG(t),
	})
}

func TestGlyphLayoutAndMeasurement(t *testing.T) {
	c := New(400, 300)
	db := testTextAssets(t)
	c.SetAssets(db)
	s := c.Text("A é\nA", 20).At(80, 50).Tracking(2).Font("Sample").Bold()
	size, err := c.MeasureText(nil, s)
	if err != nil || size != (matrix.Vec2{29, 50}) {
		t.Fatalf("text bounds %v, %v", size, err)
	}
	if len(c.media.pixels) != 0 {
		t.Fatal("measurement should not decode the atlas")
	}
	for _, tc := range []struct {
		align  string
		x0, x2 matrix.Float
	}{
		{"left", 80, 80}, {"center", 65.5, 75}, {"right", 51, 70},
	} {
		q, err := c.media.layout(nil, s.Align(tc.align))
		if err != nil || len(q) != 3 {
			t.Fatalf("%s: got %d glyphs, %v", tc.align, len(q), err)
		}
		if q[0].pixels == nil || q[0].pixels != c.media.pixels["Sample-Bold.png"] ||
			q[0].pos[0] != (matrix.Vec2{tc.x0, 27.5}) || q[1].pos[0] != (matrix.Vec2{tc.x0 + 19, 27.5}) ||
			q[2].pos[0] != (matrix.Vec2{tc.x2, 52.5}) || q[0].half != (matrix.Vec2{4, 4}) ||
			q[0].uv != ([4]matrix.Vec2{{0, 0}, {.5, 0}, {.5, .5}, {0, .5}}) {
			t.Errorf("%s: unexpected glyph placement %+v", tc.align, q)
		}
	}
	if _, err := c.media.layout(nil, s.Align("unknown")); err == nil {
		t.Error("unsupported alignment accepted")
	}
	missing, err := c.media.layout(nil, c.Text("?", 16).Font("Missing"))
	if err != nil || len(missing) != 1 || missing[0].pixels != c.media.pixels["OpenSans-Regular.png"] {
		t.Fatalf("expected fallback atlas and proxy glyph, got %v, %v", missing, err)
	}
}

func TestIndividualGlyphTransform(t *testing.T) {
	c := New(400, 300)
	c.SetAssets(testTextAssets(t))
	var calls int
	s := c.Text("A é", 20).Align("left").EachGlyph(func(g *Glyph) {
		if g.Index != calls {
			t.Errorf("index %d, want %d", g.Index, calls)
		}
		calls++
		if g.Rune == 'é' {
			if g.Center != (matrix.Vec2{20, 0}) {
				t.Errorf("pivot %v", g.Center)
			}
			g.Opacity = .25
			g.Scale = matrix.Vec2{2, 1}
			g.Offset = matrix.Vec2{3, 6}
			g.Rotation = 90
		}
	})
	q, err := c.media.layout(nil, s)
	if err != nil || len(q) != 2 || calls != 2 {
		t.Fatalf("got %d glyphs, %d calls, %v", len(q), calls, err)
	}
	if q[0].opacity != 1 || q[1].opacity != .25 ||
		q[1].pos[0].Subtract(matrix.Vec2{33, -4}).Length() > .0001 ||
		q[1].pos[2].Subtract(matrix.Vec2{13, 16}).Length() > .0001 {
		t.Fatalf("unexpected glyph transform %+v", q)
	}
}
