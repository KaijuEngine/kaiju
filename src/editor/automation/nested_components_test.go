package automation

import (
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/content_id"
)

func TestNestedComponentMCP(t *testing.T) {
	type effect struct {
		Amount int `field:"amount" clamp:"4,0,20"`
		Target engine.EntityId
		Icon   content_id.Texture
	}
	type book struct {
		Items []struct {
			Name    string
			Effects []effect
			Matrix  [2][]int
		}
	}
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			o.Current.Bindings = project.ComponentBindings{codegen.GeneratedTypeFromValue("book", book{})}
			h := Session(mode, o, Permissions{}).Handler()
			info, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"components.describe","params":{"id":"book"}}`))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(info)
			if !strings.Contains(string(raw), "element") || !strings.Contains(string(raw), "Texture") {
				t.Fatal(string(raw))
			}
			run(t, h, `
 local schema=kaiju.components.describe{id="book"}
 local list=schema.fields[1]
 assert(list.type=="list" and list.element.type=="struct")
 local fields=list.element.fields
 assert(fields[2].element.fields[1].default==4 and fields[3].length==2)
 local s=kaiju.stage.current()
 local target=s:create("entity",{name="Target"})
 local owner=s:create("entity",{name="Book",components={book={Items={
   {Name="One", Effects={{Target="Target"}}, Matrix={{1,2},{3}}},
   {Name="Two", Effects={{amount=0}}}
 }}}})
 local items=owner:describe().components.book.Items
 assert(items[1].Effects[1].Target==target.id)
 assert(items[1].Effects[1].amount==4 and items[2].Effects[1].amount==0)
 items[1].Effects[1].amount=7
 table.insert(items,1,table.remove(items,2))
 owner.components={book={Items=items}}
 `)
			run(t, h, `
 local e=kaiju.stage.current():get("Book")
 local items=e:describe().components.book.Items
 assert(items[2].Effects[1].amount==7 and items[2].Matrix[1][2]==2)
 assert(items[1].Name=="Two")
 `)
			for _, bad := range []string{"Matrix={{1}}", "Effects={{amount=22}}", "Effects={{wrong=3}}", "Effects={{Target='missing'}}", "Effects={{Icon='missing'}}", "Effects={{amount=1.5}}"} {
				before := o.Current
				raw, _ := json.Marshal(Args{"script": `kaiju.stage.current():get("Book").components={book={Items={{` + bad + `}}}}`})
				if _, err := h(t.Context(), "execute", raw); err == nil || o.Current != before {
					t.Fatalf("accepted %s: %v", bad, err)
				}
			}
			run(t, h, `
 local e=kaiju.stage.current():get("Book")
 e.components={book={Items={}}}
 assert(#e:describe().components.book.Items==0)
 `)
		})
	}
}
