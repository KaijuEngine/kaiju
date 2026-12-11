package style

import (
	"cmp"
	"slices"
	"strings"
)

// CompareCascade orders low to high CSS priority. Equal values retain input
// order; SourceOrder is independent of property processor execution Sort.
func CompareCascade(a, b Rule) int {
	if n := cmp.Compare(originPriority(a), originPriority(b)); n != 0 {
		return n
	}
	if a.Inline != b.Inline {
		if a.Inline {
			return 1
		}
		return -1
	}
	if n := a.Specificity.Compare(b.Specificity); n != 0 {
		return n
	}
	return cmp.Compare(a.SourceOrder, b.SourceOrder)
}

func originPriority(r Rule) int {
	rank := r.Origin.rank()
	if r.Important {
		return 5 - rank
	}
	return rank
}

func (o Origin) rank() int {
	switch o {
	case OriginUserAgent:
		return 0
	case OriginUser:
		return 1
	default:
		return 2
	}
}

// Cascade returns matching declarations in increasing priority. Conditional
// winners remain available until the element's current state is known.
func Cascade(in []Rule) []Rule {
	out := slices.DeleteFunc(slices.Clone(in), func(r Rule) bool { return r.Invalid })
	slices.SortStableFunc(out, CompareCascade)
	// Walk highest priority first. An unconditional winner also dominates all
	// weaker state-dependent declarations of the same longhand.
	type key struct {
		property string
		state    RuleInvoke
		origin   Origin
	}
	claimed := make(map[key]bool, len(out))
	first := len(out)
	for i := len(out) - 1; i >= 0; i-- {
		r := out[i]
		k := key{property: r.Property, state: r.Invocation}
		// Keep the winner from each origin until a custom property's state and
		// any origin rollback have been resolved on its element.
		if strings.HasPrefix(r.Property, "--") {
			k.origin = r.Origin
		}
		if claimed[k] || k.state != RuleInvokeImmediate && claimed[key{property: k.property, origin: k.origin}] {
			continue
		}
		first--
		out[first] = r
		claimed[k] = true
		for _, property := range shorthandLonghands[r.Property] {
			k.property = property
			claimed[k] = true
		}
	}
	clear(out[:first])
	return out[first:]
}

// The matching phase can discard longhands superseded by a stronger shorthand
// before variable substitution. Use the same side names as actual expansion.
var shorthandLonghands = func() map[string][]string {
	names := make(map[string][]string)
	for name, sides := range boxLonghands {
		names[name] = sides[:]
	}
	border := []string{"border-width", "border-style", "border-color"}
	for i, side := range borderSides {
		parts := []string{boxLonghands["border-width"][i], boxLonghands["border-style"][i], boxLonghands["border-color"][i]}
		names[side] = parts
		border = append(border, side)
		border = append(border, parts...)
	}
	names["gap"] = []string{"row-gap", "column-gap"}
	names["border"] = border
	return names
}()
