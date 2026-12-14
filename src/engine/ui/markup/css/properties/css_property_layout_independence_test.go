/******************************************************************************/
/* css_property_layout_independence_test.go                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestLayoutIndependentValues(t *testing.T) {
	for _, c := range []struct {
		property      document.CSSPropertyLayoutIndependent
		fixed, varied []string
	}{
		{BackgroundColor{}, []string{"#123456", "red", "transparent", "rgb(1 2 3 / 50%)"}, []string{"currentcolor", "inherit", "initial", "unset", "red blue"}},
		{BorderTopColor{}, []string{"#123456", "red"}, []string{"currentcolor", "inherit", "initial", "unset"}},
		{BorderLeftStyle{}, []string{"solid", "none", "dashed"}, []string{"inherit", "initial", "unset", "solid dashed"}},
		{BorderRightWidth{}, []string{"0", "1px", "2pt", "thin", "medium", "thick"}, []string{"1em", "10%", "1vw", "calc(1px)", "-1px", "inherit", "initial"}},
		{BorderTopLeftRadius{}, []string{"0", "4px"}, []string{"4px 2px", "10%", "1em", "-1px", "calc(4px)"}},
		{PaddingBottom{}, []string{"0", "2px", "1in"}, []string{"1em", "10%", "1vh", "calc(2px)", "inherit", "initial", "unset"}},
	} {
		for _, source := range c.fixed {
			if !c.property.LayoutIndependent(style.ParseValues(source)) {
				t.Errorf("%T %s is not layout independent", c.property, source)
			}
		}
		for _, source := range c.varied {
			if c.property.LayoutIndependent(style.ParseValues(source)) {
				t.Errorf("%T %s is layout independent", c.property, source)
			}
		}
	}
}
