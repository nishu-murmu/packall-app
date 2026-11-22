package repo

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

func primaryXML(pkgs ...string) string {
	out := `<?xml version="1.0" encoding="UTF-8"?>
<metadata xmlns="http://linux.duke.edu/metadata/common" xmlns:rpm="http://linux.duke.edu/metadata/rpm" packages="2">
`
	for _, p := range pkgs {
		out += p
	}
	return out + "</metadata>\n"
}

func rpmPkg(name, arch, epoch, ver, rel, summary string) string {
	return `<package type="rpm">
  <name>` + name + `</name>
  <arch>` + arch + `</arch>
  <version epoch="` + epoch + `" ver="` + ver + `" rel="` + rel + `"/>
  <checksum type="sha256" pkgid="YES">abc</checksum>
  <summary>` + summary + `</summary>
  <description>long text</description>
  <format><rpm:license>MIT</rpm:license><rpm:provides><rpm:entry name="` + name + `"/></rpm:provides></format>
</package>
`
}

func writeCompressed(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	switch filepath.Ext(path) {
	case ".gz":
		w := gzip.NewWriter(&buf)
		w.Write([]byte(content))
		w.Close()
	case ".zst":
		w, _ := zstd.NewWriter(&buf)
		w.Write([]byte(content))
		w.Close()
	case ".xz":
		w, _ := xz.NewWriter(&buf)
		w.Write([]byte(content))
		w.Close()
	default:
		buf.WriteString(content)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDnfReadsEveryRepoAndKeepsTheNewest(t *testing.T) {
	root := t.TempDir()
	// dnf 5 layout, zstd, as on Fedora 41+.
	writeCompressed(t, filepath.Join(root, "libdnf5", "fedora-2d95c80a1fa0a67d", "repodata", "aa-primary.xml.zst"),
		primaryXML(
			rpmPkg("neovim", "x86_64", "0", "0.10.1", "1.fc41", "Vim-fork focused on extensibility"),
			rpmPkg("neovim", "src", "0", "0.10.1", "1.fc41", "source package"),
			rpmPkg("htop", "x86_64", "0", "3.3.0", "2.fc41", "Interactive process viewer"),
		))
	// The updates repo carries a newer neovim; it must win.
	writeCompressed(t, filepath.Join(root, "libdnf5", "updates-0123456789abcdef", "repodata", "bb-primary.xml.gz"),
		primaryXML(rpmPkg("neovim", "x86_64", "0", "0.10.4", "1.fc41", "Vim-fork focused on extensibility")))
	// dnf 4 layout, xz, as on some RHEL-family mirrors.
	writeCompressed(t, filepath.Join(root, "dnf", "epel-fedcba9876543210", "repodata", "cc-primary.xml.xz"),
		primaryXML(rpmPkg("btop", "x86_64", "1", "1.3.0", "1.el9", "Resource monitor")))
	// Leftovers that are not metadata.
	writeCompressed(t, filepath.Join(root, "libdnf5", "fedora-2d95c80a1fa0a67d", "repodata", "aa-filelists.xml.zst"), "junk")
	writeCompressed(t, filepath.Join(root, "libdnf5", "fedora-2d95c80a1fa0a67d", "repodata", "dd-primary.xml.zst.tmp"), "junk")

	pkgs, err := loadDnfFiles([]string{filepath.Join(root, "libdnf5"), filepath.Join(root, "dnf")})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Pkg{}
	for _, p := range pkgs {
		got[p.Name] = p
	}
	if len(got) != 3 || len(pkgs) != 3 {
		t.Fatalf("got %d packages %v, want neovim, htop, btop once each", len(pkgs), pkgs)
	}
	if nv := got["neovim"]; nv.Version != "0.10.4-1.fc41" || nv.Repo != "updates" || nv.Manager != "dnf" {
		t.Errorf("neovim = %+v, want 0.10.4-1.fc41 from updates", nv)
	}
	if h := got["htop"]; h.Repo != "fedora" || h.Summary != "Interactive process viewer" {
		t.Errorf("htop = %+v", h)
	}
	if b := got["btop"]; b.Version != "1:1.3.0-1.el9" || b.Repo != "epel" {
		t.Errorf("btop = %+v, want the epoch kept", b)
	}
}

func TestLoadZypperReadsRawRepodata(t *testing.T) {
	root := t.TempDir()
	writeCompressed(t, filepath.Join(root, "repo-oss", "repodata", "ee-primary.xml.zst"),
		primaryXML(
			rpmPkg("fish", "x86_64", "0", "3.7.1", "1.1", "The friendly interactive shell"),
			rpmPkg("fonts-config", "noarch", "0", "20230724", "1.1", "Font configuration"),
		))
	writeCompressed(t, filepath.Join(root, "repo-update", "repodata", "ff-primary.xml.gz"),
		primaryXML(rpmPkg("fish", "x86_64", "0", "3.7.1", "2.1", "The friendly interactive shell")))

	pkgs, err := LoadZypper(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 2 {
		t.Fatalf("got %v", pkgs)
	}
	for _, p := range pkgs {
		if p.Manager != "zypper" {
			t.Errorf("%s manager = %q", p.Name, p.Manager)
		}
		if p.Name == "fish" && (p.Version != "3.7.1-2.1" || p.Repo != "repo-update") {
			t.Errorf("fish = %+v, want the update", p)
		}
	}
}

func TestLoadRpmMDWithNoCacheIsEmptyNotAnError(t *testing.T) {
	pkgs, err := loadDnfFiles([]string{filepath.Join(t.TempDir(), "missing")})
	if err != nil || len(pkgs) != 0 {
		t.Fatalf("= %v, %v", pkgs, err)
	}
	pkgs, err = LoadZypper(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(pkgs) != 0 {
		t.Fatalf("= %v, %v", pkgs, err)
	}
}

func TestLoadRpmMDReportsACorruptFileOnlyWhenNothingLoads(t *testing.T) {
	root := t.TempDir()
	writeCompressed(t, filepath.Join(root, "bad", "repodata", "x-primary.xml.gz"), "")
	os.WriteFile(filepath.Join(root, "bad", "repodata", "x-primary.xml.gz"), []byte("not gzip"), 0o644)
	if _, err := LoadZypper(root); err == nil {
		t.Fatal("a corrupt only file should be an error")
	}

	writeCompressed(t, filepath.Join(root, "good", "repodata", "y-primary.xml"),
		primaryXML(rpmPkg("git", "x86_64", "0", "2.47.0", "1", "Fast VCS")))
	pkgs, err := LoadZypper(root)
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("one good repo should still load: %v, %v", pkgs, err)
	}
}

func TestRpmVerCmp(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0-1", "1.0-1", 0},
		{"1.10-1", "1.9-1", 1},
		{"0.10.4-1.fc41", "0.10.1-1.fc41", 1},
		{"3.7.1-2.1", "3.7.1-1.1", 1},
		{"1:1.0-1", "2.0-1", 1},
		{"1.0~rc1-1", "1.0-1", -1},
		{"1.0a-1", "1.0-1", 1},
		{"1.0-1", "1.0.1-1", -1},
		{"2.0-01", "2.0-1", 0},
	}
	for _, c := range cases {
		if got := rpmVerCmp(c.a, c.b); got != c.want {
			t.Errorf("rpmVerCmp(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := rpmVerCmp(c.b, c.a); got != -c.want {
			t.Errorf("rpmVerCmp(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
}

func TestParseRepoqueryKeepsTheNewestBuildOfEachName(t *testing.T) {
	// dnf 4 output: every build listed, and a blank line after each.
	out := "vim-enhanced\t2:8.2.2637-26.el9_8.10\tappstream\tA version of the VIM editor\n\n" +
		"vim-enhanced\t2:8.2.2637-26.el9_8.23\tappstream\tA version of the VIM editor\n\n" +
		"vim-enhanced\t2:8.2.2637-26.el9_8.5\tappstream\tA version of the VIM editor\n\n" +
		"htop\t3.5.3-1.fc45\tfedora\tInteractive process viewer\n" +
		"garbage line without tabs\n"
	pkgs := parseRepoquery([]byte(out))
	if len(pkgs) != 2 {
		t.Fatalf("got %v", pkgs)
	}
	if v := pkgs[0]; v.Name != "vim-enhanced" || v.Version != "2:8.2.2637-26.el9_8.23" || v.Manager != "dnf" || v.Repo != "appstream" {
		t.Errorf("vim = %+v, want the .23 build", v)
	}
	if h := pkgs[1]; h.Summary != "Interactive process viewer" {
		t.Errorf("htop = %+v", h)
	}
}

func TestDnfQueryFormatUsesRealTabs(t *testing.T) {
	// dnf 5 prints a backslash-t literally, which would break parsing.
	if !strings.Contains(dnfQueryFormat, "\t") || strings.Contains(dnfQueryFormat, `\t`) {
		t.Fatalf("format %q must contain real tab characters", dnfQueryFormat)
	}
}
