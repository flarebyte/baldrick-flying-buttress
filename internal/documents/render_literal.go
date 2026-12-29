// purpose: Validates and renders literal Markdown annotations.
// responsibilities: validate annotation shapes and render supported literal modes
package documents

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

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

func mustInt(number json.Number) int {
	if value, err := number.Int64(); err == nil {
		return int(value)
	}
	value, _ := number.Float64()
	return int(value)
}
