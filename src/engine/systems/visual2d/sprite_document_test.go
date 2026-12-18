package visual2d

import (
	"bytes"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

const spriteFixture = `{
    "ContentID":"sheet","kind":"sprite","version":1,
    "pixelsPerUnit":16,"texture":"face",
    "regions":[{"id":"idle","name":"Idle","source":[16,8,32,16],"size":[64,48],"trim":[8,4],"pivot":[32,28]}]
}`

func TestSpriteDocumentRoundTrip(t *testing.T) {
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	size := matrix.Vec2i{128, 64}
	raw, err := d.RuntimeBytes(size)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := DecodeSprite(raw, "sheet")
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := saved.Region("idle"); !ok || r != d.Regions[0] {
		t.Fatal(r)
	}
	if _, ok := saved.Region("Idle"); ok {
		t.Fatal("used name as ID")
	}
	if again, err := saved.RuntimeBytes(size); err != nil || !bytes.Equal(raw, again) {
		t.Fatal(err, string(again))
	}
	if _, err := saved.RuntimeBytes(matrix.Vec2i{50, 48}); err == nil {
		t.Fatal("logical trim exceeds texture")
	}
}

func TestSpriteDocumentRejectsInvalid(t *testing.T) {
	if _, err := DecodeSprite([]byte(spriteFixture), "wrong"); err == nil {
		t.Fatal("accepted mismatched Content ID")
	}
	for _, replace := range [][2]string{
		{`"version":1`, `"version":2`}, {`"kind":"sprite"`, `"kind":"rig"`},
		{`"texture":"face"`, `"texture":"Content/face.png"`},
		{`"pixelsPerUnit":16`, `"pixelsPerUnit":0`}, {`"id":"idle"`, `"id":""`},
		{`"source":[16,8,32,16]`, `"source":[-1,8,32,16]`},
		{`"trim":[8,4]`, `"trim":[18,4]`}, {`"name":"Idle"`, `"name":" "`},
		{`"id":"idle"`, `"extra":1,"id":"idle"`},
	} {
		raw := strings.Replace(spriteFixture, replace[0], replace[1], 1)
		if _, err := DecodeSprite([]byte(raw), "sheet"); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	d, err := DecodeSprite([]byte(spriteFixture), "sheet")
	if err != nil {
		t.Fatal(err)
	}
	d.Regions = append(d.Regions, d.Regions[0])
	if err := d.Validate(matrix.Vec2i{128, 64}); err == nil {
		t.Fatal("duplicate ID")
	}
}
