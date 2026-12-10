//! Commands that run on the host, outside the AppImage.
//!
//! The AppImage runtime and its AppRun hooks point `LD_LIBRARY_PATH`, `PATH`,
//! `XDG_DATA_DIRS`, the GTK/GIO module paths and friends at the bundled
//! libraries under `$APPDIR`. Packall needs them; the host's tools do not.
//! A child that inherits them loads the AppImage's (older) libraries instead
//! of its own — pacman, yay and flatpak then die with "symbol lookup error",
//! so package scans came back empty and installs failed.
//!
//! Every external command therefore goes through [`command`], which hands the
//! child the environment the user actually had.

use std::ffi::{OsStr, OsString};
use std::process::Command;

/// What to do with one variable for a host child.
#[derive(Debug, PartialEq, Eq)]
pub enum Fix {
    Set(String),
    Remove,
}

/// Works out which variables must change so a child no longer sees `appdir`.
/// Path lists lose the entries inside the AppImage (and the variable goes if
/// nothing is left); any other value that points into it is dropped.
pub fn scrub(appdir: &str, vars: impl IntoIterator<Item = (String, String)>) -> Vec<(String, Fix)> {
    let appdir = appdir.trim_end_matches('/');
    if appdir.is_empty() {
        return Vec::new();
    }
    let prefix = format!("{}/", appdir);
    let inside = |p: &str| p == appdir || p.starts_with(&prefix);

    let mut fixes = Vec::new();
    for (key, value) in vars {
        let entries: Vec<&str> = value.split(':').filter(|p| !p.is_empty()).collect();
        if !entries.iter().any(|p| inside(p)) {
            continue;
        }
        let kept: Vec<&str> = entries.into_iter().filter(|p| !inside(p)).collect();
        if kept.is_empty() {
            fixes.push((key, Fix::Remove));
        } else {
            fixes.push((key, Fix::Set(kept.join(":"))));
        }
    }
    fixes
}

fn appdir() -> Option<String> {
    // APPIMAGE is set by the runtime itself, so APPDIR alone (e.g. a stray
    // export in a shell) is not enough to start rewriting the environment.
    std::env::var_os("APPIMAGE")?;
    std::env::var("APPDIR").ok().filter(|d| !d.trim_end_matches('/').is_empty())
}

fn host_fixes() -> Vec<(String, Fix)> {
    match appdir() {
        Some(dir) => scrub(&dir, std::env::vars()),
        None => Vec::new(),
    }
}

/// A variable as the host sees it: with the AppImage's entries removed.
pub fn var(key: &str) -> Option<String> {
    let value = std::env::var(key).ok()?;
    for (k, fix) in host_fixes() {
        if k == key {
            return match fix {
                Fix::Set(v) => Some(v),
                Fix::Remove => None,
            };
        }
    }
    Some(value)
}

/// `Command::new` for programs that belong to the host.
pub fn command<S: AsRef<OsStr>>(program: S) -> Command {
    let mut cmd = Command::new(program);
    for (key, fix) in host_fixes() {
        match fix {
            Fix::Set(v) => cmd.env(&key, OsString::from(v)),
            Fix::Remove => cmd.env_remove(&key),
        };
    }
    cmd
}

#[cfg(test)]
mod tests {
    use super::*;

    fn run(vars: &[(&str, &str)]) -> Vec<(String, Fix)> {
        scrub(
            "/tmp/.mount_packalX",
            vars.iter().map(|(k, v)| (k.to_string(), v.to_string())),
        )
    }

    #[test]
    fn drops_library_path_made_only_of_appimage_entries() {
        let f = run(&[(
            "LD_LIBRARY_PATH",
            "/tmp/.mount_packalX/usr/lib/:/tmp/.mount_packalX/lib64/:",
        )]);
        assert_eq!(f, vec![("LD_LIBRARY_PATH".into(), Fix::Remove)]);
    }

    #[test]
    fn keeps_host_entries_of_path() {
        let f = run(&[("PATH", "/tmp/.mount_packalX/usr/bin/:/usr/local/bin:/usr/bin")]);
        assert_eq!(f, vec![("PATH".into(), Fix::Set("/usr/local/bin:/usr/bin".into()))]);
    }

    #[test]
    fn removes_single_values_pointing_inside() {
        let f = run(&[("GIO_MODULE_DIR", "/tmp/.mount_packalX//usr/lib/gio/modules")]);
        assert_eq!(f, vec![("GIO_MODULE_DIR".into(), Fix::Remove)]);
    }

    #[test]
    fn leaves_unrelated_and_lookalike_variables() {
        let f = run(&[
            ("HOME", "/home/me"),
            ("OTHER", "/tmp/.mount_packalXYZ/usr/bin"),
        ]);
        // A different mount that merely shares the prefix is not ours.
        assert!(f.is_empty());
    }

    #[test]
    fn nothing_to_do_without_appdir() {
        assert!(scrub("", vec![("PATH".into(), "/usr/bin".into())]).is_empty());
    }
}
