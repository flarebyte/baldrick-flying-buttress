// purpose: Renders a selected document from literal JSON Schema Markdown annotations.
// responsibilities: cache schemas per Markdown generation; validate annotations; fail closed for hidden hints on unsupported schema paths
// architecture_notes: Rendering annotations are checked with a bundled local meta-schema and never affect ordinary document lint.
package documents

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strconv"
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

var (
	markdownMetaOnce sync.Once
	markdownMeta     markdownMetaSchemas
	markdownMetaErr  error
)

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

func validateLiteralAnnotations(root any, annotationSchema *jsonschema.Schema) (int, error) {
	count := 0
	var walk func(any, string) error
	walk = func(value any, pointer string) error {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		if annotation, exists := object["markdown"]; exists {
			if err := annotationSchema.Validate(annotation); err != nil {
				return fmt.Errorf("schema pointer %s: %w", pointer+"/markdown", err)
			}
			count++
		}
		properties, _ := object["properties"].(map[string]any)
		keys := make([]string, 0, len(properties))
		for key := range properties {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if err := walk(properties[key], pointer+"/properties/"+escapePointerToken(key)); err != nil {
				return err
			}
		}
		if prefixes, ok := object["prefixItems"].([]any); ok {
			for index, child := range prefixes {
				if err := walk(child, fmt.Sprintf("%s/prefixItems/%d", pointer, index)); err != nil {
					return err
				}
			}
		}
		if child, ok := object["items"]; ok {
			if err := walk(child, pointer+"/items"); err != nil {
				return err
			}
		}
		return nil
	}
	return count, walk(root, "")
}

func renderLiteralValue(schema, value any, pointer string) ([]string, error) {
	object, isSchemaObject := schema.(map[string]any)
	if !isSchemaObject {
		return nil, nil
	}
	annotation, annotated := object["markdown"].(map[string]any)
	if annotated {
		kind, _ := annotation["type"].(string)
		switch kind {
		case "hidden":
			return nil, nil
		case "heading":
			text, ok := value.(string)
			level, levelOK := annotation["level"].(json.Number)
			if !ok || !levelOK || strings.TrimSpace(text) == "" || strings.ContainsAny(text, "\r\n") {
				return nil, fmt.Errorf("instance pointer %s cannot be rendered as a heading", pointer)
			}
			return []string{strings.Repeat("#", mustInt(level)) + " " + escapeMarkdownText(text)}, nil
		case "paragraph":
			text, ok := markdownScalar(value)
			if !ok {
				return nil, fmt.Errorf("instance pointer %s cannot be rendered as a paragraph", pointer)
			}
			return []string{escapeMarkdownText(text)}, nil
		case "code":
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("instance pointer %s cannot be rendered as code", pointer)
			}
			language, _ := annotation["language"].(string)
			if !safeMarkdownLanguage(language) {
				language = ""
			}
			fence := strings.Repeat("`", max(3, longestBacktickRun(text)+1))
			return []string{fence + language + "\n" + text + "\n" + fence}, nil
		case "bullet-list":
			values, ok := value.([]any)
			if !ok {
				return nil, fmt.Errorf("instance pointer %s cannot be rendered as a bullet list", pointer)
			}
			for _, itemSchema := range bulletItemSchemas(object) {
				if itemObject, ok := itemSchema.(map[string]any); ok {
					if _, annotated := itemObject["markdown"]; annotated {
						return nil, fmt.Errorf("instance pointer %s uses bullet-list with an annotated item schema", pointer)
					}
				}
			}
			items := make([]string, 0, len(values))
			for index, item := range values {
				text, ok := markdownScalar(item)
				if !ok {
					return nil, fmt.Errorf("instance pointer %s/%d is not a scalar list item", pointer, index)
				}
				text = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(text)
				items = append(items, "- "+escapeMarkdownText(text))
			}
			if len(items) == 0 {
				return nil, nil
			}
			return []string{strings.Join(items, "\n")}, nil
		}
	}

	blocks := make([]string, 0)
	if values, ok := value.(map[string]any); ok {
		properties, _ := object["properties"].(map[string]any)
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			childSchema, exists := properties[key]
			if !exists {
				continue
			}
			childBlocks, err := renderLiteralValue(childSchema, values[key], pointer+"/"+escapePointerToken(key))
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, childBlocks...)
		}
		return blocks, nil
	}
	if values, ok := value.([]any); ok {
		prefixItems, _ := object["prefixItems"].([]any)
		itemsSchema, hasItems := object["items"]
		for index, item := range values {
			var itemSchema any
			if index < len(prefixItems) {
				itemSchema = prefixItems[index]
			} else if hasItems {
				itemSchema = itemsSchema
			} else {
				continue
			}
			childBlocks, err := renderLiteralValue(itemSchema, item, pointer+"/"+strconv.Itoa(index))
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, childBlocks...)
		}
	}
	return blocks, nil
}

