// purpose: Renders media and source files in Markdown.
// responsibilities: construct media links and safe code fences
package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func renderFileMedia(note domain.Note) (string, error) {
	title := strings.TrimSpace(note.Title)
	if title == "" {
		title = note.ID
	}
	return fmt.Sprintf("![%s](%s)", title, filepath.ToSlash(note.Filepath)), nil
}

func renderFileCode(data []byte, lang string) string {
	var b strings.Builder
	b.WriteString("```")
	b.WriteString(lang)
	b.WriteByte('\n')
	b.Write(data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		b.WriteByte('\n')
	}
	b.WriteString("```")
	return b.String()
}

func codeLanguage(path string, ext string) string {
	base := filepath.Base(path)
	switch base {
	case "Dockerfile":
		return "dockerfile"
	}
	switch ext {
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".sh", ".bash":
		return "bash"
	case ".hbs", ".handlebars":
		return "handlebars"
	case ".tex", ".math":
		return "latex"
	case ".dockerfile":
		return "dockerfile"
	case ".md":
		return "markdown"
	case ".mmd", ".mermaid":
		return "mermaid"
	case ".puml", ".plantuml":
		return "plantuml"
	case ".yaml", ".yml":
		return "yaml"
	default:
		if strings.HasPrefix(ext, ".") {
			return ext[1:]
		}
		return ext
	}
}

func isMediaExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp":
		return true
	default:
		return false
	}
}

func isCodeExt(ext string) bool {
	switch ext {
	case ".go", ".ts", ".js", ".json", ".md", ".txt", ".mmd", ".mermaid", ".puml", ".plantuml", ".yaml", ".yml", ".sql", ".cue",
		".dart", ".py", ".tex", ".math", ".stl", ".sh", ".bash", ".dockerfile", ".css", ".rs", ".toml", ".env", ".hbs", ".handlebars", ".dot", ".diff":
		return true
	default:
		return false
	}
}

func isCodeFile(path string, ext string) bool {
	if isCodeExt(ext) {
		return true
	}
	return filepath.Base(path) == "Dockerfile"
}
