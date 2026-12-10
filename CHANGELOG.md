# Changelog

## 0.6.0

### Added

- **Sync & retry when downloads fail** — an install or update that fails with
  "failed retrieving file … 404" usually is not a broken mirror: the local
  package database is out of date, so it asks for a version the mirrors have
  already deleted, and every mirror says 404. Packall now spots these failures
  (pacman, yay/paru, apt, dnf and zypper) and offers to sync the package
  databases and retry the failed packages. On Arch the sync is a full
  `pacman -Syu`, because refreshing the databases without upgrading is a
  partial upgrade, which Arch does not support. In the TUI press `r` on the
  finished batch; in the desktop app click **Sync & retry** on the progress
  card.
- **Refresh mirrors** — switch to fresh, working mirrors, on its own or before
  a retry (`m` in the TUI's Managers view or on a failed batch; **Refresh
  Mirrors** in the desktop app's System view, or **Refresh mirrors & retry**
  on a failed batch). On Arch the current `/etc/pacman.d/mirrorlist` is saved
  to `mirrorlist.packall.bak` and replaced with ranked mirrors from
  `pacman-mirrors` (Manjaro), `reflector`, or, when neither is installed,
  archlinux.org's mirror list generator. Fedora drops dnf's cached mirror
  choice and openSUSE forces a refresh. apt mirrors are left to the user.

### Fixed

- **`packall ls --installed` and `ls --system` listed nothing** — the AppImage
  points `LD_LIBRARY_PATH`, `PATH` and the GTK/GIO module paths at its bundled
  libraries, and every command Packall started inherited them. pacman, yay and
  flatpak then loaded the wrong libraries and crashed ("symbol lookup error"),
  so the package scan came back empty. That also left `search`, `info` and
  `scan` blind to installed packages, and could break installs, updates and
  removals started from the desktop app. Commands now run with the user's own
  environment, with the AppImage's entries taken out.

### Changed

- **`packall --help` is up to date** — it lists `version`, the `uninstall`,
  `up` and `--gui` aliases and `ls [category]`, says that `--installed` and
  `--available` filter the catalogue (use `--system` for every package), and
  points to `packall-tui` for the terminal app.

## 0.5.2

### Changed

- **Self-update is a flag now** — `packall --update` and `packall-tui --update`
  (add `--check` to only check) replace the `self-update` subcommand.
- **Repository renamed to `nishu-murmu/packall-app`** — self-update, links and
  the Go module path (`go install github.com/nishu-murmu/packall-app/cmd/packall@latest`)
  follow it. The website moved to https://packall.pages.dev.

### Fixed

- **Self-update could not find new releases** — it still asked GitHub for the
  old repository name. Installs of 0.5.1 and older need one re-run of the
  install command to pick up this fix.

## 0.5.1

### Fixed

- **TUI hung at a hidden sudo prompt on AUR installs** — `yay` and `paru` call
  sudo themselves once the build is done, but because their commands never
  say `sudo`, Packall did not ask for the password before starting. sudo then
  tried to prompt underneath the UI, where nothing could be typed, and the
  batch stalled. AUR helpers and `makepkg` now count as needing root, so the
  password is asked for up front.
- **A lost sudo credential hangs a batch no more** — while a privileged batch
  runs, every `sudo` it calls is non-interactive (`sudo -n`). If the cached
  password has expired, the command fails at once with "a password is
  required" instead of waiting at a prompt nobody can see.
- **The first `ctrl+c` now stops a stuck sudo** — a process paused while
  trying to prompt ignored SIGTERM until it was resumed, so only the force-stop
  could end it. Cancel now resumes the process group (SIGCONT) along with
  SIGTERM, and stops waiting on output held open by a process that left the
  group.

## 0.5.0

### Added

- **dnf and zypper in Repositories (TUI)** — the Repositories view now also
  searches Fedora, RHEL, Rocky and Alma (dnf) and openSUSE (zypper). dnf is
  read through `dnf repoquery --cacheonly`, because Fedora's metadata is
  zchunk; zypper's cached rpm-md files are read directly (gzip, zstd, xz).
- **`install.sh --update`** — updates every Packall app already installed
  (GUI, TUI or both) in place, whatever its version. Builds older than 0.4.0
  have no `self-update`, so this is how they catch up.

### Fixed

- **TUI stuck on "cancelling…"** — a cancelled command that ignored SIGTERM (or
  ran under sudo) kept the batch alive forever, and nothing could quit the TUI.
  Cancelled commands are now SIGKILLed after 3 seconds; in the TUI a second
  `ctrl+c` force-stops at once, a third quits, and `q` quits a cancelled batch.
  Quitting never leaves a package manager running behind.
- **TUI help named the wrong command** — help and error messages said
  `packall …` even when the binary is `packall-tui`; they now use the name it
  was run as, so suggested commands like `self-update` work as typed.

### Changed

- The README is shorter and focused on installing, updating and shortcuts.

## 0.4.1

### Changed

- **New app icon** — the desktop app's icon (window, taskbar, app menu and
  the .deb, .rpm and AppImage) and its favicon now use the ▚ logo from the
  website header, replacing the old download-arrow icon.

## 0.4.0

### Added

- **Repositories and Updates in the desktop app** — the GUI gets both views.
  Repositories (`2`) searches pacman's sync databases and apt's package lists
  (read from disk in Rust) plus the AUR, and installs results with one click.
  Updates (`5`) lists every outdated package as `installed → newer`, with a
  per-row Update button, *Update selected*, and *Update all* (`U`, confirmed
  first). The sidebar shows the update count, System Packages marks outdated
  rows and gains an *Outdated* filter, and installed catalogue apps with an
  update show an amber arrow.
