package documents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestParseBindingsAndMatch(t *testing.T) {
	bindings, diagnostics := ParseBindings(map[string]any{
		".json":      "schemas/default.json",
		".todo.json": "schemas/todo.json",
	})
	if len(diagnostics) != 0 {
		t.Fatalf("unexpected binding diagnostics: %#v", diagnostics)
	}
	if got, ok := MatchBinding("weekly.todo.json", bindings); !ok || got.Extension != ".todo.json" {
		t.Fatalf("expected longest suffix, got %#v, %v", got, ok)
	}
	if _, ok := MatchBinding("weekly.TODO.json", bindings); !ok {
		t.Fatal("expected the generic case-sensitive JSON suffix to match")
	}
	if _, ok := MatchBinding("weekly.csv", bindings); ok {
		t.Fatal("unexpected suffix match")
	}

	bindings, diagnostics = ParseBindings(map[string]any{
		"bad":          "schemas/a.json",
		".xml":         "schemas/b.json",
		".todo.yaml":   "../todo.json",
		".todo.csv":    42,
		".valid.json":  "schemas/ok.json",
		".other.json":  "C:\\schemas\\bad.json",
		".remote.yaml": "https://example.test/schema.json",
	})
	if len(bindings) != 1 || bindings[0].Extension != ".valid.json" {
		t.Fatalf("expected only valid binding, got %#v", bindings)
	}
	if len(diagnostics) != 6 {
		t.Fatalf("expected six binding diagnostics, got %#v", diagnostics)
	}
	if _, diagnostics = ParseBindings([]any{"not", "a", "map"}); len(diagnostics) != 1 {
		t.Fatalf("expected top-level binding shape diagnostic, got %#v", diagnostics)
	}
	if bindings, diagnostics = ParseBindings(nil); len(bindings) != 0 || len(diagnostics) != 0 {
		t.Fatalf("nil bindings should be empty, got %#v %#v", bindings, diagnostics)
	}
}

func TestCleanRelativePath(t *testing.T) {
	for _, path := range []string{"", ".", "..", "../outside.json", "/absolute.json", "a\\b.json", "a:b.json", "https://example.test/schema.json", "//server/file"} {
		t.Run(path, func(t *testing.T) {
			if _, err := CleanRelativePath(path); err == nil {
				t.Fatalf("expected path %q to be rejected", path)
			}
		})
	}
	if got, err := CleanRelativePath("schemas/./todo.json"); err != nil || got != "schemas/todo.json" {
		t.Fatalf("unexpected cleaned path %q, %v", got, err)
	}
}

