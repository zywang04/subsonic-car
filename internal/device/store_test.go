package device

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func openTest(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func issue(t *testing.T, s *Store) string {
	t.Helper()
	code, err := s.Issue()
	if err != nil || len(code) != 8 {
		t.Fatal("issue failed", err)
	}
	return code
}

func pair(t *testing.T, s *Store) string {
	t.Helper()
	token, err := s.Pair(issue(t, s), "local")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestAtomicPair(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "data"))
	code := issue(t, s)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Pair(code, fmt.Sprint(i)); err != nil && !errors.Is(err, ErrPair) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if devices, err := s.List(); err != nil || len(devices) != 1 {
		t.Fatal("expected exactly one session", err)
	}
}

func TestCodeLifecycle(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "data"))
	now := time.Now()
	s.now = func() time.Time { return now }
	deny := func(code string) {
		t.Helper()
		if _, err := s.Pair(code, "local"); !errors.Is(err, ErrPair) {
			t.Fatal("expected rejection", err)
		}
	}
	old := issue(t, s)
	code := issue(t, s)
	deny(old)
	for range 4 {
		deny(old)
	}
	deny(code)
	code = issue(t, s)
	now = now.Add(CodeTTL)
	deny(code)
	code = issue(t, s)
	if err := s.Revoke("all"); err != nil {
		t.Fatal(err)
	}
	deny(code)
}

func TestRateLimits(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "data"))
	now := time.Now()
	s.now = func() time.Time { return now }
	for i := range 40 {
		if _, err := s.Pair("", fmt.Sprint(i/10)); !errors.Is(err, ErrPair) {
			t.Fatal(err)
		}
		if i == 9 {
			if _, err := s.Pair("", "0"); !errors.Is(err, ErrLimited) {
				t.Fatal("per-peer limit not enforced")
			}
		}
	}
	if _, err := s.Pair("", "new"); !errors.Is(err, ErrLimited) {
		t.Fatal("global limit not enforced")
	}
	now = now.Add(time.Minute)
	pair(t, s)
}

func TestRestartAndRevoke(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s := openTest(t, dir)
	if other, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("unexpected second writer")
	}
	a, b := pair(t, s), pair(t, s)
	unused := issue(t, s)
	if err := s.Close(); err != nil || s.Ready() {
		t.Fatal("close failed", err)
	}
	s = openTest(t, dir)
	if _, err := s.Pair(unused, "local"); !errors.Is(err, ErrPair) {
		t.Fatal("pending code survived restart")
	}
	d, err := s.Check(a)
	if err != nil || d.ID == "" || s.Revoke(d.ID) != nil {
		t.Fatal("single-device revoke failed", err)
	}
	if _, err := s.Check(a); !errors.Is(err, ErrSession) {
		t.Fatal("session survived revocation")
	}
	if _, err := s.Check(b); err != nil {
		t.Fatal("unrelated session revoked", err)
	}
	if err := s.Revoke("all"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s = openTest(t, dir)
	if _, err := s.Check(b); !errors.Is(err, ErrSession) {
		t.Fatal("session survived revoke-all and restart")
	}
}

func TestSessionTimeouts(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "data"))
	start := time.Now()
	now := start
	s.now = func() time.Time { return now }
	idle, active := pair(t, s), pair(t, s)
	for _, day := range []int{20, 40, 60, 80} {
		now = start.Add(time.Duration(day) * 24 * time.Hour)
		if _, err := s.Check(active); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Check(idle); !errors.Is(err, ErrSession) {
		t.Fatal("idle session accepted")
	}
	now = start.Add(MaxTTL)
	if _, err := s.Check(active); !errors.Is(err, ErrSession) {
		t.Fatal("absolute session timeout not enforced")
	}
	if devices, err := s.List(); err != nil || len(devices) != 0 {
		t.Fatal("expired devices still listed", err)
	}
}
