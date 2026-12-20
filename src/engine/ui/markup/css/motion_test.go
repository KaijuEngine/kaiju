package css

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func motionDocument(t testing.TB, html, css string) *document.Document {
	t.Helper()
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	d := document.DocumentFromHTMLString(man, html, nil, nil)
	var s style.StyleSheet
	s.Add(css, style.OriginAuthor, "motion-test")
	d.SetupStyle(s, man.Host, Stylizer{})
	for _, e := range d.Elements {
		if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) > 0 {
			t.Fatal(errs)
		}
	}
	return d
}

func closeMotion[T ~float32 | ~float64](t *testing.T, got T, want float32) {
	t.Helper()
	if math.Abs(float64(got)-float64(want)) > .002 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func TestMotionSparseSeekAndCompetingEffects(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box { opacity:.2; animation: swell 2s linear 1s 2 alternate both; }
 @keyframes swell { 50% { opacity:.4; } 25% { color:red } 50% { opacity:.8; } }`)
	box, _ := d.GetElementById("box")
	for _, sample := range [][2]float32{{0, .2}, {1, .2}, {1.5, .5}, {2, .8}, {2.5, .5}, {4, .8}, {5, .2}, {2, .8}} {
		d.SeekAnimations(float64(sample[0]))
		closeMotion(t, box.UIPanel.CSSOpacity(), sample[1])
	}
	d = motionDocument(t, "<div id='box'></div>", `#box {animation: one 2s linear both, two 1s linear both;}
 @keyframes one {from {opacity:0} to {opacity:1}}
 @keyframes two {from {opacity:.4} to {opacity:.8}}
 #box.locked {opacity:.1 !important}`)
	box, _ = d.GetElementById("box")
	d.TickStyleTimeline(.5)
	closeMotion(t, box.UIPanel.CSSOpacity(), .6)
	d.SetElementClasses(box, "locked")
	box.Stylizer.ProcessPendingStyle(box.UI.Layout())
	closeMotion(t, box.UIPanel.CSSOpacity(), .1)
	d.TickStyleTimeline(.25)
	d.SetElementClasses(box)
	closeMotion(t, box.UIPanel.CSSOpacity(), .7)
}

func TestMotionTransitionReverseAndRetarget(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{opacity:.2;transition:opacity 1s linear}#box:hover{opacity:1 !important}#box.other{opacity:.8}`)
	box, _ := d.GetElementById("box")
	read := func(want float32) {
		t.Helper()
		box.Stylizer.ProcessPendingStyle(box.UI.Layout())
		closeMotion(t, box.UIPanel.CSSOpacity(), want)
	}
	read(.2)
	box.UI.ExecuteEvent(ui.EventTypeEnter)
	read(.2)
	d.TickStyleTimeline(.25)
	read(.4)
	box.UI.ExecuteEvent(ui.EventTypeExit)
	read(.4)
	d.TickStyleTimeline(.125)
	read(.3)
	d.TickStyleTimeline(.125)
	read(.2)
	box.UI.ExecuteEvent(ui.EventTypeEnter)
	d.TickStyleTimeline(.5)
	read(.6)
	d.SetElementClasses(box, "other")
	box.UI.ExecuteEvent(ui.EventTypeExit)
	read(.6)
	d.TickStyleTimeline(.5)
	read(.7)
}

func TestMotionInheritedHoverAndIntrinsicEndpoints(t *testing.T) {
	d := motionDocument(t, "<section id='parent'><div id='box'></div></section>", `section{color:red}section:hover{color:blue}
 #box{transition:color 1s linear;animation:size 1s linear both}
 @keyframes size{from{width:20px;padding:0;margin:0;border-color:red}to{width:fit-content;padding:8px;margin:4px;border-color:blue}}`)
	parent, _ := d.GetElementById("parent")
	box, _ := d.GetElementById("box")
	parent.UI.ExecuteEvent(ui.EventTypeEnter)
	d.TickStyleTimeline(.25)
	closeMotion(t, box.UIPanel.ForegroundColor()[0], .75)
	closeMotion(t, box.UI.Layout().Padding()[0], 2)
	closeMotion(t, box.UI.Layout().Margin()[0], 1)
	closeMotion(t, box.UIPanel.BorderColor()[0][2], .25)
	if box.UIPanel.FittingContentWidth() {
		t.Fatal("numeric width was lost before switching to intrinsic sizing")
	}
	d.TickStyleTimeline(.5)
	if !box.UIPanel.FittingContentWidth() {
		t.Fatal("fit-content no longer fits its contents")
	}
}

func TestMotionPrecedenceDuringTransition(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{opacity:.2;animation:fade 1s linear both;transition:opacity 1s linear}
 #box.base{opacity:.8}#box.locked{opacity:1!important}@keyframes fade{from{opacity:0}to{opacity:1}}`)
	box, _ := d.GetElementById("box")
	d.TickStyleTimeline(.25)
	d.SetElementClasses(box, "base")
	d.TickStyleTimeline(.25)
	closeMotion(t, box.UIPanel.CSSOpacity(), .5)
	d.SetElementClasses(box, "locked")
	closeMotion(t, box.UIPanel.CSSOpacity(), .5)
	d.TickStyleTimeline(.25)
	closeMotion(t, box.UIPanel.CSSOpacity(), .625)
}

func TestMotionPauseAndResume(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{animation: fade 1s linear infinite}#box.pause{animation-play-state:paused}
 @keyframes fade{from{opacity:0}to{opacity:1}}`)
	box, _ := d.GetElementById("box")
	d.TickStyleTimeline(.25)
	d.SetElementClasses(box, "pause")
	d.TickStyleTimeline(6.2)
	closeMotion(t, box.UIPanel.CSSOpacity(), .25)
	d.SetElementClasses(box)
	d.TickStyleTimeline(.25)
	closeMotion(t, box.UIPanel.CSSOpacity(), .5)
}

func TestMotionRelativeLengthAndFullTurn(t *testing.T) {
	d := motionDocument(t, "<section id='parent'><div id='box'></div></section>", `#parent{width:200px;height:100px}
 #box{animation:grow 1s linear both}
 @keyframes grow { from{width:10%;transform:rotate(0deg)} to{width:calc(50% + 20px);transform:rotate(360deg)} }`)
	p, _ := d.GetElementById("parent")
	box, _ := d.GetElementById("box")
	d.SeekAnimations(.25)
	closeMotion(t, box.UIPanel.CSSAffine()[1], 1)
	d.SeekAnimations(.5)
	closeMotion(t, box.UIPanel.CSSAffine()[0], -1)
	box.Stylizer.ProcessStyle(box.UI.Layout())
	closeMotion(t, box.UI.Layout().PixelSize()[0], 70)
	d.SetElementStyleProperty(p, "width", "400px")
	p.Stylizer.ProcessPendingStyle(p.UI.Layout())
	box.Stylizer.ProcessStyle(box.UI.Layout())
	closeMotion(t, box.UI.Layout().PixelSize()[0], 130)
}

func TestMotionInterruptedRotationPreservesTurns(t *testing.T) {
	for _, tc := range []struct{ property, start, end string }{
		{"transform", "rotate(0deg)", "rotate(360deg)"},
		{"rotate", "0deg", "360deg"},
	} {
		t.Run(tc.property, func(t *testing.T) {
			source := fmt.Sprintf("#box{%[1]s:%[2]s;transition:%[1]s 1s linear} #box.turn{%[1]s:%[3]s}", tc.property, tc.start, tc.end)
			d := motionDocument(t, "<div id='box'></div>", source)
			box, _ := d.GetElementById("box")
			angle := func(want float64) {
				t.Helper()
				sin, cos := math.Sincos(want * math.Pi / 180)
				m := box.UIPanel.CSSAffine()
				closeMotion(t, m[0], float32(cos))
				closeMotion(t, m[1], float32(sin))
			}
			d.SetElementClasses(box, "turn")
			d.TickStyleTimeline(.75)
			angle(270)
			d.SetElementClasses(box)
			d.TickStyleTimeline(.375)
			angle(135)
			d.SetElementClasses(box, "turn")
			d.TickStyleTimeline(.3125)
			angle(247.5)
			d.TickStyleTimeline(.3125)
			angle(360)
		})
	}
}

func TestMotionTransitionFromAnimatedRotation(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{animation:spin 1s linear both;transition:transform 1s linear}
	@keyframes spin{from{transform:rotate(0deg)}to{transform:rotate(360deg)}} #box.reset{transform:rotate(0deg)!important}`)
	box, _ := d.GetElementById("box")
	d.TickStyleTimeline(.75)
	d.SetElementClasses(box, "reset")
	d.TickStyleTimeline(.5)
	m := box.UIPanel.CSSAffine()
	closeMotion(t, m[0], -math.Sqrt2/2)
	closeMotion(t, m[1], math.Sqrt2/2)
}

