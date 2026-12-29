package validate

import (
	"context"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

type diagExpectation struct {
	code string
	path string
}

func assertHasDiagnostics(t *testing.T, diagnostics []domain.Diagnostic, want []diagExpectation, label string) {
	t.Helper()
	for _, item := range want {
		found := false
		for _, d := range diagnostics {
			if d.Code == item.code && d.Path == item.path {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %s diagnostic %s at %s, got %#v", label, item.code, item.path, diagnostics)
		}
	}
}

func TestCollectDiagnosticsCanonicalizesNilAndOrder(t *testing.T) {
	if got := collectDiagnostics(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil diagnostics were not canonicalized: %#v", got)
	}
	got := collectDiagnostics([]domain.Diagnostic{{Code: "z"}, {Code: "a"}})
	if len(got) != 2 || got[0].Code != "a" || got[1].Code != "z" {
		t.Fatalf("diagnostics were not sorted: %#v", got)
	}
}

func validateRaw(t *testing.T, raw domain.RawApp) (domain.ValidatedApp, domain.ValidationReport) {
	t.Helper()
	app, report, err := AppDataValidator{}.Validate(context.Background(), raw)
	if err != nil {
		t.Fatalf("validate failed: %v", err)
	}
	return app, report
}

func rawAppWithMinimalShape(registry domain.RawArgumentRegistry) domain.RawApp {
	return domain.RawApp{
		Source:        "app",
		Reports:       []domain.RawReport{{Title: "R", Filepath: "reports/r.md", Sections: []domain.RawReportSection{{Title: "S"}}}},
		Notes:         []domain.RawNote{{Name: "n1", Title: "N1"}},
		Relationships: []domain.RawRelationship{{FromID: "n1", ToID: "n2", Label: "L"}},
		Registry:      registry,
	}
}
