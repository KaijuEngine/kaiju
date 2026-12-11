package document_test

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func eventDocument(t *testing.T, html, source string) *document.Document {
	t.Helper()
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	d := document.DocumentFromHTMLString(man, html, nil, nil)
	var s style.StyleSheet
	s.Add(source, style.OriginAuthor, "events")
	d.SetupStyle(s, man.Host, css.Stylizer{})
	return d
}

func TestCSSAnimationEventLifecycle(t *testing.T) {
	d := eventDocument(t, `<section id="owner"><div id="box"></div></section>
 <script>local box = document:getElementById("box")
 local function gone(e) box:setAttribute("wrong","yes") end
 box:addEventListener("animationend",gone)
 box:removeEventListener("animationend",gone)
 document:addEventListener("animationend",function(e)
   if e.target==box and e.currentTarget==document and e.elapsedTime==2 and e.animationName=="fade" then box:setAttribute("completed","yes") end
 end)</script>`, `#box{animation:fade 1s .25s linear 2 both}@keyframes fade{from{opacity:0}to{opacity:1}}`)
	box, _ := d.GetElementById("box")
	owner, _ := d.GetElementById("owner")
	var phases []document.CSSEventType
	for _, typ := range []document.CSSEventType{document.AnimationStart, document.AnimationIteration, document.AnimationEnd, document.AnimationCancel} {
		owner.AddEventListener(typ, func(ev document.CSSEvent) {
			if ev.CurrentTarget != owner || ev.Target != box || ev.PropertyName != "" || ev.AnimationName != "fade" || ev.PseudoElement != "" {
				t.Fatalf("bad event %+v", ev)
			}
			phases = append(phases, ev.Type)
		})
	}
	var elapsed []float64
	for _, typ := range []document.CSSEventType{document.AnimationStart, document.AnimationIteration, document.AnimationEnd} {
		d.AddEventListener(typ, func(ev document.CSSEvent) { elapsed = append(elapsed, ev.ElapsedTime) })
	}
	d.TickStyleTimeline(.25)
	if len(phases) != 0 {
		t.Fatal("listener ran during sampling")
	}
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(1)
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(1)
	d.DispatchQueuedMotionForTest()
	if !slices.Equal(phases, []document.CSSEventType{document.AnimationStart, document.AnimationIteration, document.AnimationEnd}) || !slices.Equal(elapsed, []float64{0, 1, 2}) {
		t.Fatalf("phases %v elapsed %v", phases, elapsed)
	}
	if box.Attribute("completed") != "yes" || box.HasAttribute("wrong") {
		t.Fatal("Lua event payload or listener removal failed")
	}
	d.SeekAnimations(.5)
	d.DispatchQueuedMotionForTest()
	if len(phases) != 3 {
		t.Fatal("seeking dispatched an event")
	}
}

func TestCSSTransitionEventCancellationAndRemoval(t *testing.T) {
	d := eventDocument(t, `<div id="box"></div>`, `#box{opacity:0;transition:opacity 2s .5s linear}#box.on{opacity:1}`)
	box, _ := d.GetElementById("box")
	var phases []document.CSSEventType
	var times []float64
	for _, typ := range []document.CSSEventType{document.TransitionRun, document.TransitionStart, document.TransitionEnd, document.TransitionCancel} {
		d.AddEventListener(typ, func(ev document.CSSEvent) {
			if ev.Target != box || ev.CurrentTarget != d || ev.PropertyName != "opacity" || ev.AnimationName != "" {
				t.Fatal(ev)
			}
			phases = append(phases, ev.Type)
			times = append(times, ev.ElapsedTime)
		})
	}
	id := box.AddEventListener(document.TransitionRun, func(document.CSSEvent) { t.Fatal("removed Go listener ran") })
	box.RemoveEventListener(document.TransitionRun, id)
	box.AddEventListener(document.TransitionEnd, func(document.CSSEvent) { d.RemoveElement(box) })
	d.SetElementClasses(box, "on")
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(1.5)
	d.SetElementClasses(box)
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(.5)
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(1)
	d.DispatchQueuedMotionForTest()
	want := []document.CSSEventType{document.TransitionRun, document.TransitionStart, document.TransitionCancel, document.TransitionRun, document.TransitionStart, document.TransitionEnd}
	if !slices.Equal(phases, want) || !slices.Equal(times, []float64{0, 0, 1, 0, 0, 1}) {
		t.Fatalf("phases %v, times %v", phases, times)
	}
	if _, exists := d.GetElementById("box"); exists {
		t.Fatal("completion handler did not remove the panel")
	}
}

