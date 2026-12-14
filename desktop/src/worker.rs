use std::collections::hash_map::DefaultHasher;
use std::env;
use std::ffi::OsStr;
use std::fs;
use std::hash::{Hash, Hasher};
use std::path::{Path, PathBuf};
use std::process::Command;
use std::time::Instant;

use pdf_inspector::{MarkdownOptions, PdfOptions};
use serde::Deserialize;
use uuid::Uuid;

use crate::models::{EnvironmentInfo, ParseResult, RenderedPage, ReviewBlock};

/// A child process without a console window of its own: the release build is
/// a GUI app, and every Python call would otherwise flash a terminal.
fn command(program: impl AsRef<OsStr>) -> Command {
    let mut cmd = Command::new(program);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    cmd
}

#[derive(Debug, Deserialize)]
struct MineruWorkerOutput {
    markdown: String,
    page_count: u32,
    elapsed_ms: u64,
    #[serde(default)]
    blocks: Vec<ReviewBlock>,
    #[serde(default)]
    ocr_pages: Vec<u32>,
}

#[derive(Debug, Deserialize)]
struct RenderWorkerOutput {
    page: u32,
    page_count: u32,
    width: u32,
    height: u32,
    image_path: String,
}

/// The Python worker ships in `ocr-worker/` beside the executable; during
/// development it is found from the working directory instead.
pub fn find_worker_script() -> PathBuf {
    let beside_exe = env::current_exe()
        .ok()
        .and_then(|exe| exe.parent().map(|dir| dir.join("ocr-worker/run_ocr.py")));
    let candidates = beside_exe.into_iter().chain([
        PathBuf::from("ocr-worker/run_ocr.py"),
        PathBuf::from("desktop/ocr-worker/run_ocr.py"),
        PathBuf::from("../ocr-worker/run_ocr.py"),
    ]);
    for candidate in candidates {
        if candidate.exists() {
            return candidate;
        }
    }
    PathBuf::from("ocr-worker/run_ocr.py")
}

fn worker_dir() -> PathBuf {
    find_worker_script()
        .parent()
        .map(Path::to_path_buf)
        .unwrap_or_else(|| PathBuf::from("ocr-worker"))
}

fn venv_python_in(venv: &Path) -> PathBuf {
    if cfg!(windows) {
        venv.join("Scripts").join("python.exe")
    } else {
        venv.join("bin").join("python")
    }
}

/// The user's local app data, so the app itself can live in a folder it cannot
/// write to.
pub fn data_dir() -> PathBuf {
    env::var_os("LOCALAPPDATA")
        .map(|dir| PathBuf::from(dir).join("Prelude Studio"))
        .or_else(|| {
            env::var_os("HOME").map(|home| PathBuf::from(home).join(".local/share/prelude-studio"))
        })
        .unwrap_or_else(worker_dir)
}

/// Where the app keeps MinerU's Python environment.
fn venv_dir() -> PathBuf {
    let venv = data_dir().join("venv");
    // Development checkouts may already hold one beside the worker.
    let legacy = worker_dir().join(".venv");
    if !venv_python_in(&venv).exists() && venv_python_in(&legacy).exists() {
        return legacy;
    }
    venv
}

fn venv_python_path() -> PathBuf {
    venv_python_in(&venv_dir())
}

/// Python versions MinerU 4.3 supports, in the order to prefer them.
const SUPPORTED_PYTHONS: [(u32, u32); 4] = [(3, 12), (3, 13), (3, 11), (3, 14)];
pub const SUPPORTED_PYTHON_RANGE: &str = "3.11–3.14";

/// A Python installed on this machine that MinerU can run on.
#[derive(Debug, Clone)]
pub struct SystemPython {
    pub executable: PathBuf,
    pub version: (u32, u32),
}

impl SystemPython {
    fn lockfile(&self) -> PathBuf {
        let (major, minor) = self.version;
        worker_dir()
            .join("locks")
            .join(format!("py{major}.{minor}.txt"))
    }
}

