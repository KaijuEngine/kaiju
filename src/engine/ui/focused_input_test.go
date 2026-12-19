/******************************************************************************/
/* focused_input_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import "testing"

func TestAnyInputFocusedTracksGroupFocus(t *testing.T) {
	g := &Group{}
	input := &UI{elmType: ElementTypeInput}
	input.entity.Init(nil)
	input.elmData = &inputData{isActive: true}
	defer g.setFocus(nil)
	if AnyInputFocused() {
		t.Fatal("no input focused before setFocus")
	}
	g.setFocus(input)
	if !AnyInputFocused() {
		t.Fatal("focused input was not reported")
	}
	g.setFocus(nil)
	if AnyInputFocused() {
		t.Fatal("cleared input focus still reported")
	}
}
