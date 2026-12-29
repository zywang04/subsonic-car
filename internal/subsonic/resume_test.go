package subsonic

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResumeAfterRestart(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("timeOffset") != "60" || r.PostFormValue("id") != "fixture" || r.PostForm.Has("marker") {
			t.Error("incorrect restore request")
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte{255, 251, 148, 0})
	}))
	defer server.Close()
	a, _ := New(server.URL, "test-key")
	b, _ := New(server.URL, "test-key")
	b.http.Transport = server.Client().Transport
	other, _ := New(server.URL, "different-key")
	moved, _ := New(server.URL+"/different", "test-key")
	if a.LibraryID() != b.LibraryID() || a.LibraryID() == other.LibraryID() || a.LibraryID() == moved.LibraryID() {
		t.Fatal("invalid namespace")
	}
	marker := a.marker(sample{"fixture", 180, true})
	for _, bad := range []AudioRequest{{ID: "fixture", Marker: strings.Replace(marker, "180", "190", 1)}, {ID: "other", Marker: marker}, {ID: "fixture", Marker: marker, Start: 180}, {ID: "fixture", Marker: other.marker(sample{"fixture", 180, true})}} {
		if _, err := b.Stream(context.Background(), bad); err != ErrSample {
			t.Fatal("invalid restored sample accepted")
		}
	}
	res, err := b.Stream(context.Background(), AudioRequest{ID: "fixture", Marker: marker, Start: 60})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}