func TestMotionInterruptedTranslationKeepsPercentage(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{width:100px;transform:translateX(0%);transition:transform 1s linear}
	#box.move{transform:translateX(100%)}`)
	box, _ := d.GetElementById("box")
	d.SetElementClasses(box, "move")
	d.TickStyleTimeline(.5)
	d.SetElementClasses(box)
	d.TickStyleTimeline(.25)
	closeMotion(t, box.UIPanel.CSSAffine()[4], 25)
	d.SetElementStyleProperty(box, "width", "200px")
	box.Stylizer.ProcessPendingStyle(box.UI.Layout())
	closeMotion(t, box.UIPanel.CSSAffine()[4], 50)
}

type layoutMotionCounter struct {
	*document.ElementLayoutStylizer
	passes int
}

func (c *layoutMotionCounter) ProcessStyle(l *ui.Layout) []error {
	c.passes++
	return c.ElementLayoutStylizer.ProcessStyle(l)
}

func TestMotionPaintStaysOutOfLayout(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{animation:paint 1s linear infinite}@keyframes paint{from{color:red;opacity:.1}to{color:blue;opacity:.9}}`)
	box, _ := d.GetElementById("box")
	d.Clean()
	count := &layoutMotionCounter{ElementLayoutStylizer: &box.Stylizer}
	box.UI.Layout().Stylizer = count
	for range 10 {
		d.TickStyleTimeline(.05)
		d.Clean()
	}
	closeMotion(t, box.UIPanel.CSSOpacity(), .5)
	if count.passes != 0 {
		t.Fatalf("%d stabilization passes for animated paint", count.passes)
	}
}

func TestMotionIndividualTransformsAndResize(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{width:80px;rotate:90deg;scale:2;transform:translateX(10px);animation:move 1s linear both}
 @keyframes move{from{translate:0%}to{translate:100%}}`)
	box, _ := d.GetElementById("box")
	d.SeekAnimations(.5)
	m := box.UIPanel.CSSAffine()
	closeMotion(t, m[1], 2)
	closeMotion(t, m[4], 40)
	closeMotion(t, m[5], 20)
	d.SetElementStyleProperty(box, "width", "120px")
	box.Stylizer.ProcessPendingStyle(box.UI.Layout())
	closeMotion(t, box.UIPanel.CSSAffine()[4], 60)
}

