package meshgi

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// Demo places the existing static gallery and its unplaced props in a
// reproducible benchmark shot. Only the instance transforms are authored here.
func Demo(path string) (*Scene, Camera, Light, Config, error) {
	cfg := DefaultConfig()
	cam := Camera{Eye: vec{0, 1.65, 4.9}, Target: vec{0, .35, -1.5}, Up: vec{0, 1, 0}, FovY: 55, Aspect: 16.0 / 9}
	light := Light{Position: vec{-.8, 2.3, 1.1}, Power: vec{16, 14, 12}}
	input, err := LoadGLB(path)
	if err != nil {
		return nil, cam, light, cfg, err
	}
	byName := make(map[string]*Mesh)
	for _, i := range input {
		byName[i.Mesh.Name] = i.Mesh
	}
	var items []Instance
	place := func(name string, x, z scalar) {
		m := matrix.Mat4Identity()
		m.Translate(vec{x, 0, z})
		items = append(items, Instance{Mesh: byName[name], Transform: m})
	}
	if byName["Gallery"] == nil || byName["Marble"] == nil {
		return nil, cam, light, cfg, fmt.Errorf("expected Nocturne gallery meshes")
	}
	place("Gallery", 0, 0)
	place("Marble", 0, 0)
	for i, x := range []scalar{-2.5, 0, 2.5} {
		place("Plinth", x, -1.4)
		place([]string{"Opal", "Ruby", "Key"}[i], x, -1.4)
	}
	place("Palm", -3.6, -2.5)
	place("Palm", 3.6, -2.5)
	place("Sentry", 1.55, -.2)
	place("Bullion", -1.3, -3.8)
	place("Velvet", -2.55, .6)
	place("Velvet", 2.55, .6)
	scene, err := NewScene(items)
	return scene, cam, light, cfg, err
}
