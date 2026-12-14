/******************************************************************************/
/* html_rule_set_cache_test.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"runtime"
	"strconv"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func testRuleList(width string) []style.Rule {
	return []style.Rule{{Property: "width", RawValue: width, Values: style.ParseValues(width), SourceAsset: "test.css"}}
}

func TestRuleSetCacheInternsIdenticalRules(t *testing.T) {
	var c ruleSetCache
	first := c.intern(testRuleList("10px"))
	if c.intern(testRuleList("10px")) != first {
		t.Fatal("separately built identical rules were not given the same rule set")
	}
	other := testRuleList("10px")
	other[0].SourceAsset = "other.css"
	if c.intern(other) == first {
		t.Fatal("rules from another stylesheet were given the same rule set")
	}
	if c.intern(testRuleList("11px")) == first {
		t.Fatal("rules with another value were given the same rule set")
	}
}

func TestRuleSetCacheDropsUnusedRuleSets(t *testing.T) {
	var c ruleSetCache
	kept := c.intern(testRuleList("0px"))
	for i := 1; i < 2*ruleSetCacheMinPrune; i++ {
		c.intern(testRuleList(strconv.Itoa(i) + "px"))
	}
	runtime.GC()
	c.intern(testRuleList("-1px"))
	c.prune()
	if c.entries > 2 {
		t.Fatalf("%d cache entries after the unused rule sets were collected, want at most 2", c.entries)
	}
	if c.intern(testRuleList("0px")) != kept {
		t.Fatal("pruning dropped a rule set that is still in use")
	}
	runtime.KeepAlive(kept)
}
