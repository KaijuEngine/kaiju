package style

import "testing"

func TestNESCapabilityConditions(t *testing.T) {
	c := ParseCondition("media", `all and (-webkit-min-device-pixel-ratio:0) and (min-resolution:0.001dpcm)`)
	if !c.Matches(ConditionContext{DPR: 1, WebKit: true}) {
		t.Fatal("declared WebKit DPR/resolution condition must match")
	}
	if c.Matches(ConditionContext{DPR: 1}) {
		t.Fatal("inactive vendor condition matched")
	}
	if (ParseCondition("supports", `(-moz-appearance:meterbar)`)).Matches(ConditionContext{}) {
		t.Fatal("unknown property map is not support")
	}
}

func TestNESMaxWidthBoundary(t *testing.T) {
	c := ParseCondition("media", "screen and (max-width:768px)")
	for _, w := range []float64{767, 768, 769, 768} {
		if got := c.Matches(ConditionContext{Width: w, MediaType: "screen", DPR: 2}); got != (w <= 768) {
			t.Fatalf("width %v matches=%v", w, got)
		}
	}
}

func TestViewportMediaLengths(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  bool
	}{
		{"(max-width:43.75em)", true},
		{"(min-width:43.76rem)", false},
		{"(height:6.25in)", true},
		{"(min-height:85vw)", true},
		{"(max-height:99vh)", false},
		{"(min-width:0)", true},
		{"(width:700)", false},
		{"(min-width:1%)", false},
		{"(min-width:1s)", false},
	} {
		if got := ParseCondition("media", tc.query).Matches(ConditionContext{Width: 700, Height: 600}); got != tc.want {
			t.Errorf("%s matches = %t, want %t", tc.query, got, tc.want)
		}
	}
}

func TestNESAtRuleKinds(t *testing.T) {
	s := StyleSheet{}
	s.Add(`@media screen and (max-width:768px){.a{color:red}@supports (-moz-appearance:meterbar){.b{color:blue}}.c{color:green}}@keyframes blink{0%,100%{opacity:1}50%{opacity:0}}@unknown foo{.bad{color:pink}}.plain{color:black}`, OriginAuthor, "")
	if len(s.Groups) != 4 {
		t.Fatalf("normal groups=%d, want 4; keyframes/unknown must not become selectors: %#v", len(s.Groups), s.Groups)
	}
	for i, want := range []int{1, 2, 1, 0} {
		if len(s.Groups[i].Conditions) != want {
			t.Fatalf("group %d conditions=%#v", i, s.Groups[i].Conditions)
		}
	}
	if s.Groups[1].Conditions[1].Kind != "supports" {
		t.Fatal("supports confused with media")
	}
	if len(s.Keyframes) != 1 || s.Keyframes[0].Name != "blink" || len(s.Keyframes[0].Frames) != 2 {
		t.Fatalf("timelines=%#v", s.Keyframes)
	}
	if got := s.Keyframes[0].Frames[0].Offsets; len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("offsets=%v", got)
	}
}

func TestMediaTypeNegatesWholeQuery(t *testing.T) {
	c := ParseCondition("media", "not screen and (min-width:600px), print")
	if !c.Matches(ConditionContext{MediaType: "screen", Width: 599}) || c.Matches(ConditionContext{MediaType: "screen", Width: 600}) {
		t.Fatal(c)
	}
}
