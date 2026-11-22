package repo

import (
	"compress/bzip2"
	"compress/gzip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// Default locations of the rpm-md metadata dnf and zypper keep on disk.
var (
	// DnfCacheDirs covers dnf 4 (Fedora ≤ 40, RHEL, Rocky, Alma) and dnf 5
	// (Fedora 41+), which moved its cache.
	DnfCacheDirs = []string{"/var/cache/libdnf5", "/var/cache/dnf"}
	// ZypperRawDir is where zypper keeps each repository's downloaded metadata.
	ZypperRawDir = "/var/cache/zypp/raw"
)

// LoadDnf lists every package dnf's enabled repositories offer.
//
// Fedora ships its main repositories' metadata as zchunk (.zck), a chunked
// format with a shared zstd dictionary that nothing in Go reads, so the index
// comes from dnf itself: `dnf repoquery --cacheonly` reads the cache dnf has
// already built, needs no root, never touches the network, and takes well under
// a second on Fedora's ~74k packages. If dnf is missing or fails, the cached
// primary.xml files are read directly, which covers RHEL-family mirrors.
func LoadDnf(cacheDirs []string) ([]Pkg, error) {
	if pkgs, err := dnfRepoquery(); err == nil && len(pkgs) > 0 {
		return pkgs, nil
	}
	return loadDnfFiles(cacheDirs)
}

// dnfQueryFormat uses real tabs and newline: dnf 5 does not expand "\t".
// %{repoid} is the one repository tag dnf 4 and dnf 5 both understand.
const dnfQueryFormat = "%{name}\t%{evr}\t%{repoid}\t%{summary}\n"

// dnfCommand is a variable so tests can substitute a fake dnf.
var dnfCommand = func(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "dnf", "repoquery", "--cacheonly", "--available",
		"--quiet", "--queryformat", dnfQueryFormat)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd
}

func dnfRepoquery() ([]Pkg, error) {
	if _, err := exec.LookPath("dnf"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := dnfCommand(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("repo: dnf repoquery: %w", err)
	}
	return parseRepoquery(out), nil
}

// parseRepoquery reads name, evr, repo and summary per line. dnf 4 lists every
// build a repository carries, so only the newest of each name is kept.
func parseRepoquery(out []byte) []Pkg {
	index := map[string]int{}
	var pkgs []Pkg
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) < 4 || f[0] == "" {
			continue
		}
		p := Pkg{Manager: "dnf", Name: f[0], Version: f[1], Repo: f[2], Summary: strings.TrimSpace(f[3])}
		if i, ok := index[p.Name]; ok {
			if rpmVerCmp(p.Version, pkgs[i].Version) > 0 {
				pkgs[i] = p
			}
			continue
		}
		index[p.Name] = len(pkgs)
		pkgs = append(pkgs, p)
	}
	return pkgs
}

// loadDnfFiles reads the primary metadata dnf has cached for every enabled
// repository: <cache>/<repoid>-<hash>/repodata/<hash>-primary.xml.<ext>.
// zchunk files are skipped; see LoadDnf.
func loadDnfFiles(cacheDirs []string) ([]Pkg, error) {
	var files []string
	for _, dir := range cacheDirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "*", "repodata", "*primary.xml*"))
		files = append(files, matches...)
	}
	return loadRpmMD("dnf", files, dnfRepoName)
}

// LoadZypper reads the primary metadata zypper has cached for every repository:
// <raw>/<alias>/repodata/<hash>-primary.xml.<ext>, written by `zypper refresh`.
func LoadZypper(rawDir string) ([]Pkg, error) {
	files, _ := filepath.Glob(filepath.Join(rawDir, "*", "repodata", "*primary.xml*"))
	return loadRpmMD("zypper", files, zypperRepoName)
}

// dnfCacheSuffix is the "-<hash>" dnf appends to a repo id to name its cache
// directory: fedora-2d95c80a1fa0a67d becomes fedora.
var dnfCacheSuffix = regexp.MustCompile(`-[0-9a-f]{16}$`)

func dnfRepoName(primary string) string {
	dir := filepath.Base(filepath.Dir(filepath.Dir(primary)))
	return dnfCacheSuffix.ReplaceAllString(dir, "")
}

func zypperRepoName(primary string) string {
	return filepath.Base(filepath.Dir(filepath.Dir(primary)))
}

// loadRpmMD reads every primary file and keeps one row per package name, with
// the newest version any repository offers (updates beats the release repo).
func loadRpmMD(manager string, files []string, repoName func(string) string) ([]Pkg, error) {
	if len(files) == 0 {
		return nil, nil
	}

	index := map[string]int{}
	var out []Pkg
	var firstErr error
	for _, f := range files {
		// A half-downloaded or superseded file (dnf leaves *.tmp around)
		// is not metadata.
		if !isPrimaryFile(f) {
			continue
		}
		pkgs, err := readPrimary(f, manager, repoName(f))
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("repo: %s: %w", f, err)
			}
			continue
		}
		for _, p := range pkgs {
			if i, ok := index[p.Name]; ok {
				if rpmVerCmp(p.Version, out[i].Version) > 0 {
					out[i] = p
				}
				continue
			}
			index[p.Name] = len(out)
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, firstErr
	}
	return out, nil
}

func isPrimaryFile(path string) bool {
	base := filepath.Base(path)
	for _, ext := range []string{".xml", ".xml.gz", ".xml.zst", ".xml.xz", ".xml.bz2"} {
		if strings.HasSuffix(base, "primary"+ext) {
			return true
		}
	}
	return false
}

