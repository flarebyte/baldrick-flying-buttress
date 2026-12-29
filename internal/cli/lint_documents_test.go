package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
	"github.com/flarebyte/baldrick-flying-buttress/internal/outcome"
	"github.com/flarebyte/baldrick-flying-buttress/internal/pipeline"
)

type documentLintErrorWriter struct{}

func (documentLintErrorWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestLintDocumentsCommandOutcomes(t *testing.T) {
	loaderFactory := func(raw domain.RawApp, loadErr error) LoaderFactory {
		return func(string) pipeline.AppLoader {
			return pipeline.LoaderFunc(func(context.Context) (domain.RawApp, error) { return raw, loadErr })
		}
	}
	var out, errOut bytes.Buffer
	code := ExecuteWithFactory([]string{"lint", "documents", "--config", "unused.cue"}, &out, &errOut, loaderFactory(domain.RawApp{}, nil), nil)
	if code != outcome.ExitCodeSuccess || out.String() != "{\"diagnostics\":[]}\n" || errOut.Len() != 0 {
		t.Fatalf("unexpected clean outcome: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = ExecuteWithFactory([]string{"lint", "documents"}, &out, &errOut, loaderFactory(domain.RawApp{SchemasByExtension: []any{"bad"}}, nil), nil)
	if code != outcome.ExitCodeValidationBlocked || !strings.Contains(out.String(), "document-schema-binding-invalid") || errOut.Len() != 0 {
		t.Fatalf("unexpected diagnostic outcome: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = ExecuteWithFactory([]string{"lint", "documents"}, &out, &errOut, loaderFactory(domain.RawApp{}, errors.New("load failed")), nil)
	if code != outcome.ExitCodeRuntimeFailure || !strings.Contains(errOut.String(), "load failed") || out.Len() != 0 {
		t.Fatalf("unexpected loader error outcome: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	if err := runLintDocuments(context.Background(), nil, nil, io.Discard); err == nil {
		t.Fatal("expected missing loader factory error")
	}
	if err := runLintDocuments(context.Background(), loaderFactory(domain.RawApp{}, nil), nil, io.Discard); err == nil {
		t.Fatal("expected missing config path error")
	}
	if err := runLintDocuments(context.Background(), func(string) pipeline.AppLoader { return nil }, ptrString("x.cue"), io.Discard); err == nil {
		t.Fatal("expected missing loader error")
	}
	if err := runLintDocuments(context.Background(), loaderFactory(domain.RawApp{}, nil), ptrString("x.cue"), documentLintErrorWriter{}); err == nil || !strings.Contains(err.Error(), "write document diagnostics") {
		t.Fatalf("expected output write error, got %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runLintDocuments(canceled, loaderFactory(domain.RawApp{}, nil), ptrString("x.cue"), io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation error, got %v", err)
	}
}

func ptrString(value string) *string { return &value }
