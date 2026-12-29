// purpose: Orders graph renderer roots and children.
// responsibilities: build adjacency and apply query ordering preferences
package graph

import (
	"slices"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func buildAdjForRender(rels []domain.Relationship, noteByID map[string]domain.Note, query Query) map[string][]string {
	adj := buildAdj(rels)
	for fromID, childIDs := range adj {
		adj[fromID] = orderedNodeIDs(childIDs, noteByID, query)
	}
	return adj
}

func orderedNodeIDs(ids []string, noteByID map[string]domain.Note, query Query) []string {
	out := append([]string(nil), ids...)
	slices.SortStableFunc(out, func(a, b string) int {
		if v := compareBranchPriority(noteByID[a], noteByID[b], query.BranchPriority); v != 0 {
			return v
		}
		switch query.ChildOrder {
		case ChildOrderTitle:
			if v := cmpString(noteDisplayName(noteByID[a]), noteDisplayName(noteByID[b])); v != 0 {
				return v
			}
		}
		return cmpString(a, b)
	})
	return out
}

func compareBranchPriority(a, b domain.Note, priorities []string) int {
	if len(priorities) == 0 {
		return 0
	}
	rankA := branchPriorityRank(a, priorities)
	rankB := branchPriorityRank(b, priorities)
	if rankA < rankB {
		return -1
	}
	if rankA > rankB {
		return 1
	}
	return 0
}

func branchPriorityRank(note domain.Note, priorities []string) int {
	for i, label := range priorities {
		if noteHasLabel(note, label) {
			return i
		}
	}
	return len(priorities)
}

func cmpString(a, b string) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
