package pipeline

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/flarebyte/baldrick-flying-buttress/internal/domain"
)

func TestRunCallsLoadValidateAction(t *testing.T) {
	t.Parallel()

	var calls []string
	wantRaw := domain.RawApp{Source: "raw-stub"}
	wantValidated := domain.ValidatedApp{Name: "validated", Modules: []string{"core"}}
	wantReport := domain.ValidationReport{Diagnostics: []domain.Diagnostic{{
		Code:     "FBW01",
		Severity: domain.SeverityWarning,
		Message:  "warning",
		Path:     "module.stub",
	}}}

	err := Run(
		context.Background(),
		LoaderFunc(func(context.Context) (domain.RawApp, error) {
			calls = append(calls, "load")
			return wantRaw, nil
		}),
		ValidatorFunc(func(_ context.Context, raw domain.RawApp) (domain.ValidatedApp, domain.ValidationReport, error) {
			calls = append(calls, "validate")
			if raw.Source != wantRaw.Source {
				t.Fatalf("unexpected raw source: %#v", raw)
			}
			return wantValidated, wantReport, nil
		}),
		testAction{
			run: func(_ context.Context, validated domain.ValidatedApp, report domain.ValidationReport) error {
				calls = append(calls, "action")
				if validated.Name != wantValidated.Name {
					t.Fatalf("unexpected app name: %s", validated.Name)
				}
				if len(validated.Modules) != len(wantValidated.Modules) || validated.Modules[0] != wantValidated.Modules[0] {
					t.Fatalf("unexpected modules: %#v", validated.Modules)
				}
				if !reflect.DeepEqual(report.Diagnostics, wantReport.Diagnostics) {
					t.Fatalf("unexpected report: %#v", report)
				}
				return nil
			},
		},
	)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	if len(calls) != 3 || calls[0] != "load" || calls[1] != "validate" || calls[2] != "action" {
		t.Fatalf("unexpected call order: %#v", calls)
	}
}

func TestRunShortCircuitsActionOnValidationErrorDiagnostic(t *testing.T) {
	t.Parallel()

	err, actionCalled := runWithValidationError(t, false)
	assertValidationBlockedAndActionSkipped(t, err, actionCalled)
}

func TestRunPropagatesCancellationAcrossStages(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := make([]string, 0)
	err := Run(
		ctx,
		LoaderFunc(func(context.Context) (domain.RawApp, error) {
			calls = append(calls, "load")
			return domain.RawApp{Source: "x"}, nil
		}),
		ValidatorFunc(func(context.Context, domain.RawApp) (domain.ValidatedApp, domain.ValidationReport, error) {
			calls = append(calls, "validate")
			return domain.ValidatedApp{}, domain.ValidationReport{}, nil
		}),
		testAction{run: func(context.Context, domain.ValidatedApp, domain.ValidationReport) error {
			calls = append(calls, "action")
			return nil
		}},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("expected no stage calls after canceled context, got %#v", calls)
	}
}

func TestRunRejectsMissingDependencies(t *testing.T) {
	loader := LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, nil })
	validator := ValidatorFunc(func(context.Context, domain.RawApp) (domain.ValidatedApp, domain.ValidationReport, error) {
		return domain.ValidatedApp{}, domain.ValidationReport{}, nil
	})
	action := testAction{}
	for _, test := range []struct {
		name      string
		ctx       context.Context
		loader    AppLoader
		validator AppValidator
		action    CommandAction
	}{
		{name: "loader", ctx: context.Background(), validator: validator, action: action},
		{name: "validator", ctx: context.Background(), loader: loader, action: action},
		{name: "action", ctx: context.Background(), loader: loader, validator: validator},
		{name: "context", loader: loader, validator: validator, action: action},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := Run(test.ctx, test.loader, test.validator, test.action); err == nil {
				t.Fatal("expected missing dependency error")
			}
		})
	}
}

func TestRunPropagatesStageErrors(t *testing.T) {
	wantErr := errors.New("stage failed")
	baseValidator := ValidatorFunc(func(context.Context, domain.RawApp) (domain.ValidatedApp, domain.ValidationReport, error) {
		return domain.ValidatedApp{}, domain.ValidationReport{}, nil
	})
	baseAction := testAction{run: func(context.Context, domain.ValidatedApp, domain.ValidationReport) error { return nil }}
	cases := []struct {
		name      string
		loader    AppLoader
		validator AppValidator
		action    CommandAction
	}{
		{
			name:      "loader",
			loader:    LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, wantErr }),
			validator: baseValidator,
			action:    baseAction,
		},
		{
			name:   "validator",
			loader: LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, nil }),
			validator: ValidatorFunc(func(context.Context, domain.RawApp) (domain.ValidatedApp, domain.ValidationReport, error) {
				return domain.ValidatedApp{}, domain.ValidationReport{}, wantErr
			}),
			action: baseAction,
		},
		{
			name:      "action",
			loader:    LoaderFunc(func(context.Context) (domain.RawApp, error) { return domain.RawApp{}, nil }),
			validator: baseValidator,
			action:    testAction{run: func(context.Context, domain.ValidatedApp, domain.ValidationReport) error { return wantErr }},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := Run(context.Background(), test.loader, test.validator, test.action); !errors.Is(err, wantErr) {
				t.Fatalf("Run() error = %v, want %v", err, wantErr)
			}
		})
	}
}
