// Command packall browses and installs a curated catalogue of Linux software.
//
// With no arguments it opens the terminal interface. With arguments it runs the
// plain-text CLI, which stays first-class: it is what makes Packall scriptable,
// and it is the accessible path, since screen readers handle line output far
// better than a full-screen TUI.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nishu-murmu/packall-app/catalog"
	"github.com/nishu-murmu/packall-app/internal/actions"
	"github.com/nishu-murmu/packall-app/internal/distro"
	"github.com/nishu-murmu/packall-app/internal/runner"
	"github.com/nishu-murmu/packall-app/internal/selfupdate"
	"github.com/nishu-murmu/packall-app/internal/tui"
)

// version is set at build time: -ldflags "-X main.version=v0.2.0".
var version = "dev"

// usage lists the commands; "%[1]s" is the binary name (see prog). Columns are
// tab-separated and aligned by printUsage.
var usageLines = []string{
	"%[1]s\topen the terminal interface",
	"%[1]s list [category]\tlist the catalogue, or one category",
	"%[1]s categories\tlist the categories",
	"%[1]s search <query>\tsearch by name, tag or description",
	"%[1]s info <app>\tshow one app and how it installs here",
	"%[1]s install <app>...\tinstall apps",
	"%[1]s update <app>...\tupdate apps",
	"%[1]s remove <app>...\tremove apps",
	"%[1]s doctor\tshow what this machine is and what it has",
}

var optionLines = []string{
	"-u, --update\tupdate packall itself to the latest release",
	"    --check\twith --update: only check for a newer release",
	"-n, --dry-run\tprint the commands instead of running them",
	"-y, --yes\tdo not ask for confirmation",
	"-h, --help\tshow this help",
	"-V, --version\tshow the version",
}

func printUsage() {
	fmt.Println("packall — a curated catalogue of Linux software")
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "\nusage:")
	for _, l := range usageLines {
		fmt.Fprintf(w, "  "+l+"\n", prog())
	}
	fmt.Fprintln(w, "\noptions:")
	for _, l := range optionLines {
		fmt.Fprintln(w, "  "+l)
	}
	w.Flush()
}

func main() {
	args := os.Args[1:]

	// Flags can come before or after the subcommand.
	var dryRun, assumeYes, selfUpdate, checkOnly bool
	var rest []string
	for _, a := range args {
		switch a {
		case "-u", "--update":
			selfUpdate = true
		case "--check":
			checkOnly = true
		case "-n", "--dry-run":
			dryRun = true
		case "-y", "--yes":
			assumeYes = true
		case "-h", "--help", "help":
			printUsage()
			return
		case "-V", "--version", "version":
			fmt.Printf("packall %s\n", version)
			return
		default:
			rest = append(rest, a)
		}
	}

	tui.Version = version

	if selfUpdate || checkOnly {
		if len(rest) > 0 {
			fmt.Fprintf(os.Stderr, "%s: --update takes no command, got %q\n", prog(), rest[0])
			os.Exit(2)
		}
		if err := cmdSelfUpdate(checkOnly || dryRun, assumeYes); err != nil {
			fmt.Fprintln(os.Stderr, prog()+":", err)
			os.Exit(1)
		}
		return
	}

	if len(rest) == 0 {
		if err := runTUI(); err != nil {
			fmt.Fprintln(os.Stderr, prog()+":", err)
			os.Exit(1)
		}
		return
	}

	if err := runCLI(rest, dryRun, assumeYes); err != nil {
		fmt.Fprintln(os.Stderr, prog()+":", err)
		os.Exit(1)
	}
}

// prog is the name this binary was invoked as: "packall-tui" when installed by
// the installer, "packall" when built with `go install`. Help and error text
// use it so the commands it suggests actually exist on this machine.
func prog() string {
	if len(os.Args) > 0 {
		if name := filepath.Base(os.Args[0]); name != "" && name != "." && name != "/" {
			return name
		}
	}
	return "packall"
}

