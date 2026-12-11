package document_test

import (
	"slices"
	"testing"

	"kaijuengine.com/engine/ui/markup/document"
)

func TestDisplayExitEventsAndSafeRemoval(t *testing.T) {
	d := eventDocument(t, `<div id="box"><i></i></div><div id="log"></div>
 <script>local box=document:getElementById("box")
 local log=document:getElementById("log")
 local phases={}
 for _,kind in ipairs({"transitionrun","transitionstart","transitionend","transitioncancel"}) do
 document:addEventListener(kind,function(e)
 if e.propertyName=="display" and e.target==box and e.currentTarget==document and e.animationName=="" and e.pseudoElement=="" then
 table.insert(phases,string.format("%s=%g",e.type,e.elapsedTime))
 log:setAttribute("display-events",table.concat(phases," "))
 end end)
 end</script>`, `#box{display:block;transition:display 1s allow-discrete}#box.hide{display:none}`)
	box, _ := d.GetElementById("box")
	log, _ := d.GetElementById("log")
	var elapsed []float64
	box.AddEventListener(document.TransitionCancel, func(e document.CSSEvent) {
		if e.PropertyName == "display" {
			elapsed = append(elapsed, e.ElapsedTime)
		}
	})
	d.SetElementClasses(box, "hide")
	d.TickStyleTimeline(.25)
	d.SetElementClasses(box)
	d.SetElementClasses(box, "hide")
	d.TickStyleTimeline(1)
	d.DispatchQueuedMotionForTest()
	if !slices.Equal(elapsed, []float64{.25}) {
		t.Fatal(elapsed)
	}
	want := "transitionrun=0 transitionstart=0 transitioncancel=0.25 transitionrun=0 transitionstart=0 transitionend=1"
	if got := log.Attribute("display-events"); got != want {
		t.Fatalf("Lua got %q", got)
	}
	d.SetElementClasses(box)
	d.SetElementClasses(box, "hide")
	d.TickStyleTimeline(.5)
	d.RemoveElement(box)
	d.DispatchQueuedMotionForTest()
	if got := log.Attribute("display-events"); got != want+" transitionrun=0 transitionstart=0 transitioncancel=0.5" {
		t.Fatalf("DOM removal: %q", got)
	}
}

func TestStartingStyleSeekAcrossExit(t *testing.T) {
	d := eventDocument(t, "<div id='box'></div>", `#box{opacity:1;display:block;transition:opacity 1s linear,display 1s allow-discrete;@starting-style{opacity:0}}
 #box.hide{opacity:0;display:none}`)
	b, _ := d.GetElementById("box")
	d.SeekAnimations(1)
	d.SetElementClasses(b, "hide")
	d.AddEventListener(document.TransitionEnd, func(document.CSSEvent) { t.Fatal("event during seek") })
	for _, tc := range []struct {
		time    float64
		shown   bool
		opacity float32
	}{{1.25, true, .75}, {2, false, 0}, {1.5, true, .5}, {2, false, 0}} {
		d.SeekAnimations(tc.time)
		d.DispatchQueuedMotionForTest()
		if b.UI.IsActive() != tc.shown || b.UIPanel.CSSOpacity() != tc.opacity {
			t.Fatalf("at %g active=%v opacity=%g", tc.time, b.UI.IsActive(), b.UIPanel.CSSOpacity())
		}
	}
}

func TestTransitionShorthandPropertyMatching(t *testing.T) {
	d := eventDocument(t, "<div id='box'></div>", `#box{border:2px solid red;border-radius:0;gap:0;transition: border 1s linear,row-gap 1s}
 #box.change{border-color:blue;border-width:4px;border-radius:24px;gap:10px 20px}`)
	b, _ := d.GetElementById("box")
	names := map[string]int{}
	d.AddEventListener(document.TransitionRun, func(e document.CSSEvent) { names[e.PropertyName]++ })
	d.SetElementClasses(b, "change")
	d.DispatchQueuedMotionForTest()
	for _, side := range []string{"left", "right", "top", "bottom"} {
		for _, part := range []string{"color", "width"} {
			n := "border-" + side + "-" + part
			if names[n] != 1 {
				t.Fatalf("%s: %v", n, names)
			}
		}
	}
	if len(names) != 9 || names["row-gap"] != 1 {
		t.Fatal(names)
	}
}
