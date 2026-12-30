// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"log/slog"
	"os"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/virtual_geometry"
)

func init() {
	tests["material_stability"] = materialStability
}

// #985. One static mesh and its cooked material are sufficient. Compare
// frames on the same device, since edge coverage varies across drivers.
func materialStability(host *engine.Host) {
	const root = "docs/examples/velvet/Content/"
	raw, err := os.ReadFile(root + "Looks/Nocturne.material")
	if err != nil {
		panic(err)
	}
	var data rendering.MaterialData
	if err := json.Unmarshal(raw, &data); err != nil {
		panic(err)
	}
	mat, err := host.MaterialCache().InstallProgram(data)
	if err != nil {
		panic(err)
	}
	instance, err := mat.NewInstance()
	if err != nil {
		panic(err)
	}
	raw, err = os.ReadFile(root + "models/Nocturne.glb")
	if err != nil {
		panic(err)
	}
	set, err := kaiju_mesh.DeserializeSet(raw)
	if err != nil {
		panic(err)
	}
	var mesh *rendering.Mesh
	for _, m := range set.Meshes {
		if m.Name == "mesh.glb/Gallery" {
			h, err := virtual_geometry.Build(m.Verts, m.Indexes, nil)
			if err != nil {
				panic(err)
			}
			mesh = host.MeshCache().MeshWithGeometry(m.Name, m.Verts, m.Indexes, h)
			break
		}
	}
	if mesh == nil {
		panic("Gallery mesh missing")
	}
	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{1.2, 5.6, 13}, matrix.Vec3{-.75, .9, 0})
	entity := engine.NewEntity(host.WorkGroup())
	entity.OnDestroy.Add(instance.Destroy)
	host.Drawings.AddDrawing(rendering.Drawing{Material: mat.CreateInstance(nil), Mesh: mesh,
		ShaderData: instance, Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary})
	view, _ := host.RenderViews.Default()
	const samples = 180
	for phase, mode := range []rendering.GeometryViewMode{rendering.GeometryShaded, rendering.GeometryOriginal} {
		// Allow the original mesh to upload and settle before comparing.
		start := phase * (samples + 10)
		host.RunAfterFrames(start+1, func() { view.SetGeometryView(mode) })
		var reference *image.RGBA
		for i := range samples {
			host.RunAfterFrames(start+10+i, func() {
				img, err := captureScreenshotImage(host)
				if err != nil {
					panic(err)
				}
				if i == 0 {
					if bytes.Equal(img.Pix[4:], img.Pix[:len(img.Pix)-4]) {
						panic("empty material stability frame")
					}
					reference = img
				} else if !bytes.Equal(img.Pix, reference.Pix) {
					for path, frame := range map[string]*image.RGBA{"material_reference.png": reference, "material_changed.png": img} {
						if err := writeScreenshotImage(frame, path); err != nil {
							slog.Error("Saving material stability capture", "error", err)
						}
					}
					panic(fmt.Sprintf("%s changed at sample %d", mode.String(), i))
				}
				if i == samples-1 {
					slog.Info("Stable material", "mode", mode.String(), "frames", samples)
					if mode == rendering.GeometryOriginal {
						os.Exit(0)
					}
				}
			})
		}
	}
}
