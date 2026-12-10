package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/nishu-murmu/packall-app/catalog"
	"github.com/nishu-murmu/packall-app/internal/actions"
	"github.com/nishu-murmu/packall-app/internal/distro"
	"github.com/nishu-murmu/packall-app/internal/runner"
)

// Layout constants. Everything else is derived from the terminal size, so the
// UI works from an 80x24 ssh session up.
const (
	sidebarWidth = 24
	detailWidth  = 46
	minListWidth = 28
	headerHeight = 2
	footerHeight = 2
)

// contentHeight is the height available to the panes.
func (m Model) contentHeight() int {
	h := m.height - headerHeight - footerHeight
	if h < 3 {
		return 3
	}
	return h
}

// listHeight is how many rows a list pane can show, inside its border.
func (m Model) listHeight() int {
	return max(1, m.contentHeight()-2)
}

// jobListRoom returns how many rows the job list gets in the jobs view.
// The pane's inner height is shared between a 3-line header (title, progress
// bar, blank line), the job list, a gap line, and the log/summary section.
func (m Model) jobListRoom() int {
	inner := m.contentHeight() - 2
	room := inner - 3 - 1 - m.logHeight()
	return max(3, room)
}

// logHeight is the room the job log gets, under the job list.
func (m Model) logHeight() int {
	inner := m.contentHeight() - 2
	return max(3, inner/3)
}

// sidebarOn reports whether there is room for the sidebar as well as a list.
func (m Model) sidebarOn() bool {
	return m.showSidebar && m.view == viewCatalogue &&
		m.width >= sidebarWidth+minListWidth
}

// detailOn reports whether the detail pane fits beside the list.
func (m Model) detailOn() bool {
	if m.view != viewCatalogue {
		return false
	}
	used := 0
	if m.sidebarOn() {
		used = sidebarWidth
	}
	return m.width-used >= detailWidth+minListWidth
}

// View renders the whole screen.
func (m Model) View() string {
	if !m.ready {
		return "\n  starting Packall…\n"
	}

	var body string
	switch m.view {
	case viewJobs:
		body = m.viewJobs()
	case viewDetail:
		body = m.viewDetailFull()
	case viewManagers:
		body = m.viewManagers()
	case viewInstalled:
		body = m.viewInstalled()
	case viewRepos:
		body = m.viewRepos()
	case viewUpdates:
		body = m.viewUpdates()
	default:
		body = m.viewCatalogue()
	}

	screen := lipgloss.JoinVertical(lipgloss.Left, m.viewHeader(), body, m.viewFooter())

	if m.showHelp {
		return m.centre(m.viewHelp())
	}
	return screen
}

// ------------------------------------------------------------------- chrome

func (m Model) viewHeader() string {
	left := m.styles.Title.Render("Packall")

	host := "detecting…"
	if m.host.Name != "" {
		host = m.host.Name
		if m.host.Preferred != "" {
			host += " · " + distro.Label(m.host.Preferred)
		}
	}
	right := m.styles.Host.Render(host)
	if badge := m.selfBadge(); badge != "" {
		right = badge + "  " + right
	}

	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right + "\n" + m.viewTabs()
}

// viewTabs names the views and the number that opens each. Without it the
// Repositories view is only findable through `?`, and it is the one most
// people would not guess exists.
func (m Model) viewTabs() string {
	active := m.view
	if active == viewDetail {
		active = viewCatalogue
	}

	type tab struct {
		key   string
		name  string
		short string
		extra string
		// alert draws extra in the update colour: it is something to act on.
		alert bool
		view  view
	}
	repos := ""
	switch {
	case m.repos.loading:
		repos = "…"
	case m.repos.index.Len() > 0:
		repos = compact(m.repos.index.Len())
	}
	updates, alert := "…", false
	if m.updates.checked {
		updates, alert = fmt.Sprint(len(m.updates.list)), len(m.updates.list) > 0
	}
	tabs := []tab{
		{"1", "Catalogue", "Apps", fmt.Sprint(len(catalog.All())), false, viewCatalogue},
		{"2", "Repositories", "Repos", repos, false, viewRepos},
		{"3", "Installed", "Installed", "", false, viewInstalled},
		{"4", "Managers", "Managers", "", false, viewManagers},
		{"5", "Updates", "Updates", updates, alert, viewUpdates},
	}

	// Widest first; drop the counts, then shorten the names, to fit.
	render := func(counts, short bool) string {
		parts := make([]string, 0, len(tabs))
		for _, t := range tabs {
			name := t.name
			if short {
				name = t.short
			}
			style := m.styles.Subtitle
			if t.view == active {
				style = m.styles.ItemSelected.Underline(true)
			}
			part := m.styles.Key.Render(t.key) + " " + style.Render(name)
			switch {
			case t.alert:
				// Kept even when the other counts are dropped for room: it is
				// the one number that asks for something.
				part += " " + m.styles.Update.Render("↑"+t.extra)
			case counts && t.extra != "":
				part += " " + m.styles.Count.Render(t.extra)
			}
			parts = append(parts, part)
		}
		return strings.Join(parts, "   ")
	}
	for _, opt := range [][2]bool{{true, false}, {false, false}, {false, true}} {
		if line := render(opt[0], opt[1]); lipgloss.Width(line) <= m.width {
			return line
		}
	}
	return ""
}

