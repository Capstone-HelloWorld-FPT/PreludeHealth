use std::collections::BTreeMap;
use std::path::PathBuf;

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum EngineKind {
    PaddleOcrVl18,
    RustPdfInspector,
}

impl EngineKind {
    pub const ALL: [Self; 2] = [Self::PaddleOcrVl18, Self::RustPdfInspector];

    pub fn label(self) -> &'static str {
        match self {
            Self::PaddleOcrVl18 => "PaddleOCR-VL 1.8",
            Self::RustPdfInspector => "pdf-inspector (Rust)",
        }
    }

    pub fn uses_paddle(self) -> bool {
        matches!(self, Self::PaddleOcrVl18)
    }
}

#[derive(Debug, Clone)]
pub struct EnvironmentInfo {
    pub gpu_name: Option<String>,
    pub paddle_version: Option<String>,
    pub llama_ready: bool,
    pub models_ready: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ReviewBlock {
    pub id: String,
    pub page: u32,
    pub index: u32,
    pub block_type: String,
    /// Normalized [x1, y1, x2, y2] in [0..1] page coordinates.
    pub bbox: [f32; 4],
    pub markdown: String,
    /// What the extractor read, before any edit.
    #[serde(default)]
    pub raw_markdown: String,
    pub excluded: bool,
    pub reviewed: bool,
    /// `None` = auto stitch heuristic, `Some(true)` = force merge with previous, `Some(false)` = force split.
    #[serde(default)]
    pub continues_previous: Option<bool>,
    /// The version last seen on the server; `None` until the block is sent to a shared draft.
    #[serde(skip)]
    pub lock_version: Option<i32>,
}

#[derive(Debug, Clone)]
pub struct ParseResult {
    pub page_count: u32,
    pub elapsed_ms: u64,
    pub markdown: String,
    pub blocks: Vec<ReviewBlock>,
}

#[derive(Debug, Clone)]
pub struct RenderedPage {
    pub page: u32,
    pub page_count: u32,
    pub width: u32,
    pub height: u32,
    pub image_path: PathBuf,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum QaSeverity {
    High,
    Medium,
}

#[derive(Debug, Clone)]
pub struct QaIssue {
    pub severity: QaSeverity,
    pub line: usize,
    pub title: String,
    pub snippet: String,
}

/// Rebuilds full Markdown from ordered ReviewBlocks (skipping excluded/empty blocks).
pub fn build_markdown_from_blocks(blocks: &[ReviewBlock]) -> String {
    let mut by_page: BTreeMap<u32, Vec<&ReviewBlock>> = BTreeMap::new();
    for block in blocks {
        if block.excluded || block.markdown.trim().is_empty() {
            continue;
        }
        by_page.entry(block.page).or_default().push(block);
    }

    let mut page_sections = Vec::with_capacity(by_page.len());
    for (page, mut page_blocks) in by_page {
        page_blocks.sort_by_key(|b| b.index);
        let body = page_blocks
            .into_iter()
            .map(|b| b.markdown.trim())
            .collect::<Vec<_>>()
            .join("\n\n");
        page_sections.push(format!("<!-- page: {page} -->\n\n{body}"));
    }

    page_sections.join("\n\n")
}

impl ReviewBlock {
    /// 1 to 6 for a Markdown heading. Level 1 starts a disease or a technique, and the levels below
    /// are its sections: that is how the backend cuts the document for search.
    pub fn heading_level(&self) -> Option<usize> {
        let level = self.markdown.chars().take_while(|&c| c == '#').count();
        ((1..=6).contains(&level) && self.markdown[level..].starts_with(' ')).then_some(level)
    }

    /// The same text as a heading of another level, or as plain text.
    pub fn with_heading_level(&self, level: Option<usize>) -> String {
        let current = self.heading_level().unwrap_or(0);
        let text = self.markdown[current..].trim_start();
        level.map_or_else(
            || text.to_owned(),
            |level| format!("{} {text}", "#".repeat(level)),
        )
    }
}

#[cfg(test)]
mod tests {
    use super::EngineKind;

    #[test]
    fn engine_kind_uses_paddle() {
        assert!(EngineKind::PaddleOcrVl18.uses_paddle());
        assert!(!EngineKind::RustPdfInspector.uses_paddle());
    }
}
