// purpose: Reads manifest-relative documents and schemas without path traversal.
// responsibilities: confine opens to the manifest directory; bound bytes; honor cancellation; reject special files
// architecture_notes: Use the standard library's rooted file APIs instead of checking symlinks before a normal open.
package documents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/flarebyte/baldrick-flying-buttress/internal/safety"
)

func ReadDocument(ctx context.Context, manifestDir, relativePath string) ([]byte, error) {
	return ReadConfined(ctx, manifestDir, relativePath, safety.MaxDocumentFileBytes)
}

func ReadSchema(ctx context.Context, manifestDir, relativePath string) ([]byte, error) {
	return ReadConfined(ctx, manifestDir, relativePath, safety.MaxSchemaFileBytes)
}

func ReadConfined(ctx context.Context, rootDir, relativePath string, maxBytes int64) (data []byte, resultErr error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if maxBytes < 0 {
		return nil, fmt.Errorf("maximum file size must not be negative")
	}
	clean, err := CleanRelativePath(relativePath)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, fmt.Errorf("open manifest root: %w", err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("close manifest root: %w", closeErr))
			data = nil
		}
	}()
	file, err := root.Open(filepath.FromSlash(clean))
	if err != nil {
		return nil, fmt.Errorf("open manifest-relative file %s: %w", clean, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("close manifest-relative file %s: %w", clean, closeErr))
			data = nil
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat manifest-relative file %s: %w", clean, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("manifest-relative file %s is not a regular file", clean)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("manifest-relative file %s exceeds %d bytes", clean, maxBytes)
	}

	data = make([]byte, 0, min(info.Size(), maxBytes))
	buffer := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		readSize := int64(len(buffer))
		if remaining := maxBytes + 1 - int64(len(data)); remaining < readSize {
			readSize = remaining
		}
		if readSize <= 0 {
			return nil, fmt.Errorf("manifest-relative file %s exceeds %d bytes", clean, maxBytes)
		}
		n, readErr := file.Read(buffer[:int(readSize)])
		data = append(data, buffer[:n]...)
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("manifest-relative file %s exceeds %d bytes", clean, maxBytes)
		}
		if readErr == io.EOF {
			return data, nil
		}
		if readErr != nil {
			return nil, fmt.Errorf("read manifest-relative file %s: %w", clean, readErr)
		}
		if n == 0 {
			return nil, fmt.Errorf("read manifest-relative file %s: %w", clean, io.ErrNoProgress)
		}
	}
}
