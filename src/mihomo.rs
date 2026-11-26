#![allow(dead_code)]

use anyhow::{Context, Result, anyhow};
use futures_util::StreamExt;
use ipnet::IpNet;
use reqwest::header::{AUTHORIZATION, HeaderMap, HeaderValue};
use serde::{Deserialize, Serialize};
use std::net::IpAddr;
use std::time::Duration;
use tokio::sync::watch;
use tokio_tungstenite::tungstenite::client::IntoClientRequest;
use url::Url;

pub const DIRECT_OUTBOUND: &str = "DIRECT";
pub const UNKNOWN_RULE_GROUP: &str = "unknown";

pub const DNS_MODE_NORMAL: &str = "normal";
pub const DNS_MODE_FAKE_IP: &str = "fake-ip";
pub const DNS_MODE_FAKE_IP_UNRESOLVED: &str = "fake-ip-unresolved";
pub const DNS_MODE_REDIR_HOST: &str = "redir-host";

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub struct ControllerSettings {
    pub url: String,
    pub secret: String,
}

impl ControllerSettings {
    pub fn normalized(&self) -> Self {
        Self {
            url: self.url.trim().trim_end_matches('/').to_string(),
            secret: self.secret.trim().to_string(),
        }
    }

    pub fn web_ui_url(&self) -> Option<String> {
        let norm = self.normalized();
        if norm.url.is_empty() {
            return None;
        }
        let mut parsed = Url::parse(&format!("{}/ui/", norm.url)).ok()?;
        if !norm.secret.is_empty() {
            parsed.query_pairs_mut().append_pair("secret", &norm.secret);
        }
        Some(parsed.to_string())
    }
}

/// Read-only connection parameters extracted from a user's Mihomo YAML without modifying it.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct YamlConnection {
    pub endpoint: String,
    pub secret: String,
    pub proxy_port: u16,
    pub has_tun: bool,
    pub tun_enabled: bool,
    pub global_ua: String,
}

impl YamlConnection {
    pub fn controller_settings(&self) -> ControllerSettings {
        ControllerSettings {
            url: self.endpoint.clone(),
            secret: self.secret.clone(),
        }
    }

    pub fn web_url(&self) -> Option<String> {
        self.controller_settings().web_ui_url()
    }
}

#[derive(Debug, Deserialize)]
struct RawListener {
    #[serde(default, rename = "type")]
    kind: String,
    #[serde(default)]
    port: i64,
    #[serde(default)]
    listen: String,
}

#[derive(Debug, Deserialize)]
struct RawYamlConfig {
    #[serde(default, rename = "external-controller")]
    controller: String,
    #[serde(default)]
    secret: String,
    #[serde(default, rename = "mixed-port")]
    mixed_port: i64,
    #[serde(default)]
    port: i64,
    #[serde(default)]
    listeners: Vec<RawListener>,
    #[serde(default, rename = "global-ua")]
    global_ua: String,
    #[serde(default)]
    tun: Option<serde_yaml_ng::Value>,
}

fn valid_port(p: i64) -> Option<u16> {
    if (1..=65535).contains(&p) {
        Some(p as u16)
    } else {
        None
    }
}

fn is_local_listen(listen: &str) -> bool {
    let host = listen
        .trim()
        .trim_matches(|c| c == '[' || c == ']')
        .to_ascii_lowercase();
    matches!(
        host.as_str(),
        "" | "0.0.0.0" | "::" | "*" | "127.0.0.1" | "localhost" | "::1"
    )
}

fn pick_proxy_port(mixed_port: i64, port: i64, listeners: &[RawListener]) -> u16 {
    if let Some(p) = valid_port(mixed_port) {
        return p;
    }
    if let Some(p) = valid_port(port) {
        return p;
    }
    let mut http_port = 0u16;
    for l in listeners {
        let Some(p) = valid_port(l.port) else {
            continue;
        };
        if !is_local_listen(&l.listen) {
            continue;
        }
        match l.kind.trim().to_ascii_lowercase().as_str() {
            "mixed" => return p,
            "http" if http_port == 0 => http_port = p,
            _ => {}
        }
    }
    http_port
}

