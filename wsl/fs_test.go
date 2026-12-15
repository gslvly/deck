package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestExpandPath(t *testing.T) {
	home := "/home/tester"
	cases := []struct {
		in   string
		want string
	}{
		{"", "/home/tester"},
		{"~", "/home/tester"},
		{"~/proj", "/home/tester/proj"},
		{"~/proj/../a", "/home/tester/a"},
		{"rel/dir", "/home/tester/rel/dir"},
		{"/var/log/", "/var/log"},
	}
	for _, tc := range cases {
		if got := expandPath(home, tc.in); got != tc.want {
			t.Errorf("expandPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestListDirAndStat(t *testing.T) {
	tmp := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(filepath.Join(tmp, "dirB"), 0o755))
	must(os.Mkdir(filepath.Join(tmp, "dir10"), 0o755))
	must(os.Mkdir(filepath.Join(tmp, "dir2"), 0o755))
	must(os.Mkdir(filepath.Join(tmp, ".hiddenDir"), 0o755))
	must(os.WriteFile(filepath.Join(tmp, "file10.txt"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(tmp, "file2.txt"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(tmp, ".dotfile"), []byte("x"), 0o644))
	must(os.Symlink(filepath.Join(tmp, "dirB"), filepath.Join(tmp, "linkToDir")))
	must(os.Symlink(filepath.Join(tmp, "does-not-exist"), filepath.Join(tmp, "brokenLink")))

	// Without hidden files.
	res, err := listDir(tmp, "~", false)
	must(err)
	if res.Path != tmp {
		t.Fatalf("path = %q, want %q", res.Path, tmp)
	}
	// Expected order: dirs first (dir2, dir10, dirB, linkToDir), then files (brokenLink, file2.txt, file10.txt)
	wantNames := []string{"dir2", "dir10", "dirB", "linkToDir", "brokenLink", "file2.txt", "file10.txt"}
	if len(res.Entries) != len(wantNames) {
		t.Fatalf("got %d entries (%+v), want %d", len(res.Entries), res.Entries, len(wantNames))
	}
	for i, w := range wantNames {
		if res.Entries[i].Name != w {
			t.Errorf("entry[%d] = %q, want %q (all=%+v)", i, res.Entries[i].Name, w, res.Entries)
		}
	}
	if !res.Entries[3].Dir || !res.Entries[3].Link {
		t.Errorf("linkToDir expected dir=true link=true, got %+v", res.Entries[3])
	}
	if res.Entries[4].Dir || !res.Entries[4].Link {
		t.Errorf("brokenLink expected dir=false link=true, got %+v", res.Entries[4])
	}

	// With hidden files.
	resH, err := listDir(tmp, "~", true)
	must(err)
	foundHiddenDir, foundDotFile := false, false
	for _, e := range resH.Entries {
		if e.Name == ".hiddenDir" && e.Dir && e.Hidden {
			foundHiddenDir = true
		}
		if e.Name == ".dotfile" && !e.Dir && e.Hidden {
			foundDotFile = true
		}
	}
	if !foundHiddenDir || !foundDotFile {
		t.Errorf("expected hidden entries, got %+v", resH.Entries)
	}

	// Stat checks.
	if st := statPath(tmp, "~/dir2"); !st.Exists || !st.Dir {
		t.Errorf("stat dir2 = %+v", st)
	}
	if st := statPath(tmp, "~/file2.txt"); !st.Exists || st.Dir {
		t.Errorf("stat file2.txt = %+v", st)
	}
	if st := statPath(tmp, "~/nope"); st.Exists || st.Dir {
		t.Errorf("stat nope = %+v", st)
	}
}

func TestCompleteDir(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"Alpha", "alpine", ".secret", "beta"} {
		if err := os.Mkdir(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "alpha-file.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Case-insensitive tilde prefix, dirs only.
	got := completeDir(home, "~/al")
	if len(got) != 2 || got[0] != "~/Alpha" || got[1] != "~/alpine" {
		t.Fatalf("complete ~/al = %v, want [~/Alpha ~/alpine]", got)
	}

	// Trailing slash lists non-hidden dirs inside home.
	got = completeDir(home, "~/")
	if len(got) != 3 {
		t.Fatalf("complete ~/ = %v, want 3 dirs", got)
	}

	// Dot prefix matches hidden dirs.
	got = completeDir(home, "~/.")
	if len(got) != 1 || got[0] != "~/.secret" {
		t.Fatalf("complete ~/. = %v, want [~/.secret]", got)
	}

	// Cap at 50 entries.
	manyDir := filepath.Join(home, "many")
	if err := os.Mkdir(manyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if err := os.Mkdir(filepath.Join(manyDir, fmt.Sprintf("d%02d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got = completeDir(home, "~/many/")
	if len(got) != 50 {
		t.Fatalf("complete cap = %d, want 50", len(got))
	}
}

func TestDirWatcherRefCountAndDebounce(t *testing.T) {
	dir := t.TempDir()

	var (
		mu     sync.Mutex
		events []string
	)
	w, err := newDirWatcher(60*time.Millisecond, func(p string) {
		mu.Lock()
		events = append(events, p)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if w.Watch(filepath.Join(dir, "missing")) {
		t.Fatal("expected watch on missing dir to fail")
	}
	if !w.Watch(dir) || !w.Watch(dir) {
		t.Fatal("expected watch to succeed twice")
	}

	// Trigger multiple rapid writes; debounce should coalesce into 1 event.
	for i := 0; i < 5; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(150 * time.Millisecond)

	mu.Lock()
	c1 := len(events)
	mu.Unlock()
	if c1 != 1 {
		t.Fatalf("expected 1 debounced event, got %d", c1)
	}

	// First unwatch drops refs from 2 -> 1; still watching.
	if !w.Unwatch(dir) {
		t.Fatal("first unwatch failed")
	}
	if err := os.WriteFile(filepath.Join(dir, "after1.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)

	mu.Lock()
	c2 := len(events)
	mu.Unlock()
	if c2 != 2 {
		t.Fatalf("expected event while refcount=1, got total=%d", c2)
	}

	// Second unwatch removes watch completely.
	if !w.Unwatch(dir) {
		t.Fatal("second unwatch failed")
	}
	if w.Unwatch(dir) {
		t.Fatal("third unwatch should return false")
	}
	if err := os.WriteFile(filepath.Join(dir, "after2.txt"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)

	mu.Lock()
	c3 := len(events)
	mu.Unlock()
	if c3 != 2 {
		t.Fatalf("expected no event after final unwatch, got total=%d", c3)
	}
}
