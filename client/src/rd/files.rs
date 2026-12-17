//! File browser jobs ("fs") from the console: list a folder, send a file to
//! the server, fetch a file from it, create a folder, delete. They run as
//! SYSTEM like scripts and are signed by the job key like every job.
//! Transfers use PowerShell's Invoke-WebRequest, like updates, so they go
//! through the same TLS and proxy settings.
//!
//! The protocol matches `server/internal/api/files.go`.

use super::agent::{api, device_sign, now};
use super::fleet::{file_sha256, powershell, ps_quote};
use hbb_common::config::Config;
use serde::Deserialize;
use std::{
    path::{Path, PathBuf},
    time::{Duration, UNIX_EPOCH},
};

const MAX_ENTRIES: usize = 2000;
const MAX_FILE: u64 = 1 << 30;

#[derive(Deserialize)]
struct FsBody {
    op: String,
    #[serde(default)]
    path: String,
    #[serde(default)]
    url: String,
    #[serde(default)]
    sha256: String,
    #[serde(default)]
    overwrite: bool,
}

/// Runs a file job; returns (ok, exit code, output) like a script.
pub fn run(job_id: i64, body: &str) -> (bool, i32, String) {
    let b: FsBody = match serde_json::from_str(body) {
        Ok(b) => b,
        Err(e) => return (false, -1, format!("bad file job: {}", e)),
    };
    let res = match b.op.as_str() {
        "list" => list(&b.path),
        "get" => get(job_id, &b.path),
        "put" => put(&b),
        "mkdir" => std::fs::create_dir_all(&b.path)
            .map(|_| format!("Created {}", b.path))
            .map_err(|e| e.to_string()),
        "delete" => delete(&b.path),
        other => Err(format!("unknown file operation {}", other)),
    };
    match res {
        Ok(out) => (true, 0, out),
        Err(e) => (false, 1, e),
    }
}

fn mtime(m: &std::fs::Metadata) -> i64 {
    m.modified()
        .ok()
        .and_then(|t| t.duration_since(UNIX_EPOCH).ok())
        .map(|d| d.as_secs() as i64)
        .unwrap_or_default()
}

fn list(path: &str) -> Result<String, String> {
    if path.trim().is_empty() {
        // "This PC": the drives
        let mut entries = Vec::new();
        for c in b'A'..=b'Z' {
            let root = format!("{}:\\", c as char);
            if Path::new(&root).exists() {
                entries.push(serde_json::json!({ "name": format!("{}:", c as char), "dir": true, "size": 0, "mtime": 0 }));
            }
        }
        return Ok(serde_json::json!({ "path": "", "entries": entries }).to_string());
    }
    let mut dir = PathBuf::from(path);
    if path.len() == 2 && path.ends_with(':') {
        dir = PathBuf::from(format!("{}\\", path));
    }
    let rd = std::fs::read_dir(&dir).map_err(|e| format!("{}: {}", dir.display(), e))?;
    let mut entries = Vec::new();
    let mut truncated = false;
    for e in rd.flatten() {
        if entries.len() >= MAX_ENTRIES {
            truncated = true;
            break;
        }
        let name = e.file_name().to_string_lossy().into_owned();
        let (is_dir, size, mt) = match e.metadata() {
            Ok(m) => (m.is_dir(), if m.is_dir() { 0 } else { m.len() }, mtime(&m)),
            Err(_) => (false, 0, 0),
        };
        entries.push(serde_json::json!({ "name": name, "dir": is_dir, "size": size, "mtime": mt }));
    }
    Ok(serde_json::json!({ "path": dir.display().to_string(), "entries": entries, "truncated": truncated }).to_string())
}

fn delete(path: &str) -> Result<String, String> {
    let p = Path::new(path);
    if p.parent().is_none() || path.trim_end_matches(['\\', '/']).len() <= 2 {
        return Err("Refusing to delete a drive".into());
    }
    let m = std::fs::symlink_metadata(p).map_err(|e| format!("{}: {}", path, e))?;
    if m.is_dir() {
        std::fs::remove_dir_all(p)
    } else {
        std::fs::remove_file(p)
    }
    .map_err(|e| format!("{}: {}", path, e))?;
    Ok(format!("Deleted {}", path))
}

fn ps_str(s: &str) -> String {
    format!("'{}'", s.replace('\'', "''"))
}

const PS_PRELUDE: &str =
    "$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; \
     [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; ";

fn get(job_id: i64, path: &str) -> Result<String, String> {
    let p = Path::new(path);
    let m = std::fs::metadata(p).map_err(|e| format!("{}: {}", path, e))?;
    if m.is_dir() {
        return Err("That is a folder. Download a file.".into());
    }
    if m.len() > MAX_FILE {
        return Err("The file is larger than 1 GB".into());
    }
    let sum = file_sha256(p)?;
    let id = Config::get_id();
    let ts = now().to_string();
    let sig = device_sign(&format!("rd-file\n{}\n{}\n{}\n{}", id, job_id, sum, ts))
        .ok_or("no device key")?;
    let script = format!(
        "{}Invoke-WebRequest -UseBasicParsing -Method Post -Uri {} -InFile {} -ContentType 'application/octet-stream' \
         -Headers @{{ 'X-RD-ID' = {}; 'X-RD-Job' = '{}'; 'X-RD-TS' = '{}'; 'X-RD-SHA256' = '{}'; 'X-RD-Sig' = {} }} | Out-Null",
        PS_PRELUDE,
        ps_str(&format!("{}/api/agent/file", api())),
        ps_quote(p),
        ps_str(&id),
        job_id,
        ts,
        sum,
        ps_str(&sig)
    );
    let (ok, _, out) = powershell(&script, Duration::from_secs(1800));
    if !ok {
        return Err(format!("sending the file failed: {}", out.trim()));
    }
    Ok(serde_json::json!({ "name": p.file_name().map(|n| n.to_string_lossy().into_owned()).unwrap_or_default(), "size": m.len(), "sha256": sum }).to_string())
}

fn put(b: &FsBody) -> Result<String, String> {
    if !b.url.starts_with("/api/agent/file/") || b.sha256.len() != 64 {
        return Err("bad upload job".into());
    }
    let target = Path::new(&b.path);
    if target.exists() && !b.overwrite {
        return Err(format!("{} already exists", b.path));
    }
    if let Some(dir) = target.parent() {
        std::fs::create_dir_all(dir).map_err(|e| format!("{}: {}", dir.display(), e))?;
    }
    let part = PathBuf::from(format!("{}.rdpart", b.path));
    let script = format!(
        "{}Invoke-WebRequest -UseBasicParsing -Uri {} -OutFile {}",
        PS_PRELUDE,
        ps_str(&format!("{}{}", api(), b.url)),
        ps_quote(&part)
    );
    let (ok, _, out) = powershell(&script, Duration::from_secs(1800));
    if !ok {
        std::fs::remove_file(&part).ok();
        return Err(format!("download failed: {}", out.trim()));
    }
    let got = file_sha256(&part)?;
    if !got.eq_ignore_ascii_case(&b.sha256) {
        std::fs::remove_file(&part).ok();
        return Err("the file does not match the signed SHA-256".into());
    }
    if target.exists() {
        std::fs::remove_file(target).map_err(|e| format!("{}: {}", b.path, e))?;
    }
    std::fs::rename(&part, target).map_err(|e| format!("{}: {}", b.path, e))?;
    let size = std::fs::metadata(target)
        .map(|m| m.len())
        .unwrap_or_default();
    Ok(format!("Saved {} bytes to {}", size, b.path))
}
