/******************************************************************************/
/* rule.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package style

import "kaijuengine.com/engine/ui/markup/css/syntax"

type RuleInvoke uint16

const (
	RuleInvokeImmediate RuleInvoke = 0
	RuleInvokeHover     RuleInvoke = 1 << (iota - 1)
	RuleInvokeActive
	RuleInvokeFocus
	RuleInvokeVisited
	RuleInvokeInvalid
	RuleInvokeValid
)

func (r RuleInvoke) Matches(state RuleInvoke) bool {
	return r == RuleInvokeImmediate || state&r == r
}

func (r RuleInvoke) With(state RuleInvoke) RuleInvoke {
	return r | state
}

// OriginAuthor is zero to keep manually constructed legacy rules author rules.
type Origin uint8

const (
	OriginAuthor Origin = iota
	OriginUserAgent
	OriginUser
)

type Rule struct {
	Origin      Origin
	Inline      bool
	Specificity Specificity
	SourceOrder uint64
	SourceAsset string
	Declaration uint64
	// RawValue is authored source for auditing. Runtime handlers consume Values.
	Span         syntax.Span
	Variable     bool
	Invalid      bool
	RawValue     string
	Important    bool
	Property     string
	Values       Values
	Invocation   RuleInvoke
	Sort         int
	SelfDestruct bool
}

func (r *Rule) Clone() Rule {
	out := *r
	out.Values = r.Values.Clone()
	return out
}

func CloneRules(in []Rule) []Rule {
	out := make([]Rule, len(in))
	for i := range in {
		out[i] = in[i].Clone()
	}
	return out
}

func (r Rule) ValueList() []string {
	groups := r.Values.Groups()
	out := make([]string, len(groups))
	for i, g := range groups {
		out[i] = g.CSS()
	}
	return out
}