func (m Model) viewFooter() string {
	// A flash message replaces the hints while it is up; it is more urgent.
	if m.flash != "" {
		return "\n" + m.styles.Prompt.Render("› "+m.flash)
	}

	var left string
	switch {
	case m.searching:
		left = m.search.View()
	case len(m.queue) > 0:
		left = m.styles.ItemQueued.Render(fmt.Sprintf("%d queued", len(m.queue)))
	case len(m.pkgQueue) > 0:
		left = m.styles.ItemQueued.Render(fmt.Sprintf("%d selected", len(m.pkgQueue)))
	case len(m.updates.queue) > 0:
		hint := "u to update them"
		if m.view != viewUpdates {
			hint = "5 to see them"
		}
		left = m.styles.ItemQueued.Render(fmt.Sprintf("%d updates selected — %s", len(m.updates.queue), hint))
	case len(m.repos.queue) > 0:
		left = m.styles.ItemQueued.Render(fmt.Sprintf("%d queued from the repositories", len(m.repos.queue)))
	case m.scanning:
		left = m.styles.Subtitle.Render("scanning installed packages…")
	}

	// A catalogue search also says how much more the repositories hold, so the
	// wider search is offered at the moment it is useful.
	if hint := m.scopeHint(); hint != "" {
		if left != "" {
			left += "  "
		}
		left += hint
	}

	hints := m.help.ShortHelpView(m.keys.ShortHelp())
	if left == "" {
		return "\n" + hints
	}
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(hints)
	if gap < 2 {
		return "\n" + left
	}
	return "\n" + left + strings.Repeat(" ", gap) + hints
}

// scopeHint points a catalogue search at the repositories when they match too.
func (m Model) scopeHint() string {
	if m.view != viewCatalogue || m.repoQuery() == "" || m.repos.total == 0 {
		return ""
	}
	return m.styles.Key.Render("tab") + m.styles.Subtitle.Render(
		fmt.Sprintf(" → %s in your repositories", plural(m.repos.total, "match", "matches")))
}

// ---------------------------------------------------------------- catalogue

func (m Model) viewCatalogue() string {
	h := m.contentHeight()

	var panes []string
	remaining := m.width

	if m.sidebarOn() {
		panes = append(panes, m.pane(m.viewSidebar(), sidebarWidth, h, m.focus == paneSidebar))
		remaining -= sidebarWidth
	}

	detail := ""
	if m.detailOn() {
		detail = m.pane(m.viewDetailPane(), detailWidth, h, false)
		remaining -= detailWidth
	}

	panes = append(panes, m.pane(m.viewList(remaining-4), remaining, h, m.focus == paneList))
	if detail != "" {
		panes = append(panes, detail)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, panes...)
}

// pane frames content at a fixed size, highlighting the focused one.
func (m Model) pane(content string, width, height int, focused bool) string {
	style := m.styles.Pane
	if focused {
		style = m.styles.PaneActive
	}
	// The border takes 2 columns and 2 rows, the padding another 2 columns.
	return style.Width(max(1, width-2)).Height(max(1, height-2)).Render(content)
}

