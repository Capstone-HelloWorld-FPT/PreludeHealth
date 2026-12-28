use std::collections::hash_map::DefaultHasher;
use std::collections::{HashMap, VecDeque};
use std::env;
use std::ffi::OsStr;
use std::fs;
use std::hash::{Hash, Hasher};
use std::io::{BufRead, BufReader, Write};
use std::net::TcpListener;
use std::path::{Path, PathBuf};
use std::process::{Child, ChildStdin, ChildStdout, Command, Stdio};
use std::sync::atomic::{AtomicBool, AtomicU32, AtomicU64, Ordering};
use std::sync::{Arc, LazyLock, Mutex};
use std::thread;
use std::time::{Duration, Instant, UNIX_EPOCH};

use pdf_inspector::{MarkdownOptions, PdfOptions};
use serde::Deserialize;
use serde_json::Value;
use uuid::Uuid;

use crate::models::{EnvironmentInfo, ParseResult, RenderedPage, ReviewBlock};

const PINNED_UV_VERSION: &str = "0.13.0";
const UV_WINDOWS_URL: &str =
    "https://github.com/astral-sh/uv/releases/download/0.13.0/uv-x86_64-pc-windows-msvc.zip";
const PINNED_LLAMA_TAG: &str = "b13171";
const LLAMA_VULKAN_URL: &str = "https://github.com/ggml-org/llama.cpp/releases/download/b13171/llama-b13171-bin-win-vulkan-x64.zip";
const MANAGED_PYTHON_VERSION: &str = "3.12";
const VLM_MODEL_ALIAS: &str = "PaddleOCR-VL-1.8-0.9B";
const LLAMA_PARALLEL_SLOTS: &str = "2";
const STDERR_TAIL_LIMIT: usize = 40;

type PageCacheKey = (PathBuf, u64, u32, u32);

static NEXT_REQUEST_ID: AtomicU64 = AtomicU64::new(1);
static ACTIVE_OCR_PID: AtomicU32 = AtomicU32::new(0);
static ACTIVE_RENDER_PID: AtomicU32 = AtomicU32::new(0);
static ACTIVE_LLAMA_PID: AtomicU32 = AtomicU32::new(0);
static OCR_CANCELLED: AtomicBool = AtomicBool::new(false);

static OCR_WORKER: LazyLock<Mutex<Option<WorkerProcess>>> = LazyLock::new(|| Mutex::new(None));
static RENDER_WORKER: LazyLock<Mutex<Option<WorkerProcess>>> = LazyLock::new(|| Mutex::new(None));
static LLAMA_SERVER: LazyLock<Mutex<Option<LlamaServer>>> = LazyLock::new(|| Mutex::new(None));
static PAGE_CACHE: LazyLock<Mutex<HashMap<PageCacheKey, RenderedPage>>> =
    LazyLock::new(|| Mutex::new(HashMap::new()));

/// A child process without a console window of its own: the release build is
/// a GUI app, and every child process would otherwise flash a terminal.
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
struct PaddleWorkerOutput {
    markdown: String,
    page_count: u32,
    elapsed_ms: u64,
    #[serde(default)]
    blocks: Vec<ReviewBlock>,
}

#[derive(Debug, Deserialize)]
struct RenderWorkerOutput {
    page: u32,
    page_count: u32,
    width: u32,
    height: u32,
    image_path: String,
}

#[derive(Debug, Deserialize)]
struct HealthOutput {
    paddleocr_version: Option<String>,
    #[serde(default)]
    layout_runtime_ready: bool,
    #[serde(default)]
    models_ready: bool,
    #[serde(default)]
    gguf_ready: bool,
    #[serde(default)]
    gguf_model_path: String,
    #[serde(default)]
    gguf_mmproj_path: String,
}

#[derive(Debug, Deserialize)]
struct DownloadGgufOutput {
    gguf_model_path: String,
    gguf_mmproj_path: String,
}

#[derive(Debug, PartialEq)]
enum NdjsonLine {
    Progress { page: u32, current: u32, total: u32 },
    Ok(Value),
    Err(String),
    Ignore,
}

