//! Ties the long-running children (llama-server, the Python workers) to this
//! process: Windows ends them when it dies, however it dies. Shutting them down
//! on exit is not enough, because a crash or Task Manager runs no code of ours,
//! and an orphaned llama-server keeps gigabytes of VRAM.

use std::process::Child;

/// Call right after spawning; what the child then starts is tied too.
#[cfg(windows)]
pub fn adopt(child: &Child) {
    use std::os::windows::io::AsRawHandle;
    use std::sync::LazyLock;
    use win32job::{ExtendedLimitInfo, Job};

    // Never dropped: closing the last handle, which the system does for a dead
    // process, is what ends the children.
    static JOB: LazyLock<Option<Job>> = LazyLock::new(|| {
        let mut limits = ExtendedLimitInfo::new();
        limits.limit_kill_on_job_close();
        Job::create_with_limit_info(&limits).ok()
    });

    // Where Windows refuses, the child still ends on a normal exit.
    if let Some(job) = JOB.as_ref() {
        let _ = job.assign_process(child.as_raw_handle() as isize);
    }
}

/// The Studio ships for Windows only.
#[cfg(not(windows))]
pub fn adopt(_: &Child) {}

#[cfg(all(test, windows))]
mod tests {
    use std::io::{BufRead, BufReader};
    use std::process::{Command, Stdio};
    use std::thread;
    use std::time::Duration;

    const MARK: &str = "child-pid=";

    fn running(pid: &str) -> bool {
        let list = Command::new("tasklist")
            .args(["/FI", &format!("PID eq {pid}"), "/NH"])
            .output()
            .expect("tasklist runs");
        String::from_utf8_lossy(&list.stdout).contains(pid)
    }

    /// Plays the app: starts a long-running child, then waits to be killed.
    #[test]
    #[ignore = "run by a_killed_app_takes_its_children_with_it"]
    fn stand_in_app() {
        let mut child = Command::new("ping")
            .args(["-n", "60", "127.0.0.1"])
            .stdout(Stdio::null())
            .spawn()
            .expect("ping starts");
        super::adopt(&child);
        println!("{MARK}{}", child.id());
        child.wait().expect("ping ends");
    }

    #[test]
    fn a_killed_app_takes_its_children_with_it() {
        let mut app = Command::new(std::env::current_exe().expect("test binary"))
            .args([
                "job::tests::stand_in_app",
                "--exact",
                "--ignored",
                "--nocapture",
            ])
            .stdout(Stdio::piped())
            .spawn()
            .expect("stand-in starts");
        let out = BufReader::new(app.stdout.take().expect("piped"));
        let pid = out
            .lines()
            .map_while(Result::ok)
            .find_map(|line| line.split_once(MARK).map(|(_, pid)| pid.to_owned()))
            .expect("stand-in reports its child");
        assert!(running(&pid));

        // Terminates without running any of the stand-in's code, as a crash does.
        app.kill().expect("stand-in is killed");
        app.wait().expect("stand-in ends");

        for _ in 0..50 {
            if !running(&pid) {
                return;
            }
            thread::sleep(Duration::from_millis(100));
        }
        panic!("child {pid} outlived the app");
    }
}
