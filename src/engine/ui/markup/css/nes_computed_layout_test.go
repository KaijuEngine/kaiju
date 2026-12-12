package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestNESResponsiveFlexPropertiesInactiveInBlock(t *testing.T) {
	for _, declaration := range []string{"flex-grow:1;flex-basis:0", "flex:1", "flex:1 1 0"} {
		t.Run(declaration, func(t *testing.T) {
			man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
			man.Host.WorkGroup().Init()
			doc := document.DocumentFromHTMLString(man, `<div><label id="label">Long field label</label><span></span></div>`, nil, nil)
			sheet := style.StyleSheet{}
			sheet.Add(`div{display:flex}label{display:block;`+declaration+`}@media(max-width:768px){div{display:block}}`, style.OriginAuthor, "")
			ctx := style.ConditionContext{Width: 768, Height: 900, DPR: 1, MediaType: "screen"}
			doc.SetupStyle(sheet, man.Host, Stylizer{Context: &ctx})
			for _, e := range doc.Elements {
				if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
					t.Fatal(errs)
				}
			}
			label, _ := doc.GetElementById("label")
			if !label.UIPanel.FittingContentWidth() {
				t.Fatal("flex item properties changed sizing under display:block parent")
			}
			if !label.UIPanel.FittingContentHeight() {
				t.Fatal("flex item properties changed block height sizing")
			}
		})
	}
}

func TestNESInitialInsetClearsPreviousTop(t *testing.T) {
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(man, `<div id="box"></div>`, nil, nil)
	e, _ := doc.GetElementById("box")
	e.UI.Layout().SetInnerOffsetTop(-39)
	sheet := style.StyleSheet{}
	sheet.Add(`div{top:initial}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, man.Host, Stylizer{})
	if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if got := e.UI.Layout().InnerOffset().Top(); got != 0 {
		t.Fatalf("top:initial kept previous constraint %g, want auto", got)
	}
}

func TestNESComputedSpacingUsesRootFont(t *testing.T) {
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(man, `<section id="box"></section>`, nil, nil)
	sheet := style.StyleSheet{}
	sheet.Add(`html{font-size:16px}section{padding:1.5rem 2rem;margin-top:-1.8rem}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, man.Host, Stylizer{})
	e, _ := doc.GetElementById("box")
	if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
		t.Fatal(errs)
	}
	if got := e.UI.Layout().Padding().X(); got != 32 {
		t.Fatalf("padding-left=%g, want 32px from root16", got)
	}
	if got := e.UI.Layout().Margin().Y(); got > -28.79 || got < -28.81 {
		t.Fatalf("negative margin-top=%g, want -28.8", got)
	}
}

func TestNESButtonInheritsComputedFontSize(t *testing.T) {
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(man, `<div style="font-size:20px"><button id="button">Default</button></div>`, nil, nil)
	sheet := style.StyleSheet{}
	sheet.Add(`body{font-size:16px;line-height:1.5}button{font-size:inherit;line-height:inherit}`, style.OriginAuthor, "")
	doc.SetupStyle(sheet, man.Host, Stylizer{})
	for _, e := range doc.Elements {
		if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
			t.Fatal(errs)
		}
	}
	button, _ := doc.GetElementById("button")
	if got := button.Children[0].UI.ToLabel().FontSize(); got != 20 {
		t.Fatalf("caption font-size=%g, want 20", got)
	}
	if got := button.CSSLineHeight(); got != 30 {
		t.Fatalf("inherited unitless line-height=%g, want 30", got)
	}
}
