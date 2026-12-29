// purpose: Dispatches note bodies to their file renderer.
// responsibilities: parse note arguments, read note files, and route content
package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/documents"
	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/ordering"
	"github.com/flarebyte/baldrick-flying-buttress/internal/textutil"
)

type noteArgs struct {
	formatCSV      string
	renderDocument string
	includes       []csvFilter
	excludes       []csvFilter
}

type csvFilter struct {
	column string
	value  string
}

func renderNoteBody(ctx context.Context, note domain.Note, configDir string) (string, error) {
	return renderNoteBodyWithDocuments(ctx, note, configDir, nil)
}

func renderNoteBodyWithDocuments(ctx context.Context, note domain.Note, configDir string, documentRenderer *documents.RenderSession) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(note.Filepath) == "" {
		if hasSchemaRenderArgument(note) {
			return "", fmt.Errorf("render-document=schema requires a file-backed note")
		}
		return note.Markdown, nil
	}
	args, err := resolveNoteArgs(note)
	if err != nil {
		return "", err
	}
	if args.renderDocument == "schema" {
		if documentRenderer == nil {
			return "", fmt.Errorf("schema document renderer is unavailable")
		}
		return documentRenderer.Render(ctx, note.Filepath)
	}
	fullPath := filepath.Join(configDir, note.Filepath)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", fmt.Errorf("read note file %s: %w", note.Filepath, err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(note.Filepath))
	if ext == ".csv" {
		return renderFileCSV(ctx, data, args)
	}
	if isMediaExt(ext) {
		return renderFileMedia(note)
	}
	if isCodeFile(note.Filepath, ext) {
		return renderFileCode(data, codeLanguage(note.Filepath, ext)), nil
	}
	return "", fmt.Errorf("unsupported note file type: %s", ext)
}

func resolveNoteArgs(note domain.Note) (noteArgs, error) {
	resolved := noteArgs{formatCSV: "table"}
	for _, arg := range splitArgLines(note.ArgumentsCSV) {
		key, value, ok := textutil.ParseKeyValue(arg)
		if !ok {
			continue
		}
		switch key {
		case "format-csv":
			resolved.formatCSV = value
		case "render-document":
			resolved.renderDocument = value
		case "csv-include":
			filter, err := parseCSVFilter(value)
			if err != nil {
				return noteArgs{}, err
			}
			resolved.includes = append(resolved.includes, filter)
		case "csv-exclude":
			filter, err := parseCSVFilter(value)
			if err != nil {
				return noteArgs{}, err
			}
			resolved.excludes = append(resolved.excludes, filter)
		}
	}
	resolved.includes = sortCSVFilters(resolved.includes)
	resolved.excludes = sortCSVFilters(resolved.excludes)
	return resolved, nil
}

func hasSchemaRenderArgument(note domain.Note) bool {
	for _, arg := range splitArgLines(note.ArgumentsCSV) {
		key, value, ok := textutil.ParseKeyValue(arg)
		if ok && key == "render-document" && value == "schema" {
			return true
		}
	}
	return false
}

func parseCSVFilter(value string) (csvFilter, error) {
	parts := strings.SplitN(strings.TrimSpace(value), ":", 2)
	if len(parts) != 2 {
		return csvFilter{}, fmt.Errorf("invalid csv filter: %s", value)
	}
	column := strings.TrimSpace(parts[0])
	target := strings.TrimSpace(parts[1])
	if column == "" || target == "" {
		return csvFilter{}, fmt.Errorf("invalid csv filter: %s", value)
	}
	return csvFilter{column: column, value: target}, nil
}

func splitArgLines(input string) []string {
	return ordering.Strings(textutil.SplitNonEmptyLines(input))
}
