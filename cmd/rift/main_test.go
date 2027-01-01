package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const checkout = "../../safari/rift"

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	if err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A new run brings back what is old or gone, and leaves the reader's own
// files alone.
func TestInstallKeepsWhatIsNotOurs(t *testing.T) {
	to := filepath.Join(t.TempDir(), "Rift")
	first, err := install(checkout, to)
	if err != nil {
		t.Fatal(err)
	}
	if first.written == 0 || first.same != 0 || first.version == "" {
		t.Fatalf("the first run: %+v", first)
	}
	write(t, to, "key.txt", "mine")
	write(t, to, "content.js", "old")
	if err := os.Remove(filepath.Join(to, "card.js")); err != nil {
		t.Fatal(err)
	}
	again, err := install(checkout, to)
	if err != nil {
		t.Fatal(err)
	}
	if again.written != 2 || again.same != first.written-2 ||
		!slices.Equal(again.others, []string{"key.txt"}) {
		t.Errorf("the second run: %+v", again)
	}
	if got := read(t, to, "key.txt"); got != "mine" {
		t.Errorf("key.txt is now %q", got)
	}
	for _, name := range []string{"content.js", "card.js"} {
		if read(t, to, name) != read(t, checkout, name) {
			t.Errorf("%s is not the checkout's", name)
		}
	}
}

func TestInstallLeavesAnotherFolderAlone(t *testing.T) {
	to := t.TempDir()
	write(t, to, "content.js", "someone else's")
	if _, err := install(checkout, to); err == nil {
		t.Error("it wrote in a folder that is not Rift's")
	}
	if got := read(t, to, "content.js"); got != "someone else's" {
		t.Errorf("content.js is now %q", got)
	}
}

func TestInstallWantsEveryFile(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "Rift")
	write(t, from, "manifest.json",
		`{"name":"Rift","background":{"scripts":["gone.js"]}}`)
	if _, err := install(from, to); err == nil {
		t.Error("gone.js is missing, and nothing was said")
	}
	if _, err := os.Stat(to); err == nil {
		t.Error("a broken extension was copied")
	}
}
