// Package editor_theme provides the Workbench colors for non-markup controls.
// TestPalette checks these values against editor/ui/base.css.
package editor_theme

import (
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

// StyleNativeControls applies the Workbench palette to the native parts
// of controls that are outside the document's CSS tree.
func StyleNativeControls(doc *document.Document) {
	for _, el := range doc.GetElementsByTagName("select") {
		StyleSelect(el.UI.ToSelect())
	}
	for _, el := range doc.GetElementsByTagName("input") {
		if el.UI.IsType(ui.ElementTypeSlider) {
			StyleSlider(el.UI.ToSlider())
		}
	}
}

// StyleSelect also applies to selects cloned after document initialization.
func StyleSelect(selectField *ui.Select) {
	selectField.SetOptionsColor(Panel)
	popup := selectField.OptionsPanel()
	popup.SetBorderColor(Edge, Edge, Edge, Edge)
	popup.SetBorderRadius(2, 2, 2, 2)
}

// StyleSlider colors the native track and thumb, which are drawn separately
// from the input element styled by base.css.
func StyleSlider(slider *ui.Slider) {
	slider.SetBGColor(Edge)
	slider.SetFGColor(Red)
}

var (
	Base     = matrix.ColorRGBInt(12, 14, 18)
	Panel    = matrix.ColorRGBInt(17, 20, 25)
	Header   = matrix.ColorRGBInt(25, 29, 36)
	Line     = matrix.ColorRGBInt(42, 48, 57)
	Input    = matrix.ColorRGBInt(9, 11, 15)
	Edge     = matrix.ColorRGBInt(52, 59, 70)
	Text     = matrix.ColorRGBInt(220, 225, 233)
	Subtle   = matrix.ColorRGBInt(164, 172, 186)
	Hot      = matrix.ColorRGBInt(255, 72, 88)
	Red      = matrix.ColorRGBInt(197, 31, 55)
	Selected = matrix.ColorRGBInt(65, 25, 35)
	Hover    = matrix.ColorRGBInt(36, 42, 51)
)
