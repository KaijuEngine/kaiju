/******************************************************************************/
/* stage_workspace_details_ui_test.go                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import "testing"

func TestEnumOptionNameTrimsFieldPrefix(t *testing.T) {
	if got := enumOptionName("Shape", "ShapeMesh"); got != "Mesh" {
		t.Fatalf("expected Mesh, got %q", got)
	}
	if got := enumOptionName("Mode", "Model"); got != "Model" {
		t.Fatalf("expected Model to remain untrimmed, got %q", got)
	}
}