fn parse_ndjson_line(line: &str, expected_id: u64) -> Result<NdjsonLine, String> {
    let value: Value = serde_json::from_str(line.trim())
        .map_err(|e| format!("JSON từ worker không hợp lệ: {e}\nRaw: {line}"))?;

    if let Some(id) = value.get("id").and_then(Value::as_u64)
        && id != expected_id
    {
        return Ok(NdjsonLine::Ignore);
    }

    if value.get("event").and_then(Value::as_str) == Some("progress") {
        let page = value.get("page").and_then(Value::as_u64).unwrap_or(1) as u32;
        let current = value.get("current").and_then(Value::as_u64).unwrap_or(1) as u32;
        let total = value.get("total").and_then(Value::as_u64).unwrap_or(1) as u32;
        return Ok(NdjsonLine::Progress {
            page,
            current,
            total,
        });
    }

    if value.get("ok").and_then(Value::as_bool) == Some(true) {
        let result = value.get("result").cloned().unwrap_or(Value::Null);
        return Ok(NdjsonLine::Ok(result));
    }

    let err = value
        .get("error")
        .and_then(Value::as_str)
        .unwrap_or("Worker trả về lỗi không xác định")
        .to_owned();
    Ok(NdjsonLine::Err(err))
}

fn spawn_stderr_drain(stderr: std::process::ChildStderr) -> Arc<Mutex<VecDeque<String>>> {
    let stderr_tail = Arc::new(Mutex::new(VecDeque::with_capacity(STDERR_TAIL_LIMIT)));
    let tail_ref = Arc::clone(&stderr_tail);
    thread::spawn(move || {
        let reader = BufReader::new(stderr);
        for line in reader.lines().map_while(Result::ok) {
            if let Ok(mut buf) = tail_ref.lock() {
                if buf.len() >= STDERR_TAIL_LIMIT {
                    buf.pop_front();
                }
                buf.push_back(line);
            }
        }
    });
    stderr_tail
}

fn format_tail(tail: &Mutex<VecDeque<String>>) -> String {
    tail.lock()
        .map(|buf| buf.iter().cloned().collect::<Vec<_>>().join("\n"))
        .unwrap_or_default()
}

struct WorkerProcess {
    python: String,
    child: Child,
    stdin: ChildStdin,
    stdout: BufReader<ChildStdout>,
    stderr_tail: Arc<Mutex<VecDeque<String>>>,
}

impl WorkerProcess {
    fn spawn(python: &str) -> Result<Self, String> {
        let script = find_worker_script();
        if !script.exists() {
            return Err(format!(
                "Không tìm thấy OCR worker tại {}.",
                script.display()
            ));
        }

        let mut cmd = command(python);
        cmd.env("PYTHONIOENCODING", "utf-8")
            .env("PYTHONUNBUFFERED", "1")
            .arg("-u")
            .arg(&script)
            .arg("--serve")
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());

        let mut child = cmd
            .spawn()
            .map_err(|e| format!("Không khởi chạy được Python worker ({python}): {e}"))?;
        crate::job::adopt(&child);

        let stdin = child
            .stdin
            .take()
            .ok_or_else(|| "Không mở được stdin của Python worker.".to_owned())?;
        let stdout = child
            .stdout
            .take()
            .ok_or_else(|| "Không mở được stdout của Python worker.".to_owned())?;
        let stderr = child
            .stderr
            .take()
            .ok_or_else(|| "Không mở được stderr của Python worker.".to_owned())?;

