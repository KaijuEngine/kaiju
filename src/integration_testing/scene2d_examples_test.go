//go:build editor && debug

package integration_testing

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
)

func saveExamplePNG(t *testing.T, root, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(root, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, img)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
}

func checkPlayable2D(t *testing.T, root, scripts string, run func(string, ...string)) {
	t.Helper()
	scene := filepath.Base(root)
	read := func(parts ...string) []byte {
		data, err := os.ReadFile(filepath.Join(parts...))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	create := func(script string, params string) {
		run("", "run", filepath.Join(scripts, script+".lua"), "--params", params, "--project", root, "--allow-save")
	}
	exampleImages(scene, func(name string, img image.Image) {
		saveExamplePNG(t, root, name, img)
		params := fmt.Sprintf(`{"file":"%s.png"}`, name)
		create("import", params)
		create("nearest", params)
	})
	dir := filepath.Join(root, "src", "gameplay")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	component := strings.ToLower(scene) + ".go"
	if err := os.WriteFile(filepath.Join(dir, component), read(scripts, component), 0644); err != nil {
		t.Fatal(err)
	}
	if scene == "RPG" {
		create("world_tiles", `{"op":"sheet","projection":"orthogonal"}`)
	}
	create("examples", fmt.Sprintf(`{"input":true,"scene":%q}`, scene))
	create("examples", fmt.Sprintf(`{"scene":%q}`, scene))
	run("", "validate", "--project", root)
	compare := func(a, b string, min, max float64) {
		t.Helper()
		_, rms, _, err := automation.CompareStudioPNGs(read(root, a), read(root, b))
		t.Logf("%s vs %s RMS %.5f", a, b, rms)
		if err != nil || float64(rms) < min || float64(rms) > max {
			t.Fatalf("expected RMS between %.3f and %.3f: %v", min, max, err)
		}
	}
	for _, op := range []string{"edit", "restore", "check"} {
		run(op, "-integrationtest=example-inspector")
		run("", "validate", "--project", root)
		if op == "restore" {
			continue
		}
		run("", "test", filepath.Join(scripts, "examples_play.lua"), "--params", fmt.Sprintf(`{"scene":%q,"edited":%t}`, scene, op == "edit"), "--launch", "--project", root, "--checkpoints", filepath.Join(root, op), "--update-checkpoints")
		compare(op+"-preview.png", op+"/start.png", 0, .025)
		compare(op+"/start.png", op+"/finish.png", .01, 1)
		compare(op+"/start.png", op+"/restart.png", 0, .001)
		if scene == "Cards" {
			compare(op+"/start.png", op+"/hidden.png", 0, .001)
			compare(op+"/start.png", op+"/mismatch.png", .04, 1)
			want := "start"
			if op == "edit" {
				want = "mismatch"
			}
			compare(op+"/"+want+".png", op+"/tuned.png", 0, .001)
		}
	}
	compare("edit/tuned.png", "check/tuned.png", .01, 1)
}

// Keep the generated sources small, deterministic and independent. Replacing
// one character or card face does not require changing the layout or gameplay.
func exampleImages(scene string, save func(string, image.Image)) {
	if scene == "RPG" {
		save("Meadow", meadowSheet("orthogonal"))
		pixelSources(func(name string, img image.Image) {
			if name == "Traveler" {
				save(name, img)
			}
		})
		for _, name := range []string{"Pine", "Keeper", "Sun"} {
			save(name, islandArt(name))
		}
	} else {
		for _, name := range []string{"Felt", "Back", "Sun", "Moon", "Star"} {
			save(name, skyArt(name))
		}
	}
}

func ink(rgb int) color.NRGBA {
	return color.NRGBA{uint8(rgb >> 16), uint8(rgb >> 8), uint8(rgb), 255}
}

func islandArt(name string) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 25, 31))
	for y := range 31 {
		for x := range 25 {
			dx, dy := x-12, y-15
			a, b := max(dx, -dx), max(dy, -dy)
			c := 0
			switch name {
			case "Sun":
				switch {
				case a*a+b*b < 34:
					c = 0xfff4a8
				case a*a+b*b < 60:
					c = 0xffa63d
				case a*a+b*b < 76:
					c = 0x8c2533
				case a+b < 13 && min(a, b) < 2 || a == b && a <= 8:
					c = 0xffdf68
				}
			case "Pine":
				if y >= 26 && dx*dx+9*(y-28)*(y-28) < 110 {
					c = 0x244c40
				}
				if y >= 21 && y <= 28 && a < 3 {
					c = 0x5a3940
				}
				for i := 2; i >= 0; i-- {
					h := y - 1 - i*6
					if h >= 0 && h <= 10+i && a <= h*(6+2*i)/10 {
						c = 0x183d43
						if h < 9+i && a < h*(6+2*i)/10 {
							c = 0x176058
						}
						if dx <= 0 && h < 8+i && a < h*(6+2*i)/10 {
							c = 0x28936c
						}
						if h < 5 && dx <= 0 {
							c = 0x72bb79
						}
					}
				}
			case "Keeper":
				if y >= 14 && y <= 28 && a <= 6+(y-14)/3 {
					c = 0x281f46
					if a < 5+(y-14)/3 && y < 27 {
						c = 0x8a5091
					}
					if a <= 1 || y == 26 {
						c = 0xf1ad58
					}
				}
				if y >= 10 && y <= 17 && a <= 6 {
					c = 0xe4a57b
				}
				if y >= 16 && y <= 23 && a <= (23-y)*6/7 {
					c = 0xffe8be
				}
				if y == 14 && a == 3 {
					c = 0x221c39
				}
				if y >= 2 && y <= 11 && a <= (y-1)*2/3 || y >= 10 && y <= 12 && a <= 10 {
					c = 0x37305e
					if y == 9 || a == 0 && y == 5 {
						c = 0xfbd26d
					}
				}
				if dx == 10 && y >= 13 && y <= 29 {
					c = 0x803f3a
				}
				if max(dx-10, 10-dx)+max(y-12, 12-y) <= 2 {
					c = 0xffce5a
				}
			}
			if c != 0 {
				img.SetNRGBA(x, y, ink(c))
			}
		}
	}
	return img
}