func (m Model) viewSidebar() string {
	rows := make([]string, 0, len(m.categories)+1)

	label := func(i int, name string, n int) string {
		text := name
		count := m.styles.Count.Render(fmt.Sprintf("%3d", n))
		pad := sidebarWidth - 6 - lipgloss.Width(text) - 3
		if pad < 1 {
			pad = 1
		}
		line := text + strings.Repeat(" ", pad) + count
		if i == m.catCursor {
			return m.styles.CategorySelected.Render("▸ " + line)
		}
		return m.styles.Category.Render("  " + line)
	}

	rows = append(rows, label(0, "All", len(catalog.All())))
	for i, c := range m.categories {
		rows = append(rows, label(i+1, c.Name, catalog.Count(c.ID)))
	}

	// Scroll the sidebar too; 14 categories plus All does not fit on 24 rows.
	height := m.listHeight()
	offset := scroll(0, m.catCursor, height, len(rows))
	if offset+height > len(rows) {
		height = len(rows) - offset
	}
	return strings.Join(rows[offset:offset+height], "\n")
}

// viewList renders the app list.
func (m Model) viewList(width int) string {
	if len(m.entries) == 0 {
		msg := "nothing matches " + quote(m.search.Value())
		if m.repos.index.Len() > 0 {
			msg += " in the catalogue"
			if m.repos.total > 0 {
				msg += fmt.Sprintf("\n\nbut your repositories have %s — tab to see them",
					plural(m.repos.total, "match", "matches"))
			} else {
				msg += fmt.Sprintf("\n\ntab to search all %s packages in your repositories",
					thousands(m.repos.index.Len()))
			}
		}
		return m.styles.Empty.Render(msg)
	}

	height := m.listHeight()
	end := min(m.offset+height, len(m.entries))
	ctx := m.host.Context(m.packages)

	rows := make([]string, 0, end-m.offset)
	for i := m.offset; i < end; i++ {
		rows = append(rows, m.listRow(m.entries[i], i == m.cursor, width, ctx))
	}
	return strings.Join(rows, "\n")
}

// listRow is one app: a queue marker, the name, its tagline, and how it would
// be installed here.
func (m Model) listRow(e *catalog.Entry, cursor bool, width int, ctx actions.Context) string {
	marker := "  "
	if m.queue[e.ID] {
		marker = m.styles.ItemQueued.Render("● ")
	}
	if cursor {
		marker = m.styles.ItemSelected.Render("▸ ")
	}
	if cursor && m.queue[e.ID] {
		marker = m.styles.ItemSelected.Render("▸") + m.styles.ItemQueued.Render("●")
	}

	// The right-hand badge says what this host would use, or why it cannot.
	badge := ""
	switch opt := actions.Pick(e, actions.Install, ctx); {
	case opt == nil:
		badge = m.styles.Skipped.Render("—")
	case actions.OptionInstalled(*opt, m.packages):
		badge = m.styles.Installed.Render("installed")
	default:
		badge = m.styles.Method.Render(string(opt.Method))
	}

	name := e.Name
	style := m.styles.Item
	if cursor {
		style = m.styles.ItemSelected
	}

	// name + tagline, truncated to fit, with the badge right-aligned.
	room := width - lipgloss.Width(marker) - lipgloss.Width(badge) - 2
	if room < 8 {
		return marker + style.Render(truncate(name, max(1, width-3)))
	}

	text := style.Render(name)
	if rest := room - lipgloss.Width(name) - 2; rest > 12 {
		text += "  " + m.styles.Subtitle.Render(truncate(e.Tagline, rest))
	}

	gap := width - lipgloss.Width(marker) - lipgloss.Width(text) - lipgloss.Width(badge)
	if gap < 1 {
		gap = 1
	}
	return marker + text + strings.Repeat(" ", gap) + badge
}

// ------------------------------------------------------------------- detail

// viewDetailPane is the side-by-side detail, kept short.
func (m Model) viewDetailPane() string {
	if len(m.entries) == 0 {
		return ""
	}
	return m.renderDetail(m.entries[m.cursor], detailWidth-4, false)
}

// viewDetailFull is the whole-screen detail reached with Enter.
func (m Model) viewDetailFull() string {
	e := m.detail
	if e == nil {
		return ""
	}
	return m.pane(m.renderDetail(e, m.width-6, true), m.width, m.contentHeight(), true)
}

