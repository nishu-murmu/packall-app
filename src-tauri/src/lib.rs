pub mod cli;
pub mod commands;
pub mod data;
pub mod host;
pub mod jobs;
pub mod plan;
pub mod self_update;
pub mod repos;
pub mod system;
pub mod updates;

use commands::{
    detect_package_managers, execute_multi_step_action, execute_package_action,
    cancel_batch_job, forget_privileges, get_all_categories, get_catalogue_software, get_distro_info, get_system_packages,
    open_external_url, resolve_app_icon, start_batch, sudo_state, unlock_privileges,
    check_app_update, apply_app_update,
    check_package_updates, repo_index_info, search_aur_packages, search_repositories,
};

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_shell::init())
        .setup(|_app| {
            // Pre-warm system package and distro caches in background thread for instant UI response
            std::thread::spawn(|| {
                let _ = system::detect_distro_info();
                let _ = system::scan_system_packages();
            });
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            get_all_categories,
            get_catalogue_software,
            get_system_packages,
            detect_package_managers,
            get_distro_info,
            execute_package_action,
            execute_multi_step_action,
            open_external_url,
            resolve_app_icon,
            start_batch,
            cancel_batch_job,
            sudo_state,
            unlock_privileges,
            forget_privileges,
            check_app_update,
            apply_app_update,
            check_package_updates,
            repo_index_info,
            search_repositories,
            search_aur_packages,
        ])
        .run(tauri::generate_context!())
        .expect("error while running tauri application");
}
