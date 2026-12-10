package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nishu-murmu/packall-app/catalog"
	"github.com/nishu-murmu/packall-app/internal/actions"
	"github.com/nishu-murmu/packall-app/internal/runner"
)

// MirrorFailures returns the failed jobs whose output says the package index
// is stale or a mirror is broken, and whose manager Packall can re-sync. These
// are the ones a "sync & retry" can fix.
func (b *Batch) MirrorFailures() []Job {
	var out []Job
	for _, j := range b.Jobs {
		if j.Status == runner.Failed && len(j.Command) > 0 &&
			actions.SyncCommands(j.Method) != nil && actions.MirrorFailure(j.Lines) {
			out = append(out, j)
		}
	}
	return out
}

// mirrorJob is the job that switches the host to working mirrors, or nil when
// Packall cannot do that on this family.
func mirrorJob(family actions.Family) *Job {
	cmds := actions.RefreshMirrors(family)
	if len(cmds) == 0 {
		return nil
	}
	return &Job{
		ID:      "mirrors",
		Label:   "Refresh mirrors",
		Command: cmds,
		Status:  runner.Queued,
		Percent: -1,
	}
}

// NewMirrorBatch plans a mirror refresh on its own, from the Managers view.
// It returns nil when the family has no automatic way to do it.
func NewMirrorBatch(family actions.Family) *Batch {
	job := mirrorJob(family)
	if job == nil {
		return nil
	}
	return &Batch{Action: actions.Update, Title: "Refresh mirrors", Active: -1, Started: time.Now(), Jobs: []Job{*job}}
}

// NewRetryBatch plans a second attempt at the jobs of prev that failed on a
// stale index or a broken mirror: optionally refresh the mirrors, sync each
// manager's index once, then run the failed jobs again as they were.
func NewRetryBatch(prev *Batch, family actions.Family, refreshMirrors bool) *Batch {
	failed := prev.MirrorFailures()
	if len(failed) == 0 {
		return nil
	}
	b := &Batch{Action: prev.Action, Title: "Retry " + string(prev.Action), Active: -1, Started: time.Now()}

	if refreshMirrors {
		if job := mirrorJob(family); job != nil {
			b.Jobs = append(b.Jobs, *job)
		}
	}

	// One sync per distinct set of commands: yay and pacman jobs share pacman's.
	seen := map[string]bool{}
	for _, j := range failed {
		cmds := actions.SyncCommands(j.Method)
		k := strings.Join(cmds, "\n")
		if seen[k] {
			continue
		}
		seen[k] = true
		b.Jobs = append(b.Jobs, Job{
			ID:      "sync:" + string(j.Method),
			Label:   "Sync " + syncLabel(j.Method) + " package databases",
			Method:  j.Method,
			Command: cmds,
			Status:  runner.Queued,
			Percent: -1,
		})
	}

	for _, j := range failed {
		// A failed sync from an earlier retry is redone by the sync above.
		if strings.HasPrefix(j.ID, "sync:") {
			continue
		}
		b.Jobs = append(b.Jobs, Job{
			ID:      j.ID,
			Label:   j.Label,
			Method:  j.Method,
			Command: j.Command,
			Status:  runner.Queued,
			Percent: -1,
		})
	}
	return b
}

func syncLabel(m catalog.Method) string {
	switch m {
	case catalog.AUR, catalog.Paru, catalog.Yay:
		return "pacman"
	default:
		return string(m)
	}
}

// retry starts a sync-and-retry of the finished batch's mirror failures.
func (m Model) retry(refreshMirrors bool) (tea.Model, tea.Cmd) {
	if m.batch == nil || !m.batch.Finished {
		return m, nil
	}
	if refreshMirrors && actions.RefreshMirrors(m.host.Family) == nil {
		m.flash, m.flashAt = "Packall cannot switch mirrors on "+string(m.host.Family)+" — r to sync & retry", time.Now()
		return m, nil
	}
	plan := NewRetryBatch(m.batch, m.host.Family, refreshMirrors)
	if plan == nil {
		return m, nil
	}
	view := m.returnTo
	m.pending, m.pendingPlan = plan.Action, plan
	m.batch = nil
	m.view = view
	return m.launch()
}

// refreshMirrors starts a standalone mirror refresh.
func (m Model) refreshMirrors() (tea.Model, tea.Cmd) {
	plan := NewMirrorBatch(m.host.Family)
	if plan == nil {
		m.flash, m.flashAt = "Packall cannot switch mirrors on "+string(m.host.Family)+" automatically", time.Now()
		return m, nil
	}
	m.pending, m.pendingPlan = plan.Action, plan
	return m.launch()
}
