package domain

import "testing"

func TestFormatDiagnosticMessage(t *testing.T) {
	if got := FormatDiagnosticMessage("invalid", Diagnostic{}); got != "invalid" {
		t.Fatalf("unexpected empty-context message %q", got)
	}
	diagnostic := Diagnostic{
		ReportTitle:      "Architecture",
		SectionTitle:     "Overview",
		NoteName:         "intro",
		RelationshipFrom: "a",
		RelationshipTo:   "b",
		ArgumentName:     "renderer",
		SubjectLabel:     "flow",
		EdgeLabel:        "contains",
		CounterpartLabel: "step",
		LabelValue:       "primary",
	}
	want := "invalid [reportTitle=Architecture, sectionTitle=Overview, noteName=intro, relationship=a->b, argumentName=renderer, subjectLabel=flow, edgeLabel=contains, counterpartLabel=step, labelValue=primary]"
	if got := FormatDiagnosticMessage("invalid", diagnostic); got != want {
		t.Fatalf("unexpected contextual message %q", got)
	}
}

func TestValidationReportHasErrors(t *testing.T) {
	for _, test := range []struct {
		name   string
		report ValidationReport
		want   bool
	}{
		{name: "empty"},
		{name: "warning", report: ValidationReport{Diagnostics: []Diagnostic{{Severity: SeverityWarning}}}},
		{name: "error", report: ValidationReport{Diagnostics: []Diagnostic{{Severity: SeverityError}}}, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.report.HasErrors(); got != test.want {
				t.Fatalf("HasErrors() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestReportIDFromFilepath(t *testing.T) {
	for path, want := range map[string]string{
		"reports/architecture.md": "architecture",
		"README":                  "README",
		"nested/report.v1.json":   "report.v1",
	} {
		if got := ReportIDFromFilepath(path); got != want {
			t.Errorf("ReportIDFromFilepath(%q) = %q, want %q", path, got, want)
		}
	}
}