func TestProjectJSON(t *testing.T) {
	projected, err := Project("x.json", []byte(`{"n":9007199254740993,"nested":{"a/b":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	object := projected.Value.(map[string]any)
	if object["n"].(jsonNumberStringer).String() != "9007199254740993" {
		t.Fatalf("number lost precision: %#v", object["n"])
	}
	if projected.Locations == nil {
		t.Fatal("JSON projection should return a locations map")
	}

	for _, data := range [][]byte{
		[]byte(`{"a":1,"a":2}`),
		[]byte(`{} {}`),
		[]byte(`{"broken":`),
		{0xff},
	} {
		if _, err := Project("x.json", data); err == nil {
			t.Fatalf("expected JSON parse error for %q", data)
		}
	}
	if _, err := Project("x.txt", []byte("text")); err == nil {
		t.Fatal("expected unsupported extension error")
	}
	if _, err := Project("x.json", make([]byte, 1<<20+1)); err == nil {
		t.Fatal("expected document size limit error")
	}
}

type jsonNumberStringer interface{ String() string }

func TestProjectYAML(t *testing.T) {
	projected, err := Project("x.yaml", []byte("title: Example\ncount: 12\nitems: [true, null, 1.5]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if projected.Locations["/title"].Line != 1 || projected.Locations["/items/2"].Column == 0 {
		t.Fatalf("expected YAML source locations, got %#v", projected.Locations)
	}
	for name, data := range map[string]string{
		"duplicate":  "a: 1\na: 2\n",
		"non-string": "1: value\n",
		"alias":      "a: &x value\nb: *x\n",
		"merge":      "base: &x {a: 1}\ncopy: {<<: *x}\n",
		"tag":        "value: !custom text\n",
		"multi-doc":  "a: 1\n---\nb: 2\n",
		"bad-yaml":   "a: [\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Project("x.yml", []byte(data)); err == nil {
				t.Fatal("expected YAML projection error")
			}
		})
	}
	quotedMergeKey, err := Project("x.yaml", []byte("'<<': ordinary\n"))
	if err != nil {
		t.Fatalf("quoted merge spelling should remain an ordinary string key: %v", err)
	}
	if quotedMergeKey.Value.(map[string]any)["<<"] != "ordinary" {
		t.Fatalf("unexpected quoted key projection: %#v", quotedMergeKey.Value)
	}
	if _, err := Project("x.yaml", []byte{0xff}); err == nil {
		t.Fatal("expected invalid UTF-8 error")
	}
}

func TestProjectCSV(t *testing.T) {
	projected, err := Project("x.csv", []byte("id,title\n001,\"Quoted, title\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	root := projected.Value.(map[string]any)
	if root["columns"].([]any)[0] != "id" || root["rows"].([]any)[0].(map[string]any)["id"] != "001" {
		t.Fatalf("unexpected CSV projection: %#v", root)
	}
	if projected.Locations["/rows/0/id"].Line != 2 {
		t.Fatalf("missing CSV cell location: %#v", projected.Locations)
	}
	if got := len(root["rows"].([]any)); got != 1 {
		t.Fatalf("unexpected CSV row count %d", got)
	}
	headerOnly, err := Project("x.csv", []byte("a,b\n"))
	if err != nil || len(headerOnly.Value.(map[string]any)["rows"].([]any)) != 0 {
		t.Fatalf("header-only CSV should produce empty rows: %#v, %v", headerOnly, err)
	}
	for name, data := range map[string]string{
		"empty":        "",
		"empty-header": ",b\n1,2\n",
		"duplicate":    "a,a\n1,2\n",
		"wrong-width":  "a,b\n1\n",
		"bad-quote":    "a\n\"broken\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Project("x.csv", []byte(data)); err == nil {
				t.Fatal("expected CSV projection error")
			}
		})
	}
}

func TestReadConfined(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "inputs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inputs", "todo.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := ReadDocument(context.Background(), root, "inputs/todo.json")
	if err != nil || string(data) != "{}" {
		t.Fatalf("unexpected confined read %q, %v", data, err)
	}
	for _, path := range []string{"../outside", "/absolute", "missing.json", "inputs"} {
		if _, err := ReadConfined(context.Background(), root, path, 10); err == nil {
			t.Errorf("expected read %q to fail", path)
		}
	}
	if _, err := ReadConfined(context.Background(), root, "inputs/todo.json", 1); err == nil {
		t.Fatal("expected size limit error")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadDocument(canceled, root, "inputs/todo.json"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.json"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.json"), filepath.Join(root, "inputs", "link.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ReadDocument(context.Background(), root, "inputs/link.json"); err == nil {
		t.Fatal("expected escaping symlink to be refused")
	}
}

func TestCompileSchemaAndReferences(t *testing.T) {
	schema, err := CompileSchema("schemas/todo.json", []byte(`{"$defs":{"todo":{"type":"object","required":["title"],"properties":{"title":{"type":"string"}}}},"$ref":"#/$defs/todo"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(map[string]any{"title": "ok"}); err != nil {
		t.Fatalf("valid document rejected: %v", err)
	}
	if err := schema.Validate(map[string]any{}); err == nil {
		t.Fatal("invalid document accepted")
	}
	for name, data := range map[string]string{
		"bad-json":       `{"type":`,
		"duplicate":      `{"type":"string","type":"number"}`,
		"unsupported":    `{"$schema":"https://json-schema.org/draft/2019-09/schema","type":"string"}`,
		"external-ref":   `{"$ref":"https://example.test/schema.json"}`,
		"relative-ref":   `{"$ref":"other.json"}`,
		"nested-dialect": `{"properties":{"x":{"$schema":"https://json-schema.org/draft/2019-09/schema"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := CompileSchema("schemas/bad.json", []byte(data)); err == nil {
				t.Fatal("expected schema compilation error")
			}
		})
	}
	if _, err := CompileSchema("schemas/big.json", make([]byte, 1<<20+1)); err == nil {
		t.Fatal("expected schema size error")
	}
	if got := InstancePointer([]string{"a/b", "x~y", "0"}); got != "/a~1b/x~0y/0" {
		t.Fatalf("unexpected instance pointer %q", got)
	}
}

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

func TestRenderSessionAndAnnotationPreflight(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	schemaText := `{
  "$schema":"https://json-schema.org/draft/2020-12/schema",
  "type":"object",
  "properties":{
    "title":{"type":"string","markdown":{"type":"heading","level":2}},
    "description":{"type":"string","markdown":{"type":"paragraph"}},
    "script":{"type":"string","markdown":{"type":"code","language":"sh"}},
    "tags":{"type":"array","items":{"type":"string"},"markdown":{"type":"bullet-list"}},
    "hidden":{"type":"string","markdown":{"type":"hidden"}}
  },
  "required":["title","description","script","tags","hidden"]
}`
	if err := os.WriteFile(filepath.Join(root, "schemas", "todo.json"), []byte(schemaText), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "x.todo.json"), []byte(`{"title":"A *title*","description":"Details","script":"echo hi","tags":["one","two"],"hidden":"SECRET"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	session := NewRenderSession(root, map[string]any{".todo.json": "schemas/todo.json"})
	got, err := session.Render(context.Background(), "x.todo.json")
	if err != nil {
		t.Fatal(err)
	}
	want := "Details\n\n```sh\necho hi\n```\n\n- one\n- two\n\n## A \\*title\\*"
	if got != want {
		t.Fatalf("render mismatch\nwant: %q\n got: %q", want, got)
	}
	if strings.Contains(got, "SECRET") {
		t.Fatal("hidden value leaked into Markdown")
	}
	if meta, err := localMarkdownMetaSchemas(); err != nil || meta.extensionSchema == nil || meta.keywordSchema == nil {
		t.Fatalf("local annotation meta-schema did not compile: %#v, %v", meta, err)
	}

	if _, err := NewRenderSession(root, nil).Render(context.Background(), "x.todo.json"); err == nil {
		t.Fatal("expected missing schema binding error")
	}
	if _, err := NewRenderSession(root, []any{}).Render(context.Background(), "x.todo.json"); err == nil {
		t.Fatal("expected invalid binding error")
	}
	if _, err := session.Render(context.Background(), "../outside.todo.json"); err == nil {
		t.Fatal("expected unsafe document path error")
	}
	if _, err := session.Render(context.Background(), "missing.todo.json"); err == nil {
		t.Fatal("expected missing document error")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.Render(canceled, "x.todo.json"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected render cancellation, got %v", err)
	}
}

func TestRenderFailureCasesAndHelpers(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSchema := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "schemas", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeData := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "x.todo.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := func(schema string) *RenderSession {
		return NewRenderSession(root, map[string]any{".todo.json": "schemas/" + schema})
	}
	writeSchema("invalid.json", `{"type":"object","properties":{"x":{"type":"string","markdown":{"type":"unknown"}}}}`)
	writeData(`{"x":"value"}`)
	if _, err := base("invalid.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "invalid Markdown annotation") {
		t.Fatalf("expected malformed annotation error, got %v", err)
	}
	writeSchema("none.json", `{"type":"object","properties":{"x":{"type":"string"}}}`)
	if _, err := base("none.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "no supported Markdown annotations") {
		t.Fatalf("expected missing annotation error, got %v", err)
	}
	writeSchema("bad-value.json", `{"type":"object","properties":{"x":{"type":"object","markdown":{"type":"paragraph"}}}}`)
	writeData(`{"x":{}}`)
	if _, err := base("bad-value.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "cannot be rendered") {
		t.Fatalf("expected incompatible scalar annotation error, got %v", err)
	}
	writeSchema("bad-list.json", `{"type":"object","properties":{"x":{"type":"array","items":{"type":"string","markdown":{"type":"hidden"}},"markdown":{"type":"bullet-list"}}}}`)
	writeData(`{"x":["secret"]}`)
	if _, err := base("bad-list.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "annotated item schema") {
		t.Fatalf("expected bullet-list item annotation error, got %v", err)
	}
	writeSchema("hidden-combinator.json", `{"type":"object","anyOf":[{"properties":{"x":{"markdown":{"type":"hidden"}}}}],"properties":{"x":{"type":"string","markdown":{"type":"paragraph"}}}}`)
	writeData(`{"x":"text"}`)
	if _, err := base("hidden-combinator.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "unsafe Markdown annotation placement") {
		t.Fatalf("expected unsupported hidden annotation error, got %v", err)
	}
	writeSchema("hidden-ref.json", `{"$defs":{"hidden":{"markdown":{"type":"hidden"}}},"properties":{"x":{"$ref":"#/$defs/hidden"}}}`)
	if _, err := base("hidden-ref.json").Render(context.Background(), "x.todo.json"); err == nil {
		t.Fatal("expected hidden reference annotation error")
	}
	writeSchema("dynamic.json", `{"$dynamicAnchor":"root","properties":{"x":{"$dynamicRef":"#root"}}}`)
	writeData(`{}`)
	if _, err := base("dynamic.json").Render(context.Background(), "x.todo.json"); err == nil || !strings.Contains(err.Error(), "dynamic reference") {
		t.Fatalf("expected dynamic reference failure, got %v", err)
	}
	if err := preflightHiddenAnnotations(map[string]any{"$defs": map[string]any{"loop": map[string]any{"$ref": "#/$defs/loop"}}, "$ref": "#/$defs/loop"}); err != nil {
		t.Fatalf("cycle without hidden hints should terminate safely: %v", err)
	}
	if _, err := resolveLocalSchemaRef("#missing", "", map[string]any{}, map[string]string{}); err == nil {
		t.Fatal("expected unknown anchor error")
	}
	if _, err := resolveLocalSchemaRef("#/$defs/nope", "", map[string]any{}, map[string]string{}); err == nil {
		t.Fatal("expected unknown schema pointer error")
	}
	if _, err := resolveLocalSchemaRef("https://example.test/x", "", map[string]any{}, map[string]string{}); err == nil {
		t.Fatal("expected external reference error")
	}
	if _, err := resolveLocalSchemaRef("#/%zz", "", map[string]any{}, map[string]string{}); err == nil {
		t.Fatal("expected invalid percent escape error")
	}
	if got := longestBacktickRun("one``two````three"); got != 4 {
		t.Fatalf("unexpected backtick run %d", got)
	}
	if !safeMarkdownLanguage("sh-2_0+test") || safeMarkdownLanguage("sh;bad") {
		t.Fatal("unexpected Markdown language token result")
	}
	if text, ok := markdownScalar(nil); !ok || text != "null" {
		t.Fatalf("unexpected null scalar %q, %v", text, ok)
	}
	if text, ok := markdownScalar(map[string]any{}); ok || text != "" {
		t.Fatalf("container should not be a Markdown scalar: %q, %v", text, ok)
	}
	if got := escapeMarkdownText("a*b"); got != "a\\*b" {
		t.Fatalf("unexpected Markdown escaping %q", got)
	}
	if _, err := validateLiteralAnnotations(map[string]any{"properties": map[string]any{"x": map[string]any{"markdown": map[string]any{"type": "bogus"}}}}, mustKeywordSchema(t)); err == nil {
		t.Fatal("expected invalid literal annotation")
	}
}

func mustKeywordSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	meta, err := localMarkdownMetaSchemas()
	if err != nil {
		t.Fatal(err)
	}
	return meta.keywordSchema
}

func TestRenderLiteralModes(t *testing.T) {
	tests := []struct {
		name   string
		schema any
		value  any
		want   string
		fail   bool
	}{
		{name: "heading", schema: map[string]any{"markdown": map[string]any{"type": "heading", "level": json.Number("3")}}, value: "Title", want: "### Title"},
		{name: "code", schema: map[string]any{"markdown": map[string]any{"type": "code", "language": "sh"}}, value: "```\n", want: "````sh\n```\n\n````"},
		{name: "bullet", schema: map[string]any{"markdown": map[string]any{"type": "bullet-list"}}, value: []any{"a\nb", json.Number("2"), true, nil}, want: "- a b\n- 2\n- true\n- null"},
		{name: "empty-bullet", schema: map[string]any{"markdown": map[string]any{"type": "bullet-list"}}, value: []any{}, want: ""},
		{name: "hidden", schema: map[string]any{"markdown": map[string]any{"type": "hidden"}}, value: map[string]any{"secret": "value"}, want: ""},
		{name: "heading-multiline", schema: map[string]any{"markdown": map[string]any{"type": "heading", "level": json.Number("2")}}, value: "a\nb", fail: true},
		{name: "code-non-string", schema: map[string]any{"markdown": map[string]any{"type": "code"}}, value: true, fail: true},
		{name: "paragraph-container", schema: map[string]any{"markdown": map[string]any{"type": "paragraph"}}, value: []any{}, fail: true},
		{name: "list-container", schema: map[string]any{"markdown": map[string]any{"type": "bullet-list"}}, value: []any{map[string]any{}}, fail: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := renderLiteralValue(test.schema, test.value, "/x")
			if test.fail {
				if err == nil {
					t.Fatal("expected rendering error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, "\n\n") != test.want {
				t.Fatalf("want %q, got %#v", test.want, got)
			}
		})
	}
	if got := mustInt(json.Number("2.0")); got != 2 {
		t.Fatalf("expected integer annotation conversion, got %d", got)
	}
}
