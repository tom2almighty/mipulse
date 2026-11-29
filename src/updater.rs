use crate::collector::CollectorService;
use crate::config::APP_VERSION;
use crate::core_manager::CoreManager;
use anyhow::{Context, Result, anyhow};
use parking_lot::RwLock;
use serde::Deserialize;
use sha2::{Digest, Sha256};
use std::fs;
use std::io::Cursor;
use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::time::Duration;

pub const GITHUB_REPO_URL: &str = "https://github.com/tom2almighty/mipulse";
pub const GITHUB_RELEASES_URL: &str = "https://github.com/tom2almighty/mipulse/releases/latest";
const GITHUB_RELEASES_API: &str =
    "https://api.github.com/repos/tom2almighty/mipulse/releases/latest";
const CHECKSUMS_ASSET_NAME: &str = "SHA256SUMS.txt";
const MAX_UPDATE_ARCHIVE_BYTES: usize = 150 * 1024 * 1024;
const PROGRESS_STEP_BYTES: u64 = 128 * 1024;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ReleaseInfo {
    pub version: String,
    pub tag_name: String,
    pub html_url: String,
    pub notes: String,
    pub asset_name: Option<String>,
    pub asset_url: Option<String>,
    pub asset_size: Option<u64>,
    pub checksums_url: Option<String>,
    pub can_self_update: bool,
}

#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub enum UpdatePhase {
    #[default]
    Idle,
    Checking,
    UpToDate,
    Available,
    Downloading {
        downloaded: u64,
        total: Option<u64>,
    },
    Installing,
    Error(String),
}

#[derive(Debug, Clone, Default)]
pub struct UpdateSnapshot {
    pub phase: UpdatePhase,
    pub release: Option<ReleaseInfo>,
    pub checked_at_ms: Option<i64>,
}

#[derive(Debug, Deserialize)]
struct GithubRelease {
    tag_name: String,
    #[serde(default)]
    html_url: String,
    #[serde(default)]
    body: Option<String>,
    #[serde(default)]
    assets: Vec<GithubAsset>,
}

#[derive(Debug, Deserialize)]
struct GithubAsset {
    name: String,
    browser_download_url: String,
    #[serde(default)]
    size: u64,
}

#[derive(Clone)]
pub struct UpdateManager {
    exe_path: PathBuf,
    core: CoreManager,
    state: Arc<RwLock<UpdateSnapshot>>,
}

impl UpdateManager {
    pub fn new(exe_path: PathBuf, core: CoreManager) -> Self {
        Self {
            exe_path,
            core,
            state: Arc::new(RwLock::new(UpdateSnapshot::default())),
        }
    }

    pub fn snapshot(&self) -> UpdateSnapshot {
        self.state.read().clone()
    }

    pub fn is_busy(&self) -> bool {
        matches!(
            self.state.read().phase,
            UpdatePhase::Checking | UpdatePhase::Downloading { .. } | UpdatePhase::Installing
        )
    }

