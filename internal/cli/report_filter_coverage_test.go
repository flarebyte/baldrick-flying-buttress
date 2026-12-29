package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/pipeline"
)

func TestReportFilterHelpers(t *testing.T) {
	if got, err := normalizeReportFilters(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty filter normalization = %#v, %v", got, err)
	}
	got, err := normalizeReportFilters([]string{" beta ", "alpha", "beta"})
	if err != nil || strings.Join(got, ",") != "alpha,beta" {
		t.Fatalf("unexpected normalized filters %#v, %v", got, err)
	}
	if _, err := normalizeReportFilters([]string{"alpha", " "}); err == nil {
		t.Fatal("expected empty report filter error")
	}
	if rawReportFilterID(domain.RawReport{Title: "Fallback"}) != "Fallback" || rawReportFilterID(domain.RawReport{Filepath: "out/report.md", Title: "Ignored"}) != "report" {
		t.Fatal("unexpected report filter identifier")
	}
	app := domain.RawApp{Reports: []domain.RawReport{{Filepath: "out/a.md"}, {Filepath: "out/b.md"}}}
	filtered, err := filterRawReports(app, []string{"b"})
	if err != nil || len(filtered.Reports) != 1 || filtered.Reports[0].Filepath != "out/b.md" {
		t.Fatalf("unexpected filtered app %#v, %v", filtered, err)
	}
	if _, err := filterRawReports(app, []string{"missing"}); err == nil || !strings.Contains(err.Error(), "available: a,b") {
		t.Fatalf("expected unknown filter with available IDs, got %v", err)
	}
	wantErr := errors.New("loader failed")
	loader := pipeline.LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, wantErr })
	if _, err := withReportFilter(loader, []string{"a"}).Load(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected loader failure, got %v", err)
	}
}
