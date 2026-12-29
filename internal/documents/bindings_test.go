package documents

import "testing"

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
