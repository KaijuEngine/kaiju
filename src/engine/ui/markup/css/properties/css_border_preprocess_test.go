/******************************************************************************/
/* css_border_preprocess_test.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestBorderShorthandLonghandOrder(t *testing.T) {
	for _, tc := range []struct{ first, second, bottom, left string }{
		{"border:1px solid #2A303B", "border-bottom-width:0px", "0px", "1px"},
		{"border-bottom:1px solid #2A303B", "border-bottom-width:0px", "0px", ""},
		{"border-bottom-width:0px", "border-bottom:1px solid #2A303B", "1px", ""},
		{"border-width:0px", "border-bottom:1px solid #2A303B", "1px", "0px"},
	} {
		t.Run(tc.first+";"+tc.second, func(t *testing.T) {
			var sheet style.StyleSheet
			sheet.Add("div{"+tc.first+";"+tc.second+"}", style.OriginAuthor, "")
			got := map[string]string{}
			for _, r := range style.ComputeLonghands(sheet.Groups[0].Rules) {
				got[r.Property] = r.Values.CSS()
			}
			if got["border-bottom-width"] != tc.bottom || got["border-left-width"] != tc.left || got["border-bottom-style"] != "solid" {
				t.Errorf("computed border: %v", got)
			}
		})
	}
}
