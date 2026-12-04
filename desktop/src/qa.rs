use std::sync::LazyLock;

use regex::Regex;

use crate::models::{QaIssue, QaSeverity};

static DEGREE_CONTEXT_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"(?i)(?:góc|nhiệt độ|co rút|gấp|duỗi)").unwrap());
static FLATTENED_DEGREE_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"\b\d{2,3}0\s*(?:-|đến)\s*\d{1,3}0\b").unwrap());
static NUMBERED_ITEM_RE: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"\b\d+\.\s+\p{Lu}").unwrap());

/// Clinical QA checks catching common Bộ Y tế PDF extraction issues:
/// - Legacy Vietnamese font glyph `ƣ` instead of `ư`
/// - Degree symbol `°` flattened to trailing `0` (e.g. `25° - 50°` -> `250 - 500`)
/// - Multi-item numbered lists collapsed into a single Markdown table cell
/// - Empty table columns from misdetected layouts
pub fn run_clinical_qa(markdown: &str) -> Vec<QaIssue> {
    let mut issues = Vec::new();

    for (idx, raw_line) in markdown.lines().enumerate() {
        let line_num = idx + 1;
        let line = raw_line.trim();
        if line.is_empty() {
            continue;
        }

        let snippet: String = line.chars().take(120).collect();

        if line.contains('ƣ') || line.contains('Ƣ') {
            issues.push(QaIssue {
                severity: QaSeverity::Medium,
                line: line_num,
                title: "Lỗi glyph font cũ (`ƣ` thay vì `ư`)".to_owned(),
                snippet: snippet.clone(),
            });
        }

        if DEGREE_CONTEXT_RE.is_match(line) && FLATTENED_DEGREE_RE.is_match(line) {
            issues.push(QaIssue {
                severity: QaSeverity::High,
                line: line_num,
                title: "Nghi ngờ ký hiệu độ `°` bị mất thành số `0`".to_owned(),
                snippet: snippet.clone(),
            });
        }

        if line.starts_with('|') && !line.starts_with("|---") && !line.starts_with("| ---") {
            let cells: Vec<&str> = line.trim_matches('|').split('|').map(str::trim).collect();

            if cells
                .iter()
                .any(|cell| NUMBERED_ITEM_RE.find_iter(cell).count() >= 3)
            {
                issues.push(QaIssue {
                    severity: QaSeverity::High,
                    line: line_num,
                    title: "Bảng nhiều dòng bị gộp vào chung 1 ô".to_owned(),
                    snippet: snippet.clone(),
                });
            }

            if cells.len() >= 2 && cells[1..].iter().all(|cell| cell.is_empty()) {
                issues.push(QaIssue {
                    severity: QaSeverity::Medium,
                    line: line_num,
                    title: "Cột bảng rỗng (có thể do lỗi nhận diện bố cục)".to_owned(),
                    snippet,
                });
            }
        }
    }

    issues
}