    pub async fn check_for_updates(&self, silent: bool) -> Result<UpdateSnapshot> {
        if self.is_busy() {
            return Ok(self.snapshot());
        }

        let prev = self.snapshot();
        {
            let mut st = self.state.write();
            st.phase = UpdatePhase::Checking;
        }

        match self.fetch_latest_release().await {
            Ok(gh) => {
                let checked_at = chrono::Utc::now().timestamp_millis();
                let newer = is_newer_version(APP_VERSION, &gh.tag_name)
                    .context("Compare current and latest release versions")?;

                let mut st = self.state.write();
                st.checked_at_ms = Some(checked_at);
                if newer {
                    let expected_asset = platform_asset_name();
                    let asset =
                        expected_asset.and_then(|name| gh.assets.iter().find(|a| a.name == name));
                    let checksums = gh.assets.iter().find(|a| a.name == CHECKSUMS_ASSET_NAME);
                    let writable = self.exe_path.parent().map(is_dir_writable).unwrap_or(false);
                    let can_self_update = writable && asset.is_some() && checksums.is_some();

                    let version = gh.tag_name.trim().trim_start_matches('v').to_string();
                    let html_url = if gh.html_url.trim().is_empty() {
                        GITHUB_RELEASES_URL.to_string()
                    } else {
                        gh.html_url
                    };
                    st.release = Some(ReleaseInfo {
                        version,
                        tag_name: gh.tag_name,
                        html_url,
                        notes: gh.body.unwrap_or_default(),
                        asset_name: asset.map(|a| a.name.clone()),
                        asset_url: asset.map(|a| a.browser_download_url.clone()),
                        asset_size: asset.map(|a| a.size),
                        checksums_url: checksums.map(|a| a.browser_download_url.clone()),
                        can_self_update,
                    });
                    st.phase = UpdatePhase::Available;
                } else {
                    st.release = None;
                    st.phase = UpdatePhase::UpToDate;
                }
                Ok(st.clone())
            }
            Err(err) => {
                if silent {
                    tracing::debug!("Silent update check failed: {err:#}");
                    *self.state.write() = prev;
                    Ok(self.snapshot())
                } else {
                    let msg = err.to_string();
                    let mut st = self.state.write();
                    st.phase = UpdatePhase::Error(msg);
                    Err(err)
                }
            }
        }
    }

    pub async fn download_and_install(&self, collector: CollectorService) -> Result<()> {
        if matches!(
            self.state.read().phase,
            UpdatePhase::Downloading { .. } | UpdatePhase::Installing
        ) {
            return Err(anyhow!("An update installation is already in progress"));
        }

        let release = {
            let st = self.state.read();
            if st.phase != UpdatePhase::Available {
                return Err(anyhow!("No pending update available to install"));
            }
            st.release
                .clone()
                .ok_or_else(|| anyhow!("Missing release metadata"))?
        };

        if !release.can_self_update {
            return Err(anyhow!(
                "Current installation cannot be updated automatically; please download manually"
            ));
        }

        let asset_name = release
            .asset_name
            .clone()
            .ok_or_else(|| anyhow!("Missing release asset name"))?;
        let asset_url = release
            .asset_url
            .clone()
            .ok_or_else(|| anyhow!("Missing release asset download URL"))?;
        let checksums_url = release
            .checksums_url
            .clone()
            .ok_or_else(|| anyhow!("Missing SHA256SUMS.txt URL"))?;

        let result = self
            .run_download_and_install(
                &asset_name,
                &asset_url,
                release.asset_size,
                &checksums_url,
                collector,
            )
            .await;

        if let Err(ref err) = result {
            let mut st = self.state.write();
            st.phase = UpdatePhase::Error(err.to_string());
        }
        result
    }

    async fn run_download_and_install(
        &self,
        asset_name: &str,
        asset_url: &str,
        expected_size: Option<u64>,
        checksums_url: &str,
        collector: CollectorService,
    ) -> Result<()> {
        {
            let mut st = self.state.write();
            st.phase = UpdatePhase::Downloading {
                downloaded: 0,
                total: expected_size.filter(|&s| s > 0),
            };
        }

        let archive_bytes = self
            .download_bytes_with_progress(asset_url, expected_size)
            .await
            .context("Download update archive")?;

        let checksums_text = self
            .get_text_with_fallback(checksums_url, false)
            .await
            .context("Download SHA256SUMS.txt")?;
        let expected_hash = parse_sha256sums(&checksums_text, asset_name).ok_or_else(|| {
            anyhow!("Checksum entry for {asset_name} not found in SHA256SUMS.txt")
        })?;
        verify_sha256(&archive_bytes, &expected_hash)?;

        {
            let mut st = self.state.write();
            st.phase = UpdatePhase::Installing;
        }

        let exe_path = self.exe_path.clone();
        let exe_dir = exe_path
            .parent()
            .map(Path::to_path_buf)
            .ok_or_else(|| anyhow!("Executable has no parent directory"))?;

        tokio::task::spawn_blocking(move || -> Result<()> {
            let staging_path = exe_dir.join(format!(".mipulse-update-{}.tmp", std::process::id()));
            let extract_res = extract_binary_from_archive(&archive_bytes, &staging_path);
            if let Err(err) = extract_res {
                let _ = fs::remove_file(&staging_path);
                return Err(err);
            }
            let replace_res = self_replace::self_replace(&staging_path)
                .context("Replace running executable with downloaded binary");
            let _ = fs::remove_file(&staging_path);
            replace_res
        })
        .await
        .map_err(|e| anyhow!("Update install task panicked: {e}"))??;

        collector.shutdown_and_flush();

        let exe_dir = self
            .exe_path
            .parent()
            .map(Path::to_path_buf)
            .ok_or_else(|| anyhow!("Executable has no parent directory"))?;
        std::process::Command::new(&self.exe_path)
            .current_dir(&exe_dir)
            .spawn()
            .context("Launch updated mipulse executable")?;

        std::process::exit(0);
    }

