// purpose: Lints only file-backed notes selected by schema bindings.
// responsibilities: cache schemas and file projections per invocation; emit deterministic findings; keep graph policy out of document lint
// architecture_notes: This operation depends on RawApp and does not require the full application pipeline validator.
package documents

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type Diagnostic struct {
	Code         string `json:"code"`
	Severity     string `json:"severity"`
	Message      string `json:"message"`
	DocumentPath string `json:"documentPath,omitempty"`
	SchemaPath   string `json:"schemaPath,omitempty"`
	InstancePath string `json:"instancePath"`
	Line         int    `json:"line,omitempty"`
	Column       int    `json:"column,omitempty"`
}

type cachedSchema struct {
	schema *jsonschema.Schema
	err    error
}

func Lint(ctx context.Context, raw domain.RawApp) ([]Diagnostic, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bindings, bindingErrors := ParseBindings(raw.SchemasByExtension)
	diagnostics := make([]Diagnostic, 0, len(bindingErrors))
	for _, bindingErr := range bindingErrors {
		diagnostics = append(diagnostics, Diagnostic{
			Code:     "document-schema-binding-invalid",
			Severity: "error",
			Message:  bindingErr.Message,
		})
	}
	if len(bindings) == 0 {
		return sortDiagnostics(diagnostics), nil
	}

	manifestDir := "."
	if raw.ConfigPath != "" {
		manifestDir = filepath.Dir(raw.ConfigPath)
	}
	schemaCache := make(map[string]cachedSchema)
	schemaDiagnosticEmitted := make(map[string]bool)
	checkedDocuments := make(map[string]bool)

	for _, note := range raw.Notes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		binding, matched := MatchBinding(note.Filepath, bindings)
		if !matched {
			continue
		}
		documentPath, err := CleanRelativePath(note.Filepath)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{
				Code:         "document-input-unavailable",
				Severity:     "error",
				Message:      "document path must be relative to the manifest directory",
				DocumentPath: note.Filepath,
				SchemaPath:   binding.SchemaPath,
			})
			continue
		}
		if checkedDocuments[documentPath] {
			continue
		}
		checkedDocuments[documentPath] = true

		compiled, cached := schemaCache[binding.SchemaPath]
		if !cached {
			compiled = loadAndCompileSchema(ctx, manifestDir, binding.SchemaPath)
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			schemaCache[binding.SchemaPath] = compiled
		}
		if compiled.err != nil {
			if !schemaDiagnosticEmitted[binding.SchemaPath] {
				code := "document-schema-compile-error"
				message := "JSON Schema could not be compiled"
				if errors.Is(compiled.err, errSchemaUnavailable) {
					code = "document-schema-unavailable"
					message = "schema file is missing, unreadable, or exceeds its size limit"
				} else {
					message += ": " + compiled.err.Error()
				}
				diagnostics = append(diagnostics, Diagnostic{Code: code, Severity: "error", Message: message, SchemaPath: binding.SchemaPath})
				schemaDiagnosticEmitted[binding.SchemaPath] = true
			}
			continue
		}

		data, err := ReadDocument(ctx, manifestDir, documentPath)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			diagnostics = append(diagnostics, Diagnostic{
				Code:         "document-input-unavailable",
				Severity:     "error",
				Message:      "document input is missing, unreadable, or exceeds its size limit",
				DocumentPath: documentPath,
				SchemaPath:   binding.SchemaPath,
			})
			continue
		}
		projected, err := Project(documentPath, data)
		if err != nil {
			var parseErr *ParseError
			if errors.As(err, &parseErr) {
				diagnostics = append(diagnostics, Diagnostic{
					Code: "document-parse-error", Severity: "error", Message: parseErr.Message,
					DocumentPath: documentPath, SchemaPath: binding.SchemaPath,
					InstancePath: parseErr.InstancePath, Line: parseErr.Line, Column: parseErr.Column,
				})
			} else {
				diagnostics = append(diagnostics, Diagnostic{
					Code: "document-parse-error", Severity: "error", Message: err.Error(),
					DocumentPath: documentPath, SchemaPath: binding.SchemaPath,
				})
			}
			continue
		}
		if err := compiled.schema.Validate(projected.Value); err != nil {
			var validationErr *jsonschema.ValidationError
			if errors.As(err, &validationErr) {
				pointer := InstancePointer(mostSpecificInstanceLocation(validationErr))
				location := projected.Locations[pointer]
				diagnostics = append(diagnostics, Diagnostic{
					Code: "document-schema-violation", Severity: "error", Message: validationErr.Error(),
					DocumentPath: documentPath, SchemaPath: binding.SchemaPath, InstancePath: pointer,
					Line: location.Line, Column: location.Column,
				})
			} else {
				diagnostics = append(diagnostics, Diagnostic{
					Code: "document-schema-violation", Severity: "error", Message: err.Error(),
					DocumentPath: documentPath, SchemaPath: binding.SchemaPath,
				})
			}
		}
	}
	return sortDiagnostics(diagnostics), nil
}

func mostSpecificInstanceLocation(validationErr *jsonschema.ValidationError) []string {
	if validationErr == nil {
		return nil
	}
	location := validationErr.InstanceLocation
	for _, cause := range validationErr.Causes {
		candidate := mostSpecificInstanceLocation(cause)
		if len(candidate) > len(location) {
			location = candidate
		}
	}
	return location
}

var errSchemaUnavailable = errors.New("schema unavailable")

func loadAndCompileSchema(ctx context.Context, manifestDir, schemaPath string) cachedSchema {
	data, err := ReadSchema(ctx, manifestDir, schemaPath)
	if err != nil {
		return cachedSchema{err: fmt.Errorf("%w: %v", errSchemaUnavailable, err)}
	}
	schema, err := CompileSchema(schemaPath, data)
	return cachedSchema{schema: schema, err: err}
}

func sortDiagnostics(diagnostics []Diagnostic) []Diagnostic {
	sort.Slice(diagnostics, func(i, j int) bool {
		a, b := diagnostics[i], diagnostics[j]
		if a.DocumentPath != b.DocumentPath {
			return a.DocumentPath < b.DocumentPath
		}
		if a.SchemaPath != b.SchemaPath {
			return a.SchemaPath < b.SchemaPath
		}
		if a.InstancePath != b.InstancePath {
			return a.InstancePath < b.InstancePath
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Message < b.Message
	})
	return diagnostics
}
