// Copyright (c) 2015-present Brent Farris. MIT License.
package incident

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestShareDonors(t *testing.T) {
	f := field(t, facing(), 64)
	light := []Point{{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}}
	exact := slices.Clone(sample(t, f, light, true))
	original := f.Bytes()
	if err := f.ShareDonors(.15); err != nil {
		t.Fatal(err)
	}
	if f.Donors() == 0 || f.Bytes() <= original {
		t.Fatal("missing charged cache")
	}
	sample(t, f, light, true)
	if residual := f.DonorError(); !(residual >= 0 && residual <= .15) {
		t.Fatal(residual)
	}
	sample(t, f, light, false)
	dark(t, sample(t, f, nil, true))
	if err := f.ShareDonors(-1); err == nil {
		t.Fatal("accepted invalid size")
	}
	if err := f.ShareDonors(0); err != nil {
		t.Fatal(err)
	}
	if f.Bytes() != original || f.Donors() != 0 || !slices.Equal(sample(t, f, light, true), exact) {
		t.Fatal("failed to restore exact path")
	}
}
