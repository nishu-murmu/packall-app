package actions

import (
	"regexp"

	"github.com/nishu-murmu/packall-app/catalog"
)

// mirrorFailure matches what package managers print when a download from the
// repositories fails: a package file the local index names is gone from the
// mirror (a stale index after the repository moved on), or the mirror itself
// is broken or unreachable. Either way, re-syncing the index and/or switching
// mirrors is what fixes it, not retrying the same command.
var mirrorFailure = regexp.MustCompile(`(?i)` +
	// pacman, and yay/paru, which hand repository packages to pacman.
	`failed retrieving file|failed to retrieve some files|failed to synchronize all databases|` +
	`requested URL returned error: 404|` +
	// apt.
	`Failed to fetch|Unable to fetch some archives|Hash Sum mismatch|` +
	// dnf 4 and 5.
	`Cannot download|All mirrors were tried|Failed to download metadata|Curl error \(|` +
	// zypper.
	`Download \(curl\) error|Valid metadata not found|not found on medium`)

// MirrorFailure reports whether a failed command's output looks like a stale
// package index or a broken mirror.
func MirrorFailure(lines []string) bool {
	for _, l := range lines {
		if mirrorFailure.MatchString(l) {
			return true
		}
	}
	return false
}

// SyncCommands returns the commands that bring the package index of the
// manager behind method up to date, so a retry asks the mirrors for files they
// still have. nil means the method has no index Packall knows how to refresh.
//
// pacman is the one to be careful with: refreshing the databases without
// upgrading (-Sy) and then installing is a partial upgrade, which Arch does not
// support, so the only safe sync there is a full -Syu.
func SyncCommands(method catalog.Method) []string {
	switch method {
	case catalog.Pacman, catalog.AUR, catalog.Paru, catalog.Yay:
		return []string{"sudo pacman -Syu --noconfirm"}
	case catalog.Apt:
		return []string{"sudo apt-get update"}
	case catalog.Dnf:
		return []string{"sudo dnf clean metadata", "sudo dnf makecache"}
	case catalog.Zypper:
		return []string{"sudo zypper --non-interactive refresh --force"}
	default:
		return nil
	}
}

// MirrorlistBackup is where RefreshMirrors keeps the mirrorlist it replaced.
const MirrorlistBackup = "/etc/pacman.d/mirrorlist.packall.bak"

// archMirrors ranks fresh mirrors into /etc/pacman.d/mirrorlist, keeping the
// old list as a backup. It uses whichever tool the host has: pacman-mirrors on
// Manjaro, reflector on Arch, and otherwise the official mirrorlist generator,
// which needs nothing but curl — and, unlike installing reflector, does not
// depend on the mirrors that are failing.
const archMirrors = `sudo sh -c 'set -e
ml=/etc/pacman.d/mirrorlist
cp "$ml" "` + MirrorlistBackup + `"
echo "Old mirrorlist saved to ` + MirrorlistBackup + `"
if command -v pacman-mirrors >/dev/null 2>&1; then
  pacman-mirrors --fasttrack 10
elif command -v reflector >/dev/null 2>&1; then
  echo "Ranking mirrors with reflector…"
  reflector --protocol https --latest 20 --sort rate --save "$ml"
else
  echo "Fetching the mirror list from archlinux.org…"
  curl -fsSL "https://archlinux.org/mirrorlist/?country=all&protocol=https&ip_version=4&use_mirror_status=on" \
    | sed -n "s/^#Server/Server/p" | sed -n "1,20p" > "$ml.packall.new"
  [ -s "$ml.packall.new" ] || { rm -f "$ml.packall.new"; echo "no mirrors received" >&2; exit 1; }
  mv "$ml.packall.new" "$ml"
fi
grep "^Server" "$ml" | head -n 5'`

// RefreshMirrors returns the commands that switch the family's package manager
// to working mirrors. nil means Packall cannot do that automatically there:
// apt mirrors live in sources files in several formats that are the user's to
// edit.
func RefreshMirrors(family Family) []string {
	switch family {
	case Arch:
		return []string{archMirrors}
	case Fedora:
		// dnf picks mirrors from a metalink it caches; dropping the cache makes
		// it choose again.
		return []string{"sudo dnf clean all", "sudo dnf makecache"}
	case Suse:
		// openSUSE's download server redirects each request to a mirror, so a
		// forced refresh is a fresh choice of mirror.
		return []string{"sudo zypper --non-interactive refresh --force"}
	default:
		return nil
	}
}
