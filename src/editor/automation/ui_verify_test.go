package automation

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/platform/hid"
)

func verificationCase() StudioScenario {
	return StudioScenario{Name: "Small", View: StudioView{Width: 320, Height: 180, DPR: 1.5}}
}

func TestUIStudioVerifyGuards(t *testing.T) {
	base := verificationCase()
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*StudioScenario){
		func(s *StudioScenario) { s.Name = " " },
		func(s *StudioScenario) { s.View.Seconds = math.Inf(1) },
		func(s *StudioScenario) { s.View.Width = 319 },
		func(s *StudioScenario) { s.Safe.Bottom = 180 },
		func(s *StudioScenario) { s.Tolerance = math.NaN() },
		func(s *StudioScenario) { s.Inputs = make([]StudioInput, StudioRecordingLimit+1) },
		func(s *StudioScenario) { s.Inputs = []StudioInput{{Delta: .3}} },
		func(s *StudioScenario) { s.Inputs = []StudioInput{{Navigate: "paste"}} },
		func(s *StudioScenario) { s.Inputs = []StudioInput{{Keys: []int{hid.KeyboardKeyRightCtrl}}} },
		func(s *StudioScenario) { s.Inputs = []StudioInput{{Releases: []int{hid.KeyboardKeyLeftMeta}}} },
		func(s *StudioScenario) { s.Steps = []StudioStep{{Op: "click"}} },
		func(s *StudioScenario) { s.Steps = []StudioStep{{Op: "Tab"}}; s.Inputs = []StudioInput{{}} },
		func(s *StudioScenario) {
			s.Requirements = []StudioRequirement{{Kind: "visible", Path: "root", Property: "bad"}}
		},
		func(s *StudioScenario) {
			s.Requirements = []StudioRequirement{{Kind: "metric", Path: "root", Property: "x"}}
		},
		func(s *StudioScenario) {
			s.Requirements = []StudioRequirement{{Kind: "inside", Path: "root", Other: "root"}}
		},
		func(s *StudioScenario) {
			s.Requirements = []StudioRequirement{{Kind: "performance", Property: "frameMs", Max: new(-1.0)}}
		},
	} {
		test := base
		change(&test)
		if err := test.Validate(); err == nil {
			t.Fatalf("accepted %#v", test)
		}
	}
}

func TestUIStudioVerifyRequirements(t *testing.T) {
	m := func(x float64) Args {
		return Args{"rect": Args{"x": x, "y": 20.0, "width": 60.0, "height": 30.0}, "styles": Args{"opacity": "1"}, "hit": true, "opacity": 1.0, "control": true, "named": true, "active": true, "reachable": true}
	}
	report := StudioReport{Metrics: Args{"buy": m(24), "other": m(84)}, Actions: []string{"purchase  /  buy"}, Focus: "buy", Profile: StudioProfile{Frames: 8, FrameMs: 16}}
	s := verificationCase()
	s.Safe.Left = 4
	s.Requirements = []StudioRequirement{
		{Kind: "accessible"}, {Kind: "visible", Path: "buy"}, {Kind: "focus", Path: "buy"}, {Kind: "hit", Path: "buy"}, {Kind: "reachable", Path: "buy"},
		{Kind: "safe", Path: "buy", Min: new(20.0)}, {Kind: "separate", Path: "buy", Other: "other"}, {Kind: "absent", Path: "hidden"},
		{Kind: "metric", Path: "buy", Property: "width", Min: new(60.0), Max: new(60.0)},
		{Kind: "action", Path: "buy", Value: "purchase"}, {Kind: "style", Path: "buy", Property: "opacity", Value: "1"}, {Kind: "performance", Property: "frameMs", Max: new(16.0)},
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	report.evaluate(s)
	if !report.Passed || len(report.Warnings) != 0 {
		t.Fatal(report.Failures, report.Warnings)
	}
	s.Safe.Left = 5
	report.Metrics["buy"].(Args)["named"] = false
	report.Metrics["other"] = m(83.9)
	report.Actions = []string{"purchase  /  other"}
	report.Profile.FrameMs = 16.01
	s.Requirements = append(s.Requirements, StudioRequirement{Kind: "inside", Path: "other", Other: "buy"}, StudioRequirement{Kind: "visible", Path: "unknown"})
	report.evaluate(s)
	if report.Passed || len(report.Failures) != 7 || len(report.Warnings) != 1 {
		t.Fatal(report.Failures, report.Warnings)
	}
}

func TestUIStudioVerifyImage(t *testing.T) {
	encode := func(width int, rgba color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, width, 1))
		img.SetNRGBA(0, 0, rgba)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	a := encode(2, color.NRGBA{A: 255})
	b := encode(2, color.NRGBA{R: 255, A: 255})
	if _, r, n, err := CompareStudioPNGs(a, a); err != nil || r != 0 || n != 0 {
		t.Fatal(r, n, err)
	}
	diff, r, n, err := CompareStudioPNGs(a, b)
	if err != nil || math.Abs(r-1/math.Sqrt(8)) > 1e-8 || n != 1 {
		t.Fatal(r, n, err)
	}
	img, err := png.Decode(bytes.NewReader(diff))
	if err != nil || img.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatal(err)
	}
	if _, _, _, err = CompareStudioPNGs(a, encode(1, color.NRGBA{})); err == nil {
		t.Fatal("mismatched images compared")
	}
	if _, _, _, err = CompareStudioPNGs(nil, a); err == nil {
		t.Fatal("missing reference compared")
	}
}

func TestUIStudioVerifyVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	root, _ := contentProject(t)
	c, err := kui.Compile(`<kui version="1"><action name="buy"/><style>
	body {margin:0} button{display:block;width:120px;height:50px;background-color:#124568}
	</style><body key="root"><button key="buy" onclick="buy">Buy</button></body></kui>`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := verificationCase()
	s.Steps = []StudioStep{{Op: "Tab"}, {Op: "Enter"}}
	s.Requirements = []StudioRequirement{
		{Kind: "action", Value: "buy", Path: "root/buy"},
		{Kind: "focus", Path: "root/buy"},
		{Kind: "visible", Path: "root/buy"},
		{Kind: "reachable", Path: "root/buy"},
		{Kind: "hit", Path: "root/buy"},
		{Kind: "accessible"},
	}
	run := func(reference []byte) StudioReport {
		r, err := RunStudioScenario(t.Context(), root, c.HTML, c.Actions, s, reference)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Passed || !r.Simulated || len(r.PNG) == 0 || r.Profile.Frames != 4 || r.Profile.FrameMs <= 0 || r.Profile.AllocBytes <= 0 || !slices.Equal(r.Actions, []string{"buy  /  root/buy"}) {
			t.Fatal(r.Failures, r.Warnings, r.Profile, r.Focus, r.Actions)
		}
		return r
	}
	first := run(nil)
	s.Inputs, err = s.sequence()
	if err != nil {
		t.Fatal(err)
	}
	s.Steps = nil
	second := run(first.PNG)
	if !second.Compared || second.RMS != 0 || second.ChangedPixels != 0 || len(second.Diff) == 0 {
		t.Fatal(second.RMS, second.ChangedPixels)
	}
}
