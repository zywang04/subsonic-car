package main

import (
	"errors"
	"strings"
	"testing"

	"subsonic-car/internal/subsonic"
)

func TestCheckLibraryWithoutConfig(t *testing.T) {
	for _, name := range []string{"SUBSONIC_BASE_URL", "SUBSONIC_API_KEY_FILE", "SUBSONIC_AUTH"} {
		t.Setenv(name, "")
	}
	var out strings.Builder
	if err := checkLibrary(&out); err == nil || !strings.Contains(err.Error(), "source .local/env") || out.Len() != 0 {
		t.Fatal("expected configuration guidance")
	}
}

func TestCheckLibraryOutput(t *testing.T) {
	track := subsonic.Song{Title: "private-title", ID: "private-id", Artist: "private-artist", Suffix: "private-suffix"}
	report := subsonic.Report{Songs: []subsonic.Song{track, track, track}, Capabilities: subsonic.Capabilities{TranscodeOffset: true}}
	var out strings.Builder
	if err := printLibraryCheck(&out, report, nil); err != nil || strings.Contains(out.String(), "private") || !strings.Contains(out.String(), "3/3") || !strings.Contains(out.String(), "transcodeOffset：已声明；transcoding：未声明") {
		t.Fatal("expected only a sanitized summary")
	}
	for _, problem := range []error{errors.New("private transport data"), subsonic.ErrAuth, subsonic.ErrAPIKey, subsonic.ErrFormPost, subsonic.ErrConflict, subsonic.ErrLimited, subsonic.ErrMissing, subsonic.ErrForbidden, subsonic.ErrResponse} {
		out.Reset()
		err := printLibraryCheck(&out, report, problem)
		if err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
			t.Fatal("expected a sanitized failure")
		}
	}
	out.Reset()
	report.Songs = report.Songs[:1]
	if err := printLibraryCheck(&out, report, nil); err == nil || !strings.Contains(out.String(), "1/3") {
		t.Fatal("expected insufficient samples")
	}
}
