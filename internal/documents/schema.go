// purpose: Compiles local JSON Schemas and validates projected documents.
// responsibilities: pin Draft 2020-12; reject external resource loads; provide stable instance pointers
// architecture_notes: A fresh compiler is created for a lint invocation and accepts only the schema resource explicitly added by the caller.
package documents

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const draft2020URI = "https://json-schema.org/draft/2020-12/schema"

type rejectSchemaResourceLoader struct{}

func (rejectSchemaResourceLoader) Load(resourceURL string) (any, error) {
	return nil, fmt.Errorf("external JSON Schema resource is not permitted: %s", resourceURL)
}

func CompileSchema(schemaPath string, data []byte) (*jsonschema.Schema, error) {
	if err := safety.CheckSchemaFileSize(int64(len(data))); err != nil {
		return nil, err
	}
	value, err := parseJSON(data)
	if err != nil {
		return nil, fmt.Errorf("parse schema JSON: %w", err)
	}
	if err := rejectUnsupportedDrafts(value); err != nil {
		return nil, err
	}
	uri := localSchemaURI(schemaPath)
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(rejectSchemaResourceLoader{})
	if err := compiler.AddResource(uri, value); err != nil {
		return nil, fmt.Errorf("register schema resource: %w", err)
	}
	schema, err := compiler.Compile(uri)
	if err != nil {
		return nil, err
	}
	return schema, nil
}

func localSchemaURI(schemaPath string) string {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(schemaPath)))
	return "https://schemas.flyb.invalid/" + key
}

func rejectUnsupportedDrafts(root any) error {
	var visit func(any, string) error
	visit = func(value any, location string) error {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		if dialect, ok := object["$schema"]; ok {
			if dialect != draft2020URI {
				return fmt.Errorf("unsupported JSON Schema dialect at %s", location)
			}
		}
		for _, keyword := range []string{"$ref", "$dynamicRef"} {
			if ref, ok := object[keyword].(string); ok && !strings.HasPrefix(ref, "#") {
				return fmt.Errorf("external JSON Schema reference %q is not permitted at %s", ref, location+"/"+keyword)
			}
		}

		for _, keyword := range []string{"$defs", "properties", "patternProperties", "dependentSchemas"} {
			children, ok := object[keyword].(map[string]any)
			if !ok {
				continue
			}
			for name, child := range children {
				if err := visit(child, location+"/"+keyword+"/"+escapePointerToken(name)); err != nil {
					return err
				}
			}
		}
		for _, keyword := range []string{"items", "contains", "additionalProperties", "unevaluatedProperties", "unevaluatedItems", "propertyNames", "not", "if", "then", "else", "contentSchema"} {
			if child, ok := object[keyword]; ok {
				if err := visit(child, location+"/"+keyword); err != nil {
					return err
				}
			}
		}
		for _, keyword := range []string{"prefixItems", "allOf", "anyOf", "oneOf"} {
			children, ok := object[keyword].([]any)
			if !ok {
				continue
			}
			for index, child := range children {
				if err := visit(child, fmt.Sprintf("%s/%s/%d", location, keyword, index)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(root, "")
}

func InstancePointer(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	var builder strings.Builder
	for _, part := range parts {
		builder.WriteByte('/')
		builder.WriteString(escapePointerToken(part))
	}
	return builder.String()
}
