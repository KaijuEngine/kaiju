package content_previews

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"slices"

	"golang.org/x/image/draw"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

// Evaluate the saved layers, independent of the live Terrain tab or any
// published Stage. Skipping foliage scattering keeps the cost tied to the mesh.
func renderTerrainThumbnail(root *os.Root, path string) ([]byte, error) {
	doc, err := terrain.ReadDocument(root, path)
	if err != nil {
		return nil, err
	}
	mesh, err := terrain.Evaluate(doc)
	if err != nil {
		return nil, err
	}
	if len(mesh.Indices) == 0 {
		return nil, errors.New("empty terrain")
	}

	// Rotate the private mesh into the rasterizer's XZ plane. The nearest
	// surface along the viewing direction wins, including on vertical cliffs.
	eye := matrix.Vec3{.32, .55, 1}.Normal()
	right := matrix.Vec3Up().Cross(eye).Normal()
	down := right.Cross(eye)
	light := matrix.Vec3{-.5, .8, .32}.Normal()
	if len(mesh.Normals) != len(mesh.Positions) {
		mesh.RecalculateNormals()
	}
	if len(mesh.Colors) == 0 {
		mesh.Colors = make([]matrix.Color, len(mesh.Positions))
		for i := range mesh.Colors {
			mesh.Colors[i] = matrix.Color{.46, .52, .59, 1}
		}
	}
	for i, v := range mesh.Positions {
		mesh.Positions[i] = matrix.Vec3{v.Dot(right), v.Dot(eye), v.Dot(down)}
		shade := .38 + .75*max(0, mesh.Normals[i].Dot(light))
		for channel := range 3 {
			intensity := matrix.Float(mesh.Colors[i][channel]) * shade
			mesh.Colors[i][channel] = float32(matrix.Sqrt(matrix.Clamp(intensity, 0, 1)))
		}
	}
	lo, hi := terrainFrame(mesh.Positions)
	const size = 192
	full := image.NewNRGBA(image.Rect(0, 0, 2*size, 2*size))
	var tri terrainvt.Triangle
	terrainvt.RasterizeIndexed(len(mesh.Indices)/3, func(i int) *terrainvt.Triangle {
		for corner, index := range mesh.Indices[i*3 : i*3+3] {
			tri.P[corner], tri.Color[corner] = mesh.Positions[index], mesh.Colors[index]
		}
		// Thin sheets, open caves and imported meshes may face either way.
		if tri.P[1].Subtract(tri.P[0]).Cross(tri.P[2].Subtract(tri.P[0])).Y() < 0 {
			tri.P[1], tri.P[2] = tri.P[2], tri.P[1]
			tri.Color[1], tri.Color[2] = tri.Color[2], tri.Color[1]
		}
		return &tri
	}, lo, hi, full)

	// The rasterizer encodes depth in alpha and reserves zero for empty
	// pixels. Composite onto the dark tile before downsampling the silhouette.
	for i := 0; i < len(full.Pix); i += 4 {
		if full.Pix[i+3] == 0 {
			full.Pix[i], full.Pix[i+1], full.Pix[i+2] = 26, 31, 38
		}
		full.Pix[i+3] = 255
	}
	thumb := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.BiLinear.Scale(thumb, thumb.Bounds(), full, full.Bounds(), draw.Src, nil)
	var data bytes.Buffer
	err = png.Encode(&data, thumb)
	return data.Bytes(), err
}

func terrainFrame(points []matrix.Vec3) (matrix.Vec3, matrix.Vec3) {
	lo, hi := points[0], points[0]
	for _, p := range points[1:] {
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	center := lo.Add(hi).Scale(.5)
	width := max(hi.X()-lo.X(), hi.Z()-lo.Z())
	// Sparse, distant scenery such as a sky plane can shrink the terrain to
	// a few pixels. Only tighten the frame for extreme outliers. Sample a
	// bounded number of vertices regardless of the size of the source mesh.
	if len(points) >= 256 {
		const samples = 4096
		step := (len(points) + samples - 1) / samples
		x, z := make([]matrix.Float, 0, samples), make([]matrix.Float, 0, samples)
		for i := 0; i < len(points); i += step {
			x, z = append(x, points[i].X()), append(z, points[i].Z())
		}
		slices.Sort(x)
		slices.Sort(z)
		q, r := len(x)/4, len(x)*3/4
		spread := max(x[r]-x[q], z[r]-z[q])
		if spread > 0 && width > 5*spread {
			width = 2.5 * spread
			center[0], center[2] = (x[q]+x[r])*.5, (z[q]+z[r])*.5
		}
	}
	half := width * .55
	depth := max(half, hi.Y()-lo.Y())
	extent := matrix.Vec3{half, depth, half}
	return center.Subtract(extent), center.Add(extent)
}