    async fn fetch_latest_release(&self) -> Result<GithubRelease> {
        let text = self
            .get_text_with_fallback(GITHUB_RELEASES_API, true)
            .await
            .context("Fetch latest GitHub release")?;
        serde_json::from_str::<GithubRelease>(&text).context("Parse GitHub release JSON")
    }

    async fn send_get_with_fallback(
        &self,
        url: &str,
        timeout: Duration,
        github_api: bool,
    ) -> Result<reqwest::Response> {
        let user_agent = format!("mipulse/{APP_VERSION}");
        let primary = reqwest::Client::builder().timeout(timeout).build()?;

        let mut req = primary
            .get(url)
            .header(reqwest::header::USER_AGENT, &user_agent);
        if github_api {
            req = req.header(reqwest::header::ACCEPT, "application/vnd.github+json");
        }

        match req.send().await {
            Ok(resp) => Ok(resp.error_for_status()?),
            Err(primary_err) => {
                let snap = self.core.snapshot();
                if snap.running && snap.proxy_port > 0 {
                    let proxy_url = format!("http://127.0.0.1:{}", snap.proxy_port);
                    if let Ok(proxy) = reqwest::Proxy::all(&proxy_url)
                        && let Ok(fallback) = reqwest::Client::builder()
                            .proxy(proxy)
                            .timeout(timeout)
                            .build()
                    {
                        let mut fb_req = fallback
                            .get(url)
                            .header(reqwest::header::USER_AGENT, &user_agent);
                        if github_api {
                            fb_req = fb_req
                                .header(reqwest::header::ACCEPT, "application/vnd.github+json");
                        }
                        if let Ok(resp) = fb_req.send().await {
                            return Ok(resp.error_for_status()?);
                        }
                    }
                }
                Err(primary_err.into())
            }
        }
    }

    async fn get_text_with_fallback(&self, url: &str, github_api: bool) -> Result<String> {
        let resp = self
            .send_get_with_fallback(url, Duration::from_secs(15), github_api)
            .await?;
        Ok(resp.text().await?)
    }

    async fn download_bytes_with_progress(
        &self,
        url: &str,
        expected_size: Option<u64>,
    ) -> Result<Vec<u8>> {
        let mut resp = self
            .send_get_with_fallback(url, Duration::from_secs(180), false)
            .await?;
        let total = resp.content_length().or(expected_size).filter(|&s| s > 0);
        if let Some(t) = total
            && t as usize > MAX_UPDATE_ARCHIVE_BYTES
        {
            return Err(anyhow!("Update archive exceeds 150 MiB safety limit"));
        }

        let mut buf = Vec::with_capacity(
            total
                .map(|t| (t as usize).min(MAX_UPDATE_ARCHIVE_BYTES))
                .unwrap_or(0),
        );
        let mut downloaded = 0u64;
        let mut last_reported = 0u64;

        while let Some(chunk) = resp.chunk().await? {
            if buf.len().saturating_add(chunk.len()) > MAX_UPDATE_ARCHIVE_BYTES {
                return Err(anyhow!("Update archive exceeds 150 MiB safety limit"));
            }
            buf.extend_from_slice(&chunk);
            downloaded = buf.len() as u64;
            if downloaded.saturating_sub(last_reported) >= PROGRESS_STEP_BYTES {
                last_reported = downloaded;
                let mut st = self.state.write();
                st.phase = UpdatePhase::Downloading { downloaded, total };
            }
        }

        let mut st = self.state.write();
        st.phase = UpdatePhase::Downloading { downloaded, total };
        Ok(buf)
    }
}

