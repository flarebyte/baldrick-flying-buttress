// purpose: Indexes schema nodes and checks hidden annotations across references.
// responsibilities: traverse schema keywords and resolve local references
package documents

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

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
