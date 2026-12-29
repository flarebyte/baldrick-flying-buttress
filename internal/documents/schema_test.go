package documents

import "testing"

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

func TestRejectSchemaResourceLoader(t *testing.T) {
	if _, err := (rejectSchemaResourceLoader{}).Load("https://example.test/schema.json"); err == nil {
		t.Fatal("expected external resource load to be rejected")
	}
}