func runTUI() error {
	p := tea.NewProgram(tui.New(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	// Commands run in their own process groups, so they would outlive us;
	// whatever way the TUI ended, leave no package manager running behind it.
	runner.KillAll()
	return err
}

// ------------------------------------------------------------------------ cli

func runCLI(args []string, dryRun, assumeYes bool) error {
	command, rest := args[0], args[1:]

	switch command {
	case "list":
		return cmdList(rest)
	case "categories":
		return cmdCategories()
	case "search":
		if len(rest) == 0 {
			return fmt.Errorf("search needs a query")
		}
		return cmdSearch(strings.Join(rest, " "))
	case "info":
		if len(rest) == 0 {
			return fmt.Errorf("info needs an app")
		}
		return cmdInfo(rest[0])
	case "doctor":
		return cmdDoctor()
	case "install":
		return cmdAction(actions.Install, rest, dryRun, assumeYes)
	case "update", "upgrade":
		return cmdAction(actions.Update, rest, dryRun, assumeYes)
	case "remove", "uninstall":
		return cmdAction(actions.Remove, rest, dryRun, assumeYes)
	default:
		return fmt.Errorf("unknown command %q — try `%s --help`", command, prog())
	}
}

func cmdCategories() error {
	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	for _, c := range catalog.Categories() {
		fmt.Fprintf(w, "%s\t%d\t%s\n", c.ID, catalog.Count(c.ID), c.Description)
	}
	return w.Flush()
}

func cmdList(args []string) error {
	entries := catalog.All()
	if len(args) > 0 {
		entries = catalog.InCategory(args[0])
		if len(entries) == 0 {
			return fmt.Errorf("no category %q — try `%s categories`", args[0], prog())
		}
	}
	return printEntries(entries)
}

func cmdSearch(query string) error {
	entries := catalog.Search(query)
	if len(entries) == 0 {
		return fmt.Errorf("nothing matches %q", query)
	}
	return printEntries(entries)
}

// printEntries lists entries with the method this host would use, so the output
// is useful rather than merely a catalogue dump.
func printEntries(entries []catalog.Entry) error {
	host := distro.Detect()
	ctx := host.Context(nil)

	w := tabwriter.NewWriter(os.Stdout, 0, 8, 2, ' ', 0)
	for i := range entries {
		method := "—"
		if opt := actions.Pick(&entries[i], actions.Install, ctx); opt != nil {
			method = string(opt.Method)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", entries[i].ID, method, entries[i].Tagline)
	}
	return w.Flush()
}

func cmdInfo(token string) error {
	e, ok := catalog.Lookup(token)
	if !ok {
		return fmt.Errorf("no app %q — try `%s search %s`", token, prog(), token)
	}

	host := distro.Detect()
	ctx := host.Context(nil)

	fmt.Printf("%s — %s\n\n", e.Name, e.Tagline)
	if e.Description != "" {
		fmt.Printf("%s\n\n", e.Description)
	}
	fmt.Printf("category  %s\n", e.Category)
	fmt.Printf("license   %s\n", e.License)
	fmt.Printf("homepage  %s\n", e.Homepage)
	if len(e.Tags) > 0 {
		fmt.Printf("tags      %s\n", strings.Join(e.Tags, " "))
	}

	fmt.Printf("\non this machine (%s)\n", host.Name)
	chosen := actions.Pick(e, actions.Install, ctx)
	if chosen == nil {
		fmt.Println("  nothing here can install it")
		if want := actions.MissingUniversal(e, ctx); want != "" {
			fmt.Printf("  install %s first and it becomes available\n", want)
		}
	} else {
		for _, c := range actions.Build(actions.Install, *chosen, host.Managers) {
			fmt.Printf("  %s\n", c)
		}
	}

	fmt.Println("\nevery option")
	for _, o := range e.Install {
		mark := " "
		if actions.MethodAvailable(o.Method, host.Managers) {
			mark = "✓"
		}
		fmt.Printf("  %s %-12s %s\n", mark, o.Method.Label(), o.Command)
	}
	return nil
}

func cmdDoctor() error {
	host := distro.Detect()

	fmt.Printf("packall   %s\n", version)
	fmt.Printf("system    %s\n", host.Name)
	fmt.Printf("id        %s", orDash(host.ID))
	if host.IDLike != "" {
		fmt.Printf(" (like %s)", host.IDLike)
	}
	fmt.Println()
	fmt.Printf("family    %s\n", host.Family)
	fmt.Printf("preferred %s\n", orDash(host.Preferred))

	fmt.Println("\nmanagers")
	for _, m := range host.Managers {
		mark := " "
		if m.Available {
			mark = "✓"
		}
		fmt.Printf("  %s %s\n", mark, distro.Label(m.ID))
	}
	if !tui.SudoAvailable() {
		fmt.Println("\n! sudo was not found; privileged installs will fail")
	}

	fmt.Printf("\ncatalogue %d apps in %d categories\n",
		len(catalog.All()), len(catalog.Categories()))
	return nil
}

// cmdAction installs, updates or removes, printing plain lines as it goes.
func cmdAction(action actions.Action, names []string, dryRun, assumeYes bool) error {
	if len(names) == 0 {
		return fmt.Errorf("%s needs at least one app", action)
	}

	var entries []*catalog.Entry
	var unknown []string
	for _, n := range names {
		if e, ok := catalog.Lookup(n); ok {
			entries = append(entries, e)
			continue
		}
		unknown = append(unknown, n)
	}
	if len(unknown) > 0 {
		return fmt.Errorf("not in the catalogue: %s", strings.Join(unknown, ", "))
	}

	host := distro.Detect()
	// Update and remove need to know what is installed to pick the method the
	// package actually came from; install does not, and the scan is slow.
	var packages []actions.Package
	if action != actions.Install {
		packages = distro.ScanInstalled(context.Background())
	}
	ctx := host.Context(packages)

	type plan struct {
		entry    *catalog.Entry
		commands []string
	}
	var planned []plan
	for _, e := range entries {
		cmds := actions.For(e, action, ctx)
		if cmds.Option == nil || len(cmds.Commands) == 0 {
			fmt.Fprintf(os.Stderr, "skipping %s: nothing here can %s it\n", e.Name, action)
			continue
		}
		planned = append(planned, plan{e, cmds.Commands})
	}
	if len(planned) == 0 {
		return fmt.Errorf("nothing to %s", action)
	}

	fmt.Printf("%s %d:\n", action, len(planned))
	for _, p := range planned {
		fmt.Printf("  %s\n", p.entry.Name)
		for _, c := range p.commands {
			fmt.Printf("    %s\n", c)
		}
	}

	if dryRun {
		return nil
	}
	if !assumeYes && !confirm() {
		fmt.Println("nothing was run")
		return nil
	}

	var jobs []runner.Job
	for _, p := range planned {
		jobs = append(jobs, runner.Job{ID: p.entry.ID, Label: p.entry.Name, Commands: p.commands})
	}

	// ctrl+c should stop the batch cleanly — and take the manager's process
	// group with it — rather than leaving apt half-way through.
	runCtx, cancel := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var failed int
	for ev := range (runner.Runner{Env: cliEnv()}).Run(runCtx, jobs) {
		switch {
		case ev.Done:
		case ev.Status == runner.Running:
			fmt.Printf("\n==> %s\n", jobs[ev.Job].Label)
		case ev.Status == runner.Done:
			fmt.Printf("    ok\n")
		case ev.Status == runner.Failed:
			failed++
			fmt.Printf("    failed: %v\n", ev.Err)
		case ev.Status == runner.Skipped:
			fmt.Printf("    skipped\n")
		case ev.Line != "":
			fmt.Printf("    %s\n", ev.Line)
		}
	}

	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, len(jobs))
	}
	return nil
}

// cmdSelfUpdate replaces this binary with the latest release's.
func cmdSelfUpdate(checkOnly, assumeYes bool) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	fmt.Printf("installed %s\n", version)
	rel, err := selfupdate.Latest(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("latest    %s\n", rel.Version)

	if !selfupdate.Newer(rel.Version, version) {
		fmt.Println("\npackall is up to date")
		return nil
	}
	if checkOnly {
		fmt.Printf("\nan update is available — run `%s --update`\n", prog())
		return nil
	}

	target, err := selfupdate.Executable()
	if err != nil {
		return err
	}
	fmt.Printf("\nreplace %s with %s\n", target, rel.Tag)
	if !assumeYes && !confirm() {
		fmt.Println("nothing was changed")
		return nil
	}
	fmt.Printf("downloading %s…\n", selfupdate.AssetName)
	if err := selfupdate.Apply(ctx, rel, target); err != nil {
		return err
	}
	fmt.Printf("updated to %s\n", rel.Version)
	return nil
}

func cliEnv() []string {
	return []string{
		"DEBIAN_FRONTEND=noninteractive",
		"PAGER=cat",
		"SYSTEMD_PAGER=",
	}
}

func confirm() bool {
	fmt.Print("\nproceed? [y/N] ")
	var answer string
	if _, err := fmt.Scanln(&answer); err != nil {
		return false
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
