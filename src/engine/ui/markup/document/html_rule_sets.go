/******************************************************************************/
/* html_rule_sets.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"hash/maphash"
	"math"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// ruleSet is the cascaded rules of every element of a document that matched
// identical declarations (see ruleSetCache). Those elements share it and,
// through it, the computed style of each pseudo-class state, so a style is
// computed once per document instead of once per element. A ruleSet and its
// computed styles are never modified once built.
type ruleSet struct {
	rules []style.Rule
	// states holds every pseudo-class state that a rule depends on.
	states style.RuleInvoke
	// mu guards computed: layout computes styles on worker threads.
	mu       sync.Mutex
	computed []*computedStyle
}

// computedStyle is a ruleSet's computed rules in one pseudo-class state: the
// rules that apply in it with shorthands expanded, in processor order.
type computedStyle struct {
	state style.RuleInvoke
	rules []style.Rule
	// processors holds the processor of each rule (see ruleProcessors).
	processors []CSSProperty
	// layoutIndependent marks the rules a layout pass can skip, nil if none
	// (see layoutIndependentRules).
	layoutIndependent []bool
}

func newRuleSet(rules []style.Rule) *ruleSet {
	rs := &ruleSet{rules: slices.Clip(rules)}
	for i := range rules {
		rs.states |= rules[i].Invocation
	}
	return rs
}

// computedStyle returns the computed style of the rules in state, computing
// it the first time the state is asked for. States that differ only in
// states no rule depends on share one computed style.
func (rs *ruleSet) computedStyle(state style.RuleInvoke) *computedStyle {
	state &= rs.states
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for _, c := range rs.computed {
		if c.state == state {
			return c
		}
	}
	c := computeStyle(rs.rules, state)
	rs.computed = append(rs.computed, c)
	return c
}

func computeStyle(rules []style.Rule, state style.RuleInvoke) *computedStyle {
	// Filter in cascade order before folding shorthands. Several simultaneous
	// state masks can match the same property with different specificity.
	var matching []style.Rule
	for _, r := range rules {
		if r.Invocation.Matches(state) {
			r.Invocation = style.RuleInvokeImmediate
			matching = append(matching, r)
		}
	}
	all := style.ComputeLonghands(matching)
	slices.SortStableFunc(all, func(x, y style.Rule) int { return styleApplicationOrder(x) - styleApplicationOrder(y) })
	for i := range all {
		all[i].Invocation = style.RuleInvokeImmediate
		all[i].SelfDestruct = false
	}
	processors := ruleProcessors(all)
	return &computedStyle{state: state, rules: all, processors: processors, layoutIndependent: layoutIndependentRules(all, processors)}
}

// ruleSetCache interns a document's rule sets, so elements whose rules are
// identical share one. It holds them weakly: once no element uses a rule set
// the garbage collector frees it, and the cache drops its entry.
type ruleSetCache struct {
	mu      sync.Mutex
	seed    maphash.Seed
	sets    map[uint64][]weak.Pointer[ruleSet]
	entries int
	// pruneAt is the entry count at which entries of freed sets are dropped.
	pruneAt int
}

// ruleSetCacheMinPrune is the smallest entry count at which a ruleSetCache
// drops the entries of freed rule sets.
const ruleSetCacheMinPrune = 256

// internRuleSet returns d's rule set for rules, made from rules if d has no
// identical one yet. Without a document the rule set is not shared.
func internRuleSet(d *Document, rules []style.Rule) *ruleSet {
	if d == nil {
		return newRuleSet(rules)
	}
	return d.ruleSets.intern(rules)
}

func (c *ruleSetCache) intern(rules []style.Rule) *ruleSet {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sets == nil {
		c.seed = maphash.MakeSeed()
		c.sets = make(map[uint64][]weak.Pointer[ruleSet])
		c.pruneAt = ruleSetCacheMinPrune
	}
	key := hashRules(c.seed, rules)
	bucket := c.sets[key]
	for _, w := range bucket {
		if rs := w.Value(); rs != nil && style.RulesIdentical(rs.rules, rules) {
			return rs
		}
	}
	rs := newRuleSet(rules)
	c.sets[key] = append(bucket, weak.Make(rs))
	if c.entries++; c.entries >= c.pruneAt {
		c.prune()
	}
	return rs
}

// prune drops the entries of freed rule sets. It runs each time the entry
// count doubles, so it costs a constant amount per interned set.
func (c *ruleSetCache) prune() {
	c.entries = 0
	for key, bucket := range c.sets {
		bucket = slices.DeleteFunc(bucket, func(w weak.Pointer[ruleSet]) bool { return w.Value() == nil })
		if len(bucket) == 0 {
			delete(c.sets, key)
			continue
		}
		c.sets[key] = bucket
		c.entries += len(bucket)
	}
	c.pruneAt = max(ruleSetCacheMinPrune, 2*c.entries)
}

// ruleKey is the part of a rule hashRules hashes as one block.
type ruleKey struct {
	declaration, sourceOrder uint64
	specificity              style.Specificity
	invocation               style.RuleInvoke
	origin                   style.Origin
	important, inline        bool
}

// valueKey is the part of a value hashValues hashes as one block.
type valueKey struct {
	kind syntax.Kind
	num  uint64
}

// hashRules returns the ruleSetCache key of rules. Identical rules (see
// style.Rule.Identical) hash alike.
func hashRules(seed maphash.Seed, rules []style.Rule) uint64 {
	var h maphash.Hash
	h.SetSeed(seed)
	for i := range rules {
		r := &rules[i]
		maphash.WriteComparable(&h, ruleKey{
			declaration: r.Declaration, sourceOrder: r.SourceOrder, specificity: r.Specificity,
			invocation: r.Invocation, origin: r.Origin, important: r.Important, inline: r.Inline,
		})
		h.WriteString(r.Property)
		hashValues(&h, r.Values)
	}
	return h.Sum64()
}

func hashValues(h *maphash.Hash, values style.Values) {
	for i := range values {
		v := &values[i]
		maphash.WriteComparable(h, valueKey{kind: v.Kind, num: math.Float64bits(v.Num)})
		h.WriteString(v.Str)
		h.WriteString(v.Unit)
		hashValues(h, v.Children)
	}
}
