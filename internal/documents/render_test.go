package documents

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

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

func TestMostSpecificInstanceLocation(t *testing.T) {
	validationErr := &jsonschema.ValidationError{
		InstanceLocation: []string{"root"},
		Causes: []*jsonschema.ValidationError{{
			InstanceLocation: []string{"root", "item"},
			Causes:           []*jsonschema.ValidationError{{InstanceLocation: []string{"root", "item", "title"}}},
		}},
	}
	if got := InstancePointer(mostSpecificInstanceLocation(validationErr)); got != "/root/item/title" {
		t.Fatalf("unexpected most specific instance path %q", got)
	}
	if got := mostSpecificInstanceLocation(nil); len(got) != 0 {
		t.Fatalf("nil validation error returned a location: %#v", got)
	}
}

func TestRenderDocumentErrorIncludesOptionalInstance(t *testing.T) {
	if got := renderDocumentError("todo.json", "todo.schema.json", "", "failed: %s", "bad input").Error(); got != "document todo.json schema todo.schema.json: failed: bad input" {
		t.Fatalf("unexpected error without instance path %q", got)
	}
	if got := renderDocumentError("todo.json", "todo.schema.json", "/title", "invalid").Error(); got != "document todo.json schema todo.schema.json instance /title: invalid" {
		t.Fatalf("unexpected error with instance path %q", got)
	}
}

func TestRenderSessionSchemaCacheOutcomes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "schemas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schemas", "valid.json"), []byte(`{"type":"string"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "schemas", "invalid.json"), []byte(`{"type":`), 0o600); err != nil {
		t.Fatal(err)
	}
	session := NewRenderSession(root, nil)
	if got := session.schema(context.Background(), "schemas/missing.json"); got.err == nil {
		t.Fatal("expected missing schema error")
	}
	if got := session.schema(context.Background(), "schemas/invalid.json"); got.err == nil {
		t.Fatal("expected invalid schema error")
	}
	if got := session.schema(context.Background(), "schemas/valid.json"); got.err != nil || got.compiled == nil {
		t.Fatalf("expected compiled schema, got %#v", got)
	}
	if got := session.schema(context.Background(), "schemas/valid.json"); got.err != nil || got.compiled == nil {
		t.Fatalf("expected cached schema, got %#v", got)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if got := session.schema(canceled, "schemas/canceled.json"); !errors.Is(got.err, context.Canceled) {
		t.Fatalf("expected cached cancellation, got %v", got.err)
	}
}
