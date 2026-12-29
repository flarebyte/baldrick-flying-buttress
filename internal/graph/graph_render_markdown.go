// purpose: Formats graph nodes, anchors, and cyclic summaries as Markdown.
// responsibilities: build stable node links and render lines
package graph

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/ordering"
)

func writeNodeLine(b *strings.Builder, note domain.Note, depth int, anchor string) {
	indent := strings.Repeat("  ", depth)
	b.WriteString(indent)
	b.WriteString("- ")
	if strings.TrimSpace(anchor) != "" {
		b.WriteString("<a id=\"")
		b.WriteString(anchor)
		b.WriteString("\"></a> ")
	}
	if strings.TrimSpace(note.Title) != "" {
		b.WriteString(note.Title)
	} else {
		b.WriteString(note.ID)
	}
	if strings.TrimSpace(note.Markdown) != "" {
		b.WriteString(": ")
		b.WriteString(note.Markdown)
	}
	b.WriteByte('\n')
}

func writeReferenceLine(b *strings.Builder, note domain.Note, depth int, anchor, prefix string) {
	indent := strings.Repeat("  ", depth)
	b.WriteString(indent)
	b.WriteString("- *(")
	b.WriteString(prefix)
	b.WriteString(" [")
	b.WriteString(noteDisplayName(note))
	b.WriteString("](#")
	b.WriteString(anchor)
	b.WriteString("))*\n")
}

func noteDisplayName(note domain.Note) string {
	if strings.TrimSpace(note.Title) != "" {
		return note.Title
	}
	return note.ID
}

func buildNoteAnchors(notes []domain.Note) map[string]string {
	ids := make([]string, 0, len(notes))
	for _, note := range notes {
		ids = append(ids, note.ID)
	}
	ids = ordering.Strings(ids)
	anchors := make(map[string]string, len(ids))
	seenBase := map[string]int{}
	for _, id := range ids {
		base := stableAnchorSlug(id)
		seenBase[base]++
		if seenBase[base] == 1 {
			anchors[id] = "graph-node-" + base
			continue
		}
		anchors[id] = fmt.Sprintf("graph-node-%s-%d", base, seenBase[base])
	}
	return anchors
}

func stableAnchorSlug(value string) string {
	trimmed := strings.TrimSpace(strings.ToLower(value))
	var b strings.Builder
	lastDash := false
	for _, r := range trimmed {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "node"
	}
	return slug
}

func writeCyclicAdjacencySummary(ctx context.Context, b *strings.Builder, notes []domain.Note, noteByID map[string]domain.Note, adj map[string][]string, anchors map[string]string) {
	if len(notes) == 0 {
		return
	}
	ids := noteIDs(notes)
	lines := make([]string, 0, len(ids))
	for _, fromID := range ids {
		if err := ctx.Err(); err != nil {
			return
		}
		toIDs := adj[fromID]
		if len(toIDs) == 0 {
			continue
		}
		fromNote, ok := noteByID[fromID]
		if !ok {
			continue
		}
		parts := make([]string, 0, len(toIDs))
		for _, toID := range toIDs {
			toNote, ok := noteByID[toID]
			if !ok {
				continue
			}
			parts = append(parts, fmt.Sprintf("[%s](#%s)", noteDisplayName(toNote), anchors[toID]))
		}
		if len(parts) == 0 {
			continue
		}
		lines = append(lines, fmt.Sprintf("- [%s](#%s) -> %s", noteDisplayName(fromNote), anchors[fromID], strings.Join(parts, ", ")))
	}
	if len(lines) == 0 {
		return
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString("Adjacency summary:\n")
	for _, line := range lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
}
