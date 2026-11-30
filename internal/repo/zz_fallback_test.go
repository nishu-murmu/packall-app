//go:build probe

package repo

import "testing"

func TestFallbackOnRealCaches(t *testing.T) {
	for _, dir := range []string{"/tmp/claude-1000/-home-nishu-Documents-packall/03c743d8-46f4-4522-ba11-558ba1a4ca13/scratchpad/caches/rocky/dnf", "/tmp/claude-1000/-home-nishu-Documents-packall/03c743d8-46f4-4522-ba11-558ba1a4ca13/scratchpad/caches/fedora/libdnf5"} {
		pkgs, err := loadDnfFiles([]string{dir})
		t.Logf("%s: %d packages, err=%v", dir[len("/tmp/claude-1000/-home-nishu-Documents-packall/03c743d8-46f4-4522-ba11-558ba1a4ca13/scratchpad/caches/"):], len(pkgs), err)
	}
}
