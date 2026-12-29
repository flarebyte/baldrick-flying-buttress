// purpose: Traverses selected graph shapes and renders Markdown lists.
// responsibilities: render trees, DAGs, and cycles with context and node limits
package graph

import (
	"context"
	"fmt"
	"strings"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
)

func RenderMarkdownText(ctx context.Context, selected Selected, shape Shape, policy CyclePolicy, query Query) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	noteByID := map[string]domain.Note{}
	for _, note := range selected.Notes {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		noteByID[note.ID] = note
	}
	adj := buildAdjForRender(selected.Relationships, noteByID, query)
	roots := orderedNodeIDs(selected.Roots, noteByID, query)
	if len(roots) == 0 {
		roots = orderedNodeIDs(noteIDs(selected.Notes), noteByID, query)
	}
	anchors := buildNoteAnchors(selected.Notes)

	var b strings.Builder
	budget := renderBudget{}
	switch shape {
	case ShapeTree:
		for _, root := range roots {
			if err := renderTree(ctx, &b, root, 0, adj, noteByID, anchors, &budget); err != nil {
				return "", err
			}
		}
	case ShapeDAG:
		rendered := map[string]bool{}
		for _, root := range roots {
			if err := renderDAG(ctx, &b, root, 0, adj, noteByID, anchors, rendered, &budget); err != nil {
				return "", err
			}
		}
	case ShapeCyclic:
		if policy == CyclePolicyAllow {
			rendered := map[string]bool{}
			for _, root := range roots {
				if rendered[root] {
					continue
				}
				if err := renderCyclic(ctx, &b, root, 0, adj, noteByID, anchors, rendered, map[string]bool{}, &budget); err != nil {
					return "", err
				}
			}
			writeCyclicAdjacencySummary(ctx, &b, selected.Notes, noteByID, adj, anchors)
		}
	}
	return b.String(), nil
}

func renderTree(ctx context.Context, b *strings.Builder, nodeID string, depth int, adj map[string][]string, noteByID map[string]domain.Note, anchors map[string]string, budget *renderBudget) error {
	note, ok, err := resolveRenderableNote(ctx, nodeID, noteByID, budget)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	writeNodeLine(b, note, depth, anchors[note.ID])
	for _, child := range adj[nodeID] {
		if err := renderTree(ctx, b, child, depth+1, adj, noteByID, anchors, budget); err != nil {
			return err
		}
	}
	return nil
}

func renderDAG(ctx context.Context, b *strings.Builder, nodeID string, depth int, adj map[string][]string, noteByID map[string]domain.Note, anchors map[string]string, rendered map[string]bool, budget *renderBudget) error {
	note, ok, err := resolveRenderableNote(ctx, nodeID, noteByID, budget)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if rendered[nodeID] {
		writeReferenceLine(b, note, depth, anchors[note.ID], "see")
		return nil
	}
	rendered[nodeID] = true
	writeNodeLine(b, note, depth, anchors[note.ID])
	for _, child := range adj[nodeID] {
		if err := renderDAG(ctx, b, child, depth+1, adj, noteByID, anchors, rendered, budget); err != nil {
			return err
		}
	}
	return nil
}

func renderCyclic(ctx context.Context, b *strings.Builder, nodeID string, depth int, adj map[string][]string, noteByID map[string]domain.Note, anchors map[string]string, rendered map[string]bool, stack map[string]bool, budget *renderBudget) error {
	note, ok, err := resolveRenderableNote(ctx, nodeID, noteByID, budget)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if stack[nodeID] {
		writeReferenceLine(b, note, depth, anchors[note.ID], "cycle back to")
		return nil
	}
	if rendered[nodeID] {
		writeReferenceLine(b, note, depth, anchors[note.ID], "see")
		return nil
	}
	rendered[nodeID] = true
	writeNodeLine(b, note, depth, anchors[note.ID])
	stack[nodeID] = true
	for _, child := range adj[nodeID] {
		if err := renderCyclic(ctx, b, child, depth+1, adj, noteByID, anchors, rendered, stack, budget); err != nil {
			return err
		}
	}
	delete(stack, nodeID)
	return nil
}

type renderBudget struct {
	used int
}

func (b *renderBudget) use() error {
	b.used++
	if err := safety.CheckGraphRenderNodeCount(b.used); err != nil {
		return fmt.Errorf("graph render limit exceeded: %w", err)
	}
	return nil
}

func resolveRenderableNote(ctx context.Context, nodeID string, noteByID map[string]domain.Note, budget *renderBudget) (domain.Note, bool, error) {
	if err := ctx.Err(); err != nil {
		return domain.Note{}, false, err
	}
	if err := budget.use(); err != nil {
		return domain.Note{}, false, err
	}
	note, ok := noteByID[nodeID]
	return note, ok, nil
}