- **Self-update** — `packall self-update` (desktop) and `packall-tui self-update`
  (terminal) install the latest release in place; `--check` only checks. The
  desktop app checks on launch and offers an Update button (also in About); the
  TUI shows a header note when a new version is out and updates with `P`.
- **Updates view (TUI)** — press `5` to see every installed package with a
  newer version waiting, as `installed → newer`, across pacman, the AUR, apt,
  dnf, zypper, Flatpak, Snap and Homebrew. Select packages and press `u`, or
  press `U` twice to upgrade everything (one full upgrade per manager). The
  tab shows the count, the Installed view marks outdated rows with `↑`, and
  `r` re-checks. Pacman packages only update through the full upgrade, since
  Arch does not support partial upgrades.
- **Repositories view (TUI)** — press `2` to search every package the host's
  repositories offer, not just the curated catalogue: pacman's sync
  databases, apt's package lists, and the AUR (searched online when `yay` or
  `paru` is installed). Results queue and install through the same batch
  runner as catalogue apps. Indexes are read straight from disk in pure Go,
  so no libalpm or libapt-pkg is linked.
- **View tabs (TUI)** — the header now lists Catalogue, Repositories,
  Installed and Managers with the key that opens each, and how many packages
  the repositories hold.
- **`tab` widens a search (TUI)** — moves the current query between the
  catalogue and the repositories, even while typing. A catalogue search shows
  how many repository matches it has in the footer, and an empty catalogue
  result points at them.
- **Repositories intro screen (TUI)** — the empty view explains what is
  searched, lists package counts per manager, and says whether the AUR is
  included or what to install to include it.

### Changed

- Release builds stamp the tag's version into the desktop app
  (`scripts/set-version.mjs`); before this, 0.2.x and 0.3.0 binaries reported 0.1.0.
- Package names from the repositories and the AUR are rejected if a shell
  would interpret them, since they end up in command lines.

## 0.3.0

### Added

- **Script install method** — a new `script` install method for apps that
  provide official vendor installers (e.g. shell-based install scripts),
  expanding how catalogue entries can be installed.
- **New catalogue entries** — added install paths for Helium, Zellij and
  Mullvad with per-distro package names and guard coverage.
- **Per-distro package names** — rebuilt catalogue install options with real,
  verified package names for each distribution, so the CLI and TUI resolve
  the correct package on every supported distro.

### Fixed

- **TUI install screen top border missing** — the jobs view was overflowing
  its pane because the log viewport claimed nearly the entire pane height;
  fixed the layout to properly split space between the header, job list and
  log sections.
- **Flatpak IDs** — corrected Flatpak application IDs after thorough
  verification against the Flathub app list; removed entries with invalid
  IDs.
- **Snap IDs** — verified and fixed Snap package identifiers.
- **Arch / AUR package names** — corrected package names verified against
  the official Arch repos and the AUR.
- **Package manager switching** — fixed the software drawer not switching
  the install method when the user picks a different package manager.
- **Default method picker** — the drawer's method picker now defaults to
  the installer's own recommended choice instead of the first option.

### Changed

- **Consolidated CI workflow** — merged the separate test, build, TUI and
  checksums workflows into a single build job; removed the old `ci.yml`.
- **Simplified release body** — replaced the vague download table with
  direct install-script commands so users can copy-paste from the release
  page.
- **Removed packaging folder** — dropped the now-unused packaging directory
  and simplified the release workflow.

## 0.2.0

### Added

- **Auto-bootstrap missing package managers** — when selected apps require a
  tool that is not installed (Flatpak, Snap, or an AUR helper like yay/paru),
  the system detects the gap and offers to install it before proceeding.
- **AUR helper bootstrapping** — full support for installing yay or paru from
  source via `git clone` + `makepkg`, since AUR helpers cannot be installed
  through pacman directly.
- **Augmented context resolution** — entries that depend on a bootstrapped tool
  are resolved against a context that assumes the tool will be available after
  its bootstrap job, preventing them from being incorrectly marked as skipped.
- **Post-bootstrap host refresh** — after a bootstrap batch completes, distro
  detection is re-run so the newly installed tool is picked up immediately.
- **AUR prompt in Tauri desktop app** — the install dialog now shows an
  AUR-specific message when an AUR helper needs to be set up.
- **TUI release binary** — the release workflow now builds a standalone Go
  binary (`packall-linux-amd64.tar.gz`) and attaches it to every GitHub
  release alongside the GUI packages.
- **Symbol lookup error handling** — detects dynamic linker errors and shows
  a friendly suggestion to install the missing library.
- **Logo** — added the Packall logo to the README.

### Changed

- `NewBatch` now prepends bootstrap jobs and uses an augmented manager list
  when planning installs that need a missing tool.
- The TUI detail view shows a more descriptive hint for AUR entries
  ("install an AUR helper (yay or paru)").
- TypeScript `missingUniversalFor` now returns `"aur"` alongside `"flatpak"`
  and `"snap"`.
- Simplified the README to focus on the `install.sh` one-liner and essential
  information.
- Split install docs into separate GUI and TUI sections.

## 0.1.0

First public release.

- Keyboard-driven software directory with 215 curated apps in 14 categories
- One-click install, update and remove in the background, with progress, per-app status and cancel
- Distro detection (Debian/Ubuntu, Fedora/RHEL, Arch, openSUSE) and a distro filter
- In-app password prompt for administrator rights; Flatpak installs per user
- Command-line interface: `packall list | search | info | install | update | remove`
- Packages: `.deb`, `.rpm`, AppImage, AUR (`packall-bin`)
