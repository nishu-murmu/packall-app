package tui

import (
	"strings"
	"testing"

	"github.com/nishu-murmu/packall-app/catalog"
	"github.com/nishu-murmu/packall-app/internal/actions"
	"github.com/nishu-murmu/packall-app/internal/runner"
)

func failedBatch() *Batch {
	return &Batch{Action: actions.Install, Active: -1, Finished: true, Jobs: []Job{
		{ID: "blender", Label: "Blender", Method: catalog.Pacman, Status: runner.Failed,
			Command: []string{"sudo pacman -S --needed --noconfirm blender"},
			Lines:   []string{"error: failed retrieving file 'blender-5.3.0-1-x86_64.pkg.tar.zst' from mirror : The requested URL returned error: 404"}},
		{ID: "gimp", Label: "GIMP", Method: catalog.Yay, Status: runner.Failed,
			Command: []string{"yay -S --needed --noconfirm gimp-git"},
			Lines:   []string{"error: failed to commit transaction (failed to retrieve some files)"}},
		{ID: "typo", Label: "Typo", Method: catalog.Pacman, Status: runner.Failed,
			Command: []string{"sudo pacman -S --needed --noconfirm typo"},
			Lines:   []string{"error: target not found: typo"}},
		{ID: "vlc", Label: "VLC", Method: catalog.Pacman, Status: runner.Done,
			Command: []string{"sudo pacman -S --needed --noconfirm vlc"}},
	}}
}

func TestMirrorFailuresOnlyPicksDownloadFailures(t *testing.T) {
	got := failedBatch().MirrorFailures()
	if len(got) != 2 || got[0].ID != "blender" || got[1].ID != "gimp" {
		t.Fatalf("MirrorFailures = %+v, want blender and gimp", got)
	}
}

func TestNewRetryBatchSyncsOnceThenRetries(t *testing.T) {
	b := NewRetryBatch(failedBatch(), actions.Arch, false)
	var ids []string
	for _, j := range b.Jobs {
		ids = append(ids, j.ID)
		if j.Status != runner.Queued || len(j.Lines) != 0 {
			t.Errorf("%s should start fresh, got %q with %d lines", j.ID, j.Status, len(j.Lines))
		}
	}
	// pacman and yay share one sync.
	if strings.Join(ids, ",") != "sync:pacman,blender,gimp" {
		t.Fatalf("jobs = %v", ids)
	}
	if !strings.Contains(b.Jobs[0].Command[0], "pacman -Syu") {
		t.Errorf("sync = %q", b.Jobs[0].Command)
	}
	if b.Jobs[1].Command[0] != "sudo pacman -S --needed --noconfirm blender" {
		t.Errorf("retry changed the command: %q", b.Jobs[1].Command)
	}
	if !b.NeedsRoot() {
		t.Error("retry batch needs root")
	}
}

func TestNewRetryBatchRefreshesMirrorsFirst(t *testing.T) {
	b := NewRetryBatch(failedBatch(), actions.Arch, true)
	if b.Jobs[0].ID != "mirrors" || b.Jobs[1].ID != "sync:pacman" {
		t.Fatalf("want mirrors then sync first, got %s, %s", b.Jobs[0].ID, b.Jobs[1].ID)
	}
	// Without an automatic mirror switch the retry still syncs.
	d := NewRetryBatch(failedBatch(), actions.Debian, true)
	if d.Jobs[0].ID != "sync:pacman" {
		t.Fatalf("got %s first", d.Jobs[0].ID)
	}
}

func TestNewRetryBatchNilWithoutMirrorFailures(t *testing.T) {
	b := &Batch{Jobs: []Job{{ID: "x", Method: catalog.Pacman, Status: runner.Failed, Command: []string{"x"}, Lines: []string{"error: target not found: x"}}}}
	if NewRetryBatch(b, actions.Arch, false) != nil {
		t.Error("nothing to retry")
	}
	if NewMirrorBatch(actions.Debian) != nil || NewMirrorBatch(actions.Arch) == nil {
		t.Error("NewMirrorBatch availability is wrong")
	}
}