pub fn platform_asset_name() -> Option<&'static str> {
    match (std::env::consts::OS, std::env::consts::ARCH) {
        ("windows", "x86_64") => Some("mipulse-windows-x86_64.zip"),
        ("macos", "aarch64") => Some("mipulse-macos-arm64.tar.gz"),
        ("linux", "x86_64") => Some("mipulse-linux-x86_64.tar.gz"),
        _ => None,
    }
}

fn binary_name_in_archive() -> &'static str {
    if cfg!(windows) {
        "mipulse.exe"
    } else {
        "mipulse"
    }
}

fn is_dir_writable(dir: &Path) -> bool {
    let probe = dir.join(format!(".mipulse-update-probe-{}", std::process::id()));
    match fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .open(&probe)
    {
        Ok(_) => {
            let _ = fs::remove_file(&probe);
            true
        }
        Err(_) => false,
    }
}

pub fn is_newer_version(current: &str, latest: &str) -> Result<bool> {
    let cur = semver::Version::parse(current.trim().trim_start_matches('v'))
        .with_context(|| format!("Invalid current version: {current}"))?;
    let lat = semver::Version::parse(latest.trim().trim_start_matches('v'))
        .with_context(|| format!("Invalid latest version: {latest}"))?;
    Ok(lat > cur)
}

pub fn parse_sha256sums(content: &str, filename: &str) -> Option<String> {
    for line in content.lines() {
        let trimmed = line.trim();
        if trimmed.is_empty() || trimmed.starts_with('#') {
            continue;
        }
        let mut parts = trimmed.splitn(2, char::is_whitespace);
        let hash = parts.next()?.trim();
        let rest = parts.next()?.trim();
        let entry_name = rest.trim_start_matches('*').trim_start_matches("./").trim();
        if entry_name == filename && hash.len() == 64 && hash.bytes().all(|b| b.is_ascii_hexdigit())
        {
            return Some(hash.to_ascii_lowercase());
        }
    }
    None
}

pub fn verify_sha256(bytes: &[u8], expected_hex: &str) -> Result<()> {
    let actual = hex::encode(Sha256::digest(bytes));
    if actual.eq_ignore_ascii_case(expected_hex.trim()) {
        Ok(())
    } else {
        Err(anyhow!(
            "SHA-256 checksum mismatch: expected {expected_hex}, got {actual}"
        ))
    }
}

#[cfg(windows)]
fn extract_binary_from_archive(archive_bytes: &[u8], dest_path: &Path) -> Result<()> {
    let target_name = binary_name_in_archive();
    let mut archive =
        zip::ZipArchive::new(Cursor::new(archive_bytes)).context("Open update zip archive")?;
    for i in 0..archive.len() {
        let mut entry = archive.by_index(i)?;
        if entry.is_dir() {
            continue;
        }
        let matches = entry
            .name()
            .ok()
            .as_deref()
            .and_then(|name| Path::new(name).file_name())
            .and_then(|n| n.to_str())
            == Some(target_name);
        if matches {
            let mut out = fs::File::create(dest_path)
                .with_context(|| format!("Create staging binary {}", dest_path.display()))?;
            std::io::copy(&mut entry, &mut out)?;
            out.sync_all()?;
            return Ok(());
        }
    }
    Err(anyhow!(
        "Binary '{target_name}' not found inside zip archive"
    ))
}

