package documents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func TestLintDocumentOutcomes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "inputs"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "app.flyb.cue")
	bindings := map[string]any{".todo.json": "schemas/todo.json"}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("schemas/todo.json", `{"type":"object","required":["title"],"properties":{"title":{"type":"string"}}}`)
	write("inputs/good.todo.json", `{"title":"ok"}`)
	write("inputs/bad.todo.json", `{"title":2}`)

	pass, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: bindings, Notes: []domain.RawNote{{Filepath: "inputs/good.todo.json"}, {Filepath: "inline.md"}}})
	if err != nil || len(pass) != 0 {
		t.Fatalf("expected clean lint, got %#v, %v", pass, err)
	}
	findings, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: bindings, Notes: []domain.RawNote{{Filepath: "inputs/bad.todo.json"}, {Filepath: "inputs/missing.todo.json"}}})
	if err != nil || len(findings) != 2 {
		t.Fatalf("expected validation and missing-input findings, got %#v, %v", findings, err)
	}
	if findings[0].Code != "document-schema-violation" || findings[1].Code != "document-input-unavailable" {
		t.Fatalf("unexpected stable diagnostic ordering: %#v", findings)
	}
	write("inputs/parse.todo.json", `{"title":`)
	parseFindings, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: bindings, Notes: []domain.RawNote{{Filepath: "inputs/parse.todo.json"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(parseFindings) != 1 || parseFindings[0].Code != "document-parse-error" {
		t.Fatalf("expected document-parse diagnostic, got %#v", parseFindings)
	}

	for name, raw := range map[string]domain.RawApp{
		"bad-binding": {ConfigPath: manifest, SchemasByExtension: map[string]any{"bad": "schema.json"}},
		"bad-root":    {ConfigPath: manifest, SchemasByExtension: []any{"bad"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Lint(context.Background(), raw)
			if err != nil || len(got) == 0 || got[0].Code != "document-schema-binding-invalid" {
				t.Fatalf("unexpected binding result %#v, %v", got, err)
			}
		})
	}

	write("schemas/bad.json", `{"type":`)
	compileFindings, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: map[string]any{".todo.json": "schemas/bad.json"}, Notes: []domain.RawNote{{Filepath: "inputs/good.todo.json"}, {Filepath: "inputs/bad.todo.json"}}})
	if err != nil || len(compileFindings) != 1 || compileFindings[0].Code != "document-schema-compile-error" {
		t.Fatalf("expected one cached schema compile finding, got %#v, %v", compileFindings, err)
	}
	missingSchema, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: map[string]any{".todo.json": "schemas/missing.json"}, Notes: []domain.RawNote{{Filepath: "inputs/good.todo.json"}}})
	if err != nil || len(missingSchema) != 1 || missingSchema[0].Code != "document-schema-unavailable" {
		t.Fatalf("unexpected missing schema result %#v, %v", missingSchema, err)
	}
	malformed, err := Lint(context.Background(), domain.RawApp{ConfigPath: manifest, SchemasByExtension: bindings, Notes: []domain.RawNote{{Filepath: "inputs/malformed.todo.json"}}})
	if err != nil || len(malformed) != 1 || malformed[0].Code != "document-input-unavailable" {
		t.Fatalf("unexpected unreadable input result %#v, %v", malformed, err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Lint(canceled, domain.RawApp{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected lint cancellation, got %v", err)
	}
}

func TestLintParseFailureAndDuplicateInput(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schemas", "s.json"), []byte(`true`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "x.todo.json"), []byte(`{"x":1,"x":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	raw := domain.RawApp{
		ConfigPath:         filepath.Join(root, "app.cue"),
		SchemasByExtension: map[string]any{".todo.json": "schemas/s.json"},
		Notes:              []domain.RawNote{{Filepath: "x.todo.json"}, {Filepath: "./x.todo.json"}},
	}
	findings, err := Lint(context.Background(), raw)
	if err != nil || len(findings) != 1 || findings[0].Code != "document-parse-error" {
		t.Fatalf("expected one parse finding for normalized duplicate path, got %#v, %v", findings, err)
	}
	if !strings.Contains(findings[0].Message, "duplicate") {
		t.Fatalf("expected duplicate-key detail, got %#v", findings[0])
	}
}

func TestSortDiagnosticsUsesEveryTieBreaker(t *testing.T) {
	setters := map[string]func(*Diagnostic){
		"document": func(d *Diagnostic) { d.DocumentPath = "z" },
		"schema":   func(d *Diagnostic) { d.SchemaPath = "z" },
		"instance": func(d *Diagnostic) { d.InstancePath = "z" },
		"code":     func(d *Diagnostic) { d.Code = "z" },
		"message":  func(d *Diagnostic) { d.Message = "z" },
	}
	base := Diagnostic{DocumentPath: "a", SchemaPath: "a", InstancePath: "a", Code: "a", Message: "a"}
	for name, set := range setters {
		t.Run(name, func(t *testing.T) {
			greater := base
			set(&greater)
			got := sortDiagnostics([]Diagnostic{greater, base})
			if got[0] != base || got[1] != greater {
				t.Fatalf("unexpected ordering: %#v", got)
			}
		})
	}
}
