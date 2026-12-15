package pkg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxFileBytes      = 400 * 1024
	maxTotalFileBytes = 1024 * 1024
)

// prefillNote explains why oversized inputs are rejected: prefill on olympus
// runs ~520 tok/s, so large file inputs mean minutes of waiting.
const prefillNote = "Prefill runs ~520 tok/s on olympus, so inputs this large mean minutes of waiting."

// errInvalidFiles rejects a files argument carrying an empty path.
var errInvalidFiles = errors.New("`files` must be a list of absolute or ~ paths.")

// readFiles reads each path and returns the fenced blocks joined for the
// prompt plus the total bytes read. Size limits are checked against stat
// before reading, so an oversized file never loads into memory.
func readFiles(paths []string) (string, int64, error) {
	if slices.Contains(paths, "") {
		return "", 0, errInvalidFiles
	}

	blocks := make([]string, 0, len(paths))
	found := make([]string, 0, len(paths))
	var total int64
	for _, path := range paths {
		full := expandUser(path)
		if !filepath.IsAbs(full) {
			return "", 0, fmt.Errorf("File path %q is not absolute. Use an absolute or ~ path.", path)
		}
		info, err := os.Stat(full)
		if err != nil {
			return "", 0, cannotRead(path, err)
		}
		if info.Size() > maxFileBytes {
			return "", 0, fmt.Errorf("File %s is %d bytes, over the %d byte per-file limit. %s Send an excerpt instead.", path, info.Size(), maxFileBytes, prefillNote)
		}
		total += info.Size()
		if total > maxTotalFileBytes {
			return "", 0, fmt.Errorf("Files total over %d bytes (1 MB) at %s. %s Send fewer files or excerpts.", maxTotalFileBytes, path, prefillNote)
		}
		found = append(found, path)
	}
	for i, full := range found {
		data, err := os.ReadFile(full)
		path := paths[i]
		if err != nil {
			return "", 0, cannotRead(path, err)
		}
		blocks = append(blocks, fencedBlock(path, decodeUTF8(data)))
	}
	return strings.Join(blocks, "\n\n"), total, nil
}

// expandUser resolves a leading ~ to the home directory, leaving other paths
// as given; when the home directory is unknown the path passes through and
// the caller's absolute check rejects it.
func expandUser(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// cannotRead wraps a filesystem failure into the tool-facing message,
// reporting the bare errno the way Python's OSError.strerror does.
func cannotRead(path string, err error) error {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) && pathErr.Err != nil {
		return fmt.Errorf("Cannot read file %s: %w", path, pathErr.Err)
	}
	return fmt.Errorf("Cannot read file %s: %w", path, err)
}

// decodeUTF8 decodes file bytes with each invalid byte replaced by U+FFFD,
// mirroring Python's decode("utf-8", errors="replace").
func decodeUTF8(data []byte) string {
	var b strings.Builder
	b.Grow(len(data))
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size <= 1 {
			b.WriteRune(utf8.RuneError)
			i++
			continue
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// fencedBlock formats one file as path, fence, text, fence, widening the
// fence until it no longer appears inside the text.
func fencedBlock(path, text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fmt.Sprintf("%s\n%s\n%s\n%s", path, fence, text, fence)
}
