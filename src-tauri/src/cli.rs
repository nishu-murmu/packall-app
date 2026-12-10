use crate::data::{find_software, get_categories, get_software_catalogue};
use crate::plan::install_plan;
use crate::system::{
    build_action_command, detect_available_managers, detect_distro_info, scan_system_packages,
};
use std::collections::HashSet;

pub fn handle_cli(args: &[String]) {
    if args.is_empty() || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
        print_help();
        return;
    }

    // `--update` is a flag, not a subcommand: `packall --update [--check]`.
    if args.iter().any(|a| a == "--update" || a == "-u") {
        let rest: Vec<String> = args
            .iter()
            .filter(|a| *a != "--update" && *a != "-u")
            .cloned()
            .collect();
        handle_self_update(&rest);
        return;
    }

    let subcmd = args[0].as_str();
    let rest = &args[1..];

    match subcmd {
        "ls" | "list" => handle_list(rest),
        "search" | "find" => handle_search(rest),
        "info" | "show" => handle_info(rest),
        "install" | "add" => handle_install(rest),
        "remove" | "uninstall" | "rm" => handle_remove(rest),
        "update" | "upgrade" | "up" => handle_update(rest),
        "scan" | "detect" => handle_scan(),
        "categories" | "cat" => handle_categories(),
        "version" | "-v" | "--version" => {
            println!(
                "Packall v{} - Linux Software Directory & Package Manager",
                crate::self_update::CURRENT_VERSION
            );
        }
        _ => {
            eprintln!(
                "Unknown command: '{}'. Run 'packall help' for usage.",
                subcmd
            );
            std::process::exit(1);
        }
    }
}

fn print_help() {
    println!(
        r#"
Packall - Essential Linux Software Directory & System Package Manager

USAGE:
    packall                          Launch the desktop app (GUI)
    packall <COMMAND> [OPTIONS]      Run a command in the terminal

COMMANDS:
    ls, list [category]              List catalogue apps with their install status
        -i, --installed              Only catalogue apps installed on this system
            --available              Only catalogue apps not installed yet
        -a, --all                    Every catalogue app (the default)
        -c, --category <name>        Only apps in one category (see `packall categories`)
        -s, --system                 Every package installed on this system
                                     (pacman, AUR, flatpak, snap, apt, rpm, brew)
            --json                   Print the result as JSON

    search, find <query>             Search the catalogue and installed system packages
    info, show <app>                 Show an app's details and how it installs
    install, add <apps...>           Install apps with the best method for this system
        -m, --manager <manager>      Use this manager (paru, yay, pacman, flatpak, apt, ...)
    remove, rm, uninstall <pkgs...>  Remove packages with the system package manager
    update, upgrade, up [pkgs...]    Update packages, or the whole system when none given
    scan, detect                     Show package managers found and count installed packages
    categories, cat                  List categories with their app counts
    gui, --gui                       Launch the desktop app
    version, -v, --version           Print the Packall version
    help, -h, --help                 Print this help

OPTIONS:
    -u, --update                     Update Packall itself to the latest release
        --check                      With --update: only check for a newer release

EXAMPLES:
    packall ls --installed
    packall ls development
    packall ls --system --json
    packall search neovim
    packall install neovim discord zen-browser
    packall update
    packall --update --check

The terminal app is installed separately as `packall-tui` (see `packall-tui --help`).
"#
    );
}

