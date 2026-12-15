package css

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestCatalogExamples(t *testing.T) {
	for property, values := range processorExamples {
		entries := Catalog(property)
		if len(entries) == 0 {
			t.Fatal(property)
		}
		for _, value := range values {
			t.Run(property+"/"+value, func(t *testing.T) {
				d := motionDocument(t, "<div id='sample'></div>", "")
				var sheet style.StyleSheet
				sheet.Add("#sample{"+property+":"+value+"}", style.OriginAuthor, "catalog")
				if len(sheet.Diagnostics) > 0 {
					t.Fatal(sheet.Diagnostics)
				}
				seen := false
				d.StyleTrace = func(r style.Rule, err error) {
					if r.SourceAsset == "catalog" {
						seen = true
						if err != nil {
							t.Error(err)
						}
					}
				}
				e, _ := d.GetElementById("sample")
				d.SetupStyle(sheet, e.UI.Host(), Stylizer{})
				if problems := e.Stylizer.ProcessStyle(e.UI.Layout()); len(problems) > 0 {
					t.Fatal(problems)
				}
				if !seen {
					t.Fatal("no declaration reached the processor")
				}
			})
		}
	}
	if c := Catalog("backdrop-filter"); len(c) != 1 || c[0].Status != "unsupported" {
		t.Fatal(c)
	}
}
