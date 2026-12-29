package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerAddr(t *testing.T) {
	want := "127.0.0.1:8080"
	if containerBuild {
		want = "0.0.0.0:8080"
	}
	if got, err := serverAddr(""); err != nil || got != want {
		t.Fatalf("serverAddr = %s, %v", got, err)
	}
	if _, err := serverAddr("8080/path"); err == nil {
		t.Fatal("accepted invalid port")
	}
}

func TestHealthcheck(t *testing.T) {
	for _, status := range []int{200, 302, 503} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" || r.URL.Path != "/readyz" {
				t.Error("unexpected request")
			}
			w.Header().Set("Location", "/healthz")
			w.WriteHeader(status)
		}))
		_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
		err := healthcheck(port)
		s.Close()
		if (err == nil) != (status == 200) {
			t.Error("incorrect readiness result", status)
		}
	}
}