// Celestial emblems and a double inlaid border. Use the same logical units
// on all four card designs and supersample the illustrations.
func skyArt(name string) image.Image {
	w, h := 144, 192
	if name == "Felt" {
		w, h = 960, 540
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2*w, 2*h))
	const gold, cream, night = 0xe49b41, 0xffeabe, 0x101c3a
	for j := range 2 * h {
		for i := range 2 * w {
			x, y := matrix.Float(i-w)/2+.25, matrix.Float(j-h)/2+.25
			a, b := matrix.Abs(x), matrix.Abs(y)
			c := night
			if name == "Felt" {
				n := max(0, int(22-16*(x*x/230400+y*y/72900))) + (i*83+j*59+i*j)%6
				c = 0x042332 + n*0x010101
				dist := min(480-a, 270-b)
				r := matrix.Sqrt((480-a)*(480-a) + (270-b)*(270-b))
				if dist < 8 {
					c = 0x132b39
				}
				if dist >= 14 && (dist < 16 || matrix.Abs(r-62) < 1.4 || matrix.Abs(r-71) < .8) {
					c = 0x9e915d
				}
				f, g := matrix.Abs(a-365), matrix.Abs(b-96)
				if f+b*.45 < 7 || f < .8 && b < 165 || f+g < 6 || matrix.Abs(f+b*.4-26) < .9 {
					c = 0xc7aa69
				}
			} else {
				dx, dy := max(a-58, 0), max(b-82, 0)
				edge := 14 - matrix.Sqrt(dx*dx+dy*dy)
				if edge <= 0 {
					continue
				}
				r := matrix.Sqrt(x*x + y*y)
				if name == "Back" {
					c = 0x192b50
					if int(a+b)%12 < 2 || int(a-b+144)%12 < 2 {
						c = 0x223762
					}
					if a+b*.65 < 49 {
						c = night
					}
					if matrix.Abs(a+b*.65-49) < 1.5 || matrix.Abs(r-28) < 1.2 || matrix.Abs(r-33) < .5 {
						c = gold
					}
					if a+b < 25 && a*b < 34 || matrix.Abs(a-12)+matrix.Abs(b-12) < 3 {
						c = cream
					}
				} else {
					c = cream
					if r < 52 {
						c = night
					}
					if matrix.Abs(r-48) < .8 || matrix.Abs(r-55) < .9 {
						c = gold
					}
					if a+matrix.Abs(b-68) < 5 || b > 67 && matrix.Abs(a-46)+matrix.Abs(b-77) < 6 {
						c = night
					}
					switch name {
					case "Sun":
						if r < 42 && r > 28 && matrix.Cos(12*matrix.Atan2(y, x)) > (r-35)/7 {
							c = gold
						}
						if r < 25 {
							c = 0xf27a4b
						}
						if r < 20 {
							c = 0xffc056
						}
					case "Moon":
						if (x+2)*(x+2)+y*y < 1024 && (x-13)*(x-13)+(y+10)*(y+10) > 710 {
							c = 0x85d6cd
						}
						if matrix.Abs(x-16)+matrix.Abs(y+5) < 6 || matrix.Abs(x-26)+matrix.Abs(y-6) < 3 {
							c = cream
						}
					case "Star":
						u, v := matrix.Abs((x+y)*.7071), matrix.Abs((x-y)*.7071)
						if max(u, v)+min(u, v)*2.5 < 36 {
							c = 0xad84c7
						}
						if max(a, b)+min(a, b)*2.5 < 42 {
							c = gold
						}
						if a+b < 11 {
							c = cream
						}
					}
				}
				if edge < 5 {
					c = night
				}
				if edge < 2 || matrix.Abs(edge-9) < .9 {
					c = gold
				}
			}
			img.SetNRGBA(i, j, ink(c))
		}
	}
	// Resolve the 3x source with a five-sample footprint on both axes
	// to antialias the fine gold lines on the 640 x 360 reference board.
	out := image.NewNRGBA(image.Rect(0, 0, 2*w/3, 2*h/3))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			var r, g, b, n int
			for dy := -1; dy <= 3; dy++ {
				for dx := -1; dx <= 3; dx++ {
					c := img.NRGBAAt(min(max(3*x+dx, 0), img.Bounds().Dx()-1), min(max(3*y+dy, 0), img.Bounds().Dy()-1))
					if c.A != 0 {
						r += int(c.R)
						g += int(c.G)
						b += int(c.B)
						n++
					}
				}
			}
			if n > 0 {
				out.SetNRGBA(x, y, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(n * 255 / 25)})
			}
		}
	}
	return out
}