pub fn read_yaml_connection(data: &[u8]) -> Result<YamlConnection> {
    let raw: RawYamlConfig =
        serde_yaml_ng::from_slice(data).context("Failed to parse Mihomo YAML")?;
    let proxy_port = pick_proxy_port(raw.mixed_port, raw.port, &raw.listeners);
    let (has_tun, tun_enabled) = match &raw.tun {
        Some(val) if !val.is_null() => {
            let enabled = val
                .get("enable")
                .and_then(serde_yaml_ng::Value::as_bool)
                .unwrap_or(false);
            (true, enabled)
        }
        _ => (false, false),
    };
    let global_ua = raw.global_ua.trim().to_string();

    let ctrl = raw.controller.trim();
    if ctrl.is_empty() {
        return Ok(YamlConnection {
            endpoint: String::new(),
            secret: raw.secret,
            proxy_port,
            has_tun,
            tun_enabled,
            global_ua,
        });
    }

    let endpoint_str = if ctrl.contains("://") {
        ctrl.to_string()
    } else {
        format!("http://{ctrl}")
    };
    let mut parsed =
        Url::parse(&endpoint_str).map_err(|_| anyhow!("Invalid external-controller address"))?;
    if parsed.host_str().is_none() || (parsed.scheme() != "http" && parsed.scheme() != "https") {
        return Err(anyhow!("Invalid external-controller address"));
    }
    match parsed.host_str() {
        Some("0.0.0.0") | Some("*") => {
            let _ = parsed.set_host(Some("127.0.0.1"));
        }
        Some("::") | Some("[::]") => {
            let _ = parsed.set_host(Some("[::1]"));
        }
        _ => {}
    }

    Ok(YamlConnection {
        endpoint: parsed.to_string().trim_end_matches('/').to_string(),
        secret: raw.secret,
        proxy_port,
        has_tun,
        tun_enabled,
        global_ua,
    })
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct VersionInfo {
    #[serde(default)]
    pub version: String,
    #[serde(default)]
    pub meta: bool,
    #[serde(default)]
    pub premium: bool,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct TunSection {
    #[serde(default)]
    pub enable: bool,
    #[serde(default)]
    pub stack: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct DnsSection {
    #[serde(default)]
    pub enable: bool,
    #[serde(default, rename = "enhanced-mode")]
    pub enhanced_mode: String,
    #[serde(default, rename = "fake-ip-range")]
    pub fake_ip_range: String,
    #[serde(default, rename = "fake-ip-range6")]
    pub fake_ip_range6: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct KernelConfig {
    #[serde(default)]
    pub mode: String,
    #[serde(default, rename = "allow-lan")]
    pub allow_lan: bool,
    #[serde(default, rename = "mixed-port")]
    pub mixed_port: u16,
    #[serde(default)]
    pub port: u16,
    #[serde(default)]
    pub tun: TunSection,
    #[serde(default)]
    pub dns: DnsSection,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct ConnectionMetadata {
    #[serde(default)]
    pub network: String,
    #[serde(default, rename = "type")]
    pub inbound_type: String,
    #[serde(default, rename = "sourceIP")]
    pub source_ip: String,
    #[serde(default, rename = "sourcePort")]
    pub source_port: String,
    #[serde(default, rename = "destinationIP")]
    pub destination_ip: String,
    #[serde(default, rename = "destinationPort")]
    pub destination_port: String,
    #[serde(default, rename = "remoteDestination")]
    pub remote_destination: String,
    #[serde(default)]
    pub host: String,
    #[serde(default, rename = "sniffHost")]
    pub sniff_host: String,
    #[serde(default, rename = "dnsMode")]
    pub dns_mode: String,
    #[serde(default)]
    pub process: String,
    #[serde(default, rename = "processPath")]
    pub process_path: String,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct RawConnection {
    #[serde(default)]
    pub id: String,
    #[serde(default)]
    pub upload: i64,
    #[serde(default)]
    pub download: i64,
    #[serde(default)]
    pub start: String,
    #[serde(default)]
    pub chains: Vec<String>,
    #[serde(default)]
    pub rule: String,
    #[serde(default, rename = "rulePayload")]
    pub rule_payload: String,
    #[serde(default)]
    pub metadata: ConnectionMetadata,
}

#[derive(Debug, Clone, Deserialize, Default)]
pub struct ConnectionsSnapshot {
    #[serde(default)]
    pub connections: Vec<RawConnection>,
    #[serde(default, rename = "uploadTotal")]
    pub upload_total: i64,
    #[serde(default, rename = "downloadTotal")]
    pub download_total: i64,
    #[serde(default)]
    pub memory: i64,
}

#[derive(Debug, Clone)]
pub struct ResolvedConnection {
    pub id: String,
    pub source_ip: String,
    pub host: String,
    pub destination_ip: String,
    pub destination_port: String,
    pub process: String,
    pub process_path: String,
    pub outbound: String,
    pub chains: Vec<String>,
    pub rule_group: String,
    pub dns_mode: String,
    pub network: String,
    pub inbound_type: String,
    pub sniff_host: String,
    pub start: String,
    pub upload: i64,
    pub download: i64,
}

#[derive(Debug, Clone)]
pub struct FakeIpDetector {
    nets: Vec<IpNet>,
}

impl Default for FakeIpDetector {
    fn default() -> Self {
        Self::new(&[])
    }
}

impl FakeIpDetector {
    pub fn new(extra_cidrs: &[&str]) -> Self {
        let defaults = ["198.18.0.0/15", "fc00::/18"];
        let mut nets = Vec::new();
        for raw in defaults.iter().chain(extra_cidrs.iter()) {
            let trimmed = raw.trim();
            if trimmed.is_empty() {
                continue;
            }
            if let Ok(net) = trimmed.parse::<IpNet>()
                && !nets.contains(&net)
            {
                nets.push(net);
            }
        }
        Self { nets }
    }

    pub fn is_fake_ip(&self, ip_str: &str) -> bool {
        let Ok(ip) = ip_str.trim().parse::<IpAddr>() else {
            return false;
        };
        self.nets.iter().any(|cidr| cidr.contains(&ip))
    }

    pub fn resolve_connection(&self, conn: &RawConnection) -> ResolvedConnection {
        let meta = &conn.metadata;
        let raw_host = meta.host.trim();
        let sniff_host = meta.sniff_host.trim();
        let remote_dest = meta.remote_destination.trim();
        let dest_ip = meta.destination_ip.trim();

        let raw_dns = meta.dns_mode.trim().to_ascii_lowercase();
        let is_fake = raw_dns == DNS_MODE_FAKE_IP || self.is_fake_ip(dest_ip);

        let dns_mode = if is_fake {
            if raw_host.is_empty() && sniff_host.is_empty() {
                DNS_MODE_FAKE_IP_UNRESOLVED
            } else {
                DNS_MODE_FAKE_IP
            }
        } else if raw_dns == DNS_MODE_REDIR_HOST {
            DNS_MODE_REDIR_HOST
        } else {
            DNS_MODE_NORMAL
        }
        .to_string();

        let host = first_non_empty(&[raw_host, sniff_host, remote_dest, dest_ip, "Unknown"]);

        let display_dest_ip =
            if !remote_dest.is_empty() && (dest_ip.is_empty() || self.is_fake_ip(dest_ip)) {
                remote_dest.to_string()
            } else {
                dest_ip.to_string()
            };

        let mut process = meta.process.trim().to_string();
        if process.is_empty() && !meta.process_path.trim().is_empty() {
            process = process_basename(&meta.process_path);
        }
        if process.is_empty() {
            process = "Unknown".to_string();
        }

        let network = {
            let n = meta.network.trim().to_ascii_lowercase();
            if n.is_empty() { "unknown".into() } else { n }
        };

        let chains = sanitize_chains(&conn.chains);
        let outbound = chains
            .first()
            .cloned()
            .unwrap_or_else(|| DIRECT_OUTBOUND.to_string());

        ResolvedConnection {
            id: conn.id.clone(),
            source_ip: if meta.source_ip.trim().is_empty() {
                "Inner".into()
            } else {
                meta.source_ip.trim().into()
            },
            host,
            destination_ip: display_dest_ip,
            destination_port: meta.destination_port.trim().into(),
            process,
            process_path: meta.process_path.trim().into(),
            outbound,
            chains,
            rule_group: rule_group_label(&conn.rule, &conn.rule_payload),
            dns_mode,
            network,
            inbound_type: meta.inbound_type.trim().into(),
            sniff_host: sniff_host.into(),
            start: conn.start.clone(),
            upload: conn.upload,
            download: conn.download,
        }
    }
}

pub fn is_fake_ip_mode(mode: &str) -> bool {
    mode == DNS_MODE_FAKE_IP || mode == DNS_MODE_FAKE_IP_UNRESOLVED
}

pub fn rule_group_label(rule: &str, payload: &str) -> String {
    let r = rule.trim().to_ascii_lowercase();
    let p = payload.trim();
    if r.is_empty() {
        UNKNOWN_RULE_GROUP.into()
    } else if p.is_empty() {
        r
    } else {
        format!("{r}:{p}")
    }
}

pub fn sanitize_chains(chains: &[String]) -> Vec<String> {
    let cleaned: Vec<String> = chains
        .iter()
        .map(|s| s.trim())
        .filter(|s| !s.is_empty())
        .map(ToString::to_string)
        .collect();
    if cleaned.is_empty() {
        vec![DIRECT_OUTBOUND.to_string()]
    } else {
        cleaned
    }
}

pub fn is_direct_connection(chains: &[String]) -> bool {
    sanitize_chains(chains)
        .iter()
        .any(|hop| hop.eq_ignore_ascii_case(DIRECT_OUTBOUND))
}

pub fn process_basename(raw: &str) -> String {
    let trimmed = raw.trim().trim_end_matches(['/', '\\']);
    if trimmed.is_empty() {
        return String::new();
    }
    match trimmed.rfind(['/', '\\']) {
        Some(idx) => trimmed[idx + 1..].to_string(),
        None => trimmed.to_string(),
    }
}

pub fn normalize_host(raw: &str) -> String {
    let mut host = raw.trim();
    if host.is_empty() {
        return String::new();
    }
    // Strip optional :port for IPv4/domain (avoid stripping IPv6 colons)
    if let Some((h, port_part)) = host.rsplit_once(':')
        && !h.contains(':')
        && port_part.chars().all(|c| c.is_ascii_digit())
    {
        host = h;
    }
    host = host.trim_matches(|c| c == '[' || c == ']');
    if host.parse::<IpAddr>().is_ok() {
        return host.to_string();
    }
    let lowered = host.trim_end_matches('.').to_ascii_lowercase();
    if !lowered.contains('.') {
        return lowered;
    }
    if let Some(domain) = psl::domain(lowered.as_bytes())
        && let Ok(s) = std::str::from_utf8(domain.as_bytes())
    {
        return s.to_string();
    }
    lowered
}

fn first_non_empty(values: &[&str]) -> String {
    for v in values {
        let t = v.trim();
        if !t.is_empty() {
            return t.to_string();
        }
    }
    String::new()
}

#[derive(Clone)]
pub struct MihomoClient {
    http: reqwest::Client,
}

impl Default for MihomoClient {
    fn default() -> Self {
        Self::new()
    }
}

impl MihomoClient {
    pub fn new() -> Self {
        let http = reqwest::Client::builder()
            .no_proxy()
            .timeout(Duration::from_secs(10))
            .build()
            .expect("build reqwest client");
        Self { http }
    }

    fn auth_headers(secret: &str) -> HeaderMap {
        let mut headers = HeaderMap::new();
        if !secret.is_empty()
            && let Ok(v) = HeaderValue::from_str(&format!("Bearer {secret}"))
        {
            headers.insert(AUTHORIZATION, v);
        }
        headers
    }

    pub async fn get_version(&self, settings: &ControllerSettings) -> Result<VersionInfo> {
        let s = settings.normalized();
        let resp = self
            .http
            .get(format!("{}/version", s.url))
            .headers(Self::auth_headers(&s.secret))
            .send()
            .await?
            .error_for_status()?;
        Ok(resp.json().await?)
    }

    pub async fn get_configs(&self, settings: &ControllerSettings) -> Result<KernelConfig> {
        let s = settings.normalized();
        let resp = self
            .http
            .get(format!("{}/configs", s.url))
            .headers(Self::auth_headers(&s.secret))
            .send()
            .await?
            .error_for_status()?;
        Ok(resp.json().await?)
    }

    pub async fn patch_tun(&self, settings: &ControllerSettings, enabled: bool) -> Result<()> {
        let s = settings.normalized();
        self.http
            .patch(format!("{}/configs", s.url))
            .headers(Self::auth_headers(&s.secret))
            .json(&serde_json::json!({ "tun": { "enable": enabled } }))
            .send()
            .await?
            .error_for_status()?;
        Ok(())
    }

    pub async fn get_connections(
        &self,
        settings: &ControllerSettings,
    ) -> Result<ConnectionsSnapshot> {
        let s = settings.normalized();
        let resp = self
            .http
            .get(format!("{}/connections", s.url))
            .headers(Self::auth_headers(&s.secret))
            .send()
            .await?
            .error_for_status()?;
        Ok(resp.json().await?)
    }

    pub async fn close_connection(&self, settings: &ControllerSettings, id: &str) -> Result<()> {
        let s = settings.normalized();
        let mut url = Url::parse(&s.url)?;
        url.path_segments_mut()
            .map_err(|_| anyhow!("invalid controller url"))?
            .extend(["connections", id]);
        self.http
            .delete(url)
            .headers(Self::auth_headers(&s.secret))
            .send()
            .await?
            .error_for_status()?;
        Ok(())
    }

    pub async fn close_all_connections(&self, settings: &ControllerSettings) -> Result<()> {
        let s = settings.normalized();
        self.http
            .delete(format!("{}/connections", s.url))
            .headers(Self::auth_headers(&s.secret))
            .send()
            .await?
            .error_for_status()?;
        Ok(())
    }

    pub async fn stream_connections<F>(
        &self,
        settings: &ControllerSettings,
        mut shutdown: watch::Receiver<bool>,
        mut on_snapshot: F,
    ) -> Result<()>
    where
        F: FnMut(ConnectionsSnapshot) + Send,
    {
        let ws_url = build_ws_url(settings, "connections", &[])?;
        let mut req = ws_url.into_client_request()?;
        let s = settings.normalized();
        if !s.secret.is_empty() {
            req.headers_mut()
                .insert("Authorization", format!("Bearer {}", s.secret).parse()?);
        }

        let (mut ws_stream, _) = tokio::time::timeout(
            Duration::from_secs(8),
            tokio_tungstenite::connect_async(req),
        )
        .await
        .context("WebSocket /connections connect timeout")??;

        loop {
            tokio::select! {
                _ = shutdown.changed() => {
                    if *shutdown.borrow() {
                        return Ok(());
                    }
                }
                msg = ws_stream.next() => {
                    match msg {
                        Some(Ok(tokio_tungstenite::tungstenite::Message::Text(text))) => {
                            if let Ok(snap) = serde_json::from_str::<ConnectionsSnapshot>(&text) {
                                on_snapshot(snap);
                            }
                        }
                        Some(Ok(tokio_tungstenite::tungstenite::Message::Close(_))) | None => {
                            return Err(anyhow!("WebSocket /connections closed"));
                        }
                        Some(Err(e)) => return Err(e.into()),
                        _ => {}
                    }
                }
            }
        }
    }
}

fn build_ws_url(
    settings: &ControllerSettings,
    segment: &str,
    extra_query: &[(&str, &str)],
) -> Result<String> {
    let s = settings.normalized();
    let mut url = Url::parse(&s.url).context("Parse controller URL")?;
    let ws_scheme = match url.scheme() {
        "https" => "wss",
        _ => "ws",
    };
    url.set_scheme(ws_scheme)
        .map_err(|_| anyhow!("Failed to set ws scheme"))?;
    url.path_segments_mut()
        .map_err(|_| anyhow!("Invalid controller URL"))?
        .push(segment);
    {
        let mut q = url.query_pairs_mut();
        if !s.secret.is_empty() {
            q.append_pair("token", &s.secret);
        }
        for (k, v) in extra_query {
            q.append_pair(k, v);
        }
    }
    Ok(url.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn yaml_connection_parses_wildcard_and_tun() {
        let yaml = br#"
mixed-port: 7897
external-controller: 0.0.0.0:9090
secret: "my-secret"
global-ua: "clash.meta"
tun:
  enable: true
  stack: mixed
"#;
        let conn = read_yaml_connection(yaml).expect("parse yaml");
        assert_eq!(conn.endpoint, "http://127.0.0.1:9090");
        assert_eq!(conn.secret, "my-secret");
        assert_eq!(conn.proxy_port, 7897);
        assert!(conn.has_tun);
        assert!(conn.tun_enabled);
        assert_eq!(conn.global_ua, "clash.meta");
    }

    #[test]
    fn fake_ip_detection_and_resolution() {
        let det = FakeIpDetector::new(&[]);
        assert!(det.is_fake_ip("198.18.0.42"));
        assert!(!det.is_fake_ip("1.1.1.1"));

        let conn = RawConnection {
            id: "1".into(),
            chains: vec!["HK-01".into(), "Proxy".into()],
            rule: "DOMAIN-SUFFIX".into(),
            rule_payload: "github.com".into(),
            metadata: ConnectionMetadata {
                destination_ip: "198.18.0.15".into(),
                remote_destination: "140.82.112.4".into(),
                host: "".into(),
                sniff_host: "api.github.com".into(),
                process_path: r"C:\Program Files\Git\usr\bin\ssh.exe".into(),
                network: "TCP".into(),
                ..Default::default()
            },
            ..Default::default()
        };
        let resolved = det.resolve_connection(&conn);
        assert_eq!(resolved.dns_mode, DNS_MODE_FAKE_IP);
        assert_eq!(resolved.host, "api.github.com");
        assert_eq!(resolved.destination_ip, "140.82.112.4");
        assert_eq!(resolved.process, "ssh.exe");
        assert_eq!(resolved.outbound, "HK-01");
        assert_eq!(resolved.rule_group, "domain-suffix:github.com");
    }

    #[test]
    fn host_normalization_etld_plus_one() {
        assert_eq!(normalize_host("api.github.com"), "github.com");
        assert_eq!(normalize_host("a.b.com.cn:443"), "b.com.cn");
        assert_eq!(normalize_host("192.168.1.1"), "192.168.1.1");
    }
}
