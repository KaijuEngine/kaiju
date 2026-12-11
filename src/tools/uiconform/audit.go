package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/integration_testing/nescase"
)

type occurrence struct {
	Index      uint64            `json:"ordinal"`
	Important  bool              `json:"important,omitempty"`
	Timeline   string            `json:"timeline,omitempty"`
	Offsets    []float64         `json:"offsets,omitempty"`
	Cases      []string          `json:"exercisedBy,omitempty"`
	ID         string            `json:"id"`
	Property   string            `json:"property"`
	Value      string            `json:"value"`
	Status     string            `json:"status"`
	Reason     string            `json:"reason"`
	Selectors  []style.Selector  `json:"selectors,omitempty"`
	Conditions []style.Condition `json:"conditions,omitempty"`
}

func auditCSS(source string) []occurrence {
	s := style.StyleSheet{}
	s.Add(source, style.OriginAuthor, "engine/ui/markup/css/testdata/nes.min.css")
	byIndex := map[uint64]*occurrence{}
	add := func(r style.Rule) *occurrence {
		if old := byIndex[r.Declaration]; old != nil {
			return old
		}
		row := &occurrence{ID: fmt.Sprintf("declaration-%04d", r.Declaration), Index: r.Declaration, Property: r.Property, Important: r.Important, Value: r.RawValue, Status: "unverified-blocking", Reason: "No matching capture has exercised this declaration"}
		byIndex[r.Declaration] = row
		return row
	}
	for _, g := range s.Groups {
		for _, r := range g.Rules {
			row := add(r)
			row.Selectors = append(row.Selectors, g.Selectors...)
			row.Conditions = g.Conditions
		}
	}
	for _, k := range s.Keyframes {
		for _, f := range k.Frames {
			for _, r := range f.Rules {
				row := add(r)
				row.Timeline = k.Name
				row.Offsets = f.Offsets
				row.Conditions = k.Conditions
			}
		}
	}
	for _, entry := range s.Skipped {
		row := add(entry.Rule)
		row.Status = "inactive"
		row.Reason = "At-rule @" + entry.AtRule + " is inactive in the Chromium screen profile"
	}
	var rows []occurrence
	for _, key := range slices.Sorted(maps.Keys(byIndex)) {
		row := byIndex[key]
		if len(row.Selectors) > 0 && !slices.ContainsFunc(row.Selectors, func(s style.Selector) bool { return !s.Invalid }) {
			row.Status, row.Reason = "inactive", "Selector list contains an unsupported pseudo-element in this profile"
		}
		for _, c := range row.Conditions {
			if c.Kind == "supports" && !c.Matches(css.DefaultCapabilities()) {
				row.Status, row.Reason = "inactive", "Feature query evaluates false: "+c.Expression
			}
		}
		rows = append(rows, *row)
	}
	return rows
}

// Only exclude a fallback defeated by the same selector in every pinned viewport.
func classifyFallbacks(rows []occurrence, cases []nescase.Case) {
	applies := func(row occurrence, width, height int, dpr float64) bool {
		ctx := css.DefaultCapabilities()
		ctx.Width, ctx.Height, ctx.DPR = float64(width), float64(height), dpr
		for _, condition := range row.Conditions {
			if !condition.Matches(ctx) {
				return false
			}
		}
		return true
	}
	for i := range rows {
		r := &rows[i]
		if r.Status != "unverified-blocking" || len(r.Selectors) == 0 {
			continue
		}
		switch r.Property {
		case "-ms-overflow-style", "-webkit-font-smoothing", "-webkit-tap-highlight-color", "-webkit-text-size-adjust":
			r.Status, r.Reason = "inactive", "Platform-specific scrollbar, text or touch behavior is inactive in the pinned desktop mouse and screen profile"
			continue
		}
		covered, applicable := true, false
		for _, c := range cases {
			viewports := [][2]int{{c.Width, c.Height}}
			for _, action := range c.Actions {
				if action.Op == "resize" {
					viewports = append(viewports, [2]int{action.Width, action.Height})
				}
			}
			for _, size := range viewports {
				if !applies(*r, size[0], size[1], c.DPR) {
					continue
				}
				applicable = true
				for _, sel := range r.Selectors {
					if sel.Invalid {
						continue
					}
					winner := slices.ContainsFunc(rows[i+1:], func(later occurrence) bool {
						if later.Property != r.Property || (r.Important && !later.Important) || (later.Status != "exercised" && later.Status != "implemented") {
							return false
						}
						return applies(later, size[0], size[1], c.DPR) && slices.ContainsFunc(later.Selectors, func(other style.Selector) bool { return sel.Equivalent(other) })
					})
					if !winner {
						covered = false
						break
					}
				}
				if !covered {
					break
				}
			}
			if !covered {
				break
			}
		}
		if covered && applicable {
			r.Status, r.Reason = "inactive", "Overridden by a later exercised declaration for the same selector and property in every applicable pinned viewport"
		}
	}
}

func writeAudit(c config, m nescase.Manifest, hashes map[string]string, source string) error {
	rows := auditCSS(source)
	lookup := make(map[uint64]*occurrence, len(rows))
	for i := range rows {
		lookup[rows[i].Index] = &rows[i]
	}
	var summary struct {
		Results     []result
		InputHashes map[string]string
		Backend     string
	}
	_ = jsonRead(filepath.Join(c.out, "run.json"), &summary)
	approved := map[string]bool{}
	if maps.Equal(summary.InputHashes, hashes) && summary.Backend == c.backend {
		for _, r := range summary.Results {
			approved[r.ID] = r.Status == "PASS"
		}
	}
	for _, v := range m.Cases {
		var evidence struct {
			CaseID, Backend string
			InputHashes     map[string]string
			Declarations    map[string]string
		}
		if err := jsonRead(filepath.Join(c.out, "cases", v.ID, "engine.json"), &evidence); err != nil || evidence.CaseID != v.ID || evidence.Backend != c.backend || !maps.Equal(evidence.InputHashes, hashes) {
			continue
		}
		for key, errText := range evidence.Declarations {
			index, err := strconv.ParseUint(key, 10, 64)
			row := lookup[index]
			if err != nil || row == nil || row.Status == "inactive" {
				continue
			}
			row.Cases = append(row.Cases, v.ID)
			if errText != "" {
				row.Status, row.Reason = "unsupported", errText
				continue
			}
			if row.Status == "unsupported" || row.Status == "implemented" {
				continue
			}
			if approved[v.ID] {
				row.Status, row.Reason = "implemented", "Declaration exercised in an approved pixel and metric comparison"
			} else {
				row.Status, row.Reason = "exercised", "Processor ran in a submitted GPU frame. Visual comparison is still open"
			}
		}
	}
	classifyFallbacks(rows, m.Cases)
	counts := map[string]int{}
	pending := 0
	for _, r := range rows {
		counts[r.Status]++
		if r.Status != "implemented" && r.Status != "inactive" {
			pending++
		}
	}
	status := "PASS"
	if pending > 0 {
		status = "BLOCKED"
	}
	if err := jsonWrite(filepath.Join(c.out, "audit.json"), map[string]any{"status": status, "backend": c.backend, "inputHashes": hashes, "counts": counts, "declaredCases": len(m.Cases), "sourceDeclarations": len(rows), "effectiveOccurrenceCoverage": pending == 0, "occurrences": rows}); err != nil {
		return err
	}
	if pending > 0 {
		return fmt.Errorf("BLOCKED: %d of %d declaration occurrences still need implementation or visual verification", pending, len(rows))
	}
	return nil
}