        Ok(Self {
            python: python.to_owned(),
            child,
            stdin,
            stdout: BufReader::new(stdout),
            stderr_tail: spawn_stderr_drain(stderr),
        })
    }

    fn pid(&self) -> u32 {
        self.child.id()
    }

    fn is_alive(&mut self) -> bool {
        matches!(self.child.try_wait(), Ok(None))
    }

    fn recent_stderr(&self) -> String {
        format_tail(&self.stderr_tail)
    }

    fn request(
        &mut self,
        payload: Value,
        mut on_progress: impl FnMut(u32, u32, u32),
    ) -> Result<Value, String> {
        let id = NEXT_REQUEST_ID.fetch_add(1, Ordering::Relaxed);
        let mut req = payload;
        if let Some(obj) = req.as_object_mut() {
            obj.insert("id".to_owned(), Value::from(id));
        }

        let line =
            serde_json::to_string(&req).map_err(|e| format!("Không tạo được JSON request: {e}"))?;
        self.stdin
            .write_all(line.as_bytes())
            .and_then(|_| self.stdin.write_all(b"\n"))
            .and_then(|_| self.stdin.flush())
            .map_err(|e| self.format_io_error("Gửi yêu cầu tới worker thất bại", e))?;

        let mut response_line = String::new();
        loop {
            response_line.clear();
            let n = self
                .stdout
                .read_line(&mut response_line)
                .map_err(|e| self.format_io_error("Đọc phản hồi từ worker thất bại", e))?;
            if n == 0 {
                let tail = self.recent_stderr();
                return Err(if tail.trim().is_empty() {
                    "Python worker đã dừng đột ngột.".to_owned()
                } else {
                    format!("Python worker đã dừng đột ngột:\n{}", tail.trim())
                });
            }

            match parse_ndjson_line(&response_line, id)? {
                NdjsonLine::Ignore => continue,
                NdjsonLine::Progress {
                    page,
                    current,
                    total,
                } => on_progress(page, current, total),
                NdjsonLine::Ok(val) => return Ok(val),
                NdjsonLine::Err(err) => return Err(err),
            }
        }
    }

    fn format_io_error(&self, prefix: &str, err: std::io::Error) -> String {
        let tail = self.recent_stderr();
        if tail.trim().is_empty() {
            format!("{prefix}: {err}")
        } else {
            format!("{prefix}: {err}\n{}", tail.trim())
        }
    }

    fn kill(mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

struct LlamaServer {
    port: u16,
    model_path: String,
    mmproj_path: String,
    child: Child,
    stderr_tail: Arc<Mutex<VecDeque<String>>>,
}

impl LlamaServer {
    fn spawn(exe: &Path, model_path: &str, mmproj_path: &str) -> Result<Self, String> {
        let listener = TcpListener::bind("127.0.0.1:0")
            .map_err(|e| format!("Không tìm được cổng trống cho llama-server: {e}"))?;
        let port = listener
            .local_addr()
            .map_err(|e| format!("Không đọc được cổng llama-server: {e}"))?
            .port();
        drop(listener);

        let mut cmd = command(exe);
        cmd.args([
            "--model",
            model_path,
            "--mmproj",
            mmproj_path,
            "--alias",
            VLM_MODEL_ALIAS,
            "--n-gpu-layers",
            "99",
            "--host",
            "127.0.0.1",
            "--port",
            &port.to_string(),
            "--ctx-size",
            "16384",
            "--parallel",
            LLAMA_PARALLEL_SLOTS,
            "--temp",
            "0",
        ])
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::piped());

        let mut child = cmd
            .spawn()
            .map_err(|e| format!("Không khởi chạy được llama-server: {e}"))?;
        crate::job::adopt(&child);
        let stderr = child
            .stderr
            .take()
            .ok_or_else(|| "Không mở được stderr của llama-server.".to_owned())?;
        let stderr_tail = spawn_stderr_drain(stderr);
        ACTIVE_LLAMA_PID.store(child.id(), Ordering::SeqCst);

        let server = Self {
            port,
            model_path: model_path.to_owned(),
            mmproj_path: mmproj_path.to_owned(),
            child,
            stderr_tail,
        };
        server.wait_ready()
    }

    fn is_alive(&mut self) -> bool {
        matches!(self.child.try_wait(), Ok(None))
    }

    fn base_url(&self) -> String {
        format!("http://127.0.0.1:{}/v1", self.port)
    }

    fn wait_ready(mut self) -> Result<Self, String> {
        //wait_ready consumes & returns Self only on success so failures don't leak a half-started child
        let health_url = format!("http://127.0.0.1:{}/health", self.port);
        let deadline = Instant::now() + Duration::from_secs(60);

        while Instant::now() < deadline {
            if !self.is_alive() {
                let tail = format_tail(&self.stderr_tail);
                ACTIVE_LLAMA_PID.store(0, Ordering::SeqCst);
                return Err(if tail.trim().is_empty() {
                    "llama-server đã dừng khi khởi động.".to_owned()
                } else {
                    format!("llama-server đã dừng khi khởi động:\n{}", tail.trim())
                });
            }
            if ureq::get(&health_url).call().is_ok() {
                return Ok(self);
            }
            thread::sleep(Duration::from_millis(200));
        }

        let tail = format_tail(&self.stderr_tail);
        self.kill();
        Err(if tail.trim().is_empty() {
            "llama-server quá thời gian chờ sẵn sàng (60s).".to_owned()
        } else {
            format!("llama-server quá thời gian chờ sẵn sàng:\n{}", tail.trim())
        })
    }

    fn kill(mut self) {
        ACTIVE_LLAMA_PID.store(0, Ordering::SeqCst);
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

fn ensure_llama_server(model_path: &str, mmproj_path: &str) -> Result<String, String> {
    let exe = ensure_llama_server_binary()?;
    let mut guard = LLAMA_SERVER
        .lock()
        .map_err(|_| "LlamaServer lock bị hỏng trạng thái.".to_owned())?;

    let needs_spawn = match guard.as_mut() {
        Some(server) => {
            server.model_path != model_path
                || server.mmproj_path != mmproj_path
                || !server.is_alive()
        }
        None => true,
    };

    if needs_spawn {
        if let Some(old) = guard.take() {
            old.kill();
        }
        *guard = Some(LlamaServer::spawn(&exe, model_path, mmproj_path)?);
    }

    guard
        .as_ref()
        .map(LlamaServer::base_url)
        .ok_or_else(|| "Không khởi tạo được llama-server.".to_owned())
}

fn kill_pid(pid: u32) {
    if pid == 0 {
        return;
    }
    #[cfg(windows)]
    {
        let _ = command("taskkill")
            .args(["/F", "/T", "/PID", &pid.to_string()])
            .output();
    }
    #[cfg(not(windows))]
    {
        let _ = command("kill").args(["-9", &pid.to_string()]).output();
    }
}

fn run_on_worker(
    slot: &Mutex<Option<WorkerProcess>>,
    pid_tracker: &AtomicU32,
    python: &str,
    payload: Value,
    retry_if_dead: bool,
    mut on_progress: impl FnMut(u32, u32, u32),
) -> Result<Value, String> {
    let mut guard = slot
        .lock()
        .map_err(|_| "Worker lock bị hỏng trạng thái.".to_owned())?;

    let mut attempts = 0;
    loop {
        attempts += 1;
        let needs_spawn = match guard.as_mut() {
            Some(worker) => worker.python != python || !worker.is_alive(),
            None => true,
        };
        if needs_spawn {
            if let Some(old) = guard.take() {
                old.kill();
            }
            *guard = Some(WorkerProcess::spawn(python)?);
        }

        let worker = guard
            .as_mut()
            .ok_or_else(|| "Không khởi tạo được worker.".to_owned())?;
        pid_tracker.store(worker.pid(), Ordering::SeqCst);
        let res = worker.request(payload.clone(), &mut on_progress);
        pid_tracker.store(0, Ordering::SeqCst);

        match res {
            Ok(val) => return Ok(val),
            Err(err) => {
                let alive = guard.as_mut().is_some_and(WorkerProcess::is_alive);
                if !alive && let Some(dead) = guard.take() {
                    dead.kill();
                }
                if retry_if_dead && !alive && attempts == 1 {
                    continue;
                }
                return Err(err);
            }
        }
    }
}

/// Immediately terminates any active OCR job so the user can cancel or switch files.
pub fn cancel_ocr() {
    OCR_CANCELLED.store(true, Ordering::SeqCst);
    let pid = ACTIVE_OCR_PID.swap(0, Ordering::SeqCst);
    kill_pid(pid);
}

/// Terminates both persistent Python workers and llama-server when the application exits.
pub fn shutdown_workers() {
    kill_pid(ACTIVE_OCR_PID.swap(0, Ordering::SeqCst));
    kill_pid(ACTIVE_RENDER_PID.swap(0, Ordering::SeqCst));
    kill_pid(ACTIVE_LLAMA_PID.swap(0, Ordering::SeqCst));
    if let Ok(mut guard) = OCR_WORKER.lock()
        && let Some(worker) = guard.take()
    {
        worker.kill();
    }
    if let Ok(mut guard) = RENDER_WORKER.lock()
        && let Some(worker) = guard.take()
    {
        worker.kill();
    }
    if let Ok(mut guard) = LLAMA_SERVER.lock()
        && let Some(server) = guard.take()
    {
        server.kill();
    }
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

/// Where the app keeps PaddleOCR's Python 3.12 virtual environment. A development
/// checkout's own `ocr-worker/.venv` wins over the one the installed app made.
fn venv_dir() -> PathBuf {
    let checkout = worker_dir().join(".venv");
    if venv_python_in(&checkout).exists() {
        return checkout;
    }
    data_dir().join("venv")
}

fn venv_python_path() -> PathBuf {
    venv_python_in(&venv_dir())
}

fn tools_dir() -> PathBuf {
    data_dir().join("tools")
}

fn llama_dir() -> PathBuf {
    tools_dir().join("llama")
}

fn uv_binary_name() -> &'static str {
    if cfg!(windows) { "uv.exe" } else { "uv" }
}

fn llama_binary_name() -> &'static str {
    if cfg!(windows) {
        "llama-server.exe"
    } else {
        "llama-server"
    }
}

fn uv_install_dir() -> PathBuf {
    data_dir().join("python")
}

fn uv_cache_dir() -> PathBuf {
    data_dir().join("uv-cache")
}

fn lockfile_path() -> PathBuf {
    worker_dir().join("locks").join("py3.12.txt")
}

pub fn resolve_python_executable(override_path: Option<&str>) -> String {
    if let Some(custom) = override_path.map(str::trim).filter(|s| !s.is_empty()) {
        return custom.to_owned();
    }
    if let Ok(from_env) = env::var("PADDLE_PYTHON") {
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

fn check_health_one_shot(python: &str) -> Option<HealthOutput> {
    let script = find_worker_script();
    if !script.exists() {
        return None;
    }
    let output = command(python)
        .env("PYTHONIOENCODING", "utf-8")
        .arg(&script)
        .arg("--check-env")
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    serde_json::from_slice(&output.stdout).ok()
}

fn bundled_llama_dir() -> Option<PathBuf> {
    env::current_exe()
        .ok()
        .and_then(|exe| exe.parent().map(|dir| dir.join("llama")))
}

fn find_llama_server_in_dirs(dirs: &[PathBuf], binary_name: &str) -> Option<PathBuf> {
    dirs.iter()
        .find_map(|dir| find_binary_in_dir(dir, binary_name))
}

fn find_llama_server_binary() -> Option<PathBuf> {
    let mut dirs = Vec::with_capacity(2);
    if let Some(bundled) = bundled_llama_dir() {
        dirs.push(bundled);
    }
    dirs.push(llama_dir());
    find_llama_server_in_dirs(&dirs, llama_binary_name())
}

pub fn check_environment(python_override: Option<&str>) -> EnvironmentInfo {
    let python = resolve_python_executable(python_override);
    let health = if Path::new(&python).exists() || has_command(&python) {
        check_health_one_shot(&python)
    } else {
        None
    };
    let llama_ready = find_llama_server_binary().is_some();

    EnvironmentInfo {
        gpu_name: detect_gpu_name(),
        paddle_version: health.as_ref().and_then(|h| h.paddleocr_version.clone()),
        llama_ready,
        models_ready: llama_ready && health.as_ref().is_some_and(|h| h.models_ready),
    }
}

fn has_command(program: &str) -> bool {
    command(program)
        .arg("--version")
        .output()
        .is_ok_and(|out| out.status.success())
}

fn find_binary_in_dir(dir: &Path, binary_name: &str) -> Option<PathBuf> {
    let direct = dir.join(binary_name);
    if direct.exists() {
        return Some(direct);
    }
    let entries = fs::read_dir(dir).ok()?;
    for entry in entries.flatten() {
        let candidate = entry.path().join(binary_name);
        if candidate.exists() {
            return Some(candidate);
        }
    }
    None
}

fn download_and_extract_zip(
    url: &str,
    dest_dir: &Path,
    zip_name: &str,
    label: &str,
) -> Result<(), String> {
    fs::create_dir_all(dest_dir)
        .map_err(|e| format!("Không tạo được thư mục {}: {e}", dest_dir.display()))?;
    let zip_path = dest_dir.join(zip_name);

    let mut response = ureq::get(url)
        .call()
        .map_err(|e| format!("Không tải được {label}: {e}"))?;
    let bytes = response
        .body_mut()
        .read_to_vec()
        .map_err(|e| format!("Lỗi đọc gói tải {label}: {e}"))?;
    fs::write(&zip_path, bytes)
        .map_err(|e| format!("Không ghi được {}: {e}", zip_path.display()))?;

    let extract_res = run_step(
        command("tar").args([
            "-xf",
            &zip_path.display().to_string(),
            "-C",
            &dest_dir.display().to_string(),
        ]),
        &format!("Giải nén {label}"),
    );
    let _ = fs::remove_file(&zip_path);
    extract_res
}

/// Finds an existing `uv` binary or downloads pinned `uv` into `%LOCALAPPDATA%\Prelude Studio\tools\`.
pub fn ensure_uv() -> Result<PathBuf, String> {
    let tools = tools_dir();
    if let Some(existing) = find_binary_in_dir(&tools, uv_binary_name()) {
        return Ok(existing);
    }
    if has_command("uv") {
        return Ok(PathBuf::from("uv"));
    }
    if !cfg!(windows) {
        return Err("Chưa có `uv` trên PATH để cài đặt Python 3.12.".to_owned());
    }

    download_and_extract_zip(
        UV_WINDOWS_URL,
        &tools,
        &format!("uv-{PINNED_UV_VERSION}.zip"),
        &format!("uv {PINNED_UV_VERSION}"),
    )?;

    find_binary_in_dir(&tools, uv_binary_name())
        .ok_or_else(|| format!("Không thấy uv.exe sau khi giải nén vào {}", tools.display()))
}

/// Finds bundled `{exe_dir}/llama/llama-server.exe` or user-local `tools/llama/`,
/// downloading the Vulkan build into `%LOCALAPPDATA%\Prelude Studio\tools\llama\` if missing.
pub fn ensure_llama_server_binary() -> Result<PathBuf, String> {
    if let Some(existing) = find_llama_server_binary() {
        return Ok(existing);
    }
    if !cfg!(windows) {
        return Err("Chưa có `llama-server` cho nền tảng này.".to_owned());
    }

    let dir = llama_dir();
    download_and_extract_zip(
        LLAMA_VULKAN_URL,
        &dir,
        &format!("llama-{PINNED_LLAMA_TAG}.zip"),
        &format!("llama-server {PINNED_LLAMA_TAG} (Vulkan)"),
    )?;

    find_binary_in_dir(&dir, llama_binary_name()).ok_or_else(|| {
        format!(
            "Không thấy llama-server.exe sau khi giải nén vào {}",
            dir.display()
        )
    })
}

fn uv_command(uv: &Path) -> Command {
    let mut cmd = command(uv);
    cmd.env("UV_PYTHON_INSTALL_DIR", uv_install_dir())
        .env("UV_CACHE_DIR", uv_cache_dir());
    cmd
}

/// Bootstraps standalone Python 3.12 via `uv` and installs the locked
/// PaddleOCR-VL 1.8 packages (PP-DocLayoutV4 runs on ONNX Runtime with DirectML).
pub fn ensure_paddle_installed(python_override: Option<&str>) -> Result<String, String> {
    let current = resolve_python_executable(python_override);
    // An environment made by an older Studio has no ONNX Runtime yet.
    if check_health_one_shot(&current)
        .is_some_and(|h| h.paddleocr_version.is_some() && h.layout_runtime_ready)
    {
        return Ok(current);
    }

    let lockfile = lockfile_path();
    if !lockfile.exists() {
        return Err(format!(
            "Thiếu {} trong thư mục cài đặt. Hãy cài lại Prelude Studio.",
            lockfile.display()
        ));
    }

    let uv = ensure_uv()?;
    let venv = venv_dir();
    let venv_py = venv_python_in(&venv);
    if !venv_py.exists() {
        if venv.exists() {
            fs::remove_dir_all(&venv)
                .map_err(|e| format!("Không xóa được môi trường cũ {}: {e}", venv.display()))?;
        }
        if let Some(parent) = venv.parent() {
            fs::create_dir_all(parent)
                .map_err(|e| format!("Không tạo được thư mục {}: {e}", parent.display()))?;
        }
        run_step(
            uv_command(&uv)
                .args([
                    "venv",
                    "--clear",
                    "--python",
                    MANAGED_PYTHON_VERSION,
                    "--managed-python",
                ])
                .arg(&venv),
            "Tải Python 3.12 & tạo môi trường",
        )?;
    }

    run_step(
        uv_command(&uv)
            .args(["pip", "install", "--python"])
            .arg(&venv_py)
            .arg("-r")
            .arg(&lockfile),
        "Cài đặt PaddleOCR-VL 1.8",
    )?;

    Ok(venv_py.display().to_string())
}

fn run_step(cmd: &mut Command, step: &str) -> Result<(), String> {
    let output = cmd.output().map_err(|e| format!("{step} thất bại: {e}"))?;
    if output.status.success() {
        return Ok(());
    }
    let stderr = String::from_utf8_lossy(&output.stderr);
    let tail: Vec<&str> = stderr.trim().lines().rev().take(6).collect();
    let tail: Vec<&str> = tail.into_iter().rev().collect();
    Err(format!("{step} thất bại:\n{}", tail.join("\n")))
}

fn ensure_gguf_paths(python: &str) -> Result<(String, String), String> {
    let health = check_health_one_shot(python);
    if let Some(h) = health
        && h.gguf_ready
    {
        return Ok((h.gguf_model_path, h.gguf_mmproj_path));
    }

    let val = run_on_worker(
        &OCR_WORKER,
        &ACTIVE_OCR_PID,
        python,
        serde_json::json!({ "op": "download_gguf" }),
        false,
        |_, _, _| {},
    )?;
    let downloaded: DownloadGgufOutput =
        serde_json::from_value(val).map_err(|e| format!("JSON download_gguf không hợp lệ: {e}"))?;
    Ok((downloaded.gguf_model_path, downloaded.gguf_mmproj_path))
}

/// Ensures `llama-server.exe` (Vulkan), `PaddleOCR-VL-1.8-GGUF`, and `PP-DocLayoutV4` are ready.
pub fn ensure_models_ready(python: &str) -> Result<(), String> {
    let _ = ensure_llama_server_binary()?;
    let (model_path, mmproj_path) = ensure_gguf_paths(python)?;
    let server_url = ensure_llama_server(&model_path, &mmproj_path)?;

    if check_health_one_shot(python).is_some_and(|h| h.models_ready) {
        return Ok(());
    }

    run_on_worker(
        &OCR_WORKER,
        &ACTIVE_OCR_PID,
        python,
        serde_json::json!({ "op": "preload", "server_url": server_url }),
        false,
        |_, _, _| {},
    )?;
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
            "<!-- PDF không có text layer. Hãy chuyển sang PaddleOCR-VL 1.8 để trích xuất bằng AI. -->"
                .to_owned()
        });

    Ok(ParseResult {
        page_count: result.page_count,
        elapsed_ms: result.processing_time_ms,
        markdown,
        blocks: Vec::new(),
    })
}

pub fn parse_with_paddle(
    path: &Path,
    start_page: Option<u32>,
    end_page: Option<u32>,
    use_layout_deform: bool,
    dpi: u32,
    python_override: Option<&str>,
    on_progress: impl FnMut(u32, u32, u32),
) -> Result<ParseResult, String> {
    OCR_CANCELLED.store(false, Ordering::SeqCst);
    let python = resolve_python_executable(python_override);
    let started = Instant::now();

    let (model_path, mmproj_path) = ensure_gguf_paths(&python)?;
    let server_url = ensure_llama_server(&model_path, &mmproj_path)?;

    let payload = serde_json::json!({
        "op": "parse",
        "server_url": server_url,
        "pdf": path.display().to_string(),
        "start_page": start_page,
        "end_page": end_page,
        "use_layout_deform": use_layout_deform,
        "dpi": dpi,
    });

    let res = run_on_worker(
        &OCR_WORKER,
        &ACTIVE_OCR_PID,
        &python,
        payload,
        false,
        on_progress,
    );

    if OCR_CANCELLED.swap(false, Ordering::SeqCst) {
        return Err("Đã hủy trích xuất.".to_owned());
    }

    let value = res?;
    let mut parsed: PaddleWorkerOutput = serde_json::from_value(value)
        .map_err(|e| format!("JSON từ PaddleOCR-VL worker không hợp lệ: {e}"))?;

    for block in &mut parsed.blocks {
        block.id = Uuid::new_v4().to_string();
        block.raw_markdown = block.markdown.clone();
    }

    Ok(ParseResult {
        page_count: parsed.page_count,
        elapsed_ms: parsed.elapsed_ms.max(started.elapsed().as_millis() as u64),
        markdown: parsed.markdown,
        blocks: parsed.blocks,
    })
}

fn page_cache_key(path: &Path, page: u32, dpi: u32) -> PageCacheKey {
    let mtime_ns = fs::metadata(path)
        .and_then(|meta| meta.modified())
        .ok()
        .and_then(|t| t.duration_since(UNIX_EPOCH).ok())
        .map(|d| d.as_secs())
        .unwrap_or(0);
    (path.to_path_buf(), mtime_ns, page, dpi)
}

pub fn render_pdf_page(
    path: &Path,
    page: u32,
    dpi: u32,
    python_override: Option<&str>,
) -> Result<RenderedPage, String> {
    let cache_key = page_cache_key(path, page, dpi);
    if let Ok(cache) = PAGE_CACHE.lock()
        && let Some(cached) = cache.get(&cache_key)
        && cached.image_path.exists()
    {
        return Ok(cached.clone());
    }

    let out_png = page_image_path(path, &format!("p{page}_d{dpi}"));

    let python = resolve_python_executable(python_override);
    let payload = serde_json::json!({
        "op": "render_page",
        "pdf": path.display().to_string(),
        "page": page,
        "dpi": dpi,
        "out": out_png.display().to_string(),
    });

    let value = run_on_worker(
        &RENDER_WORKER,
        &ACTIVE_RENDER_PID,
        &python,
        payload,
        true,
        |_, _, _| {},
    )?;

    let parsed: RenderWorkerOutput =
        serde_json::from_value(value).map_err(|e| format!("JSON render không hợp lệ: {e}"))?;

    let rendered = RenderedPage {
        page: parsed.page,
        page_count: parsed.page_count,
        width: parsed.width,
        height: parsed.height,
        image_path: PathBuf::from(parsed.image_path),
    };

    if let Ok(mut cache) = PAGE_CACHE.lock() {
        cache.insert(cache_key, rendered.clone());
        if rendered.page != page {
            cache.insert(page_cache_key(path, rendered.page, dpi), rendered.clone());
        }
    }

    Ok(rendered)
}

/// Where an image made from this PDF is cached on disk.
fn page_image_path(pdf: &Path, name: &str) -> PathBuf {
    let mut hasher = DefaultHasher::new();
    pdf.to_string_lossy().hash(&mut hasher);
    if let Ok(meta) = fs::metadata(pdf) {
        meta.len().hash(&mut hasher);
    }
    let key = hasher.finish();
    env::temp_dir()
        .join("prelude-studio-pages")
        .join(format!("{key:x}_{name}.png"))
}

/// Part of a PDF page, as the picture of an image block.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct PageRegion {
    pdf: PathBuf,
    page: u32,
    /// `ReviewBlock::bbox` in ten-thousandths of the page, so that regions can be compared.
    bbox: [u32; 4],
}