// renderDetail describes one entry. verbose adds every install option, which is
// the point of the full-screen view.
func (m Model) renderDetail(e *catalog.Entry, width int, verbose bool) string {
	var b strings.Builder

	b.WriteString(m.styles.Name.Render(e.Name) + "\n")
	b.WriteString(m.styles.Tagline.Render(wrap(e.Tagline, width)) + "\n\n")

	field := func(label, value string) {
		if value == "" {
			return
		}
		b.WriteString(m.styles.Label.Render(label+"  ") +
			m.styles.Value.Render(value) + "\n")
	}
	field("license ", e.License)
	field("homepage", truncate(e.Homepage, width-10))

	if len(e.Tags) > 0 {
		b.WriteString(m.styles.Label.Render("tags     ") +
			m.styles.Tag.Render(strings.Join(e.Tags, " ")) + "\n")
	}

	if verbose {
		b.WriteString("\n" + m.styles.Value.Render(wrap(e.Description, width)) + "\n")
	}

	ctx := m.host.Context(m.packages)
	b.WriteString("\n" + m.styles.Label.Render("on this machine") + "\n")

	chosen := actions.Pick(e, actions.Install, ctx)
	if chosen == nil {
		b.WriteString(m.styles.Skipped.Render("  nothing here can install it") + "\n")
		if want := actions.MissingUniversal(e, ctx); want != "" {
			hint := string(want)
			if want == catalog.AUR {
				hint = "an AUR helper (yay or paru)"
			}
			b.WriteString(m.styles.Subtitle.Render(
				"  install "+hint+" first, or press i to set it up automatically") + "\n")
		}
	} else {
		for _, c := range actions.Build(actions.Install, *chosen, m.host.Managers) {
			b.WriteString("  " + m.styles.Command.Render(truncate(c, width-2)) + "\n")
		}
		if actions.OptionInstalled(*chosen, m.packages) {
			b.WriteString("  " + m.styles.Installed.Render("already installed") + "\n")
		}
	}

	if verbose {
		b.WriteString("\n" + m.styles.Label.Render("every option") + "\n")
		for _, o := range e.Install {
			mark := "  "
			avail := actions.MethodAvailable(o.Method, m.host.Managers)
			style := m.styles.Skipped
			if avail {
				mark, style = "✓ ", m.styles.Method
			}
			b.WriteString("  " + style.Render(mark+o.Method.Label()) + "  " +
				m.styles.Subtitle.Render(truncate(o.Command, max(10, width-20))) + "\n")
		}
	}
	return b.String()
}

// ----------------------------------------------------------------- installed

func (m Model) viewInstalled() string {
	list := m.installedList()

	var content string
	switch {
	case m.scanning:
		content = m.styles.Empty.Render("scanning " +
			strings.Join(m.host.Available(), ", ") + "…")
	case len(list) == 0 && m.search.Value() != "":
		content = m.styles.Empty.Render("nothing matches " + quote(m.search.Value()))
	case len(list) == 0:
		content = m.styles.Empty.Render("no packages found — is any package manager installed?")
	default:
		height := m.listHeight()
		end := min(m.pkgOffset+height, len(list))
		width := m.width - 4

		rows := make([]string, 0, end-m.pkgOffset)
		for i := m.pkgOffset; i < end; i++ {
			p := list[i]
			marker := "  "
			if m.pkgQueue[pkgKey(p)] {
				marker = m.styles.ItemQueued.Render("● ")
			}
			if i == m.pkgCursor {
				marker = m.styles.ItemSelected.Render("▸ ")
			}

			style := m.styles.Item
			if i == m.pkgCursor {
				style = m.styles.ItemSelected
			}
			badge := m.styles.Method.Render(p.Manager)
			if u, ok := m.upgradeFor(p); ok {
				badge = m.versionText(u) + "  " + badge
				if marker == "  " {
					marker = m.styles.Update.Render("↑ ")
				}
			}
			name := style.Render(truncate(p.Name, max(8, width-lipgloss.Width(badge)-4)))

			gap := width - lipgloss.Width(marker) - lipgloss.Width(name) - lipgloss.Width(badge)
			if gap < 1 {
				gap = 1
			}
			rows = append(rows, marker+name+strings.Repeat(" ", gap)+badge)
		}
		content = strings.Join(rows, "\n")
	}

	header := m.styles.Label.Render(fmt.Sprintf("Installed — %d packages", len(list)))
	if n := len(m.updates.list); n > 0 {
		header += "  " + m.styles.Update.Render(fmt.Sprintf("↑ %s", plural(n, "update", "updates"))) +
			m.styles.Subtitle.Render(" · ") + m.styles.Key.Render("5") +
			m.styles.Subtitle.Render(" to review, ") + m.styles.Key.Render("U") +
			m.styles.Subtitle.Render(" to update all")
	}
	header += "\n"
	return m.pane(header+content, m.width, m.contentHeight(), true)
}

