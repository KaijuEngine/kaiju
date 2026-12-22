package display

import (
	"image"
	"testing"
)

func TestSizing(t *testing.T) {
	c, err := (Settings{Aspect: "16:9", Locked: true}).Parse()
	if err != nil {
		t.Fatal(err)
	}
	defaults := Size{1280, 720}
	for _, test := range []struct{ work, request, want Size }{
		{Size{2000, 1200}, Size{}, Size{1600, 900}},
		{Size{2000, 1200}, Size{1280, 0}, defaults},
		{Size{2000, 1200}, Size{0, 720}, defaults},
		{Size{1000, 540}, Size{1920, 1080}, Size{960, 540}},
	} {
		if got := c.Launch(test.work, test.request, defaults); got != test.want {
			t.Errorf("launch %+v got %v", test, got)
		}
	}
	if got := c.Area(Size{2560, 1080}); got != image.Rect(320, 0, 2240, 1080) {
		t.Fatal(got)
	}
	if got := c.Area(Size{1280, 1024}); got != image.Rect(0, 152, 1280, 872) {
		t.Fatal(got)
	}
	if got := Fit(Size{1920, 1080}, Size{2560, 1080}); got != (Size{1920, 810}) {
		t.Fatal(got)
	}
	if got := Fit(Size{1919, 1079}, c.Aspect); got != (Size{1918, 1079}) {
		t.Fatal(got)
	}
}

func TestRestrictions(t *testing.T) {
	c, err := (Settings{Aspect: "16:9", Locked: true, Restricted: true, Startup: "1920x1080", Resolutions: "1280x720, 1600x900,1920x1080"}).Parse()
	if err != nil {
		t.Fatal(err)
	}
	if c.Allows(Size{1440, 810}) || c.Compatible(Size{1280, 1024}) {
		t.Fatal("invalid choices accepted")
	}
	if got := c.Launch(Size{1700, 920}, Size{}, Size{}); got != (Size{1600, 900}) {
		t.Fatal(got)
	}
	if got := c.Launch(Size{960, 550}, Size{}, Size{}); got != (Size{960, 540}) {
		t.Fatal(got)
	}
	for _, s := range []Settings{{Locked: true}, {Restricted: true}, {Aspect: "16:0"}, {Aspect: "16:9", Locked: true, Startup: "800x600"}, {Resolutions: "1920x1080,bad"}, {Startup: "40000x9999999999999999999999"}} {
		if _, err := s.Parse(); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestPortrait(t *testing.T) {
	p, err := Presets("Tablet=4:3, Phone=9:20")
	if err != nil {
		t.Fatal(err)
	}
	w, h := Preview(p[1].Ratio, 1280, 720)
	if w != 576 || h != 1280 {
		t.Fatal(w, h)
	}
	if _, err := Presets("Phone=4:3,phone=1:1"); err == nil {
		t.Fatal("duplicate")
	}
}