fn handle_list(args: &[String]) {
    let mut show_installed = false;
    let mut show_all = false;
    let mut show_system = false;
    let mut show_available = false;
    let mut as_json = false;
    let mut category_filter: Option<String> = None;

    let mut i = 0;
    while i < args.len() {
        match args[i].as_str() {
            "--installed" | "-i" => show_installed = true,
            "--all" | "-a" => show_all = true,
            "--system" | "-s" => show_system = true,
            "--available" => show_available = true,
            "--json" => as_json = true,
            "--category" | "-c" => {
                if i + 1 < args.len() {
                    category_filter = Some(args[i + 1].to_lowercase());
                    i += 1;
                }
            }
            arg if !arg.starts_with('-') => {
                category_filter = Some(arg.to_lowercase());
            }
            _ => {}
        }
        i += 1;
    }

    let catalogue = get_software_catalogue();
    let system_pkgs = scan_system_packages();
    let installed_names: HashSet<String> =
        system_pkgs.iter().map(|p| p.name.to_lowercase()).collect();

    // If --system is requested
    if show_system {
        if as_json {
            println!(
                "{}",
                serde_json::to_string_pretty(&system_pkgs).unwrap_or_default()
            );
            return;
        }

        println!("\n📦 SYSTEM PACKAGES ({} found):", system_pkgs.len());
        println!("{:<32} {:<16} {:<10}", "PACKAGE", "VERSION", "SOURCE");
        println!("{}", "-".repeat(62));
        for p in system_pkgs {
            println!("{:<32} {:<16} [{}]", p.name, p.version, p.manager);
        }
        return;
    }

    // Default or catalogue listing
    let mut items: Vec<_> = catalogue
        .into_iter()
        .filter(|entry| {
            if let Some(ref cat) = category_filter {
                if entry.category.to_lowercase() != *cat {
                    return false;
                }
            }
            let is_installed = installed_names.contains(&entry.id.to_lowercase())
                || installed_names.contains(&entry.name.to_lowercase());

            if show_installed && !is_installed {
                return false;
            }
            if show_available && is_installed {
                return false;
            }
            true
        })
        .collect();

    if as_json {
        println!(
            "{}",
            serde_json::to_string_pretty(&items).unwrap_or_default()
        );
        return;
    }

    let title = if show_installed {
        "INSTALLED PACKAGES"
    } else if show_available {
        "AVAILABLE SOFTWARE"
    } else if show_all {
        "ALL CATALOGUE SOFTWARE"
    } else if let Some(ref cat) = category_filter {
        &format!("SOFTWARE IN CATEGORY: {}", cat.to_uppercase())
    } else {
        "CATALOGUE SOFTWARE (use --installed or -c <category>)"
    };

    println!("\n📦 {} ({} items):", title, items.len());
    println!(
        "{:<24} {:<16} {:<12} {}",
        "NAME", "CATEGORY", "STATUS", "TAGLINE"
    );
    println!("{}", "-".repeat(80));

    items.sort_by(|a, b| a.category.cmp(&b.category).then(a.name.cmp(&b.name)));

    for item in items {
        let is_installed = installed_names.contains(&item.id.to_lowercase())
            || installed_names.contains(&item.name.to_lowercase());
        let status = if is_installed {
            "✔ Installed"
        } else {
            "○ Available"
        };
        println!(
            "{:<24} {:<16} {:<12} {}",
            item.name, item.category, status, item.tagline
        );
    }
}

fn handle_search(args: &[String]) {
    if args.is_empty() {
        eprintln!("Usage: packall search <query>");
        return;
    }

    let query = args.join(" ").to_lowercase();
    let catalogue = get_software_catalogue();
    let system_pkgs = scan_system_packages();

    let installed_names: HashSet<String> =
        system_pkgs.iter().map(|p| p.name.to_lowercase()).collect();

    let cat_matches: Vec<_> = catalogue
        .into_iter()
        .filter(|s| {
            s.name.to_lowercase().contains(&query)
                || s.tagline.to_lowercase().contains(&query)
                || s.description.to_lowercase().contains(&query)
                || s.tags.iter().any(|t| t.to_lowercase().contains(&query))
                || s.category.to_lowercase().contains(&query)
        })
        .collect();

    let sys_matches: Vec<_> = system_pkgs
        .into_iter()
        .filter(|p| p.name.to_lowercase().contains(&query))
        .collect();

    println!("\n🔍 SEARCH RESULTS FOR '{}'", query);
    println!("\nCatalogue Matches ({}):", cat_matches.len());
    println!(
        "{:<24} {:<16} {:<12} {}",
        "NAME", "CATEGORY", "STATUS", "TAGLINE"
    );
    println!("{}", "-".repeat(80));
    for item in cat_matches {
        let is_installed = installed_names.contains(&item.id.to_lowercase())
            || installed_names.contains(&item.name.to_lowercase());
        let status = if is_installed {
            "✔ Installed"
        } else {
            "○ Available"
        };
        println!(
            "{:<24} {:<16} {:<12} {}",
            item.name, item.category, status, item.tagline
        );
    }

    if !sys_matches.is_empty() {
        println!("\nDetected System Packages ({}):", sys_matches.len());
        println!("{:<32} {:<16} Source", "PACKAGE", "VERSION");
        println!("{}", "-".repeat(60));
        for p in sys_matches.into_iter().take(20) {
            println!("{:<32} {:<16} [{}]", p.name, p.version, p.manager);
        }
    }
}