func bulletItemSchemas(object map[string]any) []any {
	items := make([]any, 0)
	if prefixItems, ok := object["prefixItems"].([]any); ok {
		items = append(items, prefixItems...)
	}
	if schema, ok := object["items"]; ok {
		items = append(items, schema)
	}
	return items
}

func preflightHiddenAnnotations(root any) error {
	nodes := make(map[string]any)
	anchors := make(map[string]string)
	indexSchemas(root, "", "", nodes, anchors)
	visited := make(map[string]bool)
	var walk func(string, string, bool) error
	walk = func(pointer, resourceRoot string, supported bool) error {
		mode := "unsupported"
		if supported {
			mode = "supported"
		}
		visitKey := resourceRoot + "\x00" + pointer + "|" + mode
		if visited[visitKey] {
			return nil
		}
		visited[visitKey] = true
		node, exists := nodes[pointer]
		if !exists {
			return fmt.Errorf("schema reference target %q was not indexed", pointer)
		}
		object, ok := node.(map[string]any)
		if !ok {
			return nil
		}
		if _, hasID := object["$id"]; hasID {
			resourceRoot = pointer
		}
		if !supported && isHiddenAnnotation(object["markdown"]) {
			return fmt.Errorf("hidden annotation at schema pointer %s is reachable only through an unsupported path", pointer+"/markdown")
		}
		if ref, ok := object["$ref"].(string); ok {
			target, err := resolveLocalSchemaRef(ref, resourceRoot, nodes, anchors)
			if err != nil {
				return fmt.Errorf("schema pointer %s/$ref: %w", pointer, err)
			}
			if err := walk(target, resourceRoot, false); err != nil {
				return err
			}
		}
		if ref, ok := object["$dynamicRef"].(string); ok {
			return fmt.Errorf("dynamic reference %q cannot be bounded safely", ref)
		}
		for _, child := range traversableSchemaChildren(object, pointer, false) {
			childSupported := supported && (child.keyword == "properties" || child.keyword == "items" || child.keyword == "prefixItems")
			if err := walk(child.pointer, resourceRoot, childSupported); err != nil {
				return err
			}
		}
		return nil
	}
	return walk("", "", true)
}

type indexedSchemaChild struct {
	keyword string
	pointer string
	value   any
}

func indexSchemas(node any, pointer, resourceRoot string, nodes map[string]any, anchors map[string]string) {
	nodes[pointer] = node
	object, ok := node.(map[string]any)
	if !ok {
		return
	}
	if _, hasID := object["$id"]; hasID {
		resourceRoot = pointer
	}
	if anchor, ok := object["$anchor"].(string); ok {
		anchors[resourceRoot+"\x00"+anchor] = pointer
	}
	for _, child := range traversableSchemaChildren(object, pointer, true) {
		indexSchemas(child.value, child.pointer, resourceRoot, nodes, anchors)
	}
}

