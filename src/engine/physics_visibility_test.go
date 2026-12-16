package engine

import (
	"kaijuengine.com/box3d"
	"kaijuengine.com/engine/visibility"
	"kaijuengine.com/matrix"
	"testing"
)

func TestStageVisibility3D(t *testing.T) {
	var p StagePhysics
	var scratch box3d.RayCastScratch
	v := visibility.View3D{Direction: matrix.Vec3{1, 0, 0}, Up: matrix.Vec3Up(), Range: 10, HorizontalFOV: 90, VerticalFOV: 60}
	target := matrix.Vec3{7, 0, 0}
	var grid [9]matrix.Vec3
	if p.TestVisibility3D(&scratch, v, target) || p.QueryVisibility3D(&scratch, v, 3, 3, grid[:]) != -1 {
		t.Fatal("inactive world")
	}
	p.Start()
	defer p.Destroy()
	obj := NewEntity(nil)
	obj.Transform.SetPosition(matrix.Vec3{4, 0, 0})
	bd := box3d.DefaultBodyDef()
	bd.Type = box3d.KinematicBody
	body := p.AddEntity(obj, bd)
	sd := box3d.DefaultShapeDef()
	sd.Filter.CategoryBits = 4
	box3d.CreateSphereShape(body.Body, &sd, &box3d.Sphere{Radius: 1})
	if got := testing.AllocsPerRun(1000, func() {
		if p.TestVisibility3D(&scratch, v, target) {
			t.Fatal("occluded")
		}
		if p.QueryVisibility3D(&scratch, v, 3, 3, grid[:]) != 9 || matrix.Abs(grid[4][0]-3) > .0001 {
			t.Fatalf("grid %v", grid)
		}
	}); got != 0 {
		t.Fatalf("%v allocations per point + grid", got)
	}
	v.Mask = 2
	if !p.TestVisibility3D(&scratch, v, target) {
		t.Fatal("mask")
	}
	v.Mask = 4
	obj.Transform.SetPosition(matrix.Vec3{4, 3, 0})
	p.Update(0)
	if !p.TestVisibility3D(&scratch, v, target) || p.TestVisibility3D(&scratch, v, matrix.Vec3{0, 2, 0}) {
		t.Fatal("updated transform or FOV")
	}
}

func BenchmarkStageVisibility3D(b *testing.B) {
	var p StagePhysics
	p.Start()
	defer p.Destroy()
	var scratch box3d.RayCastScratch
	v := visibility.View3D{Direction: matrix.Vec3{1, 0, 0}, Up: matrix.Vec3Up(), Range: 10, HorizontalFOV: 90, VerticalFOV: 60}
	var grid [32 * 16]matrix.Vec3
	bd := box3d.DefaultBodyDef()
	bd.Position = box3d.Pos{X: 5}
	body := box3d.CreateBody(p.World(), &bd)
	sd := box3d.DefaultShapeDef()
	box3d.CreateSphereShape(body, &sd, &box3d.Sphere{Radius: 2})
	b.ReportAllocs()
	for b.Loop() {
		p.QueryVisibility3D(&scratch, v, 32, 16, grid[:])
	}
}