func BenchmarkCSSMotion(b *testing.B) {
	for _, n := range []int{0, 1, 100} {
		b.Run(fmt.Sprintf("%d-active", n), func(b *testing.B) {
			d := motionDocument(b, strings.Repeat("<i></i>", 2000)+strings.Repeat("<i class='moving'></i>", n),
				".moving{animation:fade 1000s linear infinite}@keyframes fade{from{opacity:.1}to{opacity:.9}}")
			d.TickStyleTimeline(.001)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				d.TickStyleTimeline(.0001)
			}
		})
	}
}

func BenchmarkCSSGeometry(b *testing.B) {
	for _, name := range []string{"animation", "direct"} {
		b.Run(name, func(b *testing.B) {
			source := "#box{height:20px}"
			if name == "animation" {
				source += " #box{animation:grow 1s linear infinite}@keyframes grow{from{width:100px}to{width:200px}}"
			}
			d := motionDocument(b, "<div id='box'><i></i></div>", source)
			box, _ := d.GetElementById("box")
			box.UIPanel.DontFitContentWidth()
			box.UIPanel.SetCSSWidth(100)
			d.Clean()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if name == "animation" {
					d.TickStyleTimeline(1. / 128)
				} else {
					box.UIPanel.SetCSSWidth(100 + float32((i+1)%128)*100/128)
				}
				d.Clean()
			}
		})
	}
}

func TestMotionSamplerAllocations(t *testing.T) {
	for _, declaration := range []string{"opacity:.8", "color:#9adfc7", "width:120px", "transform:rotate(260deg)", "rotate:90deg"} {
		t.Run(declaration, func(t *testing.T) {
			d := motionDocument(t, "<div id='box'><i></i></div>", "#box{opacity:.2;width:20px;color:#2968b2;transform:rotate(0deg);animation:move 3s linear both}@keyframes move{to{"+declaration+"}}")
			if n := testing.AllocsPerRun(100, func() { d.TickStyleTimeline(.001) }); n != 0 {
				t.Errorf("%g allocations per sample", n)
			}
		})
	}
}
