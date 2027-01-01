package animation_workspace

import (
	"os"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine"
	"kaijuengine.com/localization"
)

func TestLocalizedAnimationReport(t *testing.T) {
	messages, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = messages.SetLocale("es-MX"); err != nil {
		t.Fatal(err)
	}
	w := new(Workspace)
	w.Host = &engine.Host{Messages: messages}

	report := authoring.AnimationReport{Checks: []authoring.AnimationCheckResult{
		{Name: "Door {count}", Kind: "value", Message: "value 1 = 2 (tolerance 0)", Actual: 1, Expected: 2},
		{Name: "Impact", Kind: "cue", Message: "missing event Hit {count}"},
	}}
	body := w.reportDetails(report)
	for _, part := range []string{"Pistas 0", "Comprobaciones superadas 0/2", "Door {count}", "1 = 2", "tolerancia", "falta el evento Hit {count}"} {
		if !strings.Contains(body, part) {
			t.Fatalf("missing %q in %q", part, body)
		}
	}
	if report.Checks[0].Message != "value 1 = 2 (tolerance 0)" || w.recipeName("overshoot") != "Sobrepaso" {
		t.Fatal("unexpected report or preset", report)
	}
	_, err = traceEndpoint("From", "NaN")
	if err == nil || !strings.Contains(err.Error(), "From needs") || !strings.Contains(w.errorText(err), "tiempo finito") {
		t.Fatal(err)
	}
}