#[cfg(not(windows))]
fn extract_binary_from_archive(archive_bytes: &[u8], dest_path: &Path) -> Result<()> {
    use std::os::unix::fs::PermissionsExt;

    let target_name = binary_name_in_archive();
    let gz = flate2::read::GzDecoder::new(Cursor::new(archive_bytes));
    let mut archive = tar::Archive::new(gz);
    for entry_res in archive.entries()? {
        let mut entry = entry_res?;
        if !entry.header().entry_type().is_file() {
            continue;
        }
        let matches = entry.path()?.file_name().and_then(|n| n.to_str()) == Some(target_name);
        if matches {
            let mut out = fs::File::create(dest_path)
                .with_context(|| format!("Create staging binary {}", dest_path.display()))?;
            std::io::copy(&mut entry, &mut out)?;
            out.sync_all()?;
            fs::set_permissions(dest_path, fs::Permissions::from_mode(0o755))?;
            return Ok(());
        }
    }
    Err(anyhow!(
        "Binary '{target_name}' not found inside tar.gz archive"
    ))
}

#[cfg(test)]
mod tests {
    use super::{
        binary_name_in_archive, extract_binary_from_archive, is_newer_version, parse_sha256sums,
        verify_sha256,
    };
    use sha2::{Digest, Sha256};

    #[test]
    fn version_comparison_handles_v_prefix_and_prerelease() {
        assert!(is_newer_version("1.2.0", "v1.2.1").unwrap());
        assert!(is_newer_version("1.2.0-rc.1", "v1.2.0").unwrap());
        assert!(!is_newer_version("1.2.0", "v1.2.0").unwrap());
        assert!(!is_newer_version("1.2.1", "v1.2.0").unwrap());
    }

    #[test]
    fn parse_sha256sums_matches_standard_and_binary_marker() {
        let h1 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";
        let h2 = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210";
        let content = format!(
            "# comment\n{h1}  mipulse-windows-x86_64.zip\n{h2} *./mipulse-linux-x86_64.tar.gz\n"
        );
        assert_eq!(
            parse_sha256sums(&content, "mipulse-windows-x86_64.zip").as_deref(),
            Some(h1)
        );
        assert_eq!(
            parse_sha256sums(&content, "mipulse-linux-x86_64.tar.gz").as_deref(),
            Some(h2)
        );
        assert_eq!(parse_sha256sums(&content, "missing.tar.gz"), None);
    }

    #[test]
    fn verify_sha256_accepts_valid_and_rejects_tampered() {
        let payload = b"mipulse binary payload";
        let digest = hex::encode(Sha256::digest(payload));
        assert!(verify_sha256(payload, &digest).is_ok());
        assert!(verify_sha256(b"tampered", &digest).is_err());
    }

    #[test]
    fn extract_binary_from_archive_roundtrip() {
        let payload = b"fake-mipulse-executable-bytes";
        let dir = std::env::temp_dir().join(format!("mipulse-updater-test-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let dest = dir.join(binary_name_in_archive());

        #[cfg(windows)]
        let archive_bytes = {
            use std::io::{Cursor, Write};
            let mut cursor = Cursor::new(Vec::new());
            {
                let mut writer = zip::ZipWriter::new(&mut cursor);
                let opts = zip::write::SimpleFileOptions::default();
                writer.start_file("mipulse.exe", opts).unwrap();
                writer.write_all(payload).unwrap();
                writer.finish().unwrap();
            }
            cursor.into_inner()
        };

        #[cfg(not(windows))]
        let archive_bytes = {
            use flate2::Compression;
            use flate2::write::GzEncoder;
            let mut encoder = GzEncoder::new(Vec::new(), Compression::default());
            {
                let mut builder = tar::Builder::new(&mut encoder);
                let mut header = tar::Header::new_gnu();
                header.set_size(payload.len() as u64);
                header.set_mode(0o755);
                header.set_cksum();
                builder
                    .append_data(&mut header, "mipulse", &payload[..])
                    .unwrap();
                builder.finish().unwrap();
            }
            encoder.finish().unwrap()
        };

        extract_binary_from_archive(&archive_bytes, &dest).unwrap();
        let extracted = std::fs::read(&dest).unwrap();
        assert_eq!(extracted, payload);
        let _ = std::fs::remove_dir_all(&dir);
    }
}