// ------------------------------------------------------------------ managers

func (m Model) viewManagers() string {
	var b strings.Builder
	b.WriteString(m.styles.Label.Render("System") + "\n")
	b.WriteString("  " + m.styles.Value.Render(m.host.Name) + "\n")
	b.WriteString("  " + m.styles.Subtitle.Render(
		fmt.Sprintf("id %s · family %s", orDash(m.host.ID), m.host.Family)) + "\n\n")

	b.WriteString(m.styles.Label.Render("Package managers") + "\n")
	for _, mgr := range m.host.Managers {
		if mgr.Available {
			b.WriteString("  " + m.styles.Done.Render("✓ ") +
				m.styles.Value.Render(distro.Label(mgr.ID)) + "\n")
		} else {
			b.WriteString("  " + m.styles.Skipped.Render("· "+distro.Label(mgr.ID)) + "\n")
		}
	}

	if actions.RefreshMirrors(m.host.Family) != nil {
		b.WriteString("\n" + m.styles.Label.Render("Mirrors") + "\n")
		b.WriteString("  " + m.styles.Subtitle.Render("downloads failing? m switches to fresh, working mirrors") + "\n")
	}

	if !SudoAvailable() {
		b.WriteString("\n" + m.styles.Error.Render(
			"sudo was not found — privileged installs will fail") + "\n")
	}

	b.WriteString("\n" + m.styles.Label.Render("Catalogue") + "\n")
	b.WriteString("  " + m.styles.Value.Render(fmt.Sprintf("%d apps in %d categories",
		len(catalog.All()), len(catalog.Categories()))) + "\n")

	b.WriteString("\n" + m.styles.Label.Render("Repositories") + "\n")
	if m.repos.loading {
		b.WriteString("  " + m.styles.Subtitle.Render("reading package indexes…") + "\n")
	} else {
		b.WriteString("  " + m.styles.Value.Render(fmt.Sprintf("%d packages indexed", m.repos.index.Len())) + "\n")
		if m.repos.err != nil {
			b.WriteString("  " + m.styles.Error.Render(m.repos.err.Error()) + "\n")
		}
	}

	return m.pane(b.String(), m.width, m.contentHeight(), true)
}

// ---------------------------------------------------------------------- jobs

func (m Model) viewJobs() string {
	if m.batch == nil {
		return ""
	}

	var b strings.Builder

	title := titleCase(string(m.batch.Action))
	if m.batch.Title != "" {
		title = m.batch.Title
	}
	done, failed, skipped, pending := m.batch.Counts()
	status := fmt.Sprintf("%d done", done)
	if failed > 0 {
		status += fmt.Sprintf(" · %d failed", failed)
	}
	if skipped > 0 {
		status += fmt.Sprintf(" · %d skipped", skipped)
	}
	if pending > 0 {
		status += fmt.Sprintf(" · %d to go", pending)
	}

	b.WriteString(m.styles.Name.Render(title) + "  " +
		m.styles.Subtitle.Render(status) + "\n")
	b.WriteString(m.progressBar(m.batch.Progress(), m.width-6) + "\n\n")

	// One line per job. On a short terminal, only the interesting ones.
	rows := m.jobRows()
	b.WriteString(strings.Join(rows, "\n") + "\n")

	if m.batch.Finished {
		b.WriteString("\n" + m.styles.Label.Render(m.batch.Summary()) + "\n")
		for _, f := range m.batch.Failures() {
			if f.Err != nil {
				b.WriteString("  " + m.styles.Failed.Render(f.Label+": "+f.Err.Error()) + "\n")
			}
		}
		if len(m.batch.MirrorFailures()) > 0 {
			b.WriteString("\n" + m.styles.Prompt.Render(
				"Downloads failed: the package database is out of date or a mirror is broken.") + "\n")
			hint := "r sync package databases & retry"
			if actions.RefreshMirrors(m.host.Family) != nil {
				hint += " · m refresh mirrors, sync & retry"
			}
			b.WriteString("  " + m.styles.Value.Render(hint) + "\n")
		}
		b.WriteString("\n" + m.styles.Subtitle.Render("esc to go back") + "\n")
	} else if m.log.View() != "" {
		b.WriteString("\n" + m.styles.Log.Render(m.log.View()))
	}

	return m.pane(b.String(), m.width, m.contentHeight(), true)
}