/// Asks one interpreter for its version and real path. The Microsoft Store
/// `python.exe` placeholder fails here, so it never counts as installed.
fn probe_python(program: &str, args: &[&str]) -> Option<SystemPython> {
    let output = command(program)
        .args(args)
        .args([
            "-c",
            "import sys; print(sys.version_info[0], sys.version_info[1], sys.executable)",
        ])
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    let text = String::from_utf8_lossy(&output.stdout);
    let mut parts = text.trim().splitn(3, ' ');
    let major = parts.next()?.parse().ok()?;
    let minor = parts.next()?.parse().ok()?;
    let executable = PathBuf::from(parts.next()?);
    SUPPORTED_PYTHONS
        .contains(&(major, minor))
        .then_some(SystemPython {
            executable,
            version: (major, minor),
        })
}

/// Finds a supported Python: through the `py` launcher by version first, then
/// whatever `python` is on PATH.
pub fn find_system_python() -> Option<SystemPython> {
    let launcher = SUPPORTED_PYTHONS.iter().find_map(|(major, minor)| {
        cfg!(windows)
            .then(|| probe_python("py", &[&format!("-{major}.{minor}")]))
            .flatten()
    });
    launcher
        .or_else(|| probe_python("python", &[]))
        .or_else(|| probe_python("python3", &[]))
}

pub fn missing_python_message() -> String {
    format!(
        "Máy chưa có Python {SUPPORTED_PYTHON_RANGE}, nên chưa cài được MinerU.\n\
         Cài Python 3.12 từ python.org (chọn \"Add python.exe to PATH\"), rồi mở lại app.\n\
         Trong lúc đó vẫn trích xuất được chữ bằng pdf-inspector, nhưng chưa xem được trang PDF."
    )
}

fn find_mineru_kit_for_python(python: &str) -> Option<PathBuf> {
    let py_path = Path::new(python);
    if let Some(dir) = py_path.parent() {
        let name = if cfg!(windows) {
            "mineru-kit.exe"
        } else {
            "mineru-kit"
        };
        let candidate = dir.join(name);
        if candidate.exists() {
            return Some(candidate);
        }
    }
    None
}

pub fn resolve_python_executable(override_path: Option<&str>) -> String {
    if let Some(custom) = override_path.map(str::trim).filter(|s| !s.is_empty()) {
        return custom.to_owned();
    }
    if let Ok(from_env) = env::var("MINERU_PYTHON") {
        let trimmed = from_env.trim();
        if !trimmed.is_empty() {
            return trimmed.to_owned();
        }
    }

    let venv_py = venv_python_path();
    if venv_py.exists() {
        return venv_py.display().to_string();
    }

    if cfg!(windows) {
        "python".to_owned()
    } else {
        "python3".to_owned()
    }
}

fn detect_gpu_name() -> Option<String> {
    let output = command("nvidia-smi")
        .args(["--query-gpu=name,memory.total", "--format=csv,noheader"])
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    let text = String::from_utf8_lossy(&output.stdout);
    let first_line = text.lines().next()?.trim();
    (!first_line.is_empty()).then(|| first_line.to_owned())
}

fn check_mineru_version(python: &str) -> Option<String> {
    let output = command(python)
        .args([
            "-c",
            "from importlib.metadata import version; import mineru; print(version('mineru'))",
        ])
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    let version = String::from_utf8_lossy(&output.stdout).trim().to_owned();
    (!version.is_empty()).then_some(version)
}

fn check_standard_models_ready(python: &str) -> bool {
    let mut cmd = if let Some(kit) = find_mineru_kit_for_python(python) {
        command(kit)
    } else {
        let mut c = command(python);
        c.args(["-m", "mineru.kit.main"]);
        c
    };
    cmd.args(["models", "verify", "--tier", "standard"])
        .output()
        .is_ok_and(|out| out.status.success())
}

pub fn check_environment(python_override: Option<&str>) -> EnvironmentInfo {
    let python = resolve_python_executable(python_override);
    let python_available = command(&python)
        .arg("--version")
        .output()
        .is_ok_and(|out| out.status.success());
    let mineru_version = if python_available {
        check_mineru_version(&python)
    } else {
        None
    };
    let models_ready = if mineru_version.is_some() {
        check_standard_models_ready(&python)
    } else {
        false
    };

    let python_missing = mineru_version.is_none() && find_system_python().is_none();

    EnvironmentInfo {
        gpu_name: detect_gpu_name(),
        mineru_version,
        models_ready,
        python_missing,
    }
}

