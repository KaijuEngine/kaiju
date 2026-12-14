/******************************************************************************/
/* selector_index.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package style

import (
	"slices"
	"strings"
)

// Scope is how far from an element a change to it can change which
// selectors match. Each scope includes the narrower ones.
type Scope uint8

const (
	// ScopeNone means no selector can match differently.
	ScopeNone Scope = iota
	// ScopeSubtree covers the element and its descendants.
	ScopeSubtree
	// ScopeSiblings also covers the element's later siblings and their
	// descendants, which sibling combinators reach.
	ScopeSiblings
	// ScopeDocument covers every element.
	ScopeDocument
)

// SelectorRef identifies the selector Groups[Group()].Selectors[Selector()]
// of a StyleSheet. Refs order like the sheet's selectors.
type SelectorRef uint64

func newSelectorRef(group, selector int) SelectorRef {
	return SelectorRef(group)<<32 | SelectorRef(selector)
}

func (r SelectorRef) Group() int    { return int(r >> 32) }
func (r SelectorRef) Selector() int { return int(uint32(r)) }

// CandidateQuery describes an element to StyleSheet.Candidates.
type CandidateQuery struct {
	// Target is the generated box ("before", "after", ...) being matched, or
	// "" for the element itself.
	Target  string
	ID      string
	Classes []string
	Tag     string
}

// selectorIndex is what a StyleSheet works out about its selectors when a
// source is added: which selectors can match an element, and how far a
// change to an element's classes, id or attributes can change what matches.
type selectorIndex struct {
	// groups and starting are the sheet's slices the index describes.
	groups, starting []SelectorGroup
	buckets          selectorBuckets
	scopes           changeScopes
}

func newSelectorIndex(groups, starting []SelectorGroup) *selectorIndex {
	x := &selectorIndex{groups: groups, starting: starting}
	for gi := range groups {
		for si := range groups[gi].Selectors {
			if sel := &groups[gi].Selectors[si]; !sel.Invalid {
				x.buckets.add(newSelectorRef(gi, si), sel)
				x.scopes.recordSteps(sel.Steps, positionSelf)
			}
		}
	}
	for gi := range starting {
		for _, sel := range starting[gi].Selectors {
			if !sel.Invalid {
				x.scopes.recordSteps(sel.Steps, positionSelf)
			}
		}
	}
	return x
}

// currentIndex returns the sheet's index if it describes the sheet's groups.
// A copy of the sheet given other groups has none.
func (s *StyleSheet) currentIndex() *selectorIndex {
	x := s.index
	if x == nil || !sameGroups(x.groups, s.Groups) || !sameGroups(x.starting, s.StartingGroups) {
		return nil
	}
	return x
}

func sameGroups(a, b []SelectorGroup) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// Candidates appends to dst, in sheet order, each selector of s.Groups that
// can match the element q describes, and reports whether s has an index. A
// selector left out fails on a test of its last compound: the target, an
// id, a class or the tag. Without an index dst is returned as is and every
// selector is a candidate.
func (s *StyleSheet) Candidates(dst []SelectorRef, q CandidateQuery) ([]SelectorRef, bool) {
	x := s.currentIndex()
	if x == nil {
		return dst, false
	}
	return x.buckets.appendCandidates(dst, q), true
}

// ClassChangeScope reports how far from an element changing its class list
// from before to after can change which of the sheet's selectors match.
func (s *StyleSheet) ClassChangeScope(before, after []string) Scope {
	x := s.currentIndex()
	if x == nil {
		return ScopeDocument
	}
	scope := x.scopes.attributes["class"]
	for _, c := range before {
		if !slices.Contains(after, c) {
			scope = max(scope, x.scopes.classes[c])
		}
	}
	for _, c := range after {
		if !slices.Contains(before, c) {
			scope = max(scope, x.scopes.classes[c])
		}
	}
	return scope
}

// IDChangeScope reports how far from an element changing its id from before
// to after can change which of the sheet's selectors match.
func (s *StyleSheet) IDChangeScope(before, after string) Scope {
	x := s.currentIndex()
	if x == nil {
		return ScopeDocument
	}
	return max(x.scopes.attributes["id"], x.scopes.pseudoClasses, x.scopes.ids[before], x.scopes.ids[after])
}

// AttributeChangeScope reports how far from an element any change to its
// attribute name can change which of the sheet's selectors match.
// Pseudo-classes read the attributes HTML gives meaning to, so their tests
// count for every attribute but class and the author's data-* attributes.
func (s *StyleSheet) AttributeChangeScope(name string) Scope {
	x := s.currentIndex()
	if x == nil {
		return ScopeDocument
	}
	scope := x.scopes.attributes[name]
	switch {
	case name == "class":
		scope = max(scope, x.scopes.anyClass)
	case name == "id":
		scope = max(scope, x.scopes.anyID, x.scopes.pseudoClasses)
	case !strings.HasPrefix(name, "data-"):
		scope = max(scope, x.scopes.pseudoClasses)
	}
	return scope
}

// selectorBuckets files selectors by a test their last compound requires,
// so an element is matched only against selectors that can match it.
type selectorBuckets struct {
	ids, classes, tags map[string][]SelectorRef
	// any holds the selectors of the element itself without such a test.
	any []SelectorRef
	// generated holds the selectors of generated boxes, by target.
	generated map[string][]SelectorRef
}

func (b *selectorBuckets) add(ref SelectorRef, sel *Selector) {
	if sel.Target != "" {
		fileSelector(&b.generated, sel.Target, ref)
		return
	}
	var class, tag string
	if len(sel.Steps) > 0 {
		for _, p := range sel.Steps[len(sel.Steps)-1].Parts {
			switch {
			case p.Kind == SelectorID:
				fileSelector(&b.ids, p.Name, ref)
				return
			case p.Kind == SelectorClass && class == "":
				class = p.Name
			case p.Kind == SelectorTag && p.Name != "*":
				tag = p.Name
			}
		}
	}
	switch {
	case class != "":
		fileSelector(&b.classes, class, ref)
	case tag != "":
		fileSelector(&b.tags, tag, ref)
	default:
		b.any = append(b.any, ref)
	}
}

func fileSelector(bucket *map[string][]SelectorRef, key string, ref SelectorRef) {
	if *bucket == nil {
		*bucket = make(map[string][]SelectorRef)
	}
	(*bucket)[key] = append((*bucket)[key], ref)
}

func (b *selectorBuckets) appendCandidates(dst []SelectorRef, q CandidateQuery) []SelectorRef {
	if q.Target != "" {
		return append(dst, b.generated[q.Target]...)
	}
	start := len(dst)
	dst = append(dst, b.any...)
	if q.ID != "" {
		dst = append(dst, b.ids[q.ID]...)
	}
	for _, c := range q.Classes {
		if c != "" {
			dst = append(dst, b.classes[c]...)
		}
	}
	dst = append(dst, b.tags[q.Tag]...)
	// Each bucket is in sheet order; merge them, dropping the repeats of a
	// class listed twice.
	found := dst[start:]
	slices.Sort(found)
	return dst[:start+len(slices.Compact(found))]
}

// changeScopes records, for each class, id and attribute the selectors test,
// how far from an element a change to it can change what matches.
type changeScopes struct {
	classes, ids, attributes map[string]Scope
	// anyClass and anyID are the widest scopes of a class and an id test.
	anyClass, anyID Scope
	// pseudoClasses is the widest scope of a pseudo-class test.
	pseudoClasses Scope
}

// position is where an element a compound tests is, relative to the element
// whose rules are being matched.
type position uint8

const (
	// positionSelf is the element itself.
	positionSelf position = iota
	// positionAncestor is an ancestor: a change to it reaches its subtree.
	positionAncestor
	// positionSibling is an earlier sibling of the element or of one of its
	// ancestors: a change to it reaches its later siblings' subtrees.
	positionSibling
	// positionAnywhere is inside :has(), which matches an element by its
	// relatives, so a change can reach any element.
	positionAnywhere
)

func (p position) scope() Scope {
	switch p {
	case positionSibling:
		return ScopeSiblings
	case positionAnywhere:
		return ScopeDocument
	}
	return ScopeSubtree
}

// recordSteps records the tests of a selector whose last compound tests an
// element at position last. A nested selector's last compound tests the
// element its pseudo-class does, and its other compounds that element's
// ancestors or earlier siblings, so they keep their own position.
func (c *changeScopes) recordSteps(steps []SelectorStep, last position) {
	for i := len(steps) - 1; i >= 0; i-- {
		pos := last
		if i < len(steps)-1 && last != positionAnywhere {
			pos = positionAncestor
			if k := steps[i+1].Combinator; k == CombinatorAdjacent || k == CombinatorSibling {
				pos = positionSibling
			}
		}
		for j := range steps[i].Parts {
			c.recordPart(&steps[i].Parts[j], pos)
		}
	}
}

func (c *changeScopes) recordPart(p *SelectorPart, pos position) {
	scope := pos.scope()
	switch p.Kind {
	case SelectorClass:
		widenScope(&c.classes, p.Name, scope)
		c.anyClass = max(c.anyClass, scope)
	case SelectorID:
		widenScope(&c.ids, p.Name, scope)
		c.anyID = max(c.anyID, scope)
	case SelectorAttribute:
		widenScope(&c.attributes, p.Name, scope)
	case SelectorPseudoClass, SelectorPseudoFunction:
		if len(p.Selectors) == 0 {
			c.pseudoClasses = max(c.pseudoClasses, scope)
			return
		}
		nested := pos
		if p.Name == "has" {
			nested = positionAnywhere
		}
		for i := range p.Selectors {
			if !p.Selectors[i].Invalid {
				c.recordSteps(p.Selectors[i].Steps, nested)
			}
		}
	}
}

func widenScope(scopes *map[string]Scope, key string, scope Scope) {
	if *scopes == nil {
		*scopes = make(map[string]Scope)
	}
	(*scopes)[key] = max((*scopes)[key], scope)
}