impl PageRegion {
    pub fn new(pdf: &Path, page: u32, bbox: [f32; 4]) -> Self {
        Self {
            pdf: pdf.to_path_buf(),
            page,
            bbox: bbox.map(|edge| (edge.clamp(0., 1.) * 10_000.).round() as u32),
        }
    }

    pub fn image_path(&self) -> PathBuf {
        let [x1, y1, x2, y2] = self.bbox;
        page_image_path(&self.pdf, &format!("p{}_r{x1}-{y1}-{x2}-{y2}", self.page))
    }

    /// Cuts the region out of the page into `image_path`, unless an earlier call did.
    pub fn render(&self) -> Result<(), String> {
        let out = self.image_path();
        if out.exists() {
            return Ok(());
        }
        let payload = serde_json::json!({
            "op": "render_region",
            "pdf": self.pdf.display().to_string(),
            "page": self.page,
            "bbox": self.bbox.map(|edge| f64::from(edge) / 10_000.),
            "out": out.display().to_string(),
        });
        run_on_worker(
            &RENDER_WORKER,
            &ACTIVE_RENDER_PID,
            &resolve_python_executable(None),
            payload,
            true,
            |_, _, _| {},
        )
        .map(|_| ())
    }
}

/// Warms the page cache in the background for adjacent PDF pages.
pub fn prefetch_pdf_page(path: &Path, page: u32, dpi: u32, python_override: Option<&str>) {
    let _ = render_pdf_page(path, page, dpi, python_override);
}

