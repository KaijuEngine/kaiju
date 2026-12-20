package css

import (
	"math"
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestMotionStackComposesEndpoints(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{opacity:.2;animation: lower 1s linear both,upper 1s linear both;
 animation-composition:add,add;transition:opacity 1s linear}
 #box.bright{opacity:.4} @keyframes lower{from{opacity:.1}to{opacity:.3}}
 @keyframes upper{50%{opacity:.2}to{opacity:.7;animation-composition:replace}}`)
	b, _ := d.GetElementById("box")
	for _, s := range [][2]float32{{0, .3}, {.25, .45}, {.5, .6}, {.75, .675}, {1, .7}} {
		d.SeekAnimations(float64(s[0]))
		closeMotion(t, b.UIPanel.CSSOpacity(), s[1])
	}
	d.SeekAnimations(.25)
	d.SetElementClasses(b, "bright")
	closeMotion(t, b.UIPanel.CSSOpacity(), .65)
}

func TestMotionAdditiveColor(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box { color:#808080; animation:paint 1s linear both;animation-composition:add}
 @keyframes paint {from {color:rgba(255,0,0,.4)} to {color:blue}}`)
	b, _ := d.GetElementById("box")
	d.SeekAnimations(0)
	c := b.UIPanel.ForegroundColor()
	closeMotion(t, c[0], 230./255)
	closeMotion(t, c[1], 128./255)
	d.SeekAnimations(.5)
	c = b.UIPanel.ForegroundColor()
	closeMotion(t, c[0], 179./255)
	closeMotion(t, c[2], 1)
}

