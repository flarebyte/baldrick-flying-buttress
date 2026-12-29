package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func TestRenderNoteBodyWrapperAndSchemaArgumentDetection(t *testing.T) {
	note := domain.Note{ID: "inline", Markdown: "body"}
	if got, err := renderNoteBody(context.Background(), note, t.TempDir()); err != nil || got != "body" {
		t.Fatalf("renderNoteBody() = %q, %v", got, err)
	}
	if hasSchemaRenderArgument(domain.Note{ArgumentsCSV: "render-document=schema"}) != true {
		t.Fatal("schema render argument was not detected")
	}
	if hasSchemaRenderArgument(domain.Note{ArgumentsCSV: "render-document=plain\nformat-csv=raw"}) {
		t.Fatal("unexpected schema render argument")
	}
	if (lintNamesAction{}).AllowOnValidationErrors() {
		t.Fatal("name lint must not run with validation errors")
	}
	if _, err := renderNoteBody(context.Background(), domain.Note{ArgumentsCSV: "render-document=schema"}, t.TempDir()); err == nil || !strings.Contains(err.Error(), "file-backed") {
		t.Fatalf("expected inline schema render failure, got %v", err)
	}
}

func TestRootWrapperFunctions(t *testing.T) {
	validator := validatorWith(domain.ValidatedApp{}, domain.ValidationReport{}, nil)
	root := NewRootCmd(stubLoader(), validator)
	if root.Use != "flyb" {
		t.Fatalf("unexpected root command name %q", root.Use)
	}
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"validate"})
	if err := root.Execute(); err != nil {
		t.Fatalf("NewRootCmd validate failed: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Execute([]string{"--help"}, &stdout, &stderr, nil, nil); code != 0 {
		t.Fatalf("Execute help returned %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := ExecuteContext(context.Background(), []string{"--help"}, &stdout, &stderr, nil, nil); code != 0 {
		t.Fatalf("ExecuteContext help returned %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Execute([]string{"validate"}, &stdout, &stderr, stubLoader(), validator); code != 0 {
		t.Fatalf("Execute validate returned %d: %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := ExecuteContext(context.Background(), []string{"validate"}, &stdout, &stderr, stubLoader(), validator); code != 0 {
		t.Fatalf("ExecuteContext validate returned %d: %s", code, stderr.String())
	}
}

func TestSmallMarkdownHelpers(t *testing.T) {
	for _, input := range []struct {
		path string
		ext  string
		want string
	}{
		{path: "Dockerfile", want: "dockerfile"},
		{path: "script.py", ext: ".py", want: "python"},
		{path: "main.rs", ext: ".rs", want: "rust"},
		{path: "script.sh", ext: ".sh", want: "bash"},
		{path: "file.handlebars", ext: ".handlebars", want: "handlebars"},
		{path: "math.tex", ext: ".tex", want: "latex"},
		{path: "script.bash", ext: ".bash", want: "bash"},
		{path: "template.hbs", ext: ".hbs", want: "handlebars"},
		{path: "readme.md", ext: ".md", want: "markdown"},
		{path: "diagram.mmd", ext: ".mmd", want: "mermaid"},
		{path: "flow.puml", ext: ".puml", want: "plantuml"},
		{path: "config.yml", ext: ".yml", want: "yaml"},
		{path: "unknown.xyz", ext: ".xyz", want: "xyz"},
		{path: "unknown", want: ""},
	} {
		if got := codeLanguage(input.path, input.ext); got != input.want {
			t.Errorf("codeLanguage(%q, %q) = %q, want %q", input.path, input.ext, got, input.want)
		}
	}
	if got, err := parseCSVFilter(" status : active "); err != nil || got.column != "status" || got.value != "active" {
		t.Fatalf("unexpected CSV filter %#v, %v", got, err)
	}
	for _, value := range []string{"", "missing-colon", ":value", "column:"} {
		if _, err := parseCSVFilter(value); err == nil {
			t.Errorf("expected CSV filter %q to fail", value)
		}
	}
	if valueAtColumn([]string{"x"}, -1) != "" || valueAtColumn([]string{"x"}, 1) != "" || valueAtColumn([]string{"x"}, 0) != "x" {
		t.Fatal("unexpected CSV column lookup")
	}
	if resolveShowLabels([]string{"show-labels=false"}) || !resolveShowLabels([]string{"show-labels=invalid", "show-labels=true"}) {
		t.Fatal("show-labels should use the last valid argument")
	}
}

func TestArgumentAndCommandFormatHelpers(t *testing.T) {
	if normalizeWorkerCount(0) != 1 || normalizeWorkerCount(3) != 3 {
		t.Fatal("unexpected worker count normalization")
	}
	for _, kind := range []string{namesKindAll, namesKindNotes, namesKindRelationships} {
		if err := validateNamesKind(kind); err != nil {
			t.Errorf("valid names kind %q rejected: %v", kind, err)
		}
	}
	if validateNamesKind("unknown") == nil {
		t.Fatal("expected invalid names kind error")
	}
	for _, format := range []string{namesFormatTable, namesFormatJSON} {
		if err := validateNamesFormat(format); err != nil {
			t.Errorf("valid names format %q rejected: %v", format, err)
		}
	}
	if validateNamesFormat("yaml") == nil {
		t.Fatal("expected invalid names format error")
	}
	for _, format := range []string{reportsFormatTable, reportsFormatJSON} {
		if err := validateReportsFormat(format); err != nil {
			t.Errorf("valid reports format %q rejected: %v", format, err)
		}
	}
	if validateReportsFormat("yaml") == nil {
		t.Fatal("expected invalid reports format error")
	}
}

func TestRenderNoteBodyFileBranches(t *testing.T) {
	root := t.TempDir()
	for path, contents := range map[string]string{
		"src/main.go":      "package main\n",
		"img/diagram.png":  "image-bytes",
		"data/unknown.bin": "unknown",
	} {
		fullPath := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	code, err := renderNoteBody(context.Background(), domain.Note{ID: "code", Filepath: "src/main.go"}, root)
	if err != nil || !strings.Contains(code, "```go\npackage main") {
		t.Fatalf("unexpected code body %q, %v", code, err)
	}
	media, err := renderNoteBody(context.Background(), domain.Note{ID: "image", Title: "Diagram", Filepath: "img/diagram.png"}, root)
	if err != nil || media != "![Diagram](img/diagram.png)" {
		t.Fatalf("unexpected media body %q, %v", media, err)
	}
	media, err = renderFileMedia(domain.Note{ID: "image-id", Filepath: "img/diagram.png"})
	if err != nil || media != "![image-id](img/diagram.png)" {
		t.Fatalf("unexpected fallback media body %q, %v", media, err)
	}
	if _, err := renderNoteBody(context.Background(), domain.Note{ID: "unknown", Filepath: "data/unknown.bin"}, root); err == nil {
		t.Fatal("expected unsupported file type error")
	}
	if _, err := renderNoteBodyWithDocuments(context.Background(), domain.Note{ID: "schema", Filepath: "data/unknown.bin", ArgumentsCSV: "render-document=schema"}, root, nil); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("expected unavailable schema renderer error, got %v", err)
	}
}

func TestResolveSeverityValues(t *testing.T) {
	for _, test := range []struct {
		input string
		want  domain.Severity
	}{
		{input: "", want: domain.SeverityWarning},
		{input: " warning ", want: domain.SeverityWarning},
		{input: "error", want: domain.SeverityError},
	} {
		got, err := resolveSeverity(test.input)
		if err != nil || got != test.want {
			t.Errorf("resolveSeverity(%q) = %q, %v", test.input, got, err)
		}
	}
	if _, err := resolveSeverity("fatal"); err == nil {
		t.Fatal("expected invalid severity error")
	}
}
