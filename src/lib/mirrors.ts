// Recovering from failed downloads: a stale package index or a broken mirror.
// Mirrors internal/actions/mirrors.go; keep the two in step.
import { familyFromDistro } from "./actions"
import type { DistroInfo } from "./types"

/**
 * What package managers print when a download from the repositories fails:
 * the local index names a file the mirror no longer has (the repository moved
 * on), or the mirror itself is broken. Re-syncing and/or switching mirrors
 * fixes it; retrying the same command does not.
 */
const MIRROR_FAILURE = new RegExp(
  [
    // pacman, and yay/paru, which hand repository packages to pacman.
    "failed retrieving file",
    "failed to retrieve some files",
    "failed to synchronize all databases",
    "requested URL returned error: 404",
    // apt.
    "Failed to fetch",
    "Unable to fetch some archives",
    "Hash Sum mismatch",
    // dnf 4 and 5.
    "Cannot download",
    "All mirrors were tried",
    "Failed to download metadata",
    "Curl error \\(",
    // zypper.
    "Download \\(curl\\) error",
    "Valid metadata not found",
    "not found on medium",
  ].join("|"),
  "i"
)

export function isMirrorFailure(log: string[]): boolean {
  return log.some((l) => MIRROR_FAILURE.test(l))
}

/**
 * Commands that bring a manager's package index up to date, or [] when there is
 * none to refresh. On Arch the only safe sync is a full -Syu: -Sy followed by
 * an install is a partial upgrade, which Arch does not support.
 */
export function syncCommands(method: string | undefined): string[] {
  switch (method) {
    case "pacman":
    case "aur":
    case "paru":
    case "yay":
      return ["sudo pacman -Syu --noconfirm"]
    case "apt":
      return ["sudo apt-get update"]
    case "dnf":
      return ["sudo dnf clean metadata", "sudo dnf makecache"]
    case "zypper":
      return ["sudo zypper --non-interactive refresh --force"]
    default:
      return []
  }
}

/** Label for the manager whose databases a sync refreshes. */
export function syncLabel(method: string | undefined): string {
  return method === "aur" || method === "paru" || method === "yay" ? "pacman" : method ?? ""
}

export const MIRRORLIST_BACKUP = "/etc/pacman.d/mirrorlist.packall.bak"

// Ranks fresh mirrors into /etc/pacman.d/mirrorlist, keeping the old list as a
// backup: pacman-mirrors on Manjaro, reflector on Arch, otherwise the official
// mirrorlist generator, which needs only curl and not the failing mirrors.
const ARCH_MIRRORS = `sudo sh -c 'set -e
ml=/etc/pacman.d/mirrorlist
cp "$ml" "${MIRRORLIST_BACKUP}"
echo "Old mirrorlist saved to ${MIRRORLIST_BACKUP}"
if command -v pacman-mirrors >/dev/null 2>&1; then
  pacman-mirrors --fasttrack 10
elif command -v reflector >/dev/null 2>&1; then
  echo "Ranking mirrors with reflector…"
  reflector --protocol https --latest 20 --sort rate --save "$ml"
else
  echo "Fetching the mirror list from archlinux.org…"
  curl -fsSL "https://archlinux.org/mirrorlist/?country=all&protocol=https&ip_version=4&use_mirror_status=on" \\
    | sed -n "s/^#Server/Server/p" | sed -n "1,20p" > "$ml.packall.new"
  [ -s "$ml.packall.new" ] || { rm -f "$ml.packall.new"; echo "no mirrors received" >&2; exit 1; }
  mv "$ml.packall.new" "$ml"
fi
grep "^Server" "$ml" | head -n 5'`

/**
 * Commands that switch the host to working mirrors, or [] when Packall cannot
 * do it automatically (apt's sources are the user's to edit).
 */
export function refreshMirrorsCommands(distro: DistroInfo | null): string[] {
  switch (familyFromDistro(distro)) {
    case "arch":
      return [ARCH_MIRRORS]
    case "fedora":
      // dnf picks mirrors from a cached metalink; dropping it makes it choose again.
      return ["sudo dnf clean all", "sudo dnf makecache"]
    case "suse":
      // openSUSE's download server redirects each request to a mirror.
      return ["sudo zypper --non-interactive refresh --force"]
    default:
      return []
  }
}
