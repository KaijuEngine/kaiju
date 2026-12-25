// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Read the shader's wire format independently, at a nonzero offset. Use
// double precision and explicit four-tap weights to check filter order.
func materialRead(words []uint32, base, face int, u, v matrix.Float) (rho, emission matrix.Vec3) {
	fp := func(i int) float64 { return float64(math.Float32frombits(words[i])) }
	f := base + 16*face
	m := base + int(words[f])
	weighted := func(at int) float64 {
		return fp(at)*(1-float64(u)-float64(v)) + fp(at+5)*float64(u) + fp(at+10)*float64(v)
	}
	x, y := weighted(f+1), weighted(f+2)
	channel := func(slot, k int) float64 {
		tile := base + int(words[m+slot])
		w, h := int(words[tile]), int(words[tile+1])
		a, b := x*float64(w)-.5, y*float64(h)-.5
		var value float64
		for j := int(math.Floor(b)); j <= int(math.Floor(b))+1; j++ {
			for i := int(math.Floor(a)); i <= int(math.Floor(a))+1; i++ {
				pos := ((j%h+h)%h)*w + (i%w+w)%w
				weight := (1 - math.Abs(float64(j)-b)) * (1 - math.Abs(float64(i)-a))
				value += weight * float64((words[tile+2+pos]>>(8*k))&255) / 255
			}
		}
		return value
	}
	linear := func(x float64) float64 {
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	metal := fp(m+3) * channel(6, 2)
	for k := range rho {
		rho[k] = matrix.Float(.96 * (1 - metal) * linear(channel(5, k)) * fp(m+k) * weighted(f+3+k))
		if fp(m+4) > 0 {
			emission[k] = matrix.Float(fp(m+4) * linear(channel(7, k)))
		}
	}
	return
}

func materialCompare(t *testing.T, faces []MaterialFace, words []uint32) {
	t.Helper()
	const base = 19
	packed := append(make([]uint32, base, base+len(words)), words...)
	var worst matrix.Float
	for i := range faces {
		for _, bary := range [...]matrix.Vec2{{}, {1, 0}, {0, 1}, {.25, .5}, {.375, .125}} {
			u, v := bary[0], bary[1]
			rho, em := faces[i].Sample(u, v)
			x, y := materialRead(packed, base, i, u, v)
			for k := range rho {
				d := max(matrix.Abs(x[k]-rho[k]), matrix.Abs(y[k]-em[k]))
				if !(d <= 3e-5) {
					t.Fatalf("face %d bary %v got %v %v expected %v %v", i, bary, x, y, rho, em)
				}
				worst = max(worst, d)
			}
		}
	}
	t.Logf("%d faces, %d bytes, max component error against independent packed decoder %g", len(faces), len(words)*4, worst)
}

func TestMaterialSampling(t *testing.T) {
	base := &Tile{3, 1, []uint32{0xff0000ff, 0xff00ff00, 0xff000000}}
	m := Material{
		Tint: matrix.Vec3{.75, .5, 1}, Metal: .5, Strength: 4, Base: base,
		ORM:      &Tile{1, 2, []uint32{0xff000080, 0xffff0000}},
		Emission: &Tile{1, 1, []uint32{0xff0b0a80}},
	}
	f := MaterialFace{Material: &m, UV: [3]matrix.Vec2{{0, 0}, {-1.5, .25}, {1.25, .75}},
		Paint: [3]matrix.Vec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
	g := f
	g.Paint[0] = matrix.Vec3One()
	h := f
	other := m
	other.Tint = matrix.Vec3One()
	other.Strength = 0
	h.Material = &other
	faces := []MaterialFace{f, g, h}
	words, err := PackMaterials(faces)
	// Three faces, two materials, and three distinct tiles.
	if err != nil || len(words) != 3*16+2*8+5+4+3 || len(words) != cap(words) || words[0] != words[16] ||
		words[0] == words[32] || words[words[0]+5] != words[words[32]+5] || words[words[32]+7] != 0 {
		t.Fatalf("unexpected layout %v %v", words, err)
	}
	materialCompare(t, faces, words)
	again, err := PackMaterials(faces)
	if err != nil || !slices.Equal(again, words) {
		t.Fatal("packing order depends on map traversal")
	}
	rho, em := f.Sample(0, 0)
	// At (0,0), blend the last and first columns in encoded space
	// before linearization. ORM blue blends to .5 with no transfer.
	if matrix.Abs(rho[0]-.21404114*.75*.96*.75) > 1e-6 || rho[1] != 0 || rho[2] != 0 ||
		matrix.Abs(em[0]-.2158605*4) > 1e-6 || matrix.Abs(em[1]-4*10./255/12.92) > 1e-6 ||
		matrix.Abs(em[2]-.003346536*4) > 1e-6 {
		t.Fatalf("wrong repeat, transfer function, metallic or emission %v %v", rho, em)
	}
	base.Pixels[0] = 0
	m.Tint = matrix.Vec3{}
	faces[0].Paint[0] = matrix.Vec3{}
	x, y := materialRead(words, 0, 0, 0, 0)
	if x.Subtract(rho).Length() > 1e-6 || y.Subtract(em).Length() > 1e-6 {
		t.Fatal("packed output retained a reference to a mutable input")
	}
}

func TestMaterialConstantsAndRejection(t *testing.T) {
	rho, em := matrix.Vec3{0, .48, .96}, matrix.Vec3{4, 0, 4}
	f := ConstantFace(rho, em)
	if x, y := f.Sample(.25, .25); x != rho || y != em {
		t.Fatal("synthetic material", x, y)
	}
	bad := func(faces ...MaterialFace) {
		t.Helper()
		if words, err := PackMaterials(faces); err == nil || words != nil {
			t.Fatal("accepted malformed or over-budget donor")
		}
	}
	bad()
	bad(MaterialFace{})
	bad(ConstantFace(matrix.Vec3One(), em))
	bad(ConstantFace(rho, matrix.Vec3{1, 2, 0}))
	bad(ConstantFace(rho, matrix.Vec3NaN()))
	for _, mutate := range []func(*MaterialFace){
		func(f *MaterialFace) { f.Material.Base = nil },
		func(f *MaterialFace) { f.Material.ORM = nil },
		func(f *MaterialFace) { f.Material.Emission = nil },
		func(f *MaterialFace) { f.Material.Base.Width = 2 },
		func(f *MaterialFace) { f.Material.Base = &Tile{129, 1, make([]uint32, 129)} },
		func(f *MaterialFace) { f.Material.Base.Height = math.MaxInt },
		func(f *MaterialFace) { f.Material.Tint = matrix.Vec3NaN() },
		func(f *MaterialFace) { f.Material.Strength = -1 },
		func(f *MaterialFace) { f.Material.Metal = matrix.Float(math.Inf(1)) },
		func(f *MaterialFace) { f.UV[1][0] = matrix.Float(math.NaN()) },
		func(f *MaterialFace) { f.Paint[1][0] = -.1 },
	} {
		broken := ConstantFace(rho, em)
		mutate(&broken)
		bad(f, broken)
	}
	// Valid individual 128-square images cannot force an unbounded copy.
	tiles := make([]MaterialFace, 64)
	for i := range tiles {
		tiles[i] = ConstantFace(rho, matrix.Vec3{})
		tiles[i].Material.Base = &Tile{128, 128, make([]uint32, 128*128)}
	}
	bad(tiles...)
	faces := make([]MaterialFace, 1<<16)
	for i := range faces {
		faces[i] = f
	}
	bad(faces...)
}

func materialPNG(t *testing.T, dir, name string) *Tile {
	t.Helper()
	path := filepath.Join(dir, "..", "gi-general-textured", "Content", name+".png")
	side := 128
	if name == "square" {
		path = "../../../editor/editor_embedded_content/editor_content/textures/square.png"
		side = 64
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != side || img.Bounds().Dy() != side {
		t.Fatal("unexpected image dimensions", name)
	}
	out := &Tile{side, side, make([]uint32, side*side)}
	for i := range out.Pixels {
		r, g, b, a := img.At(i%side, i/side).RGBA()
		if a != 65535 {
			t.Fatal("non-opaque tile", name)
		}
		out.Pixels[i] = r>>8 | (g>>8)<<8 | (b>>8)<<16 | 0xff000000
	}
	return out
}

// Original chartcheck.py vertices and the full PNG maps from the P1
// projects. Gallery occupies the first 23 placements of the textured pair.
func TestMaterialSavedScenes(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the fixture directory")
	}
	white := materialPNG(t, dir, "square")
	stone := &Material{Tint: matrix.Vec3{.70, .65, .56}, Base: materialPNG(t, dir, "Stone"), ORM: white}
	plaster := &Material{Tint: matrix.Vec3{.76, .73, .68}, Base: white, ORM: white}
	red := &Material{Tint: matrix.Vec3{.91, .065, .022}, Base: white, ORM: white}
	gunmetal := &Material{Tint: matrix.Vec3{.58, .66, .78}, Metal: 1, Base: white, ORM: white}
	ceramic := &Material{Tint: matrix.Vec3One(), Metal: 1, Base: materialPNG(t, dir, "Glaze"), ORM: materialPNG(t, dir, "Finish")}
	paint := &Material{Tint: matrix.Vec3One(), Base: white, ORM: white}
	for _, name := range []string{"textured", "nocturne"} {
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var scene struct {
			Objects []struct {
				Name    string
				Indices []uint32
				UV      []matrix.Vec2
				Colors  []matrix.Vec4
			}
		}
		if err = json.Unmarshal(data, &scene); err != nil {
			t.Fatal(err)
		}
		var faces []MaterialFace
		for _, o := range scene.Objects {
			m := paint
			if name == "textured" {
				switch o.Name {
				case "Stock ceramic", "Studio ceramic":
					m = ceramic
				case "Atrium", "Step":
					m = stone
				case "Vermilion", "Recess":
					m = red
				case "Monolith", "FootLeft", "FootRight":
					m = gunmetal
				case "Soffit", "West", "South", "North", "WestPier", "EastPier", "Lintel", "Plinth", "Bench",
					"Partition", "VaultFloor", "VaultCeiling", "VaultNorth", "VaultSouth", "VaultEast", "Control":
					m = plaster
				default:
					t.Fatal("unmapped fixture material", o.Name)
				}
			}
			for i := 0; i < len(o.Indices); i += 3 {
				f := MaterialFace{Material: m}
				for k, id := range o.Indices[i : i+3] {
					copy(f.Paint[k][:], o.Colors[id][:3])
					if name == "textured" {
						f.UV[k] = o.UV[id]
					}
				}
				faces = append(faces, f)
			}
		}
		check := func(label string, faces []MaterialFace, count int) {
			t.Run(label, func(t *testing.T) {
				if len(faces) != count {
					t.Fatalf("got %d faces", len(faces))
				}
				words, err := PackMaterials(faces)
				if err != nil {
					t.Fatal(err)
				}
				materialCompare(t, faces, words)
			})
		}
		if name == "textured" {
			check("gallery", faces[:276], 276)
			check(name, faces, 916)
		} else {
			check(name, faces, 36308)
		}
	}
}
