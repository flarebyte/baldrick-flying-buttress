package documents

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfined(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "inputs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inputs", "todo.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := ReadDocument(context.Background(), root, "inputs/todo.json")
	if err != nil || string(data) != "{}" {
		t.Fatalf("unexpected confined read %q, %v", data, err)
	}
	for _, path := range []string{"../outside", "/absolute", "missing.json", "inputs"} {
		if _, err := ReadConfined(context.Background(), root, path, 10); err == nil {
			t.Errorf("expected read %q to fail", path)
		}
	}
	if _, err := ReadConfined(context.Background(), root, "inputs/todo.json", 1); err == nil {
		t.Fatal("expected size limit error")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadDocument(canceled, root, "inputs/todo.json"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.json"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.json"), filepath.Join(root, "inputs", "link.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ReadDocument(context.Background(), root, "inputs/link.json"); err == nil {
		t.Fatal("expected escaping symlink to be refused")
	}
}