fn handle_info(args: &[String]) {
    if args.is_empty() {
        eprintln!("Usage: packall info <package>");
        return;
    }

    let target = args[0].to_lowercase();
    let catalogue = get_software_catalogue();
    let system_pkgs = scan_system_packages();

    let found = catalogue
        .iter()
        .find(|s| s.id.to_lowercase() == target || s.name.to_lowercase() == target);

    if let Some(s) = found {
        let is_installed = system_pkgs.iter().any(|p| {
            p.name.to_lowercase() == s.id.to_lowercase()
                || p.name.to_lowercase() == s.name.to_lowercase()
        });

        println!("\n{}", "=".repeat(60));
        println!("{} ({})", s.name, s.category);
        println!(
            "Status:      {}",
            if is_installed {
                "✔ Installed on system"
            } else {
                "○ Available to install"
            }
        );
        println!("License:     {}", s.license);
        println!("Homepage:    {}", s.homepage);
        println!("Tags:        {}", s.tags.join(", "));
        println!("\nDescription:\n  {}", s.description);
        println!("\nInstallation Commands:");
        for opt in &s.install {
            println!("  • {:<10} -> {}", opt.method, opt.command);
            if let Some(ref notes) = opt.notes {
                println!("               ({})", notes);
            }
        }
        println!("{}\n", "=".repeat(60));
        return;
    }

    // Check if it's an external system package
    if let Some(p) = system_pkgs.iter().find(|p| p.name.to_lowercase() == target) {
        println!("\n{}", "=".repeat(60));
        println!("{} (System Package)", p.name);
        println!("Status:      ✔ Installed");
        println!("Version:     {}", p.version);
        println!("Manager:     {}", p.manager);
        if let Some(ref desc) = p.description {
            println!("Description: {}", desc);
        }
        println!("{}\n", "=".repeat(60));
        return;
    }

    eprintln!(
        "Package '{}' not found in Packall catalogue or system packages.",
        target
    );
}

fn handle_install(args: &[String]) {
    if args.is_empty() {
        eprintln!("Usage: packall install <package1> [package2...] [--manager <mgr>]");
        return;
    }

    let mut pkgs = Vec::new();
    let mut manager: Option<&str> = None;

    let mut i = 0;
    while i < args.len() {
        if (args[i] == "--manager" || args[i] == "-m") && i + 1 < args.len() {
            manager = Some(args[i + 1].as_str());
            i += 2;
        } else if !args[i].starts_with('-') {
            pkgs.push(args[i].clone());
            i += 1;
        } else {
            i += 1;
        }
    }

    if pkgs.is_empty() {
        eprintln!("No packages specified for installation.");
        return;
    }

    // Catalogue apps install with the right package name for this distro;
    // anything else is passed straight to the package manager as before.
    let (catalogue_apps, raw): (Vec<String>, Vec<String>) =
        pkgs.into_iter().partition(|p| find_software(p).is_some());

    if !catalogue_apps.is_empty() {
        let family = detect_distro_info().family;
        let available: Vec<String> = detect_available_managers()
            .into_iter()
            .filter(|m| m.available)
            .map(|m| m.id)
            .collect();
        for token in &catalogue_apps {
            let entry = find_software(token).expect("partitioned on find_software");
            match install_plan(&entry, &family, &available, manager) {
                Some(plan) => {
                    println!("Installing {} via {}", entry.name, plan.method);
                    for command in &plan.commands {
                        println!("Executing: {}", command);
                        if !report(crate::host::command("sh").arg("-c").arg(command).status(), "sh") {
                            break;
                        }
                    }
                }
                None => {
                    let methods: Vec<&str> =
                        entry.install.iter().map(|o| o.method.as_str()).collect();
                    eprintln!(
                        "No automatic install for {} on this system. It is available via: {}. \
                         Install one of those tools (e.g. flatpak) or run 'packall info {}'.",
                        entry.name,
                        methods.join(", "),
                        entry.id
                    );
                }
            }
        }
    }

    if raw.is_empty() {
        return;
    }
    let (bin, cmd_args) = build_action_command("install", &raw, manager);
    println!("Executing: {} {}", bin, cmd_args.join(" "));
    report(crate::host::command(&bin).args(&cmd_args).status(), &bin);
}

