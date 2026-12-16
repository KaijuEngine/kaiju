package box3d

import "testing"

func TestRayCastScratchCompound(t *testing.T) {
	compound := CreateCompound(&CompoundDef{Spheres: []CompoundSphereDef{
		{Sphere: Sphere{Center: Vec3{X: 5}, Radius: 1}, Material: cwMakeMaterial(.5, 17)},
		{Sphere: Sphere{Center: Vec3{X: 9}, Radius: 1}, Material: cwMakeMaterial(.5, 21)},
	}})
	defer DestroyCompound(compound)
	def := DefaultWorldDef()
	w := CreateWorld(&def)
	defer DestroyWorld(w)
	bd := DefaultBodyDef()
	body := CreateBody(w, &bd)
	sd := DefaultShapeDef()
	id := CreateBakedCompoundShape(body, &sd, compound)
	var scratch RayCastScratch
	filter := DefaultQueryFilter()
	if got := testing.AllocsPerRun(1000, func() {
		hit := scratch.CastRayClosest(w, Pos{}, Vec3{X: 16}, filter)
		if !hit.Hit || hit.ShapeId != id || hit.UserMaterialId != 17 || hit.Fraction != .25 {
			t.Fatal(hit)
		}
		if scratch.CastRayClosest(w, Pos{}, Vec3{X: 16, Y: 16}, filter).Hit {
			t.Fatal("stale hit")
		}
	}); got != 0 {
		t.Fatalf("allocations per hit/miss pair: %v", got)
	}
}