func TestCSSMotionStylesheetAndTeardown(t *testing.T) {
	d := eventDocument(t, "<div id='box'></div>", "#box{animation:a 1s linear infinite}@keyframes a{from{opacity:0}to{opacity:1}}")
	e, _ := d.GetElementById("box")
	d.TickStyleTimeline(.25)
	var s style.StyleSheet
	s.Add("#box{animation:a 1s linear infinite}@keyframes a{from{opacity:0}to{opacity:.8}}", style.OriginAuthor, "replacement")
	d.SetupStyle(s, e.UI.Host(), css.Stylizer{})
	if e.UIPanel.CSSOpacity() != .2 {
		t.Fatalf("replacement lost playhead: %g", e.UIPanel.CSSOpacity())
	}
	d.AddEventListener(document.AnimationCancel, func(document.CSSEvent) { t.Fatal("stale event after teardown") })
	d.Destroy()
	d.TickStyleTimeline(1)
	d.DispatchQueuedMotionForTest()
}

func TestCSSGeneratedAnimationCancel(t *testing.T) {
	d := eventDocument(t, `<div id="owner"></div>`, `#owner::after{content:"";animation:glow 1s -.5s infinite linear}#owner.off::after{content:none}@keyframes glow{to{opacity:.5}}`)
	owner, _ := d.GetElementById("owner")
	var records []document.CSSEvent
	for _, typ := range []document.CSSEventType{document.AnimationStart, document.AnimationCancel} {
		owner.AddEventListener(typ, func(ev document.CSSEvent) { records = append(records, ev) })
	}
	d.DispatchQueuedMotionForTest()
	d.TickStyleTimeline(.25)
	d.SetElementClasses(owner, "off")
	d.DispatchQueuedMotionForTest()
	if len(records) != 2 || records[0].ElapsedTime != .5 || records[1].ElapsedTime != .75 {
		t.Fatalf("events %+v", records)
	}
	for _, ev := range records {
		if ev.Target != owner || ev.PseudoElement != "::after" {
			t.Fatal(ev)
		}
	}
}

func TestLuaMotionEventOrderAndPayload(t *testing.T) {
	d := eventDocument(t, `<div id="anim"></div><div id="tr"></div><div id="log"></div>
<script>
local anim = document:getElementById("anim")
local tr = document:getElementById("tr")
local log = document:getElementById("log")
local seen = {}
local function record(e)
    local animated = e.animationName == "pulse"
    local validName = (animated and e.propertyName == "") or (e.animationName == "" and e.propertyName == "opacity")
    local target = animated and anim or tr
    if not validName or e.target ~= target or e.currentTarget ~= document or e.pseudoElement ~= "" then
        log:setAttribute("invalid", e.type)
    end
    table.insert(seen, string.format("%s=%g", e.type, e.elapsedTime))
    log:setAttribute("events", table.concat(seen, " "))
end
for _, kind in ipairs({"animationstart", "animationiteration", "animationend", "animationcancel",
                      "transitionrun", "transitionstart", "transitionend", "transitioncancel"}) do
    document:addEventListener(kind, record)
end
</script>`, `#anim.run { animation: pulse 1s linear 2 }
@keyframes pulse { from { opacity: 0 } to { opacity: 1 } }
#tr { opacity: 0; transition: opacity 1s linear } #tr.on { opacity: 1 }`)
	anim, _ := d.GetElementById("anim")
	tr, _ := d.GetElementById("tr")
	log, _ := d.GetElementById("log")
	set := func(e *document.Element, classes ...string) {
		d.SetElementClasses(e, classes...)
		d.DispatchQueuedMotionForTest()
	}
	tick := func(seconds float64) {
		d.TickStyleTimeline(seconds)
		d.DispatchQueuedMotionForTest()
	}
	set(anim, "run")
	tick(1)
	tick(1)
	set(anim)
	set(anim, "run")
	tick(.25)
	set(anim)
	set(tr, "on")
	tick(.5)
	set(tr)
	tick(.5)
	want := "animationstart=0 animationiteration=1 animationend=2 animationstart=0 animationcancel=0.25 " +
		"transitionrun=0 transitionstart=0 transitioncancel=0.5 transitionrun=0 transitionstart=0 transitionend=0.5"
	if got := log.Attribute("events"); got != want || log.HasAttribute("invalid") {
		t.Fatalf("Lua events %q, unexpected payload for %q", got, log.Attribute("invalid"))
	}
}
