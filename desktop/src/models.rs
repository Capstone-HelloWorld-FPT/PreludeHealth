use std::collections::BTreeMap;
use std::path::PathBuf;

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum EngineKind {
    MinerUStandard,
    MinerUAdvanced,
    MinerUFlash,
    RustPdfInspector,
}

impl EngineKind {
    pub const ALL: [Self; 4] = [
        Self::MinerUStandard,
        Self::MinerUAdvanced,
        Self::MinerUFlash,
        Self::RustPdfInspector,
    ];

    pub fn label(self) -> &'static str {
        match self {
            Self::MinerUStandard => "MinerU Standard (GPU)",
            Self::MinerUAdvanced => "MinerU Advanced (VLM)",
            Self::MinerUFlash => "MinerU Flash (Nhanh)",
            Self::RustPdfInspector => "pdf-inspector (Rust)",
        }
    }

    pub fn mineru_tier(self) -> Option<&'static str> {
        match self {
            Self::MinerUStandard => Some("standard"),
            Self::MinerUAdvanced => Some("advanced"),
            Self::MinerUFlash => Some("flash"),
            Self::RustPdfInspector => None,
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum OcrMode {
    Auto,
    Txt,
    Ocr,
}

impl OcrMode {
    pub const ALL: [Self; 3] = [Self::Auto, Self::Txt, Self::Ocr];

    pub fn as_str(self) -> &'static str {
        match self {
            Self::Auto => "auto",
            Self::Txt => "txt",
            Self::Ocr => "ocr",
        }
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::Auto => "auto",
            Self::Txt => "txt",
            Self::Ocr => "ocr",
        }
    }
}

#[derive(Debug, Clone)]
pub struct EnvironmentInfo {
    pub gpu_name: Option<String>,
    pub mineru_version: Option<String>,
    pub models_ready: bool,
    /// No MinerU yet and no supported Python to install it with.
    pub python_missing: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ReviewBlock {
    pub id: String,
    pub page: u32,
    pub index: u32,
    pub block_type: String,
    /// Normalized [x1, y1, x2, y2] in [0..1] page coordinates from MinerU middle_json.
    pub bbox: [f32; 4],
    pub markdown: String,
    /// What the extractor read, before any edit.
    #[serde(default)]
    pub raw_markdown: String,
    pub excluded: bool,
    pub reviewed: bool,
    /// The version last seen on the server; `None` until the block is sent to a shared draft.
    #[serde(skip)]
    pub lock_version: Option<i32>,
}

#[derive(Debug, Clone)]
pub struct ParseResult {
    pub pdf_type: String,
    pub page_count: u32,
    pub elapsed_ms: u64,
    pub markdown: String,
    pub blocks: Vec<ReviewBlock>,
    /// Pages whose PDF text layer was unreadable and were re-read with OCR.
    pub ocr_pages: Vec<u32>,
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
