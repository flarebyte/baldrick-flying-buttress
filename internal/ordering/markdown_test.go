package ordering

import (
	"reflect"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func TestMarkdownOrderingHelpers(t *testing.T) {
	reports := []domain.MarkdownReport{
		{Filepath: "z.md", Title: "A"},
		{Filepath: "a.md", Title: "Z"},
		{Filepath: "a.md", Title: "A"},
	}
	if got := MarkdownReports(reports); !reflect.DeepEqual([]string{got[0].Title, got[1].Title, got[2].Title}, []string{"A", "Z", "A"}) || got[0].Filepath != "a.md" || got[2].Filepath != "z.md" {
		t.Fatalf("unexpected Markdown report ordering: %#v", got)
	}
	if reports[0].Filepath != "z.md" {
		t.Fatal("MarkdownReports mutated its input")
	}

	h2 := MarkdownH2Sections([]domain.MarkdownH2Section{
		{Title: "B"}, {Title: "A", Description: "z"}, {Title: "A", Description: "a"},
	})
	if got := []string{h2[0].Title + h2[0].Description, h2[1].Title + h2[1].Description, h2[2].Title + h2[2].Description}; !reflect.DeepEqual(got, []string{"Aa", "Az", "B"}) {
		t.Fatalf("unexpected H2 ordering: %#v", got)
	}
	h3 := MarkdownH3Sections([]domain.MarkdownH3Section{
		{Title: "B"}, {Title: "A", Description: "z"}, {Title: "A", Description: "a"},
	})
	if got := []string{h3[0].Title + h3[0].Description, h3[1].Title + h3[1].Description, h3[2].Title + h3[2].Description}; !reflect.DeepEqual(got, []string{"Aa", "Az", "B"}) {
		t.Fatalf("unexpected H3 ordering: %#v", got)
	}
	if got := Strings([]string{"z", "a", "m"}); !reflect.DeepEqual(got, []string{"a", "m", "z"}) {
		t.Fatalf("unexpected string ordering: %#v", got)
	}
}

func TestDiagnosticsUsesAllStableTieBreakers(t *testing.T) {
	setters := map[string]func(*domain.Diagnostic){
		"code":        func(d *domain.Diagnostic) { d.Code = "z" },
		"severity":    func(d *domain.Diagnostic) { d.Severity = domain.SeverityWarning },
		"source":      func(d *domain.Diagnostic) { d.Source = "z" },
		"location":    func(d *domain.Diagnostic) { d.Location = "z" },
		"path":        func(d *domain.Diagnostic) { d.Path = "z" },
		"argument":    func(d *domain.Diagnostic) { d.ArgumentName = "z" },
		"label":       func(d *domain.Diagnostic) { d.LabelValue = "z" },
		"subject":     func(d *domain.Diagnostic) { d.SubjectLabel = "z" },
		"edge":        func(d *domain.Diagnostic) { d.EdgeLabel = "z" },
		"counterpart": func(d *domain.Diagnostic) { d.CounterpartLabel = "z" },
		"message":     func(d *domain.Diagnostic) { d.Message = "z" },
	}
	base := domain.Diagnostic{Code: "a", Severity: domain.SeverityError, Source: "a", Location: "a", Path: "a", ArgumentName: "a", LabelValue: "a", SubjectLabel: "a", EdgeLabel: "a", CounterpartLabel: "a", Message: "a"}
	for name, set := range setters {
		t.Run(name, func(t *testing.T) {
			greater := base
			set(&greater)
			input := []domain.Diagnostic{greater, base}
			got := Diagnostics(input)
			if !reflect.DeepEqual(got, []domain.Diagnostic{base, greater}) {
				t.Fatalf("diagnostic ordering failed: %#v", got)
			}
			if !reflect.DeepEqual(input, []domain.Diagnostic{greater, base}) {
				t.Fatal("Diagnostics mutated its input")
			}
		})
	}
}
