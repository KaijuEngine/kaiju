package meshgi

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Horizontal rectangular panels let us solve occlusion and transport without
// using either the candidate's polygon weights or its sampling directions.
type auditAreaPanel struct {
	y, x0, x1, z0, z1 scalar
	rgb               vec
}

// In slopes x,z from the receiving point, the normalized cosine measure is
// dx dz / (pi * (1+x*x+z*z)^2). Integrating in the two coordinates gives
// this mixed antiderivative. Differences of corner values handle rectangles
// in any quadrant, including those which straddle either axis.
func auditCorner(x, z float64) float64 {
	a, b := math.Sqrt(1+x*x), math.Sqrt(1+z*z)
	return (x/a*math.Atan(z/a) + z/b*math.Atan(x/b)) / (2 * math.Pi)
}

func auditIntegral(h Hit, panels []auditAreaPanel) vec {
	p := h.Position.Add(h.Normal.Scale(offset))
	var xs, zs []float64
	for _, r := range panels {
		dy := float64(r.y - p[1])
		xs = append(xs, float64(r.x0-p[0])/dy, float64(r.x1-p[0])/dy)
		zs = append(zs, float64(r.z0-p[2])/dy, float64(r.z1-p[2])/dy)
	}
	slices.Sort(xs)
	slices.Sort(zs)
	var sum vec
	// Split at every projected edge. Each open cell sees one nearest
	// panel, even where two masks and two emitters all overlap.
	for i, x0 := range xs[:len(xs)-1] {
		x1 := xs[i+1]
		for j, z0 := range zs[:len(zs)-1] {
			z1 := zs[j+1]
			depth := scalar(matrix.FloatMax)
			var color vec
			for _, r := range panels {
				dy := r.y - p[1]
				x, z := p[0]+scalar(.5*(x0+x1))*dy, p[2]+scalar(.5*(z0+z1))*dy
				if r.y < depth && x > r.x0 && x < r.x1 && z > r.z0 && z < r.z1 {
					depth, color = r.y, r.rgb
				}
			}
			mass := auditCorner(x1, z1) - auditCorner(x0, z1) - auditCorner(x1, z0) + auditCorner(x0, z0)
			sum.AddAssign(color.Scale(scalar(mass)))
		}
	}
	return sum.Multiply(h.Albedo)
}

const auditSites = 48

var auditCases = []string{"single", "partial", "overlap", "layers", "swapped", "dark", "divide", "screen", "lit", "cavity"}

type auditFixture struct {
	f    *areaField
	hits [auditSites]Hit
	want [auditSites]vec
}

func makeAuditFixture(t *testing.T, name string) auditFixture {
	t.Helper()
	var a auditFixture
	white := vec{1, 1, 1}
	if name == "cavity" {
		w, faces := cavity27(t)
		a.f = newAreaField(w, Screen{}, Light{})
		for i := range a.f.Faces {
			a.f.Faces[i].Front, a.f.Faces[i].Back = white, white
		}
		for i := range a.hits {
			a.hits[i] = faces[0][i*len(faces[0])/auditSites+13]
			a.want[i] = a.hits[i].Albedo
		}
		return a
	}
	source := auditAreaPanel{2.5, -2.3, 2.3, -1.95, 1.95, white}
	shutter := auditAreaPanel{1.3, -.9, .24, -1.2, .67, vec{}}
	panels := []auditAreaPanel{source}
	var screen Screen
	switch name {
	case "single":
	case "partial":
		panels = append(panels, shutter)
	case "overlap":
		panels = append(panels, shutter, auditAreaPanel{.85, -.38, .65, -.4, .94, vec{}})
	case "layers", "swapped":
		panels[0].rgb = vec{.95, .25, .07}
		panels = append(panels, auditAreaPanel{1.4, -.45, 1.32, -.7, 1.13, vec{.09, .65, .98}}, shutter)
		if name == "swapped" {
			panels[0].rgb, panels[1].rgb = panels[1].rgb, panels[0].rgb
		}
	case "dark":
		panels = append(panels, auditAreaPanel{1.05, -2.8, 2.8, -2.7, 2.7, vec{}})
	case "divide", "screen", "lit":
		panels[0].z0 = .055
		if name == "screen" {
			screen = Screen{Axis: 2, Width: 10, Low: -1, High: 3}
		}
	default:
		t.Fatal("unknown audit case", name)
	}
	// All probes are genuine intersections on one continuous floor.
	var inst []Instance
	quad := func(u, v, b, c vec) {
		m := &Mesh{Positions: []vec{u, v, b, c}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Albedo: vec{.87, .68, .51}}
		inst = append(inst, placed(m, 0))
	}
	quad(vec{-4, 0, -4}, vec{4, 0, -4}, vec{4, 0, 4}, vec{-4, 0, 4})
	for _, r := range panels {
		quad(vec{r.x0, r.y, r.z0}, vec{r.x1, r.y, r.z0}, vec{r.x1, r.y, r.z1}, vec{r.x0, r.y, r.z1})
	}
	if name == "divide" || name == "lit" {
		quad(vec{-5, -1, 0}, vec{5, -1, 0}, vec{5, 3, 0}, vec{-5, 3, 0})
	}
	w, err := NewScene(inst)
	if err != nil {
		t.Fatal(err)
	}
	a.f = newAreaField(w, screen, Light{})
	for i, r := range panels {
		for k := range 2 {
			face := &a.f.Faces[a.f.Start[i+1]+k]
			if face.N[1] > -.999 {
				t.Fatal("bad donor winding")
			}
			face.Front = r.rgb
		}
	}
	for i := range a.hits {
		x, z := (scalar(i%8)-3.5)*.34, (scalar(i/8)-2.5)*.32
		blocked := name == "divide" || name == "screen"
		if blocked || name == "lit" {
			z = .025 + scalar(i/8)*.02
			if blocked {
				z = -z
			}
		}
		h, ok := w.Trace(vec{x, .2, z}, vec{0, -1, 0}, 1)
		if !ok || h.Instance != 0 || h.Normal[1] < .999 {
			t.Fatal("floor probe", h)
		}
		a.hits[i] = h
		// Any ray to the positive-z panel from the negative side crosses
		// the opaque plane within its bounds. No angular splitting needed.
		if !blocked {
			a.want[i] = auditIntegral(h, panels)
		}
	}
	return a
}

