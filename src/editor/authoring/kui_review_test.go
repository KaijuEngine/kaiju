package authoring

import (
	"strings"
	"testing"
)

const reviewFixture = `<kui version="1">
<style>:root{--Accent:gold;--accent:red} .card{color:var(--Accent);padding:12px}
@media (max-width: 800px){.card:hover{ color: silver !important; }}</style>
<body key="root"><div key="item" class="card" style="width:54px"><span key="text">Hello</span></div><div key="other">Other</div></body></kui>`

func TestUIStudioReviewProtections(t *testing.T) {
	key := StudioProtection{Key: "item"}
	prop := StudioProtection{Key: "item", Property: "color"}
	rule := StudioProtection{Selector: ".card:hover"}
	token := StudioProtection{Selector: ":root", Property: "--Accent"}
	for _, c := range []struct {
		lock     StudioProtection
		from, to string
		pass     bool
	}{
		{key, "Hello", "World", false},
		{key, "Other", "Other value", true},
		{key, "silver", "red", false},
		{prop, "silver", "red", false},
		{prop, "12px", "24px", true},
		{rule, "800px", "600px", false},
		{token, "gold", "lime", false},
		{token, "red", "lime", true},
		{StudioProtection{Key: "item", Property: "width"}, "54px", "19px", false},
		{StudioProtection{Selector: ".absent"}, "Other", "yes", false},
		{StudioProtection{Key: "missing"}, "Other", "yes", false},
	} {
		next := strings.Replace(reviewFixture, c.from, c.to, 1)
		if err := CheckStudioProtections(reviewFixture, next, []StudioProtection{c.lock}); (err == nil) != c.pass {
			t.Errorf("%+v: %v", c, err)
		}
	}
	for _, locks := range [][]StudioProtection{{{}}, {{Key: "item", Selector: ".card"}}, {key, key}} {
		if err := ValidateStudioProtections(locks); err == nil {
			t.Fatal("accepted malformed protections", locks)
		}
	}
}

func TestUIStudioReviewChanges(t *testing.T) {
	after := strings.NewReplacer("Hello", "World", "silver", "red", "54px", "19px").Replace(reviewFixture)
	changes, err := StudioChanges(reviewFixture, after)
	if err != nil || len(changes) != 3 {
		t.Fatal(changes, err)
	}
	if !strings.Contains(changes[0].Selector, "@media") || changes[0].Before != "silver !important" ||
		changes[1].Property != "width" || changes[1].After != "19px" || changes[2].Key != "text" || changes[2].Before != "Hello" {
		t.Fatal(changes)
	}
}
