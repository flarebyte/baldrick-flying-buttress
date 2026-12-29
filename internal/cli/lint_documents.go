// purpose: Implements lint documents as a raw-config operation.
// responsibilities: load the manifest; emit the document diagnostic envelope; map findings to standard CLI outcomes
// architecture_notes: Document lint deliberately bypasses unrelated graph validation while still using the configured loader and cancellation context.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/flarebyte/baldrick-flying-buttress/internal/documents"
	"github.com/flarebyte/baldrick-flying-buttress/internal/outcome"
	"github.com/spf13/cobra"
)

type documentDiagnosticsDTO struct {
	Diagnostics []documents.Diagnostic `json:"diagnostics"`
}

func newLintDocumentsCmd(loaderFactory LoaderFactory, configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "documents",
		Short: "Lint referenced documents against their JSON Schemas",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLintDocuments(cmd.Context(), loaderFactory, configPath, cmd.OutOrStdout())
		},
	}
}

func runLintDocuments(ctx context.Context, loaderFactory LoaderFactory, configPath *string, out io.Writer) error {
	if loaderFactory == nil {
		return errors.New("loader factory is required")
	}
	if configPath == nil {
		return errors.New("config path is required")
	}
	loader := loaderFactory(*configPath)
	if loader == nil {
		return errors.New("loader is required")
	}
	raw, err := loader.Load(ctx)
	if err != nil {
		return err
	}
	diagnostics, err := documents.Lint(ctx, raw)
	if err != nil {
		return err
	}
	if diagnostics == nil {
		diagnostics = []documents.Diagnostic{}
	}
	data, err := json.Marshal(documentDiagnosticsDTO{Diagnostics: diagnostics})
	if err != nil {
		return fmt.Errorf("encode document diagnostics: %w", err)
	}
	if _, err := out.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write document diagnostics: %w", err)
	}
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == "error" {
			return outcome.ValidationBlockedError()
		}
	}
	return nil
}