func traversableSchemaChildren(object map[string]any, pointer string, includeDefinitions bool) []indexedSchemaChild {
	children := make([]indexedSchemaChild, 0)
	mapKeywords := []string{"properties", "patternProperties", "dependentSchemas"}
	if includeDefinitions {
		mapKeywords = append(mapKeywords, "$defs", "definitions")
	}
	for _, keyword := range mapKeywords {
		values, ok := object[keyword].(map[string]any)
		if !ok {
			continue
		}
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			children = append(children, indexedSchemaChild{keyword: keyword, pointer: pointer + "/" + keyword + "/" + escapePointerToken(key), value: values[key]})
		}
	}
	for _, keyword := range []string{"items", "contains", "additionalProperties", "unevaluatedProperties", "unevaluatedItems", "propertyNames", "not", "if", "then", "else", "contentSchema", "additionalItems"} {
		if value, ok := object[keyword]; ok {
			if items, ok := value.([]any); ok && keyword == "items" {
				for index, child := range items {
					children = append(children, indexedSchemaChild{keyword: keyword, pointer: pointer + "/items/" + strconv.Itoa(index), value: child})
				}
			} else {
				children = append(children, indexedSchemaChild{keyword: keyword, pointer: pointer + "/" + keyword, value: value})
			}
		}
	}
	for _, keyword := range []string{"prefixItems", "allOf", "anyOf", "oneOf"} {
		values, ok := object[keyword].([]any)
		if !ok {
			continue
		}
		for index, child := range values {
			children = append(children, indexedSchemaChild{keyword: keyword, pointer: pointer + "/" + keyword + "/" + strconv.Itoa(index), value: child})
		}
	}
	return children
}

func resolveLocalSchemaRef(ref, resourceRoot string, nodes map[string]any, anchors map[string]string) (string, error) {
	if !strings.HasPrefix(ref, "#") {
		return "", fmt.Errorf("reference must use a same-resource fragment")
	}
	fragment, err := url.PathUnescape(strings.TrimPrefix(ref, "#"))
	if err != nil {
		return "", fmt.Errorf("invalid reference fragment")
	}
	if fragment == "" {
		return resourceRoot, nil
	}
	if !strings.HasPrefix(fragment, "/") {
		target, ok := anchors[resourceRoot+"\x00"+fragment]
		if !ok {
			return "", fmt.Errorf("unknown anchor %q", fragment)
		}
		return target, nil
	}
	for _, part := range strings.Split(strings.TrimPrefix(fragment, "/"), "/") {
		for index := 0; index < len(part); index++ {
			if part[index] != '~' {
				continue
			}
			if index+1 >= len(part) || (part[index+1] != '0' && part[index+1] != '1') {
				return "", fmt.Errorf("invalid JSON Pointer escape")
			}
			index++
		}
	}
	target := resourceRoot + fragment
	if _, ok := nodes[target]; !ok {
		return "", fmt.Errorf("unknown schema pointer %q", target)
	}
	return target, nil
}

func isHiddenAnnotation(value any) bool {
	annotation, ok := value.(map[string]any)
	if !ok {
		return false
	}
	kind, _ := annotation["type"].(string)
	return kind == "hidden"
}

func markdownScalar(value any) (string, bool) {
	switch scalar := value.(type) {
	case string:
		return scalar, true
	case json.Number:
		return scalar.String(), true
	case bool:
		return strconv.FormatBool(scalar), true
	case nil:
		return "null", true
	default:
		return "", false
	}
}

func safeMarkdownLanguage(language string) bool {
	for _, r := range language {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("_+-", r) {
			continue
		}
		return false
	}
	return true
}

func longestBacktickRun(text string) int {
	best, current := 0, 0
	for _, char := range text {
		if char == '`' {
			current++
			if current > best {
				best = current
			}
		} else {
			current = 0
		}
	}
	return best
}

func escapeMarkdownText(text string) string {
	var builder strings.Builder
	for _, r := range text {
		if strings.ContainsRune("\\`*_{}[]()#+-.!|>", r) {
			builder.WriteByte('\\')
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

func renderDocumentError(documentPath, schemaPath, pointer, format string, args ...any) error {
	message := fmt.Sprintf(format, args...)
	if pointer != "" {
		return fmt.Errorf("document %s schema %s instance %s: %s", documentPath, schemaPath, pointer, message)
	}
	return fmt.Errorf("document %s schema %s: %s", documentPath, schemaPath, message)
}

func mustInt(number json.Number) int {
	if value, err := number.Int64(); err == nil {
		return int(value)
	}
	value, _ := number.Float64()
	return int(value)
}
