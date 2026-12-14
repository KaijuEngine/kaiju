package lighting

import (
	"encoding/binary"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestCubeBake(t *testing.T) {
	const cube = "TITLE \"Identity\"\nLUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1 #white\n"
	encoded, err := BakeCube(strings.NewReader(cube))
	if err != nil {
		t.Fatal(err)
	}
	var raw [CubeBytes]byte
	if err = DecodeCube(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	for i := range CubeBytes / 4 {
		x := binary.LittleEndian.Uint32(raw[i*4:])
		coord := i
		for range 3 {
			want := matrix.Float(coord%CubeEdge) / (CubeEdge - 1)
			if matrix.Abs(matrix.Float(x&1023)/1023-want) > .0005 {
				t.Fatal("resampling or channel order", i, x)
			}
			x >>= 10
			coord /= CubeEdge
		}
	}
	for _, bad := range []string{"", cube + "1 1 1", cube + "DOMAIN_MAX 1 0 1", strings.Replace(cube, "0 0 1", "0 0 NaN", 1), "LUT_3D_SIZE 256", "LUT_3D_SIZE 3\n0 0 0"} {
		if _, err := BakeCube(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted invalid LUT %q", bad)
		}
	}
	p := PostPreset("balanced")
	p.LUT = encoded[:10]
	if p.Validate() == nil {
		t.Fatal("accepted truncated data")
	}
	p.LUT = encoded
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Volumes[0].Saturation = -1
	if p.Validate() == nil {
		t.Fatal("accepted negative saturation")
	}
}
