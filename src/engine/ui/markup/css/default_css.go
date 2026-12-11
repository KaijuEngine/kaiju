/******************************************************************************/
/* default_css.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package css

import (
	_ "embed"
	"strings"
)

//go:embed default.css
var DefaultCSS string

var OverrideCSS string

// ThemeCSS returns the optional Kaiju widget and editor styles for standard HTML documents.
func ThemeCSS() string {
	_, theme, _ := strings.Cut(DefaultCSS, "/* Kaiju game and editor theme */")
	return editorMetricsCSS + theme
}

// Embedded editor layouts use 14px ems and specify the outside dimensions of
// controls and sidebars. Ordinary HTML documents keep the standard defaults.
const editorMetricsCSS = `
* { box-sizing: border-box; }
body { margin: 0; font-size: 14px; color: #ddd; }
button, .button { color: #eee; white-space: nowrap; }
select { background-color: #4b4b4b; color: #ebebeb; }
`
