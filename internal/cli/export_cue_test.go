package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/pipeline"
)

func TestEncodeRawAppToCueDeterministicAndNormalized(t *testing.T) {
	t.Parallel()

	raw := domain.RawApp{
		Source:  "app",
		Name:    "demo",
		Modules: []string{"edge", "core"},
		Reports: []domain.RawReport{{
			Title:    "Zeta",
			Filepath: "out/zeta.md",
			Sections: []domain.RawReportSection{{
				Title:     "B",
				Notes:     []string{"n.b", "n.a"},
				Arguments: []string{"show-labels=true", "x=1"},
			}},
		}, {
			Title:    "Alpha",
			Filepath: "out/alpha.md",
			Sections: []domain.RawReportSection{{
				Title:       "A",
				Description: "overview",
				Sections: []domain.RawReportSection{{
					Title: "Nested",
					Notes: []string{"n.c", "n.a"},
				}},
			}},
		}},
		Notes: []domain.RawNote{
			{Name: "n.b", Title: "Beta", Labels: []string{"v2", "future"}},
			{Name: "n.a", Title: "Alpha", Labels: []string{"v1", "implementation"}},
		},
		Relationships: []domain.RawRelationship{
			{FromID: "n.b", ToID: "n.a", Label: "depends_on", Labels: []string{"core", "depends_on"}},
			{FromID: "n.a", ToID: "n.b", Label: "depends_on", Labels: []string{"depends_on"}},
		},
	}

	got, err := encodeRawAppToCue(canonicalRawApp(raw))
	if err != nil {
		t.Fatalf("encode cue failed: %v", err)
	}

	text := string(got)
	if !strings.HasPrefix(text, "package flyb\n\n") {
		t.Fatalf("expected package header, got %q", text)
	}
	if !strings.Contains(text, "modules: [\"core\", \"edge\"]") {
		t.Fatalf("expected sorted modules, got %q", text)
	}
	if strings.Index(text, "filepath: \"out/alpha.md\"") > strings.Index(text, "filepath: \"out/zeta.md\"") {
		t.Fatalf("expected reports sorted by filepath, got %q", text)
	}
	if !strings.Contains(text, "arguments: [\"show-labels=true\", \"x=1\"]") {
		t.Fatalf("expected sorted arguments, got %q", text)
	}
	if !strings.Contains(text, "labels: [\"future\", \"v2\"]") {
		t.Fatalf("expected sorted note labels, got %q", text)
	}
}

func TestCanonicalRawArgumentDefinitionsSortsNestedValues(t *testing.T) {
	got := canonicalRawArgumentDefinitions([]domain.RawArgumentDefinition{
		{Name: "z", Scopes: []string{"note", "h3"}, AllowedValues: []string{"z", "a"}},
		{Name: "a", Scopes: []string{"renderer"}, AllowedValues: []string{"only"}},
	})
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "z" || got[1].Scopes[0] != "h3" || got[1].AllowedValues[0] != "a" {
		t.Fatalf("unexpected canonical definitions: %#v", got)
	}
}

func TestRunExportCueValidatesInputsAndPropagatesLoaderErrors(t *testing.T) {
	path := "app.cue"
	if err := runExportCue(context.Background(), nil, &path, nil, &bytes.Buffer{}); err == nil {
		t.Fatal("expected missing loader factory error")
	}
	if err := runExportCue(context.Background(), func(string) pipeline.AppLoader { return nil }, nil, nil, &bytes.Buffer{}); err == nil {
		t.Fatal("expected missing config path error")
	}
	wantErr := errors.New("load failed")
	factory := func(string) pipeline.AppLoader {
		return pipeline.LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, wantErr })
	}
	if err := runExportCue(context.Background(), factory, &path, nil, &bytes.Buffer{}); !errors.Is(err, wantErr) {
		t.Fatalf("loader error = %v, want %v", err, wantErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	loadCalls := 0
	cancelFactory := func(string) pipeline.AppLoader {
		return pipeline.LoaderFunc(func(context.Context) (domain.RawApp, error) {
			loadCalls++
			return domain.RawApp{}, nil
		})
	}
	if err := runExportCue(ctx, cancelFactory, &path, nil, &bytes.Buffer{}); !errors.Is(err, context.Canceled) || loadCalls != 1 {
		t.Fatalf("cancellation result = %v, load calls = %d", err, loadCalls)
	}
}