fn has_command(program: &str) -> bool {
    command(program)
        .arg("--version")
        .output()
        .is_ok_and(|out| out.status.success())
}

/// Creates the app's Python environment from the machine's own Python and
/// installs the locked MinerU packages into it. Refuses, rather than
/// downloading a Python, when none is installed.
pub fn ensure_mineru_installed(python_override: Option<&str>) -> Result<String, String> {
    let current = resolve_python_executable(python_override);
    if check_mineru_version(&current).is_some() {
        return Ok(current);
    }

    let system = find_system_python().ok_or_else(missing_python_message)?;
    let lockfile = system.lockfile();
    if !lockfile.exists() {
        return Err(format!(
            "Thiếu {} trong thư mục cài đặt. Hãy cài lại Prelude Studio.",
            lockfile.display()
        ));
    }

    let venv = venv_dir();
    let venv_py = venv_python_in(&venv);
    if !venv_py.exists() {
        // A half-made environment from an interrupted run would fail the same way again.
        if venv.exists() {
            fs::remove_dir_all(&venv)
                .map_err(|e| format!("Không xóa được môi trường cũ {}: {e}", venv.display()))?;
        }
        if let Some(parent) = venv.parent() {
            fs::create_dir_all(parent)
                .map_err(|e| format!("Không tạo được thư mục {}: {e}", parent.display()))?;
        }
        run_step(
            command(&system.executable).args(["-m", "venv"]).arg(&venv),
            "Tạo môi trường Python",
        )?;
    }

    // uv installs the same lockfile several times faster; pip is the fallback.
    let mut install = if has_command("uv") {
        let mut cmd = command("uv");
        cmd.args(["pip", "install", "--python"]).arg(&venv_py);
        cmd
    } else {
        let mut cmd = command(&venv_py);
        cmd.args(["-m", "pip", "install", "--disable-pip-version-check"]);
        cmd
    };
    run_step(install.arg("-r").arg(&lockfile), "Cài đặt MinerU")?;

    Ok(venv_py.display().to_string())
}

fn run_step(cmd: &mut Command, step: &str) -> Result<(), String> {
    let output = cmd.output().map_err(|e| format!("{step} thất bại: {e}"))?;
    if output.status.success() {
        return Ok(());
    }
    // pip reports the cause last; keep the tail so the banner shows it.
    let stderr = String::from_utf8_lossy(&output.stderr);
    let tail: Vec<&str> = stderr.trim().lines().rev().take(6).collect();
    let tail: Vec<&str> = tail.into_iter().rev().collect();
    Err(format!("{step} thất bại:\n{}", tail.join("\n")))
}

/// Ensures `standard` (which also covers `advanced` VLM) local models are downloaded.
pub fn ensure_standard_models(python: &str) -> Result<(), String> {
    if check_standard_models_ready(python) {
        return Ok(());
    }

    let mut cmd = if let Some(kit) = find_mineru_kit_for_python(python) {
        command(kit)
    } else {
        let mut c = command(python);
        c.args(["-m", "mineru.kit.main"]);
        c
    };

    let output = cmd
        .args(["models", "download", "--tier", "standard"])
        .output()
        .map_err(|e| format!("Không chạy được mineru-kit để tải model: {e}"))?;

    if !output.status.success() {
        let err = String::from_utf8_lossy(&output.stderr);
        let out = String::from_utf8_lossy(&output.stdout);
        return Err(format!(
            "Tải model MinerU thất bại:\n{}{}",
            err.trim(),
            out.trim()
        ));
    }

    Ok(())
}

fn fix_legacy_glyphs(text: &str) -> String {
    text.replace('ƣ', "ư").replace('Ƣ', "Ư")
}

pub fn parse_with_rust(path: &Path) -> Result<ParseResult, String> {
    let bytes = fs::read(path).map_err(|e| format!("Không đọc được file PDF: {e}"))?;
    let options = PdfOptions::new().markdown(MarkdownOptions {
        detect_underline: false,
        ..MarkdownOptions::default()
    });
    let result = pdf_inspector::process_pdf_mem_with_options(&bytes, options)
        .map_err(|e| format!("Lỗi pdf-inspector: {e}"))?;

    let markdown = result
        .markdown
        .map(|md| fix_legacy_glyphs(&md))
        .unwrap_or_else(|| {
            "<!-- PDF không có text layer. Hãy chuyển sang MinerU (Standard hoặc Advanced) để trích xuất bằng GPU. -->"
                .to_owned()
        });

    Ok(ParseResult {
        pdf_type: format!("pdf-inspector ({:?})", result.pdf_type),
        page_count: result.page_count,
        elapsed_ms: result.processing_time_ms,
        markdown,
        blocks: Vec::new(),
        ocr_pages: Vec::new(),
    })
}

