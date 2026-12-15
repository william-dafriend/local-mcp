package pkg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestReadFilesRejectsEmptyPath(t *testing.T) {
	_, _, err := readFiles([]string{"/tmp/a.txt", ""})
	if err == nil || err.Error() != "`files` must be a list of absolute or ~ paths." {
		t.Fatalf("empty path should fail with the files error, got %v", err)
	}
}

func TestReadFilesReturnsEmptyForNoPaths(t *testing.T) {
	got, total, err := readFiles(nil)
	if err != nil || got != "" || total != 0 {
		t.Fatalf("no paths should yield empty text and zero bytes, got %q %d %v", got, total, err)
	}
}

func TestReadFilesRejectsRelativePath(t *testing.T) {
	_, _, err := readFiles([]string{"local-llm/server.py"})
	if err == nil || !strings.Contains(err.Error(), "is not absolute") {
		t.Fatalf("relative path should be rejected, got %v", err)
	}
}

func TestReadFilesFencesBlocksAndTotals(t *testing.T) {
	dir := t.TempDir()
	a := writeTempFile(t, dir, "a.txt", "hello\n")
	b := writeTempFile(t, dir, "b.txt", "world")

	got, total, err := readFiles([]string{a, b})
	if err != nil {
		t.Fatalf("readFiles: %v", err)
	}
	want := a + "\n```\nhello\n\n```\n\n" + b + "\n```\nworld\n```"
	if got != want {
		t.Fatalf("blocks should be %q, got %q", want, got)
	}
	wantTotal := int64(len("hello\n") + len("world"))
	if total != wantTotal {
		t.Fatalf("total should be %d bytes, got %d", wantTotal, total)
	}
}

func TestReadFilesWidensFenceWhenTextContainsBackticks(t *testing.T) {
	dir := t.TempDir()
	p := writeTempFile(t, dir, "md.txt", "code ``` here")

	got, _, err := readFiles([]string{p})
	if err != nil {
		t.Fatalf("readFiles: %v", err)
	}
	want := p + "\n````\ncode ``` here\n````"
	if got != want {
		t.Fatalf("fence should widen to four backticks, got %q", got)
	}
}

func TestReadFilesRejectsOversizedFile(t *testing.T) {
	dir := t.TempDir()
	p := writeTempFile(t, dir, "big.txt", strings.Repeat("a", maxFileBytes+1))

	_, _, err := readFiles([]string{p})
	if err == nil || !strings.Contains(err.Error(), "per-file limit") {
		t.Fatalf("file over the per-file limit should be rejected, got %v", err)
	}
}

func TestReadFilesRejectsOversizedTotal(t *testing.T) {
	dir := t.TempDir()
	chunk := strings.Repeat("a", 350*1024)
	a := writeTempFile(t, dir, "a.txt", chunk)
	b := writeTempFile(t, dir, "b.txt", chunk)
	c := writeTempFile(t, dir, "c.txt", chunk)

	_, _, err := readFiles([]string{a, b, c})
	if err == nil || !strings.Contains(err.Error(), "Files total over") {
		t.Fatalf("total over the 1 MB limit should be rejected, got %v", err)
	}
}

func TestReadFilesReportsMissingFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.txt")

	_, _, err := readFiles([]string{missing})
	if err == nil || !strings.Contains(err.Error(), "Cannot read file") {
		t.Fatalf("missing file should be reported, got %v", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file error should wrap os.ErrNotExist, got %v", err)
	}
}

func TestReadFilesExpandsTildePaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	p := writeTempFile(t, dir, "tilde.txt", "hi")
	home, herr := os.UserHomeDir()
	full := expandUser("~/tilde.txt")
	_, statErr := os.Stat(full)
	t.Logf("dir=%q home=%q herr=%v envHOME=%q full=%q p=%q statErr=%v", dir, home, herr, os.Getenv("HOME"), full, p, statErr)

	got, total, err := readFiles([]string{"~/tilde.txt"})
	if err != nil {
		t.Fatalf("readFiles: %v", err)
	}
	if got != p+"\n```\nhi\n```" || total != 2 {
		t.Fatalf("tilde path should read %s, got %q with %d bytes", p, got, total)
	}
}

func TestExpandUser(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	cases := map[string]string{
		"~/x.txt":    "/home/test/x.txt",
		"~":         "/home/test",
		"/abs/x.txt": "/abs/x.txt",
		"rel/x.txt":  "rel/x.txt",
	}
	for path, want := range cases {
		if got := expandUser(path); got != want {
			t.Fatalf("expandUser(%q) should be %q, got %q", path, want, got)
		}
	}
}

func TestDecodeUTF8ReplacesInvalidBytes(t *testing.T) {
	if got := decodeUTF8([]byte("héllo")); got != "héllo" {
		t.Fatalf("valid UTF-8 should pass through, got %q", got)
	}
	if got := decodeUTF8([]byte{'h', 'i', 0xff, 0xfe, '!'}); got != "hi\uFFFD\uFFFD!" {
		t.Fatalf("invalid bytes should each become U+FFFD, got %q", got)
	}
}