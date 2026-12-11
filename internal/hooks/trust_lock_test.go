package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestTrustConcurrentNoLostUpdate(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "sub", "t.json")
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		repo := filepath.Join(d, fmt.Sprintf("repo%d", i))
		if err := os.MkdirAll(repo, 0o750); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() { // separate store values mimic separate processes
			defer wg.Done()
			errs <- NewTrustStore(path).Trust(repo, "h")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	s := NewTrustStore(path)
	for i := 0; i < n; i++ {
		if !s.IsTrusted(filepath.Join(d, fmt.Sprintf("repo%d", i)), "h") {
			t.Fatalf("repo%d lost", i)
		}
	}
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		t.Fatalf("lock file left behind: %v", err)
	}
}

func TestTrustConcurrentTrustUntrust(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "t.json")
	keep, drop := filepath.Join(d, "keep"), filepath.Join(d, "drop")
	for _, r := range []string{keep, drop} {
		if err := os.MkdirAll(r, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := NewTrustStore(path).Trust(drop, "h"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); _ = NewTrustStore(path).Trust(keep, "h") }()
		go func() { defer wg.Done(); _ = NewTrustStore(path).Untrust(drop) }()
	}
	wg.Wait()
	s := NewTrustStore(path)
	if !s.IsTrusted(keep, "h") || s.IsTrusted(drop, "h") {
		t.Fatal("unexpected final state")
	}
}

func TestTrustStaleLockRemoved(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "t.json")
	lp := path + ".lock"
	if err := os.WriteFile(lp, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(lp, old, old); err != nil {
		t.Fatal(err)
	}
	if err := NewTrustStore(path).Trust(d, "h"); err != nil {
		t.Fatal(err)
	}
	if !NewTrustStore(path).IsTrusted(d, "h") {
		t.Fatal("not trusted after stale lock removal")
	}
}

func TestTrustFreshLockBlocksUntilReleased(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, "t.json")
	lp := path + ".lock"
	if err := os.WriteFile(lp, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = os.Remove(lp)
	}()
	start := time.Now()
	if err := NewTrustStore(path).Trust(d, "h"); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 90*time.Millisecond {
		t.Fatal("Trust did not wait for the held lock")
	}
}
