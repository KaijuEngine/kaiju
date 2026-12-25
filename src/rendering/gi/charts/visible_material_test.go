// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// The independent chartcheck.py export includes original UVs and vertex
// colours for these fixtures. Mirror the stock first-bounce diagnostic's
// diffuse factors and bilinear repeat in encoded space, with no normal map,
// specular, emission, ambient occlusion or post processing.
type visibleTile [128 * 128]matrix.Vec3

func readVisibleTile(t *testing.T, dir, name string) *visibleTile {
	f, err := os.Open(filepath.Join(dir, "..", "gi-general-textured", "Content", name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatal("unexpected image dimensions", name)
	}
	out := new(visibleTile)
	for i := range out {
		r, g, b, a := img.At(i%128, i/128).RGBA()
		if a != 65535 {
			t.Fatal("expected opaque tile", name)
		}
		out[i] = matrix.Vec3{matrix.Float(r) / 65535, matrix.Float(g) / 65535, matrix.Float(b) / 65535}
	}
	return out
}

func (tile *visibleTile) sample(uv matrix.Vec2) matrix.Vec3 {
	x, y := uv[0]*128-.5, uv[1]*128-.5
	i, j := int(matrix.Floor(x)), int(matrix.Floor(y))
	u, v := x-matrix.Float(i), y-matrix.Float(j)
	a, b := 128*(j&127), 128*((j+1)&127)
	left, right := i&127, (i+1)&127
	var rgb matrix.Vec3
	for k := range rgb {
		rgb[k] = (tile[a+left][k]*(1-u)+tile[a+right][k]*u)*(1-v) + (tile[b+left][k]*(1-u)+tile[b+right][k]*u)*v
	}
	return rgb
}

type visibleDonor struct {
	uv        [3]matrix.Vec2
	paint     [3]matrix.Vec3
	tint      matrix.Vec3
	base, orm *visibleTile
}

func (d *visibleDonor) reflectance(u, v matrix.Float) matrix.Vec3 {
	rgb := d.tint
	if d.base != nil {
		uv := d.uv[0].Scale(1 - u - v).Add(d.uv[1].Scale(u)).Add(d.uv[2].Scale(v))
		metal := matrix.Float(0)
		if d.orm != nil {
			metal = d.orm.sample(uv)[2]
		}
		for k, x := range d.base.sample(uv) {
			if x <= .04045 {
				x /= 12.92
			} else {
				x = matrix.Pow((x+.055)/1.055, 2.4)
			}
			rgb[k] *= x * (1 - metal)
		}
	}
	for k := range rgb {
		paint := d.paint[0][k] + (d.paint[1][k]-d.paint[0][k])*u + (d.paint[2][k]-d.paint[0][k])*v
		rgb[k] = .96 * min(1, max(0, rgb[k]*paint))
	}
	return rgb
}

func visibleDonors(t *testing.T, dir, name string, parts []Placement) ([]incident.Triangle, []visibleDonor) {
	file := name
	if file == "gallery" {
		file = "textured"
	}
	raw, err := os.ReadFile(filepath.Join(dir, file+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Objects []struct {
			Name    string
			Indices []uint32
			Colors  []matrix.Vec4
			UV      []matrix.Vec2
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	var stone, glaze, finish *visibleTile
	if name != "nocturne" {
		stone = readVisibleTile(t, dir, "Stone")
	}
	if name == "textured" {
		glaze = readVisibleTile(t, dir, "Glaze")
		finish = readVisibleTile(t, dir, "Finish")
	}
	var faces []incident.Triangle
	var donors []visibleDonor
	for i, part := range parts {
		o := data.Objects[i]
		if !slices.Equal(o.Indices, part.Indices) || len(o.Colors) != len(part.Positions) || name != "nocturne" && len(o.UV) != len(o.Colors) {
			t.Fatal("donor attributes", o.Name)
		}
		// Afterlight gallery.py + material.lua, textured.lua and nocturne.lua.
		d := visibleDonor{tint: matrix.Vec3One()}
		if name != "nocturne" {
			switch o.Name {
			case "Stock ceramic", "Studio ceramic":
				d.base, d.orm = glaze, finish
			case "Atrium", "Step":
				d.base, d.tint = stone, matrix.Vec3{.70, .65, .56}
			case "Vermilion", "Recess":
				d.tint = matrix.Vec3{.91, .065, .022}
			case "Monolith", "FootLeft", "FootRight":
				d.tint = matrix.Vec3{} // Gunmetal, white ORM and unit metallic
			case "Soffit", "West", "South", "North", "WestPier", "EastPier", "Lintel", "Plinth", "Bench", "Partition", "VaultFloor", "VaultCeiling", "VaultNorth", "VaultSouth", "VaultEast", "Control":
				d.tint = matrix.Vec3{.76, .73, .68}
			default:
				t.Fatal("unknown finish", o.Name)
			}
		}
		for k := 0; k < len(part.Indices); k += 3 {
			var f incident.Triangle
			for j, id := range part.Indices[k : k+3] {
				f.P[j] = part.Positions[id]
				copy(d.paint[j][:], o.Colors[id][:3])
				if d.base != nil {
					d.uv[j] = o.UV[id]
				}
			}
			faces = append(faces, f)
			donors = append(donors, d)
		}
	}
	return faces, donors
}

func visibleLamp(name string, tick int) (incident.Source, matrix.Float) {
	u := matrix.Float((tick-1)%360) / 360
	p, color, power := matrix.Vec3{-3, 2.35, 2.10}, matrix.Vec3One(), matrix.Float(12)
	if name == "nocturne" {
		p, color, power = matrix.Vec3{-.8, 2.3, 1.1}, matrix.Vec3{1, .875, .75}, 16
	}
	p[2] = visibleFMA(1.25, matrix.Sin(4*matrix.Deg2Rad(180)*u), p[2])
	if u >= .90 {
		power = 0
	}
	return incident.Source{Position: p, Radiance: color.Scale(power), Constant: 1, Linear: .05, Quadratic: .45}, power
}

func TestVisibleLamp(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("Duo 2 uses FP32")
	}
	// SHA-256 of all 363 gi-bare3-<scene>-duo.json lamp fields in order.
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		want := "e24e0dcf22639e842ecdc0fdd363b095d71aef65a69664066114f86d5658b6a1"
		if name == "nocturne" {
			want = "42ea3bbd4f288bd758b88f01d078a57f079ca3c895412d84d1178f3828367d08"
		}
		h := sha256.New()
		for i := 10; i <= 372; i++ {
			l, power := visibleLamp(name, i)
			p := l.Position
			fmt.Fprintf(h, "%g,%g,%g,%g\n", p[0], p[1], p[2], power)
		}
		if got := fmt.Sprintf("%x", h.Sum(nil)); got != want {
			t.Errorf("lamp witness %s: %s", name, got)
		}
	}
}