fn report(status: std::io::Result<std::process::ExitStatus>, bin: &str) -> bool {
    match status {
        Ok(s) if s.success() => {
            println!("Installation completed successfully.");
            true
        }
        Ok(s) => {
            eprintln!("Command failed with exit code: {:?}", s.code());
            false
        }
        Err(e) => {
            eprintln!("Failed to launch {}: {}", bin, e);
            false
        }
    }
}

fn handle_remove(args: &[String]) {
    if args.is_empty() {
        eprintln!("Usage: packall remove <package1> [package2...]");
        return;
    }

    let (bin, cmd_args) = build_action_command("remove", args, None);
    println!("Executing: {} {}", bin, cmd_args.join(" "));

    let status = crate::host::command(&bin).args(&cmd_args).status();
    match status {
        Ok(s) => {
            if s.success() {
                println!("Removal completed successfully.");
            } else {
                eprintln!("Command failed with exit code: {:?}", s.code());
            }
        }
        Err(e) => eprintln!("Failed to launch {}: {}", bin, e),
    }
}

fn handle_update(args: &[String]) {
    let (bin, cmd_args) = build_action_command("update", args, None);
    println!("Executing: {} {}", bin, cmd_args.join(" "));

    let status = crate::host::command(&bin).args(&cmd_args).status();
    match status {
        Ok(s) => {
            if s.success() {
                println!("Update completed successfully.");
            } else {
                eprintln!("Command failed with exit code: {:?}", s.code());
            }
        }
        Err(e) => eprintln!("Failed to launch {}: {}", bin, e),
    }
}

fn handle_scan() {
    println!("\n🔍 Scanning Host System Package Managers...");
    let managers = detect_available_managers();
    for m in &managers {
        let status = if m.available {
            "AVAILABLE"
        } else {
            "NOT FOUND"
        };
        println!(
            "  • {:<14} [{:<9}] (e.g. {})",
            m.name, status, m.install_cmd
        );
    }

    let pkgs = scan_system_packages();
    println!("\nTotal Installed Packages Detected: {}", pkgs.len());
}

fn handle_categories() {
    let categories = get_categories();
    let catalogue = get_software_catalogue();

    println!("\n📂 PACKALL CATEGORIES:");
    println!("{:<20} {:<8} {}", "CATEGORY ID", "COUNT", "DESCRIPTION");
    println!("{}", "-".repeat(70));

    for cat in categories {
        let count = catalogue.iter().filter(|s| s.category == cat.id).count();
        println!("{:<20} {:<8} {}", cat.id, count, cat.description);
    }
}

fn handle_self_update(args: &[String]) {
    use crate::self_update::{apply_appimage, check};
    if let Some(bad) = args.iter().find(|a| *a != "--check" && *a != "-c") {
        eprintln!("--update takes only --check, not '{}'", bad);
        std::process::exit(2);
    }
    let check_only = !args.is_empty();

    println!("Installed: {}", crate::self_update::CURRENT_VERSION);
    let info = match check() {
        Ok(i) => i,
        Err(e) => {
            eprintln!("Could not check for updates: {}", e);
            std::process::exit(1);
        }
    };
    println!("Latest:    {}", info.latest);

    if !info.available {
        println!("\nPackall is up to date.");
        return;
    }
    if check_only {
        println!("\nAn update is available. Run: packall --update");
        return;
    }

    match info.method.as_str() {
        "appimage" => {
            println!("\nDownloading Packall {} (AppImage)...", info.latest);
            match apply_appimage() {
                Ok(v) => println!("Updated to Packall {}. Restart Packall to use it.", v),
                Err(e) => {
                    eprintln!("Update failed: {}", e);
                    std::process::exit(1);
                }
            }
        }
        "deb" | "rpm" => {
            for c in &info.commands {
                println!("\nExecuting: {}", c);
                match crate::host::command("sh").args(["-c", c]).status() {
                    Ok(s) if s.success() => {}
                    Ok(s) => {
                        eprintln!("Update failed with exit code: {:?}", s.code());
                        std::process::exit(1);
                    }
                    Err(e) => {
                        eprintln!("Failed to launch sh: {}", e);
                        std::process::exit(1);
                    }
                }
            }
            println!("Updated to Packall {}.", info.latest);
        }
        _ => {
            println!(
                "\nThis copy of Packall was not installed by the installer, a .deb or an .rpm,\n\
                 so it cannot update itself. Download {} from:\n  {}",
                info.latest, info.release_url
            );
        }
    }
}
