package actions

import (
	"strings"
	"testing"

	"github.com/nishu-murmu/packall-app/catalog"
)

func TestMirrorFailure(t *testing.T) {
	hits := [][]string{
		// pacman with a stale sync database: every mirror 404s.
		{"error: failed retrieving file 'blender-17:5.3.0-1-x86_64.pkg.tar.zst' from mirror.4v1.in : The requested URL returned error: 404",
			"error: failed to commit transaction (failed to retrieve some files)"},
		{"E: Failed to fetch http://archive.ubuntu.com/ubuntu/pool/main/b/blender_4.0.deb  404  Not Found"},
		{"Error: Failed to download metadata for repo 'fedora': Cannot download repomd.xml"},
		{"Download (curl) error for 'https://download.opensuse.org/...'"},
	}
	for _, lines := range hits {
		if !MirrorFailure(lines) {
			t.Errorf("MirrorFailure(%q) = false, want true", lines)
		}
	}

	misses := [][]string{
		nil,
		{"error: target not found: blendr"},
		{"error: failed to prepare transaction (conflicting dependencies)"},
		{"E: Unable to locate package blendr"},
	}
	for _, lines := range misses {
		if MirrorFailure(lines) {
			t.Errorf("MirrorFailure(%q) = true, want false", lines)
		}
	}
}

// Arch does not support partial upgrades, so the pacman sync must upgrade too.
func TestSyncCommandsNeverPartialUpgradeOnArch(t *testing.T) {
	for _, m := range []catalog.Method{catalog.Pacman, catalog.AUR, catalog.Paru, catalog.Yay} {
		cmds := SyncCommands(m)
		if len(cmds) != 1 || !strings.Contains(cmds[0], "-Syu") {
			t.Errorf("SyncCommands(%s) = %q, want a full -Syu", m, cmds)
		}
	}
	if SyncCommands(catalog.Flatpak) != nil || SyncCommands(catalog.Snap) != nil {
		t.Error("flatpak and snap have no mirror index to sync")
	}
	for _, m := range []catalog.Method{catalog.Apt, catalog.Dnf, catalog.Zypper} {
		if len(SyncCommands(m)) == 0 {
			t.Errorf("SyncCommands(%s) is empty", m)
		}
	}
}

func TestRefreshMirrors(t *testing.T) {
	arch := RefreshMirrors(Arch)
	if len(arch) != 1 {
		t.Fatalf("RefreshMirrors(arch) = %q", arch)
	}
	for _, want := range []string{MirrorlistBackup, "reflector", "pacman-mirrors", "archlinux.org/mirrorlist"} {
		if !strings.Contains(arch[0], want) {
			t.Errorf("arch mirror refresh does not mention %q", want)
		}
	}
	if !NeedsRoot(arch[0]) {
		t.Error("the mirror refresh writes /etc and must count as needing root")
	}
	if RefreshMirrors(Debian) != nil {
		t.Error("apt mirrors are not switched automatically")
	}
	if len(RefreshMirrors(Fedora)) == 0 || len(RefreshMirrors(Suse)) == 0 {
		t.Error("fedora and suse should refresh their mirror choice")
	}
}
