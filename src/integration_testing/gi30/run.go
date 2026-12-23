// Package gi30 hosts transient Vulkan integration tests, shared by the native
// desktop window and Android Activity. There are no saved project assets.
package gi30

import (
	"errors"
	"fmt"
	"kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"kaijuengine.com/rendering/gi/trace"
	"os"
	"time"
)

type Pose struct {
	Scene, Mode          int
	Distance, Phase, Yaw matrix.Float
	Reset                bool
}
type Draw func(Pose) ([]uint32, error)

func Run(w, h int, galleryPath string, run func(Draw) error) error {
	return RunWithPolicy(w, h, galleryPath, trace.Policy{}, run)
}

// RunWithPolicy preserves the exact fixture across hardware comparisons.
func RunWithPolicy(w, h int, galleryPath string, policy trace.Policy, run func(Draw) error) error {
	if run == nil {
		return errors.New("missing GI30 driver")
	}
	start := time.Now()
	gallery, err := Gallery(galleryPath)
	if err != nil {
		return err
	}
	room := gi29.NewScene()
	city := NewCity(32)
	capTris := max(len(gallery), city.Stats().Triangles)
	fmt.Fprintf(os.Stderr, "GI30 gallery=%d import=%v buffers=%d city=%+v\n", len(gallery), time.Since(start), trace.Bytes(w, h, capTris), city.Stats())
	return trace.Execute(w, h, capTris, policy, func(render trace.Render) error {
		return run(func(p Pose) ([]uint32, error) {
			var cam raster.Camera
			var triangles []gi.Triangle
			var l gi.Lighting
			var opt trace.Options
			switch p.Scene {
			case 0:
				triangles = gallery
				l, cam = GalleryPose(p.Distance, p.Phase, p.Yaw)
			case 1:
				q := gi29.Start()
				q.Yaw = p.Yaw
				q.Phase = p.Phase
				room.Set(q)
				triangles, l = room.Triangles, room.Lights
				cam.Eye, cam.Target = q.Camera()
				cam.FovY = gi29.FovY
				cam.Eye = cam.Eye.Add(cam.Target.Subtract(cam.Eye).Normal().Scale(p.Distance))
			case 2, 3:
				movers := 32
				if p.Scene == 3 {
					movers = 1
				}
				triangles, l, cam = city.Frame(p.Distance, p.Phase, movers)
				opt.TwoSided = true
				opt.Range = 6
				v := cam.Target.Subtract(cam.Eye)
				angle := matrix.Deg2Rad(p.Yaw)
				sn, cs := matrix.Sin(angle), matrix.Cos(angle)
				cam.Target = cam.Eye.Add(matrix.Vec3{v[0]*cs - v[2]*sn, v[1], v[2]*cs + v[0]*sn})
			default:
				return nil, errors.New("invalid scene")
			}
			return render(cam, triangles, l, p.Mode, p.Reset, opt)
		})
	})
}