#[cfg(test)]
mod tests {
    use std::fs;
    use std::path::Path;

    use super::{
        NdjsonLine, PageRegion, find_llama_server_in_dirs, lockfile_path, page_cache_key,
        parse_ndjson_line,
    };

    #[test]
    fn parses_progress_and_ok_ndjson_lines() {
        let prog = parse_ndjson_line(
            r#"{"id":7,"event":"progress","page":3,"current":2,"total":5}"#,
            7,
        )
        .unwrap();
        assert_eq!(
            prog,
            NdjsonLine::Progress {
                page: 3,
                current: 2,
                total: 5
            }
        );

        let ok =
            parse_ndjson_line(r#"{"id":7,"ok":true,"result":{"models_ready":true}}"#, 7).unwrap();
        assert!(matches!(ok, NdjsonLine::Ok(_)));

        let ignored = parse_ndjson_line(r#"{"id":99,"ok":true,"result":{}}"#, 7).unwrap();
        assert_eq!(ignored, NdjsonLine::Ignore);
    }

    #[test]
    fn uses_single_python_312_lockfile() {
        assert!(lockfile_path().ends_with("py3.12.txt"));
    }

    #[test]
    fn page_cache_key_differentiates_pages_and_dpi() {
        let p = Path::new("sample.pdf");
        assert_ne!(page_cache_key(p, 1, 150), page_cache_key(p, 2, 150));
        assert_ne!(page_cache_key(p, 1, 150), page_cache_key(p, 1, 200));
    }

    #[test]
    fn each_region_of_a_page_has_its_own_image() {
        let pdf = Path::new("guideline.pdf");
        let first = PageRegion::new(pdf, 13, [0.6, 0.1, 0.9, 0.25]);
        let second = PageRegion::new(pdf, 13, [0.6, 0.3, 0.9, 0.45]);
        assert_ne!(first.image_path(), second.image_path());
        assert_eq!(first, PageRegion::new(pdf, 13, [0.6, 0.1, 0.9, 0.25]));
    }

    #[test]
    fn prefers_bundled_llama_directory_over_user_tools() {
        let root =
            std::env::temp_dir().join(format!("prelude-llama-test-{}", uuid::Uuid::new_v4()));
        let bundled = root.join("bundled");
        let tools = root.join("tools");
        fs::create_dir_all(&bundled).unwrap();
        fs::create_dir_all(&tools).unwrap();
        let bundled_exe = bundled.join("llama-server.exe");
        let tools_exe = tools.join("llama-server.exe");
        fs::write(&bundled_exe, b"").unwrap();
        fs::write(&tools_exe, b"").unwrap();

        let found =
            find_llama_server_in_dirs(&[bundled.clone(), tools.clone()], "llama-server.exe");
        assert_eq!(found, Some(bundled_exe));

        let _ = fs::remove_dir_all(&root);
    }
}
