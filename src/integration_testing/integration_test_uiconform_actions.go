package integration_testing

import (
	"fmt"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/integration_testing/nescase"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"slices"
	"strconv"
)

func nesPointerActions(in []nescase.Action) []nescase.Action {
	var out []nescase.Action
	for _, a := range in {
		if a.Op == "click" {
			for _, op := range []string{"hover", "down", "up"} {
				b := a
				b.Op = op
				out = append(out, b)
			}
		} else {
			out = append(out, a)
		}
	}
	return out
}
func nesApplyAction(host *engine.Host, doc *document.Document, a nescase.Action) error {
	if a.Op == "seek" {
		ms, ok := a.Value.(float64)
		if !ok {
			return fmt.Errorf("seek requires milliseconds")
		}
		doc.SeekAnimations(ms / 1000)
		return nil
	}
	if a.Target == "viewport" && (a.Op == "hover" || a.Op == "down" || a.Op == "up") {
		scale := rendering.UIScale
		nesMouseTransition(&host.Window.Mouse, a, float32(a.X)*scale, float32(a.Y)*scale, float32(host.Window.Width()), float32(host.Window.Height()))
		return nil
	}
	if a.Op == "key" {
		return doc.HandleKey(a.Key)
	}
	if a.Op == "resize" {
		nesResize(host, a.Width, a.Height)
		doc.ApplyStyles()
		return nil
	}
	if a.Op == "scroll" && a.Target == "viewport" {
		body := doc.GetElementsByTagName("body")
		if len(body) != 1 {
			return fmt.Errorf("missing document viewport")
		}
		body[0].UIPanel.SetScrollX(float32(a.X) * rendering.UIScale)
		body[0].UIPanel.SetScrollY(float32(a.Y) * rendering.UIScale)
		return nil
	}
	e, ok := doc.GetElementById(a.Target)
	if !ok || e.UI == nil {
		return fmt.Errorf("missing native action target %q", a.Target)
	}
	switch a.Op {
	case "hover", "down", "up":
		p := e.UI.PaintModel()
		nesMouseTransition(&host.Window.Mouse, a, float32(host.Window.Width())/2+p[12], float32(host.Window.Height())/2-p[13], float32(host.Window.Width()), float32(host.Window.Height()))
		return nil
	case "focus":
		doc.FocusElement(e)
	case "blur":
		doc.FocusElement(nil)
	case "assert-checked":
		want, ok := a.Value.(bool)
		if !ok || !e.UI.IsType(ui.ElementTypeCheckbox) || e.UI.ToCheckbox().IsChecked() != want {
			return fmt.Errorf("expected %s.checked to be %v", a.Target, a.Value)
		}
	case "set-checked":
		value, ok := a.Value.(bool)
		if !ok {
			return fmt.Errorf("set-checked requires a boolean")
		}
		return doc.SetChecked(e, value)
	case "set-value":
		value := fmt.Sprint(a.Value)
		switch {
		case e.IsProgress():
			n, err := strconv.ParseFloat(value, 32)
			if err != nil {
				return err
			}
			maximum, _ := strconv.ParseFloat(e.Attribute("max"), 32)
			if maximum <= 0 {
				maximum = 1
			}
			e.UI.ToProgressBar().SetValue(float32(n / maximum))
		case e.IsSelect():
			e.UI.ToSelect().PickOptionByLabel(value)
		case e.IsTextArea():
			e.UI.ToTextArea().SetText(value)
		case e.IsInput():
			e.UI.ToInput().SetText(value)
		default:
			return fmt.Errorf("set-value target %q is not a control", a.Target)
		}
	case "scroll":
		e.UIPanel.SetScrollX(float32(a.X) * rendering.UIScale)
		e.UIPanel.SetScrollY(float32(a.Y) * rendering.UIScale)
	case "dialog-open":
		return doc.ShowDialog(e, a.Value == "modal")
	case "dialog-close":
		return doc.CloseDialog(e)
	case "class-add", "class-remove":
		classes := e.ClassList()
		value := fmt.Sprint(a.Value)
		i := slices.Index(classes, value)
		if a.Op == "class-add" && i < 0 {
			classes = append(classes, value)
		} else if a.Op == "class-remove" && i >= 0 {
			classes = slices.Delete(classes, i, i+1)
		}
		doc.SetElementClasses(e, classes...)
	default:
		return &nescase.UnsupportedError{Reason: "native action " + a.Op}
	}
	return nil
}

func nesMouseTransition(m *hid.Mouse, a nescase.Action, x, y, w, h float32) {
	m.SetPosition(x, y, w, h)
	switch a.Op {
	case "down":
		m.SetDown(hid.MouseButtonLeft)
	case "up":
		m.SetUp(hid.MouseButtonLeft)
	}
}

func nesResize(host *engine.Host, width, height int) {
	host.Window.SetSize(int(float32(width)*rendering.UIScale+0.5), int(float32(height)*rendering.UIScale+0.5))
}
