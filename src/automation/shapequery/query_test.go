package shapequery

import "testing"

func TestQueryForms(t *testing.T) {
	for _, valid := range []string{`{"point":[0,0]}`, `{"min":[-1,0],"max":[1,2]}`, `{"from":[0,1],"to":[0,2]}`, `{"point":[1,-2],"tolerance":0.2}`} {
		q, err := Parse([]byte(valid), false)
		if err != nil {
			t.Fatal(err)
		}
		if r := Matches(q.Run(nil)); r.Hits == nil || r.Count != 0 {
			t.Errorf("expected empty hits: %v", r)
		}
	}
	for _, bad := range []string{`{}`, `{"point":[1]}`, `{"from":[0,1]}`, `{"point":[0,0],"max":[2,2],"min":[0,0]}`, `{"pointer":true}`, `{"min":[1,1],"max":[0,2]}`, `{"point":[1,1],"tolerance":-1}`, `{"from":[0,1],"to":[0,1]}`, `{"point":[2,1],"unknown":true}`} {
		if _, err := Parse([]byte(bad), false); err == nil {
			t.Error("accepted", bad)
		}
	}
	if q, err := Parse([]byte(`{"pointer":true}`), true); err != nil || !q.Pointer {
		t.Fatal(q, err)
	}
}