func TestAreaAuditReference(t *testing.T) {
	// Midpoint integration of the original differential form factor for
	// a unit-height square, independent of the slope antiderivative.
	const n = 256
	var sum float64
	for i := range n {
		for j := range n {
			x, z := (float64(i)+.5)*2/n-1, (float64(j)+.5)*2/n-1
			q := 1 + x*x + z*z
			sum += 4 / (n * n * math.Pi * q * q)
		}
	}
	if math.Abs(sum-4*auditCorner(1, 1)) > 1e-5 {
		t.Fatal("corner integral", sum)
	}
	totals := map[string]scalar{}
	for _, name := range auditCases {
		a := makeAuditFixture(t, name)
		for _, x := range a.want {
			if (x == (vec{})) != (name == "divide" || name == "screen" || name == "dark") {
				t.Fatal(name, x)
			}
			totals[name] += luminance(x)
		}
	}
	if !(totals["single"] > totals["partial"] && totals["partial"] > totals["overlap"] && totals["layers"] != totals["swapped"]) {
		t.Fatal(totals)
	}
}

func TestAreaAudit(t *testing.T) {
	names, _, _, _, _ := experiment27(t)
	for _, name := range auditCases {
		a := makeAuditFixture(t, name)
		for _, m := range names {
			a.score(t, m, name)
		}
	}
}

func (a *auditFixture) score(t *testing.T, mode, name string) {
	var base [auditSites]vec
	var ref, estimate, errSum, mae, peak, bound, linear, black scalar
	var maxRGB vec
	var lit int
	for stage, scale := range []vec{{1, 1, 1}, {0, .375, .75}, {}} {
		field := *a.f
		field.Faces = slices.Clone(field.Faces)
		for i := range field.Faces {
			f := &field.Faces[i]
			f.Front, f.Back = f.Front.Multiply(scale), f.Back.Multiply(scale)
			for k := range 3 {
				maxRGB[k] = max(maxRGB[k], f.Front[k], f.Back[k])
			}
		}
		q := newAreaQuery(mode, &field)
		for i, h := range a.hits {
			x, _ := q.Query(h)
			for k, y := range x {
				if !(y >= 0 && y < matrix.FloatMax) {
					t.Fatal(mode, name, "invalid emitted radiance", x)
				}
				switch stage {
				case 0:
					peak = max(peak, y)
					bound = max(bound, y-h.Albedo[k]*maxRGB[k])
				case 1:
					linear = max(linear, matrix.Abs(y-base[i][k]*scale[k]))
				case 2:
					black = max(black, y)
				}
			}
			if stage == 0 {
				base[i] = x
				if x != (vec{}) {
					lit++
				}
				ref += luminance(a.want[i])
				estimate += luminance(x)
				errSum += matrix.Abs(luminance(x) - luminance(a.want[i]))
				mae += difference(x, a.want[i])
			}
		}
	}
	// Keep absolute sums to expose leaks where normalization is undefined.
	t.Logf("AREAAUDIT,%s,%s,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", mode, name, auditSites, lit, ref, estimate, errSum, mae/auditSites, peak, bound, linear, black)
}
