//! Signing in to the Prelude backend. The browser does the sign-in, so Google and passwords both
//! work and the Studio never sees either: it opens `/studio/authorize`, waits on 127.0.0.1 for the
//! one-time code, and trades it for tokens. Only the refresh token is kept, in Windows Credential
//! Manager. Everything here blocks; call it from the background executor.

use std::env;
use std::fs::{self, File};
use std::io::{BufRead, BufReader, Read, Write};
use std::net::{Ipv4Addr, TcpListener, TcpStream};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{LazyLock, Mutex, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use base64::Engine;
use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use serde::Deserialize;
use serde_json::{Value, json};
use sha2::{Digest, Sha256};

use crate::worker::data_dir;

/// What a request says once the stored session is no longer good.
pub const SESSION_EXPIRED: &str = "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.";

/// Debug builds talk to the local `make dev`, release builds to production.
const DEFAULT_URL: &str = if cfg!(debug_assertions) {
    "http://localhost:3000"
} else {
    "https://prelude.quanphung.dev"
};
const CREDENTIAL_SERVICE: &str = "Prelude Studio";
const SIGN_IN_TIMEOUT: Duration = Duration::from_secs(5 * 60);
const REQUEST_TIMEOUT: Duration = Duration::from_secs(20);

/// The site to sign in to; `PRELUDE_URL` overrides the build's own.
pub static SERVER: LazyLock<String> = LazyLock::new(|| {
    env::var("PRELUDE_URL")
        .unwrap_or_else(|_| DEFAULT_URL.to_owned())
        .trim_end_matches('/')
        .to_owned()
});

#[derive(Debug, Clone, Deserialize)]
pub struct User {
    pub full_name: String,
    pub email: String,
}

#[derive(Deserialize)]
struct Session {
    user: User,
    refresh_token: String,
    access_token: String,
    /// In seconds.
    expires_in: u64,
}

struct Access {
    token: String,
    expires_at: Instant,
}

/// Lives for minutes, so it stays in memory.
static ACCESS: Mutex<Option<Access>> = Mutex::new(None);

/// A sign-in under way: listening, with the page to open at `url`.
pub struct SignIn {
    pub url: String,
    listener: TcpListener,
    state: String,
    verifier: String,
}

impl SignIn {
    pub fn start() -> Result<Self, String> {
        let listener = TcpListener::bind((Ipv4Addr::LOCALHOST, 0))
            .map_err(|err| format!("Không mở được cổng đăng nhập: {err}"))?;
        let port = listener
            .local_addr()
            .map_err(|err| format!("Không mở được cổng đăng nhập: {err}"))?
            .port();
        let state = random_token()?;
        let verifier = random_token()?;
        let challenge = challenge(&verifier);

        Ok(Self {
            url: format!(
                "{}/studio/authorize?port={port}&state={state}&code_challenge={challenge}",
                *SERVER
            ),
            listener,
            state,
            verifier,
        })
    }

    /// Waits for the browser to come back, then stores the session. `None` when cancelled.
    pub fn finish(self, cancelled: &AtomicBool) -> Result<Option<User>, String> {
        let Some(code) = self.wait_for_code(cancelled)? else {
            return Ok(None);
        };
        let _lock = lock_session()?;
        let session = post(
            "/api/auth/studio/session",
            &json!({ "code": code, "code_verifier": self.verifier }),
        )?
        .ok_or("Phiên đăng nhập đã hết hạn. Hãy thử lại.")?;
        keep(session).map(Some)
    }

    fn wait_for_code(&self, cancelled: &AtomicBool) -> Result<Option<String>, String> {
        self.listener
            .set_nonblocking(true)
            .map_err(|err| format!("Không mở được cổng đăng nhập: {err}"))?;
        let deadline = Instant::now() + SIGN_IN_TIMEOUT;

        while Instant::now() < deadline {
            if cancelled.load(Ordering::Relaxed) {
                return Ok(None);
            }
            // Anything else on this computer may connect too: only the right state counts.
            if let Ok((stream, _)) = self.listener.accept()
                && let Some(code) = self.answer(stream)
            {
                return Ok(Some(code));
            }
            thread::sleep(Duration::from_millis(100));
        }
        Err("Hết thời gian chờ đăng nhập. Hãy thử lại.".to_owned())
    }

    fn answer(&self, mut stream: TcpStream) -> Option<String> {
        stream.set_nonblocking(false).ok()?;
        stream.set_read_timeout(Some(Duration::from_secs(2))).ok()?;

        let mut request = String::new();
        BufReader::new((&stream).take(4096))
            .read_line(&mut request)
            .ok()?;
        let code = callback_code(&request, &self.state);

        let (status, message) = if code.is_some() {
            (
                "200 OK",
                "Đã xong. Bạn có thể đóng trang này và quay lại Prelude Studio.",
            )
        } else {
            ("404 Not Found", "Không tìm thấy trang.")
        };
        let body = format!(
            "<!doctype html><html lang=\"vi\"><meta charset=\"utf-8\"><title>Prelude Studio</title>\
             <p style=\"font:16px system-ui;text-align:center;margin-top:20vh\">{message}</p></html>"
        );
        // The code is already read; a browser that hangs up early changes nothing.
        let _ = write!(
            stream,
            "HTTP/1.1 {status}\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\n\
             Cache-Control: no-store\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        code
    }
}

/// A token to call the API with, renewed when the last one is about to expire.
pub fn access_token() -> Result<String, String> {
    if let Some(token) = current_access() {
        return Ok(token);
    }
    let _lock = lock_session()?;
    // Another request may have renewed it while this one waited for the lock.
    if let Some(token) = current_access() {
        return Ok(token);
    }
    refresh_session()?
        .and_then(|_| current_access())
        .ok_or_else(|| SESSION_EXPIRED.to_owned())
}

fn current_access() -> Option<String> {
    let access = ACCESS.lock().unwrap_or_else(PoisonError::into_inner);
    access
        .as_ref()
        .filter(|access| access.expires_at > Instant::now())
        .map(|access| access.token.clone())
}

/// Signs back in with the stored refresh token. `None` when there is none, or it is no longer good.
pub fn restore() -> Result<Option<User>, String> {
    let _lock = lock_session()?;
    refresh_session()
}

/// Call with the session locked.
fn refresh_session() -> Result<Option<User>, String> {
    let Some(refresh_token) = stored_token()? else {
        return Ok(None);
    };
    match post(
        "/api/auth/studio/refresh",
        &json!({ "refresh_token": refresh_token }),
    )? {
        Some(session) => keep(session).map(Some),
        None => forget().map(|()| None),
    }
}

/// Forgets the session here even when the server can't be told.
pub fn sign_out() -> Result<(), String> {
    let _lock = lock_session()?;
    if let Some(refresh_token) = stored_token()? {
        let _ = agent()
            .post(format!("{}/api/auth/studio/logout", *SERVER))
            .send_json(json!({ "refresh_token": refresh_token }));
    }
    forget()
}

/// Refresh tokens work once, and using one twice ends the session. Two open Studios share the
/// stored token, so each must read, spend and replace it without the other in between.
fn lock_session() -> Result<File, String> {
    let dir = data_dir();
    fs::create_dir_all(&dir)
        .and_then(|()| File::create(dir.join("session.lock")))
        .and_then(|file| file.lock().map(|()| file))
        .map_err(|err| format!("Không khóa được phiên đăng nhập: {err}"))
}

pub fn agent() -> ureq::Agent {
    ureq::Agent::config_builder()
        .timeout_global(Some(REQUEST_TIMEOUT))
        .http_status_as_error(false)
        .build()
        .into()
}

/// `None` when the server refuses the credentials.
fn post(path: &str, body: &Value) -> Result<Option<Session>, String> {
    let mut response = agent()
        .post(format!("{}{path}", *SERVER))
        .header("Accept", "application/json")
        .send_json(body)
        .map_err(|err| format!("Không kết nối được tới Prelude: {err}"))?;

    match response.status().as_u16() {
        200 => response
            .body_mut()
            .read_json()
            .map(Some)
            .map_err(|err| format!("Prelude trả về dữ liệu không đọc được: {err}")),
        401 => Ok(None),
        status => Err(format!("Prelude đang gặp lỗi (mã {status}). Hãy thử lại.")),
    }
}

/// One credential per server, so development and production sessions stay apart.
fn credential() -> Result<keyring::Entry, String> {
    keyring::Entry::new(CREDENTIAL_SERVICE, &SERVER).map_err(credential_error)
}

fn stored_token() -> Result<Option<String>, String> {
    match credential()?.get_password() {
        Ok(token) => Ok(Some(token)),
        Err(keyring::Error::NoEntry) => Ok(None),
        Err(err) => Err(credential_error(err)),
    }
}

fn keep(session: Session) -> Result<User, String> {
    credential()?
        .set_password(&session.refresh_token)
        .map_err(credential_error)?;
    *ACCESS.lock().unwrap_or_else(PoisonError::into_inner) = Some(Access {
        token: session.access_token,
        // Early, so that a request never leaves with a token that expires on the way.
        expires_at: Instant::now() + Duration::from_secs(session.expires_in.saturating_sub(60)),
    });
    Ok(session.user)
}

fn forget() -> Result<(), String> {
    *ACCESS.lock().unwrap_or_else(PoisonError::into_inner) = None;
    match credential()?.delete_credential() {
        Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
        Err(err) => Err(credential_error(err)),
    }
}

#[allow(clippy::needless_pass_by_value)] // the shape `map_err` wants
fn credential_error(err: keyring::Error) -> String {
    format!("Không truy cập được Windows Credential Manager: {err}")
}

fn random_token() -> Result<String, String> {
    let mut bytes = [0u8; 32];
    getrandom::fill(&mut bytes).map_err(|err| format!("Không tạo được mã đăng nhập: {err}"))?;
    Ok(URL_SAFE_NO_PAD.encode(bytes))
}

fn challenge(verifier: &str) -> String {
    URL_SAFE_NO_PAD.encode(Sha256::digest(verifier.as_bytes()))
}

/// The code in `GET /callback?code=…&state=… HTTP/1.1`, when the state is ours.
fn callback_code(request_line: &str, state: &str) -> Option<String> {
    let target = request_line.strip_prefix("GET ")?.split(' ').next()?;
    let query = target.strip_prefix("/callback?")?;
    let param = |name: &str| {
        query
            .split('&')
            .filter_map(|pair| pair.split_once('='))
            .find_map(|(key, value)| (key == name).then_some(value))
    };
    (param("state")? == state)
        .then(|| param("code").map(str::to_owned))
        .flatten()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn takes_the_code_only_with_our_state() {
        let line = "GET /callback?code=abc&state=ours HTTP/1.1\r\n";
        assert_eq!(callback_code(line, "ours").as_deref(), Some("abc"));
        assert_eq!(callback_code(line, "other"), None);
        assert_eq!(callback_code("GET /favicon.ico HTTP/1.1\r\n", "ours"), None);
        assert_eq!(
            callback_code("GET /callback?code=abc HTTP/1.1\r\n", "ours"),
            None
        );
    }

    /// The example pair from RFC 7636, appendix B, which the backend's tests use too.
    #[test]
    fn derives_the_challenge_the_backend_expects() {
        assert_eq!(
            challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"),
            "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
        );
    }
}
