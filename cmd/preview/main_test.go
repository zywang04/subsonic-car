//go:build embedui

package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"subsonic-car/internal/subsonic"
)

type mockLibrary struct{ checks, streams atomic.Int32 }

func (l *mockLibrary) Inspect(context.Context) (subsonic.Report, error) {
	l.checks.Add(1)
	return subsonic.Report{Songs: []subsonic.Song{{ID: "demo", Title: "预览测试样本", Suffix: "flac", Duration: 180}}}, nil
}
func (l *mockLibrary) Stream(context.Context, subsonic.AudioRequest) (*http.Response, error) {
	l.streams.Add(1)
	return nil, subsonic.ErrFLAC
}

func TestPreviewIsolation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	t.Setenv("DATA_DIR", filepath.Join(root, "permanent"))
	t.Setenv("SUBSONIC_BASE_URL", "")
	t.Setenv("SUBSONIC_API_KEY_FILE", "")
	if run(context.Background()) == nil {
		t.Fatal("missing configuration accepted")
	}
	_, a, err := certificate()
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := certificate()
	if err != nil || a == b {
		t.Fatal("preview must generate a fresh key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if preview(ctx, &mockLibrary{}, "missing-script.mjs") == nil {
		t.Fatal("browser startup failure ignored")
	}
	checkClean(t, root)
}

func checkClean(t *testing.T, root string) {
	t.Helper()
	for _, pattern := range []string{"sc-preview-*", "permanent"} {
		if paths, err := filepath.Glob(filepath.Join(root, pattern)); err != nil || len(paths) != 0 {
			t.Fatal("unexpected preview data left behind")
		}
	}
}

func TestPreviewBrowser(t *testing.T) {
	if os.Getenv("SC_BROWSER_TEST") != "1" {
		t.Skip("run make check")
	}
	// Keep Chrome's temporary profile path short on macOS.
	root, err := os.MkdirTemp("/tmp", "sc-pv-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	t.Setenv("TMPDIR", root)
	t.Setenv("DATA_DIR", filepath.Join(root, "permanent"))
	t.Setenv("SUBSONIC_BASE_URL", "https://private.invalid")
	library := &mockLibrary{}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := preview(ctx, library, filepath.Join("..", "..", "web", "tests", "preview.mjs")); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || library.checks.Load() != 1 || library.streams.Load() != 1 {
		t.Fatal("expected one inspection, one explicit play attempt and normal exit")
	}
	checkClean(t, root)
}