func readPrimary(path, manager, repoName string) ([]Pkg, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r, closeFn, err := decompressByName(path, f)
	if err != nil {
		return nil, err
	}
	defer closeFn()
	return parsePrimary(r, manager, repoName)
}

// decompressByName picks the decoder from the file name, which is how createrepo
// names them.
func decompressByName(path string, f io.Reader) (io.Reader, func(), error) {
	noop := func() {}
	switch {
	case strings.HasSuffix(path, ".gz"):
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, noop, err
		}
		return gz, func() { gz.Close() }, nil
	case strings.HasSuffix(path, ".zst"):
		zr, err := zstd.NewReader(f)
		if err != nil {
			return nil, noop, err
		}
		return zr, zr.Close, nil
	case strings.HasSuffix(path, ".xz"):
		xr, err := xz.NewReader(f)
		if err != nil {
			return nil, noop, err
		}
		return xr, noop, nil
	case strings.HasSuffix(path, ".bz2"):
		return bzip2.NewReader(f), noop, nil
	default:
		return f, noop, nil
	}
}

// primaryPackage is the part of one <package> element a search needs.
type primaryPackage struct {
	Type    string `xml:"type,attr"`
	Name    string `xml:"name"`
	Arch    string `xml:"arch"`
	Summary string `xml:"summary"`
	Version struct {
		Epoch string `xml:"epoch,attr"`
		Ver   string `xml:"ver,attr"`
		Rel   string `xml:"rel,attr"`
	} `xml:"version"`
}

// parsePrimary streams an rpm-md primary.xml. The files run to hundreds of
// megabytes uncompressed on Fedora, so they are decoded one <package> at a time
// rather than unmarshalled whole.
func parsePrimary(r io.Reader, manager, repoName string) ([]Pkg, error) {
	dec := xml.NewDecoder(r)
	var out []Pkg
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "package" {
			continue
		}
		var p primaryPackage
		if err := dec.DecodeElement(&p, &start); err != nil {
			return out, err
		}
		// Source packages cannot be installed with dnf install / zypper in.
		if (p.Type != "" && p.Type != "rpm") || p.Arch == "src" || p.Arch == "nosrc" || p.Name == "" {
			continue
		}
		version := p.Version.Ver
		if p.Version.Rel != "" {
			version += "-" + p.Version.Rel
		}
		if p.Version.Epoch != "" && p.Version.Epoch != "0" {
			version = p.Version.Epoch + ":" + version
		}
		out = append(out, Pkg{
			Manager: manager,
			Name:    p.Name,
			Version: version,
			Summary: strings.TrimSpace(p.Summary),
			Repo:    repoName,
		})
	}
}

// rpmVerCmp compares two "[epoch:]version-release" strings the way rpm does,
// closely enough to pick the newer of two builds: epochs first, then runs of
// digits compared numerically and runs of letters lexically, with a ~ sorting
// before anything (pre-releases).
func rpmVerCmp(a, b string) int {
	ea, ra := splitEpoch(a)
	eb, rb := splitEpoch(b)
	if c := cmpSegments(ea, eb); c != 0 {
		return c
	}
	// Version and release are compared separately, as rpm does: joined,
	// "1.0a-1" would lose to "1.0-1" (letters against the release's digits).
	va, rela := splitRelease(ra)
	vb, relb := splitRelease(rb)
	if c := cmpSegments(va, vb); c != 0 {
		return c
	}
	return cmpSegments(rela, relb)
}

func splitRelease(v string) (string, string) {
	if i := strings.LastIndexByte(v, '-'); i >= 0 {
		return v[:i], v[i+1:]
	}
	return v, ""
}

func splitEpoch(v string) (string, string) {
	if e, rest, ok := strings.Cut(v, ":"); ok {
		return e, rest
	}
	return "0", v
}

func cmpSegments(a, b string) int {
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	isAlnum := func(c byte) bool { return isDigit(c) || (c|0x20 >= 'a' && c|0x20 <= 'z') }
	for {
		// Skip separators, but not the tilde.
		for len(a) > 0 && !isAlnum(a[0]) && a[0] != '~' {
			a = a[1:]
		}
		for len(b) > 0 && !isAlnum(b[0]) && b[0] != '~' {
			b = b[1:]
		}
		if len(a) > 0 && a[0] == '~' || len(b) > 0 && b[0] == '~' {
			switch {
			case len(a) == 0 || a[0] != '~':
				return 1
			case len(b) == 0 || b[0] != '~':
				return -1
			}
			a, b = a[1:], b[1:]
			continue
		}
		if len(a) == 0 || len(b) == 0 {
			switch {
			case len(a) > 0:
				return 1
			case len(b) > 0:
				return -1
			}
			return 0
		}

		digits := isDigit(a[0])
		take := func(s string) (string, string) {
			i := 0
			for i < len(s) && isAlnum(s[i]) && isDigit(s[i]) == digits {
				i++
			}
			return s[:i], s[i:]
		}
		var sa, sb string
		sa, a = take(a)
		sb, b = take(b)
		if sb == "" {
			// A number beats letters.
			if digits {
				return 1
			}
			return -1
		}
		if digits {
			sa, sb = strings.TrimLeft(sa, "0"), strings.TrimLeft(sb, "0")
			if len(sa) != len(sb) {
				if len(sa) > len(sb) {
					return 1
				}
				return -1
			}
		}
		if c := strings.Compare(sa, sb); c != 0 {
			return c
		}
	}
}
