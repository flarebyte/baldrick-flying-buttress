package fsio

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicCreateNewFile(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "out", "report.md")
	want := []byte("# title\n")

	if err := WriteFileAtomic(context.Background(), destination, want, 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	assertFileBytes(t, destination, want)
}

func TestWriteFileAtomicReplaceExistingFile(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "report.md")
	if err := os.WriteFile(destination, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("seed file failed: %v", err)
	}

	want := []byte("new\n")
	if err := WriteFileAtomic(context.Background(), destination, want, 0o644); err != nil {
		t.Fatalf("replace failed: %v", err)
	}

	assertFileBytes(t, destination, want)
}

func TestWriteFileAtomicRenameFailureLeavesOriginalUnchanged(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "report.md")
	if err := os.WriteFile(destination, []byte("original\n"), 0o644); err != nil {
		t.Fatalf("seed file failed: %v", err)
	}

	restore := withRenameFailure()
	defer restore()

	err := WriteFileAtomic(context.Background(), destination, []byte("new\n"), 0o644)
	if err == nil {
		t.Fatal("expected error")
	}

	got, readErr := os.ReadFile(destination)
	if readErr != nil {
		t.Fatalf("read failed: %v", readErr)
	}
	if string(got) != "original\n" {
		t.Fatalf("original file changed\ngot: %q", string(got))
	}
}

func TestWriteFileAtomicFailureCleansTempFileBestEffort(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "report.md")

	restore := withRenameFailure()
	defer restore()

	err := WriteFileAtomic(context.Background(), destination, []byte("new\n"), 0o644)
	if err == nil {
		t.Fatal("expected error")
	}

	assertNoAtomicTempFiles(t, dir)
}

func withRenameFailure() func() {
	originalRename := renameFn
	renameFn = func(string, string) error {
		return errors.New("rename failed")
	}
	return func() { renameFn = originalRename }
}

func TestWriteFileAtomicCancellationNoDestinationAndNoTempFile(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "report.md")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := WriteFileAtomic(ctx, destination, []byte("new\n"), 0o644)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}

	if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
		t.Fatalf("expected destination to not exist, got err: %v", statErr)
	}

	assertNoAtomicTempFiles(t, dir)
}

func TestWriteFileAtomicSetupAndChmodFailures(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "report.md")
	originalMkdir, originalCreate, originalChmod := mkdirAllFn, createTempFn, chmodFn
	t.Cleanup(func() {
		mkdirAllFn, createTempFn, chmodFn = originalMkdir, originalCreate, originalChmod
	})

	mkdirAllFn = func(string, os.FileMode) error { return errors.New("mkdir failed") }
	if err := WriteFileAtomic(context.Background(), destination, []byte("x"), 0o644); err == nil || !strings.Contains(err.Error(), "create output directory") {
		t.Fatalf("expected mkdir failure, got %v", err)
	}
	mkdirAllFn = originalMkdir

	createTempFn = func(string, string) (*os.File, error) { return nil, errors.New("create failed") }
	if err := WriteFileAtomic(context.Background(), destination, []byte("x"), 0o644); err == nil || !strings.Contains(err.Error(), "create failed") {
		t.Fatalf("expected temp create failure, got %v", err)
	}
	createTempFn = originalCreate

	chmodFn = func(string, os.FileMode) error { return errors.New("chmod failed") }
	if err := WriteFileAtomic(context.Background(), destination, []byte("x"), 0o644); err == nil || !strings.Contains(err.Error(), "chmod failed") {
		t.Fatalf("expected chmod failure, got %v", err)
	}
}

func TestWriteFileAtomicClosedTempWriteFailure(t *testing.T) {
	originalCreate := createTempFn
	createTempFn = func(dir, pattern string) (*os.File, error) {
		file, err := originalCreate(dir, pattern)
		if err != nil {
			return nil, err
		}
		if err := file.Close(); err != nil {
			return nil, err
		}
		return file, nil
	}
	t.Cleanup(func() { createTempFn = originalCreate })
	if err := WriteFileAtomic(context.Background(), filepath.Join(t.TempDir(), "out.md"), []byte("x"), 0o644); err == nil {
		t.Fatal("expected write to closed temp file to fail")
	}
}

func assertFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("content mismatch\nwant: %q\ngot: %q", string(want), string(got))
	}
}

func assertNoAtomicTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("list dir failed: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".flyb-write-") {
			t.Fatalf("temp file not cleaned up: %s", entry.Name())
		}
	}
}
