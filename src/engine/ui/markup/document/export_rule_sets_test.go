package document

import "kaijuengine.com/engine/ui/markup/css/style"

// ComputedRulesForTest returns the element's computed rules in its current
// pseudo-class state.
func (e *Element) ComputedRulesForTest() []style.Rule { return e.Stylizer.computedRules() }

// RuleSetForTest identifies the rule set the element's rules come from.
func (e *Element) RuleSetForTest() any { return e.Stylizer.shared }
