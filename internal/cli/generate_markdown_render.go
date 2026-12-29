// purpose: Implements CLI behavior for generate_markdown_render.go so commands expose deterministic, machine-friendly output surfaces.
// responsibilities: parse command inputs; call pipeline/domain services; render structured outputs or diagnostics; enforce deterministic CLI behavior
// architecture_notes: CLI logic is split into focused files per command area to keep Cobra wiring thin and to isolate rendering from validation and domain logic.
package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/documents"
	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/graph"
	"github.com/flarebyte/baldrick-flying-buttress/internal/ordering"
	"github.com/flarebyte/baldrick-flying-buttress/internal/orphans"
	"github.com/flarebyte/baldrick-flying-buttress/internal/renderer"
	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
	"github.com/flarebyte/baldrick-flying-buttress/internal/textutil"
)

func renderMarkdownReport(ctx context.Context, report domain.MarkdownReport, noteByID map[string]domain.Note, app domain.ValidatedApp, registry renderer.Registry) (string, []domain.Diagnostic, error) {
	return renderMarkdownReportWithDocuments(ctx, report, noteByID, app, registry, nil)
}

func renderMarkdownReportWithDocuments(ctx context.Context, report domain.MarkdownReport, noteByID map[string]domain.Note, app domain.ValidatedApp, registry renderer.Registry, documentRenderer *documents.RenderSession) (string, []domain.Diagnostic, error) {
	var b strings.Builder
	diagnostics := make([]domain.Diagnostic, 0)
	writeMarkdownHeading(&b, 1, report.Title)
	writeMarkdownParagraph(&b, report.Description)

	for _, h2 := range ordering.MarkdownH2Sections(report.Sections) {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		writeMarkdownHeading(&b, 2, h2.Title)
		writeMarkdownParagraph(&b, h2.Description)
		for _, h3 := range ordering.MarkdownH3Sections(h2.Sections) {
			if err := ctx.Err(); err != nil {
				return "", nil, err
			}
			writeMarkdownHeading(&b, 3, h3.Title)
			writeMarkdownParagraph(&b, h3.Description)
			orphanQuery, orphanMode, err := resolveOrphanQuery(h3.Arguments)
			if err != nil {
				diagnostics = append(diagnostics, domain.Diagnostic{
					Code:         "ORPHAN_QUERY_ARGS_INVALID",
					Severity:     domain.SeverityError,
					Source:       "args.orphan.query.resolve",
					Message:      err.Error(),
					Location:     h3.Path,
					Path:         h3.Path,
					ReportTitle:  h3.ReportTitle,
					SectionTitle: h3.H2Title,
				})
				continue
			}
			if orphanMode {
				orphanNotes := orphans.Find(app, orphanQuery)
				table := renderOrphanRows(orphanNotes)
				if table != "" {
					b.WriteString(table)
					if !strings.HasSuffix(table, "\n") {
						b.WriteByte('\n')
					}
					b.WriteByte('\n')
				}
				continue
			}
			if graph.HasGraphArgs(h3.Arguments) {
				query, err := graph.ResolveQuery(h3.Arguments)
				if err != nil {
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_QUERY_ARGS_INVALID",
						Severity:     domain.SeverityError,
						Source:       "graph.select",
						Message:      err.Error(),
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				selected := graph.Select(app, query)
				if err := safety.CheckGraphRenderNodeCount(len(selected.Notes)); err != nil {
					return "", nil, err
				}
				shape := graph.DetectShape(selected)
				cyclePolicy, err := graph.ResolveCyclePolicy(h3.Arguments)
				if err != nil {
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_CYCLE_POLICY_INVALID",
						Severity:     domain.SeverityError,
						Source:       "graph.policy.cycle",
						Message:      err.Error(),
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				if shape == graph.ShapeCyclic && cyclePolicy == graph.CyclePolicyDisallow {
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_CYCLE_DISALLOWED",
						Severity:     domain.SeverityWarning,
						Source:       "graph.policy.cycle",
						Message:      "cycle detected while cycle-policy=disallow; skipping graph section",
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				resolvedArgs, err := renderer.ResolveArgs(app, h3, noteByID)
				if err != nil {
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_RENDERER_ARGS_INVALID",
						Severity:     domain.SeverityError,
						Source:       "args.renderer.resolve",
						Message:      err.Error(),
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				capability, err := registry.SelectResolved(resolvedArgs, shape)
				if err != nil {
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_RENDERER_UNSUPPORTED",
						Severity:     domain.SeverityError,
						Source:       "renderer.registry.resolve",
						Message:      err.Error(),
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				graphText, err := capability.Render(ctx, selected, shape, resolvedArgs)
				if err != nil {
					if safety.IsLimitError(err) || errors.Is(err, context.Canceled) {
						return "", nil, err
					}
					diagnostics = append(diagnostics, domain.Diagnostic{
						Code:         "GRAPH_RENDER_FAILED",
						Severity:     domain.SeverityError,
						Source:       "render.graph." + capability.Name,
						Message:      err.Error(),
						Location:     h3.Path,
						Path:         h3.Path,
						ReportTitle:  h3.ReportTitle,
						SectionTitle: h3.H2Title,
					})
					continue
				}
				if graphText != "" {
					b.WriteString(graphText)
					if !strings.HasSuffix(graphText, "\n") {
						b.WriteByte('\n')
					}
					b.WriteByte('\n')
				}
				continue
			}
			for _, noteID := range ordering.Strings(h3.NoteIDs) {
				if err := ctx.Err(); err != nil {
					return "", nil, err
				}
				note, ok := noteByID[noteID]
				if !ok {
					continue
				}
				writeMarkdownHeading(&b, 4, note.Title)
				if labels := renderNoteLabels(h3.Arguments, note); labels != "" {
					writeMarkdownParagraph(&b, labels)
				}
				body, err := renderNoteBodyWithDocuments(ctx, note, app.ConfigDir, documentRenderer)
				if err != nil {
					return "", nil, fmt.Errorf("render note %s: %w", note.ID, err)
				}
				writeMarkdownParagraph(&b, body)
			}
		}
	}

	if b.Len() == 0 || !strings.HasSuffix(b.String(), "\n") {
		b.WriteByte('\n')
	}
	return b.String(), diagnostics, nil
}

func writeMarkdownHeading(b *strings.Builder, level int, title string) {
	if strings.TrimSpace(title) == "" {
		return
	}
	b.WriteString(strings.Repeat("#", level))
	b.WriteByte(' ')
	b.WriteString(title)
	b.WriteString("\n\n")
}

func writeMarkdownParagraph(b *strings.Builder, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	b.WriteString(text)
	b.WriteString("\n\n")
}

func escapeMarkdownCell(input string) string {
	return strings.ReplaceAll(input, "|", "\\|")
}

func renderNoteLabels(arguments []string, note domain.Note) string {
	if !resolveShowLabels(arguments) {
		return ""
	}
	labels := textutil.SplitCSV(note.LabelsCSV)
	if len(labels) == 0 {
		return ""
	}
	return "Labels: " + strings.Join(labels, ", ")
}

func resolveShowLabels(arguments []string) bool {
	showLabels := false
	for _, entry := range ordering.Strings(arguments) {
		key, value, ok := textutil.ParseKeyValue(entry)
		if !ok || key != "show-labels" {
			continue
		}
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			continue
		}
		showLabels = parsed
	}
	return showLabels
}
