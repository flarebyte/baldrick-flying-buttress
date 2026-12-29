// purpose: Validates and resolves manifest document-schema bindings.
// responsibilities: check suffix and relative-path syntax; choose the longest matching suffix deterministically
// architecture_notes: Binding parsing is independent of file access so lint and rendering can share the contract while opening files through a confined reader.
package documents

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type Binding struct {
	Extension  string
	SchemaPath string
}

type BindingError struct {
	Extension string
	Message   string
}

func ParseBindings(value any) ([]Binding, []BindingError) {
	if value == nil {
		return []Binding{}, []BindingError{}
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return []Binding{}, []BindingError{{Message: "schemasByExtension must be an object mapping suffixes to schema paths"}}
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	bindings := make([]Binding, 0, len(keys))
	errors := make([]BindingError, 0)
	for _, extension := range keys {
		value, ok := raw[extension].(string)
		if !validExtension(extension) {
			errors = append(errors, BindingError{Extension: extension, Message: "extension must be a literal suffix ending in .json, .yaml, .yml, or .csv"})
			continue
		}
		if !ok {
			errors = append(errors, BindingError{Extension: extension, Message: "schema path must be a string"})
			continue
		}
		clean, err := CleanRelativePath(value)
		if err != nil {
			errors = append(errors, BindingError{Extension: extension, Message: "schema path " + err.Error()})
			continue
		}
		bindings = append(bindings, Binding{Extension: extension, SchemaPath: clean})
	}

	sort.Slice(bindings, func(i, j int) bool {
		if len(bindings[i].Extension) != len(bindings[j].Extension) {
			return len(bindings[i].Extension) > len(bindings[j].Extension)
		}
		return bindings[i].Extension < bindings[j].Extension
	})
	return bindings, errors
}

func validExtension(extension string) bool {
	if len(extension) < 5 || !strings.HasPrefix(extension, ".") || strings.ContainsAny(extension, "/\\:\x00") {
		return false
	}
	if strings.HasPrefix(extension, "..") || strings.HasSuffix(extension, ".") {
		return false
	}
	switch path.Ext(extension) {
	case ".json", ".yaml", ".yml", ".csv":
		return true
	default:
		return false
	}
}

// CleanRelativePath accepts manifest paths in portable slash form and returns
// a cleaned slash path. Filesystem access must still use a root-confined open.
func CleanRelativePath(value string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("must not be empty")
	}
	if strings.ContainsAny(value, "\\:\x00") || strings.HasPrefix(value, "//") {
		return "", fmt.Errorf("must be a local relative path")
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", fmt.Errorf("must stay inside the manifest directory")
	}
	if !filepath.IsLocal(filepath.FromSlash(clean)) {
		return "", fmt.Errorf("must stay inside the manifest directory")
	}
	return clean, nil
}

func MatchBinding(documentPath string, bindings []Binding) (Binding, bool) {
	best := Binding{}
	found := false
	for _, binding := range bindings {
		if !strings.HasSuffix(documentPath, binding.Extension) {
			continue
		}
		if !found || len(binding.Extension) > len(best.Extension) ||
			(len(binding.Extension) == len(best.Extension) && binding.Extension < best.Extension) {
			best = binding
			found = true
		}
	}
	return best, found
}