pub fn parse_with_mineru(
    path: &Path,
    tier: &str,
    ocr_mode: &str,
    start_page: Option<u32>,
    end_page: Option<u32>,
    python_override: Option<&str>,
) -> Result<ParseResult, String> {
    let worker = find_worker_script();
    if !worker.exists() {
        return Err(format!(
            "Không tìm thấy MinerU worker tại {}.",
            worker.display()
        ));
    }

    let python = resolve_python_executable(python_override);
    let started = Instant::now();

    let mut cmd = command(&python);
    cmd.env("PYTHONIOENCODING", "utf-8")
        .arg(&worker)
        .arg("--pdf")
        .arg(path)
        .args(["--tier", tier, "--ocr-mode", ocr_mode]);

    if let Some(start) = start_page {
        cmd.args(["--start-page", &start.to_string()]);
    }
    if let Some(end) = end_page {
        cmd.args(["--end-page", &end.to_string()]);
    }

    let output = cmd
        .output()
        .map_err(|e| format!("Không khởi chạy được Python worker ({python}): {e}"))?;

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(format!("MinerU worker thất bại:\n{}", stderr.trim()));
    }

    let stdout = String::from_utf8_lossy(&output.stdout);
    let mut parsed: MineruWorkerOutput = serde_json::from_str(stdout.trim())
        .map_err(|e| format!("JSON từ MinerU worker không hợp lệ: {e}\nRaw: {stdout}"))?;
    for block in &mut parsed.blocks {
        // The worker numbers blocks by page; a shared draft needs ids no other extraction has.
        block.id = Uuid::new_v4().to_string();
        block.raw_markdown = block.markdown.clone();
    }

    Ok(ParseResult {
        pdf_type: format!("MinerU ({tier})"),
        page_count: parsed.page_count,
        elapsed_ms: parsed.elapsed_ms.max(started.elapsed().as_millis() as u64),
        markdown: parsed.markdown,
        blocks: parsed.blocks,
        ocr_pages: parsed.ocr_pages,
    })
}

pub fn render_pdf_page(
    path: &Path,
    page: u32,
    dpi: u32,
    python_override: Option<&str>,
) -> Result<RenderedPage, String> {
    let worker = find_worker_script();
    if !worker.exists() {
        return Err(format!("Không tìm thấy worker tại {}.", worker.display()));
    }

    let mut hasher = DefaultHasher::new();
    path.to_string_lossy().hash(&mut hasher);
    if let Ok(meta) = fs::metadata(path) {
        meta.len().hash(&mut hasher);
    }
    let key = hasher.finish();
    let cache_dir = env::temp_dir().join("prelude-studio-pages");
    let out_png = cache_dir.join(format!("{key:x}_p{page}_d{dpi}.png"));

    let python = resolve_python_executable(python_override);
    let output = command(&python)
        .env("PYTHONIOENCODING", "utf-8")
        .arg(&worker)
        .arg("--pdf")
        .arg(path)
        .args([
            "--render-page",
            &page.to_string(),
            "--dpi",
            &dpi.to_string(),
        ])
        .arg("--render-out")
        .arg(&out_png)
        .output()
        .map_err(|e| format!("Không render được trang PDF ({python}): {e}"))?;

    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        return Err(format!("Lỗi render PDF:\n{}", stderr.trim()));
    }

    let stdout = String::from_utf8_lossy(&output.stdout);
    let parsed: RenderWorkerOutput = serde_json::from_str(stdout.trim())
        .map_err(|e| format!("JSON render không hợp lệ: {e}"))?;

    Ok(RenderedPage {
        page: parsed.page,
        page_count: parsed.page_count,
        width: parsed.width,
        height: parsed.height,
        image_path: PathBuf::from(parsed.image_path),
    })
}
