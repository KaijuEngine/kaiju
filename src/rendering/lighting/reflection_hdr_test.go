package lighting

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

const hdrHeader = "#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n"

func reflectionValues(t *testing.T, content string) []matrix.Vec3 {
	t.Helper()
	baked, err := BakeHDR(strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	var raw [ReflectionWords * 4]byte
	if err = DecodeReflection(baked, &raw); err != nil {
		t.Fatal(err)
	}
	out := make([]matrix.Vec3, 189)
	for i := range out {
		word := binary.LittleEndian.Uint32(raw[i*4:])
		for j := range 3 {
			out[i][j] = matrix.Float(math.Ldexp(float64((word>>(9*j))&511), int(word>>27)-24))
		}
	}
	return out
}

func TestReflectionHDR(t *testing.T) {
	// 8x1 compressed row with a mixture of literal and repeated channels.
	data := []byte{2, 2, 0, 8, 136, 128, 8, 64, 64, 64, 64, 64, 64, 64, 64, 136, 32, 136, 131}
	flat := reflectionValues(t, hdrHeader+"-Y 1 +X 1\n"+string([]byte{128, 64, 32, 131}))
	rle := reflectionValues(t, hdrHeader+"-Y 1 +X 8\n"+string(data))
	for i, v := range flat {
		if v != (matrix.Vec3{4, 2, 1}) || rle[i] != v {
			t.Fatalf("level texel %d lost HDR energy: %v %v", i, v, rle[i])
		}
	}
	// Red overhead, blue below. All folded corners must agree with -Y.
	b := bytes.NewBufferString(hdrHeader + "-Y 2 +X 1\n")
	b.Write([]byte{128, 0, 0, 129, 0, 0, 128, 129})
	v := reflectionValues(t, b.String())
	if v[176][0] < .99 || v[164][2] < .99 || v[164] != v[188] || matrix.Abs(v[174][0]-.5) > .01 {
		t.Fatalf("incorrect cosine convolution or orientation: up %v down %v side %v", v[176], v[164], v[174])
	}
}

func TestReflectionErrors(t *testing.T) {
	for _, row := range []string{"-Y -1 +X 1\n", "-Y 1 +X 18000\n", "-Y 1 +X 8\n\x02\x02\x00\x08\x00", "-Y 1 +X 8\n\x02\x02\x00\x08\x89\x00", "-Y 1 +X 1\n\x00"} {
		if _, err := BakeHDR(strings.NewReader(hdrHeader + row)); err == nil {
			t.Fatalf("accepted malformed image %q", row)
		}
	}
	r := ReflectionPreset("ultra")
	if !r.Enabled || r.Validate() != nil {
		t.Fatal("bad ultra preset")
	}
	r.Probes[1].Radius = matrix.NaN()
	if r.Validate() == nil {
		t.Fatal("accepted NaN probe")
	}
	r.Probes[1].Radius = 1
	r.Map = "truncated"
	if r.Validate() == nil {
		t.Fatal("accepted bad reflection map")
	}
}
