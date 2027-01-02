//! Saving downloads.

use std::path::{Path, PathBuf};

use tauri::{webview::DownloadEvent, AppHandle, Manager};
use tauri_plugin_notification::NotificationExt;

/// Saves into the Downloads folder without replacing a file, then says so.
pub(super) fn download(app: &AppHandle, event: DownloadEvent<'_>) {
    match event {
        DownloadEvent::Requested { destination, .. } => {
            // A Linux account without user folders names no Downloads folder,
            // and the file would land in the working directory.
            let directory = app
                .path()
                .download_dir()
                .or_else(|_| app.path().home_dir().map(|home| home.join("Downloads")));
            if let Ok(directory) = directory {
                if let Err(error) = std::fs::create_dir_all(&directory) {
                    eprintln!("could not create the Downloads folder: {error}");
                }
                let name = destination
                    .file_name()
                    .map(|name| name.to_string_lossy().into_owned())
                    .unwrap_or_else(|| "download".into());
                *destination = free_path(&directory, &name);
            }
        }
        DownloadEvent::Finished { success, .. } => {
            let body = if success {
                "Saved to your Downloads folder."
            } else {
                "The download failed."
            };
            let _ = app
                .notification()
                .builder()
                .title("Remote")
                .body(body)
                .show();
        }
        _ => {}
    }
}

/// `name` in `directory`, numbered when something is already there.
fn free_path(directory: &Path, name: &str) -> PathBuf {
    let path = directory.join(name);
    if !path.exists() {
        return path;
    }
    let name = Path::new(name);
    let stem = name
        .file_stem()
        .unwrap_or(name.as_os_str())
        .to_string_lossy();
    let extension = name
        .extension()
        .map(|extension| format!(".{}", extension.to_string_lossy()))
        .unwrap_or_default();
    (1..)
        .map(|n| directory.join(format!("{stem} ({n}){extension}")))
        .find(|path| !path.exists())
        .expect("an unused file name")
}

#[cfg(test)]
mod tests {
    use super::free_path;

    #[test]
    fn never_replaces_a_download() {
        let directory =
            std::env::temp_dir().join(format!("remote-desktop-dl-{}", std::process::id()));
        std::fs::create_dir_all(&directory).unwrap();
        assert_eq!(free_path(&directory, "a.txt"), directory.join("a.txt"));
        std::fs::write(directory.join("a.txt"), "").unwrap();
        assert_eq!(free_path(&directory, "a.txt"), directory.join("a (1).txt"));
        std::fs::write(directory.join("notes"), "").unwrap();
        assert_eq!(free_path(&directory, "notes"), directory.join("notes (1)"));
        std::fs::remove_dir_all(directory).unwrap();
    }
}
