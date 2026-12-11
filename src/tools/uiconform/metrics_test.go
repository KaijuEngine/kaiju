package main

import "testing"

func TestNESMetricsRejectMissingComputedStyles(t *testing.T) {
	r := map[string]any{"x": map[string]any{"styles": map[string]any{"display": "inline-block"}, "rect": map[string]any{"x": 0.0, "y": 0.0, "width": 1.0, "height": 1.0}}}
	e := map[string]any{"x": map[string]any{"rect": map[string]any{"x": 0.0, "y": 0.0, "width": 1.0, "height": 1.0}}}
	_, errors := metricDifferences(r, e)
	if len(errors) == 0 {
		t.Fatal("missing computed style counted as verified")
	}
}

func TestNESMetricsDetectOnePixelShift(t *testing.T) {
	ref := map[string]any{"button": map[string]any{"rect": map[string]any{"x": 10.0, "y": 20.0, "width": 100.0, "height": 40.0}}}
	eng := map[string]any{"button": map[string]any{"rect": map[string]any{"x": 11.0, "y": 20.0, "width": 100.0, "height": 40.0}}}
	d, e := metricDifferences(ref, eng)
	if len(d) != 1 || len(e) == 0 {
		t.Fatalf("one-pixel geometry shift hidden: %v %v", d, e)
	}
}

func TestNESComparisonChecksLiveStateAndGeneratedContent(t *testing.T) {
	rect := map[string]any{"x": 0.0, "y": 0.0, "width": 1.0, "height": 1.0}
	reference := map[string]any{"control": map[string]any{"checked": true, "value": "on", "rect": rect, "after": map[string]any{"content": "none"}}}
	engine := map[string]any{"control": map[string]any{"checked": false, "value": "on", "rect": rect, "after": map[string]any{"content": "text"}}}
	if _, problems := metricDifferences(reference, engine); len(problems) != 2 {
		t.Fatal(problems)
	}
}