// jobRows renders the per-job status lines, trimmed to the room available.
func (m Model) jobRows() []string {
	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

	room := m.jobListRoom()

	jobs := m.batch.Jobs
	// With more jobs than room, centre the window on the running one.
	start := 0
	if len(jobs) > room && m.batch.Active > 0 {
		start = scroll(0, m.batch.Active, room, len(jobs))
	}
	end := min(start+room, len(jobs))

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		j := jobs[i]

		var mark string
		switch j.Status {
		case runner.Done:
			mark = m.styles.Done.Render("✓")
		case runner.Failed:
			mark = m.styles.Failed.Render("✗")
		case runner.Running:
			mark = m.styles.Running.Render(spinner[m.spin%len(spinner)])
		case runner.Skipped:
			mark = m.styles.Skipped.Render("–")
		default:
			mark = m.styles.Queued.Render("·")
		}

		line := mark + " " + j.Label
		if j.Method != "" {
			line += " " + m.styles.Method.Render("("+string(j.Method)+")")
		}
		if j.Status == runner.Running && j.Percent > 0 {
			line += m.styles.Subtitle.Render(fmt.Sprintf(" %.0f%%", j.Percent))
		}
		if j.Status == runner.Skipped && j.Err != nil {
			line += m.styles.Skipped.Render(" — " + j.Err.Error())
		}
		rows = append(rows, truncate(line, m.width-6))
	}
	if end < len(jobs) {
		rows = append(rows, m.styles.Subtitle.Render(
			fmt.Sprintf("  … %d more", len(jobs)-end)))
	}
	return rows
}

// progressBar draws the batch's overall progress.
func (m Model) progressBar(fraction float64, width int) string {
	if width < 10 {
		return ""
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	filled := int(fraction * float64(width))
	return m.styles.Running.Render(strings.Repeat("█", filled)) +
		m.styles.Queued.Render(strings.Repeat("░", width-filled)) +
		m.styles.Subtitle.Render(fmt.Sprintf(" %3.0f%%", fraction*100))
}

// ---------------------------------------------------------------------- help

func (m Model) viewHelp() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render("Keys") + "\n\n")
	b.WriteString(m.help.FullHelpView(m.keys.FullHelp()))
	b.WriteString("\n\n" + m.styles.Subtitle.Render("any key to close"))
	return m.styles.Overlay.Render(b.String())
}

// centre places a box alone on the screen. lipgloss v1 cannot composite one
// layer over another, so the help overlay replaces the view rather than
// floating above it; any key brings the view straight back.
func (m Model) centre(box string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

// titleCase capitalises the first rune. strings.Title is deprecated, and the
// words here are single lowercase verbs.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// ------------------------------------------------------------------- helpers

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	// Cut by runes, not bytes, and leave room for the ellipsis.
	runes := []rune(s)
	if width <= 1 {
		return string(runes[:1])
	}
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}

// wrap breaks text at word boundaries.
func wrap(s string, width int) string {
	if width <= 0 || s == "" {
		return s
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}

	var lines []string
	line := words[0]
	for _, w := range words[1:] {
		if len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = w
			continue
		}
		line += " " + w
	}
	return strings.Join(append(lines, line), "\n")
}

func quote(s string) string {
	if s == "" {
		return "the filter"
	}
	return "\"" + s + "\""
}

// thousands formats n with comma separators: 48213 → "48,213".
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// compact formats a large count briefly for the tab bar: 48213 → "48k".
func compact(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%dk", n/1000)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return thousands(n) + " " + many
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