func TestMotionStackTransformAllocations(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{transform:scale(2);animation:a 1s linear infinite,b 1s linear infinite,c 1s linear infinite;
 animation-composition:accumulate,add,add}
 @keyframes a{from{transform:scale(3)}to{transform:scale(3)}}
 @keyframes b{from{transform:rotate(0deg)}to{transform:rotate(360deg)}}
 @keyframes c{to{transform:translateX(100px)}}`)
	b, _ := d.GetElementById("box")
	d.TickStyleTimeline(.25)
	m := b.UIPanel.CSSAffine()
	closeMotion(t, m[1], 4)
	closeMotion(t, m[5], 100)
	if n := testing.AllocsPerRun(100, func() { d.TickStyleTimeline(.0001) }); n != 0 {
		t.Fatalf("%g allocations per stacked transform sample", n)
	}
}

func TestMotionStartingCascadeAndShownEntry(t *testing.T) {
	d := motionDocument(t, "<section id='parent'><div id='box'></div><i id='plain'></i></section>", `
 #parent {--entry:.2}
 @starting-style{#box{opacity:.1} #plain{opacity:.4}}
 #box,#plain {opacity:.9;transition:opacity 1s linear}
 #box{@starting-style {opacity:var(--entry)}}
 #parent.off{display:none}`)
	b, _ := d.GetElementById("box")
	p, _ := d.GetElementById("plain")
	parent, _ := d.GetElementById("parent")
	closeMotion(t, b.UIPanel.CSSOpacity(), .2)
	closeMotion(t, p.UIPanel.CSSOpacity(), .9)
	d.TickStyleTimeline(.5)
	closeMotion(t, b.UIPanel.CSSOpacity(), .55)
	d.SetElementClasses(parent, "off")
	d.SetElementClasses(parent)
	d.TickStyleTimeline(.25)
	closeMotion(t, b.UIPanel.CSSOpacity(), .375)
}

func TestMotionDiscreteExitAndReverse(t *testing.T) {
	d := motionDocument(t, "<div id='box'><i id='child'></i></div>", `
 #box{display:block;opacity:1;transition:display 1s allow-discrete,opacity 1s linear}
 #box.off{display:none;opacity:0}
 #child{animation:pulse 1s linear infinite}
 @keyframes pulse {from{opacity:0}to{opacity:1}}`)
	b, _ := d.GetElementById("box")
	child, _ := d.GetElementById("child")
	set := func(classes ...string) {
		d.SetElementClasses(b, classes...)
		b.Stylizer.ProcessPendingStyle(b.UI.Layout())
	}
	set("off")
	d.TickStyleTimeline(.25)
	if !b.UI.IsActive() || !child.UI.IsActive() {
		t.Fatal("child hidden during display exit")
	}
	closeMotion(t, child.UIPanel.CSSOpacity(), .25)
	closeMotion(t, b.UIPanel.CSSOpacity(), .75)
	set()
	d.TickStyleTimeline(.125)
	closeMotion(t, b.UIPanel.CSSOpacity(), .875)
	set("off")
	d.TickStyleTimeline(1)
	if b.UI.IsActive() || child.UI.IsActive() {
		t.Fatal("ended display exit is visible")
	}
	set()
	d.TickStyleTimeline(.25)
	if !b.UI.IsActive() {
		t.Fatal("reopened box is hidden")
	}
	closeMotion(t, child.UIPanel.CSSOpacity(), .25)
}

func TestMotionVisibilityAndIntrinsicOptOut(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{visibility:visible;width:40px;transition:visibility 1s linear,width 1s allow-discrete}
 #box.off{visibility:hidden;width:fit-content}`)
	b, _ := d.GetElementById("box")
	d.SetElementClasses(b, "off")
	b.Stylizer.ProcessPendingStyle(b.UI.Layout())
	if !b.UIPanel.FittingContentWidth() {
		t.Fatal("intrinsic transition started")
	}
	d.TickStyleTimeline(.75)
	if !b.UI.IsActive() {
		t.Fatal("early visibility change")
	}
	d.TickStyleTimeline(.25)
	if b.UI.IsActive() {
		t.Fatal("visibility did not finish")
	}
	d.SetElementClasses(b)
	d.TickStyleTimeline(.01)
	if !b.UI.IsActive() {
		t.Fatal("visibility did not enter")
	}
}

func TestMotionLayoutLonghands(t *testing.T) {
	d := motionDocument(t, "<section id='parent'><div id='box'><i id='child'></i></div></section>", `
 #parent{width:200px;height:100px;font-size:20px}
 #box{display:flex; animation:g 1s linear both; border:thin solid red}
 #child{width:2em;font-size:50%}
 @keyframes g{from{min-width:10%;max-height:40px;gap:0;inset:0;border-width:thin;border-radius:0;font-size:smaller;transform-origin:left top}
 to{min-width:calc(50% + 10px);max-height:80px;gap:10px 20px;inset:10px 20px;border-width:thick;border-radius:25% / 10px;font-size:larger;transform-origin:right bottom}}`)
	b, _ := d.GetElementById("box")
	child, _ := d.GetElementById("child")
	p, _ := d.GetElementById("parent")
	d.SeekAnimations(.5)
	b.Stylizer.ProcessStyle(b.UI.Layout())
	child.Stylizer.ProcessStyle(child.UI.Layout())
	closeMotion(t, b.UIPanel.GridGap()[0], 10)
	closeMotion(t, b.UIPanel.GridGap()[1], 5)
	closeMotion(t, b.UIPanel.GetMinSize()[0], 65)
	closeMotion(t, b.UIPanel.GetMaxSize()[1], 60)
	closeMotion(t, b.UIPanel.BorderSize()[0], 2.5)
	closeMotion(t, b.CSSFontSize(), 20)
	closeMotion(t, child.CSSFontSize(), 10)
	closeMotion(t, child.UI.Layout().PixelSize()[0], 20)
	d.SetElementStyleProperty(p, "width", "400px")
	p.Stylizer.ProcessPendingStyle(p.UI.Layout())
	b.Stylizer.ProcessStyle(b.UI.Layout())
	closeMotion(t, b.UIPanel.GetMinSize()[0], 125)
}

func TestLinearOvershootRespectsPropertyRanges(t *testing.T) {
	d := motionDocument(t, "<div id='box'></div>", `#box{border:solid;animation:g 1s linear(0,-1 50%,1) both}
 @keyframes g{from{transform:none;min-width:4px;max-height:4px;font-size:4px;border-width:4px;padding:4px}
 to{transform:translateX(20px);min-width:12px;max-height:12px;font-size:12px;border-width:12px;padding:12px}}`)
	b, _ := d.GetElementById("box")
	d.SeekAnimations(.5)
	closeMotion(t, b.UIPanel.CSSAffine()[4], -20)
	closeMotion(t, b.UIPanel.GetMinSize()[0], 0)
	closeMotion(t, b.UIPanel.GetMaxSize()[1], 0)
	closeMotion(t, b.CSSFontSize(), 0)
	closeMotion(t, b.UIPanel.BorderSize()[0], 0)
	closeMotion(t, b.UI.Layout().Padding()[0], 0)
}

func TestMotionInheritedKeyframeFontSize(t *testing.T) {
	d := motionDocument(t, "<div id='parent'><i id='child'></i></div>", `
 #parent{animation:grow 1s linear both}#child{animation:relative 1s linear both;width:2em}
 @keyframes grow{from{font-size:16px}to{font-size:32px}}
 @keyframes relative{from{font-size:inherit}to{font-size:150%}}`)
	child, _ := d.GetElementById("child")
	d.SeekAnimations(.5)
	d.Clean()
	closeMotion(t, child.CSSFontSize(), 30)
	closeMotion(t, child.UI.Layout().PixelSize()[0], 60)
}

func TestExtendedMotionSamplerAllocations(t *testing.T) {
	d := motionDocument(t, "<section id='parent'><div id='box'><i></i></div></section>", `
 #parent{position:relative;width:200px;height:100px}
 #box{position:absolute;border:2px solid blue;animation:values 10s linear both}
 @keyframes values{
 from{inset:2px;gap:3px;min-width:10%;max-height:2em;border-width:1px;border-radius:2px / 1px;font-size:small;transform-origin:left top}
 to{inset:10px;gap:12px;min-width:30%;max-height:4em;border-width:4px;border-radius:15% / 20%;font-size:large;transform-origin:right bottom}
 }`)
	if allocs := testing.AllocsPerRun(100, func() { d.TickStyleTimeline(.001) }); allocs != 0 {
		t.Fatalf("%g allocations in the extended property sampler", allocs)
	}
}

func TestStartingStyleWithNewTransitionOnReentry(t *testing.T) {
	d := motionDocument(t, "<section id='parent' class='off'><div id='box'></div></section>", `
 #parent.off {display:none} #box{opacity:1}
 #parent.on #box{transition:opacity 1s linear;@starting-style{opacity:.2}}`)
	p, _ := d.GetElementById("parent")
	b, _ := d.GetElementById("box")
	d.SetElementClasses(p, "on")
	d.TickStyleTimeline(.5)
	closeMotion(t, b.UIPanel.CSSOpacity(), .6)
}

func BenchmarkCSSFontReflow(b *testing.B) {
	for _, name := range []string{"animation", "direct"} {
		b.Run(name, func(b *testing.B) {
			source := "#box{width:200px} #child{display:block;width:3em;height:1em}"
			if name == "animation" {
				source += " #box{animation:grow 1s linear infinite}@keyframes grow{from{font-size:16px}to{font-size:32px}}"
			}
			d := motionDocument(b, "<div id='box'><i id='child'></i></div>", source)
			box, _ := d.GetElementById("box")
			child, _ := d.GetElementById("child")
			// Give the direct setter a writable computed token so descendant em
			// lengths see the same font-size during stabilization on both paths.
			rules := style.Inline("font-size:16px;width:200px")
			values := rules[0].Values
			if name == "direct" {
				values[0].SetComputedLength(style.PixelLength(16))
				box.Stylizer.ReplaceRules(rules)
			}
			d.Clean()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if name == "animation" {
					d.TickStyleTimeline(1. / 128)
				} else {
					values[0].SetComputedLength(style.PixelLength(16 + float64((i+1)%128)/8))
					properties.FontSize{}.Process(box.UIPanel, box, values, box.UI.Host())
					box.UI.SetDirty(ui.DirtyTypeLayout)
				}
				d.Clean()
			}
			b.StopTimer()
			want := (16 + float32(b.N%128)/8) * 3
			if got := child.UI.Layout().PixelSize()[0]; math.Abs(float64(got)-float64(want)) > .002 {
				b.Fatalf("child width %g, want %g", got, want)
			}
		})
	}
}
