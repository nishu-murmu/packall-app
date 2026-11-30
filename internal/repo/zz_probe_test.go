//go:build probe

package repo

import (
	"fmt"
	"testing"
	"time"
)

func TestProbe(t *testing.T) {
	start := time.Now()
	ix, err := Load()
	fmt.Printf("loaded %d packages in %v err=%v counts=%v\n", ix.Len(), time.Since(start).Round(time.Millisecond), err, ix.Counts())
	for _, q := range []string{"neovim", "htop", "fish", "vim-enhanced"} {
		hits, total := ix.Search(q, 1)
		if total == 0 {
			fmt.Printf("  %-13s -> no match\n", q)
			continue
		}
		h := hits[0]
		fmt.Printf("  %-13s -> %s %s [%s/%s] %q\n", q, h.Name, h.Version, h.Manager, h.Repo, h.Summary)
	}
}
