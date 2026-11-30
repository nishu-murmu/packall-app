//go:build unix

package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The shim has to turn every sudo a batch runs into `sudo -n`, so a missing
// credential is a failure rather than a prompt nobody can see.
func TestSudoShimNeverPrompts(t *testing.T) {
	// Stand in for the real sudo with one that prints its arguments.
	fake := t.TempDir()
	if err := os.WriteFile(filepath.Join(fake, "sudo"),
		[]byte("#!/bin/sh\nprintf '%s\\n' \"$*\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir, err := newSudoShim()
	if err != nil {
		t.Fatalf("newSudoShim: %v", err)
	}
	defer removeSudoShim(dir)

	cmd := exec.Command("sh", "-c", "sudo pacman -U 'a b.pkg'")
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("running through the shim: %v: %s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "-n pacman -U a b.pkg" {
		t.Errorf("the shim ran sudo with %q, want -n first and the arguments intact", got)
	}

	removeSudoShim(dir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("the shim directory outlived the batch")
	}
}
