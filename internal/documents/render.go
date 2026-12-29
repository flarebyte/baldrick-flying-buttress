// purpose: Renders selected documents with local JSON Schema Markdown annotations.
// responsibilities: manage compiled schema cache and annotation metadata
package documents

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	markdownVocabularyURI = "https://schemas.flyb.invalid/vocab/markdown"
	markdownMetaSchemaURI = "https://schemas.flyb.invalid/meta/markdown-extension"
	markdownKeywordURI    = "https://schemas.flyb.invalid/meta/markdown-keyword"
)

//go:embed markdown_extension.schema.json
var markdownSchemaFS embed.FS

var (
	markdownMetaOnce sync.Once
	markdownMeta     markdownMetaSchemas
	markdownMetaErr  error
)

type renderedSchema struct {
	compiled *jsonschema.Schema
	raw      any
	err      error
}

type RenderSession struct {
	manifestDir string
	bindings    []Binding
	bindingErrs []BindingError
	mu          sync.Mutex
	schemas     map[string]renderedSchema
}

func NewRenderSession(manifestDir string, rawBindings any) *RenderSession {
	bindings, bindingErrs := ParseBindings(rawBindings)
	return &RenderSession{manifestDir: manifestDir, bindings: bindings, bindingErrs: bindingErrs, schemas: make(map[string]renderedSchema)}
}

func (session *RenderSession) Render(ctx context.Context, documentPath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(session.bindingErrs) != 0 {
		return "", renderDocumentError(documentPath, "", "", "manifest schema bindings are invalid")
	}
	cleanDocumentPath, err := CleanRelativePath(documentPath)
	if err != nil {
		return "", renderDocumentError(documentPath, "", "", "document path is not a safe relative path")
	}
	binding, ok := MatchBinding(cleanDocumentPath, session.bindings)
	if !ok {
		return "", renderDocumentError(cleanDocumentPath, "", "", "no JSON Schema binding matches the document")
	}
	documentData, err := ReadDocument(ctx, session.manifestDir, cleanDocumentPath)
	if err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "unable to read document: %v", err)
	}
	schema := session.schema(ctx, binding.SchemaPath)
	if schema.err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "unable to load JSON Schema: %v", schema.err)
	}
	projected, err := Project(cleanDocumentPath, documentData)
	if err != nil {
		var parseErr *ParseError
		if errors.As(err, &parseErr) {
			return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, parseErr.InstancePath, "unable to project document: %v", parseErr)
		}
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "unable to project document: %v", err)
	}
	if err := schema.compiled.Validate(projected.Value); err != nil {
		var validationErr *jsonschema.ValidationError
		if errors.As(err, &validationErr) {
			return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, InstancePointer(validationErr.InstanceLocation), "document does not satisfy its schema: %v", err)
		}
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "document does not satisfy its schema: %v", err)
	}
	meta, err := localMarkdownMetaSchemas()
	if err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "unable to prepare local Markdown schema metadata: %v", err)
	}
	if err := preflightHiddenAnnotations(schema.raw); err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "unsafe Markdown annotation placement: %v", err)
	}
	annotationCount, err := validateLiteralAnnotations(schema.raw, meta.keywordSchema)
	if err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "invalid Markdown annotation: %v", err)
	}
	if annotationCount == 0 {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "schema has no supported Markdown annotations")
	}
	blocks, err := renderLiteralValue(schema.raw, projected.Value, "")
	if err != nil {
		return "", renderDocumentError(cleanDocumentPath, binding.SchemaPath, "", "%v", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return strings.Join(blocks, "\n\n"), nil
}

func (session *RenderSession) schema(ctx context.Context, schemaPath string) renderedSchema {
	session.mu.Lock()
	defer session.mu.Unlock()
	if cached, ok := session.schemas[schemaPath]; ok {
		return cached
	}
	if err := ctx.Err(); err != nil {
		cached := renderedSchema{err: err}
		session.schemas[schemaPath] = cached
		return cached
	}
	data, err := ReadSchema(ctx, session.manifestDir, schemaPath)
	if err != nil {
		cached := renderedSchema{err: err}
		session.schemas[schemaPath] = cached
		return cached
	}
	compiled, err := CompileSchema(schemaPath, data)
	if err != nil {
		cached := renderedSchema{err: err}
		session.schemas[schemaPath] = cached
		return cached
	}
	raw, err := parseJSON(data)
	cached := renderedSchema{compiled: compiled, raw: raw, err: err}
	session.schemas[schemaPath] = cached
	return cached
}

type markdownMetaSchemas struct {
	extensionSchema *jsonschema.Schema
	keywordSchema   *jsonschema.Schema
}

func localMarkdownMetaSchemas() (markdownMetaSchemas, error) {
	markdownMetaOnce.Do(func() {
		data, err := fs.ReadFile(markdownSchemaFS, "markdown_extension.schema.json")
		if err != nil {
			markdownMetaErr = err
			return
		}
		extension, err := parseJSON(data)
		if err != nil {
			markdownMetaErr = err
			return
		}
		compiler := jsonschema.NewCompiler()
		compiler.DefaultDraft(jsonschema.Draft2020)
		compiler.UseLoader(rejectSchemaResourceLoader{})
		if err := compiler.AddResource(markdownMetaSchemaURI, extension); err != nil {
			markdownMetaErr = err
			return
		}
		extensionSchema, err := compiler.Compile(markdownMetaSchemaURI)
		if err != nil {
			markdownMetaErr = err
			return
		}
		compiler.RegisterVocabulary(&jsonschema.Vocabulary{
			URL:    markdownVocabularyURI,
			Schema: extensionSchema,
			Compile: func(*jsonschema.CompilerContext, map[string]any) (jsonschema.SchemaExt, error) {
				return nil, nil
			},
		})

		root, ok := extension.(map[string]any)
		if !ok {
			markdownMetaErr = fmt.Errorf("built-in Markdown extension meta-schema must be an object")
			return
		}
		properties, ok := root["properties"].(map[string]any)
		if !ok {
			markdownMetaErr = fmt.Errorf("built-in Markdown extension meta-schema has no properties")
			return
		}
		keyword, ok := properties["markdown"]
		if !ok {
			markdownMetaErr = fmt.Errorf("built-in Markdown extension meta-schema has no markdown keyword schema")
			return
		}
		keywordCompiler := jsonschema.NewCompiler()
		keywordCompiler.DefaultDraft(jsonschema.Draft2020)
		keywordCompiler.UseLoader(rejectSchemaResourceLoader{})
		if err := keywordCompiler.AddResource(markdownKeywordURI, keyword); err != nil {
			markdownMetaErr = err
			return
		}
		keywordSchema, err := keywordCompiler.Compile(markdownKeywordURI)
		if err != nil {
			markdownMetaErr = err
			return
		}
		markdownMeta = markdownMetaSchemas{extensionSchema: extensionSchema, keywordSchema: keywordSchema}
	})
	return markdownMeta, markdownMetaErr
}

func renderDocumentError(documentPath, schemaPath, pointer, format string, args ...any) error {
	message := fmt.Sprintf(format, args...)
	if pointer != "" {
		return fmt.Errorf("document %s schema %s instance %s: %s", documentPath, schemaPath, pointer, message)
	}
	return fmt.Errorf("document %s schema %s: %s", documentPath, schemaPath, message)
}
