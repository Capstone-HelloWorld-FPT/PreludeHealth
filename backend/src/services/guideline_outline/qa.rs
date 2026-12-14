//! Stage 5: deterministic QA Validation Gates that prevent missing pages, silent dropped chunks,
//! and malformed structures before submission or approval.

use std::collections::{HashMap, HashSet};

use laravel::str::Uuid;
use serde::Serialize;

use crate::models::{BlockKind, BlockStatus, SectionKind};

use super::atoms::parse_heading_line;
use super::chunker::{HARD_MAX_CHARS, OutlineChunk};
use super::stitch::StitchWarning;
use super::tree::{SectionNode, strip_heading_prefix};

const FRONT_MATTER_WARN_CHARS: usize = 4_000;
const TINY_ARTICLE_WARN_CHARS: usize = 80;

#[derive(Clone, Debug, Serialize)]
pub struct OutlineReport {
    pub blocking_errors: Vec<QaIssue>,
    pub warnings: Vec<QaIssue>,
    pub stats: OutlineStats,
    pub can_submit: bool,
}

#[derive(Clone, Debug, Serialize)]
pub struct QaIssue {
    pub code: &'static str,
    pub message: String,
    pub page: Option<i32>,
    pub block_ids: Vec<Uuid>,
}

#[derive(Clone, Debug, Serialize)]
pub struct OutlineStats {
    pub page_count: i32,
    pub extracted_pages: usize,
    pub missing_pages: usize,
    pub missing_page_numbers: Vec<i32>,
    pub pending_blocks: usize,
    pub approved_blocks: usize,
    pub excluded_blocks: usize,
    pub searchable_blocks: usize,
    pub covered_blocks: usize,
    pub coverage_ratio: f32,
    pub stitched_paragraphs: usize,
    pub stitched_tables: usize,
    pub article_count: usize,
    pub chunk_count: usize,
    pub max_chunk_chars: usize,
}

pub struct QaContext<'a> {
    pub page_count: i32,
    pub blank_pages: &'a [i32],
    pub blocks: &'a [QaBlockRef<'a>],
    pub sections: &'a [SectionNode],
    pub chunks: &'a [OutlineChunk],
    pub stitch_warnings: Vec<StitchWarning>,
    pub stitched_paragraphs: usize,
    pub stitched_tables: usize,
}

pub struct QaBlockRef<'a> {
    pub id: Uuid,
    pub page: i32,
    pub kind: BlockKind,
    pub status: BlockStatus,
    pub markdown: &'a str,
}

pub fn evaluate(ctx: QaContext<'_>) -> OutlineReport {
    let mut blocking_errors = Vec::new();
    let mut warnings = Vec::new();

    let (present_pages, missing_page_numbers) = check_missing_pages(&ctx, &mut blocking_errors);
    let (pending_blocks, approved_blocks, excluded_blocks) = check_block_statuses(&ctx, &mut blocking_errors);
    let article_count = check_articles(&ctx, &mut blocking_errors, &mut warnings);
    let (searchable_blocks, covered_blocks) = check_coverage(&ctx, &mut blocking_errors);
    let max_chunk_chars = check_max_chunk_size(&ctx, &mut blocking_errors);

    check_front_matter(ctx.sections, &mut warnings);
    check_duplicate_siblings(ctx.sections, &mut warnings);
    check_unmarked_titles(ctx.blocks, &mut warnings);

    for stitch_warn in ctx.stitch_warnings {
        warnings.push(QaIssue {
            code: stitch_warn.code,
            message: stitch_warn.message,
            page: Some(stitch_warn.page),
            block_ids: stitch_warn.block_ids,
        });
    }

    #[allow(clippy::cast_precision_loss)] // counts are small (thousands of blocks at most)
    let coverage_ratio = if searchable_blocks == 0 {
        1.0
    } else {
        covered_blocks as f32 / searchable_blocks as f32
    };

    let can_submit = blocking_errors.is_empty();

    OutlineReport {
        blocking_errors,
        warnings,
        stats: OutlineStats {
            page_count: ctx.page_count,
            extracted_pages: present_pages,
            missing_pages: missing_page_numbers.len(),
            missing_page_numbers,
            pending_blocks,
            approved_blocks,
            excluded_blocks,
            searchable_blocks,
            covered_blocks,
            coverage_ratio,
            stitched_paragraphs: ctx.stitched_paragraphs,
            stitched_tables: ctx.stitched_tables,
            article_count,
            chunk_count: ctx.chunks.len(),
            max_chunk_chars,
        },
        can_submit,
    }
}

fn check_missing_pages(ctx: &QaContext<'_>, blocking_errors: &mut Vec<QaIssue>) -> (usize, Vec<i32>) {
    let blank_set: HashSet<i32> = ctx.blank_pages.iter().copied().collect();
    let present_pages: HashSet<i32> = ctx.blocks.iter().map(|b| b.page).collect();
    let missing: Vec<i32> = (1..=ctx.page_count)
        .filter(|page| !present_pages.contains(page) && !blank_set.contains(page))
        .collect();
    if !missing.is_empty() {
        blocking_errors.push(QaIssue {
            code: "missing_pages",
            message: format!(
                "Thiếu {} trang chưa được trích xuất hoặc đánh dấu trang trắng (ví dụ trang {}).",
                missing.len(),
                missing[0]
            ),
            page: missing.first().copied(),
            block_ids: Vec::new(),
        });
    }
    (present_pages.len(), missing)
}

fn check_block_statuses(ctx: &QaContext<'_>, blocking_errors: &mut Vec<QaIssue>) -> (usize, usize, usize) {
    let pending_ids: Vec<Uuid> = ctx
        .blocks
        .iter()
        .filter(|b| b.status == BlockStatus::Pending)
        .map(|b| b.id)
        .collect();
    let approved = ctx.blocks.iter().filter(|b| b.status == BlockStatus::Approved).count();
    let excluded = ctx.blocks.iter().filter(|b| b.status == BlockStatus::Excluded).count();
    if !pending_ids.is_empty() {
        let first_page = ctx
            .blocks
            .iter()
            .find(|b| b.status == BlockStatus::Pending)
            .map(|b| b.page);
        blocking_errors.push(QaIssue {
            code: "pending_blocks",
            message: format!("Còn {} khối chưa được duyệt hoặc loại bỏ.", pending_ids.len()),
            page: first_page,
            block_ids: pending_ids.iter().take(20).copied().collect(),
        });
    }
    (pending_ids.len(), approved, excluded)
}

fn check_articles(ctx: &QaContext<'_>, blocking_errors: &mut Vec<QaIssue>, warnings: &mut Vec<QaIssue>) -> usize {
    let article_indices: Vec<usize> = ctx
        .sections
        .iter()
        .enumerate()
        .filter(|(_, s)| matches!(s.kind, SectionKind::Article | SectionKind::Appendix))
        .map(|(i, _)| i)
        .collect();
    if article_indices.is_empty() || ctx.chunks.is_empty() {
        blocking_errors.push(QaIssue {
            code: "no_articles",
            message: "Chưa có tiêu đề bài cấp 1 (`#`) nào có nội dung tìm kiếm được.".to_owned(),
            page: None,
            block_ids: Vec::new(),
        });
    }

    let chunks_by_top = group_chunks_by_top(ctx.sections, ctx.chunks);
    for &article_idx in &article_indices {
        let article = &ctx.sections[article_idx];
        let total_chars: usize = chunks_by_top
            .get(&article_idx)
            .map_or(0, |list| list.iter().map(|c| c.content.chars().count()).sum());
        if total_chars == 0 {
            blocking_errors.push(QaIssue {
                code: "empty_articles",
                message: format!("Bài `{}` không có nội dung tìm kiếm nào.", article.title),
                page: Some(article.first_page),
                block_ids: article.block_ids.iter().take(5).copied().collect(),
            });
        } else if total_chars < TINY_ARTICLE_WARN_CHARS {
            warnings.push(QaIssue {
                code: "tiny_article",
                message: format!(
                    "Bài `{}` quá ngắn ({total_chars} ký tự) — kiểm tra xem có gắn nhầm heading `#` không.",
                    article.title
                ),
                page: Some(article.first_page),
                block_ids: article.block_ids.iter().take(5).copied().collect(),
            });
        }
    }
    article_indices.len()
}

fn check_coverage(ctx: &QaContext<'_>, blocking_errors: &mut Vec<QaIssue>) -> (usize, usize) {
    let mut searchable: HashSet<Uuid> = HashSet::new();
    for section in ctx.sections {
        if !section.searchable {
            continue;
        }
        for atom in &section.atoms {
            if atom.kind != BlockKind::Index && !atom.text.trim().is_empty() {
                searchable.insert(atom.block_id);
            }
        }
    }
    let covered: HashSet<Uuid> = ctx
        .chunks
        .iter()
        .flat_map(|chunk| chunk.source_block_ids.iter().copied())
        .filter(|id| searchable.contains(id))
        .collect();
    let uncovered: Vec<Uuid> = searchable.iter().filter(|id| !covered.contains(id)).copied().collect();
    if !uncovered.is_empty() {
        let first_page = ctx.blocks.iter().find(|b| uncovered.contains(&b.id)).map(|b| b.page);
        blocking_errors.push(QaIssue {
            code: "uncovered_blocks",
            message: format!(
                "Phát hiện {} khối nội dung bị rơi mất khi cắt chunk (lỗi độ phủ dữ liệu).",
                uncovered.len()
            ),
            page: first_page,
            block_ids: uncovered.into_iter().take(20).collect(),
        });
    }
    (searchable.len(), covered.len())
}

fn check_max_chunk_size(ctx: &QaContext<'_>, blocking_errors: &mut Vec<QaIssue>) -> usize {
    let max_chunk_chars = ctx
        .chunks
        .iter()
        .map(|chunk| chunk.content.chars().count())
        .max()
        .unwrap_or(0);
    if max_chunk_chars > HARD_MAX_CHARS {
        let worst = ctx.chunks.iter().max_by_key(|chunk| chunk.content.chars().count());
        blocking_errors.push(QaIssue {
            code: "oversized_chunk",
            message: format!("Có đoạn trích dài {max_chunk_chars} ký tự vượt ngưỡng an toàn ({HARD_MAX_CHARS} ký tự)."),
            page: worst.map(|c| c.first_page),
            block_ids: worst.map_or_else(Vec::new, |c| c.source_block_ids.clone()),
        });
    }
    max_chunk_chars
}

fn group_chunks_by_top<'a>(
    sections: &[SectionNode],
    chunks: &'a [OutlineChunk],
) -> HashMap<usize, Vec<&'a OutlineChunk>> {
    let mut map: HashMap<usize, Vec<&'a OutlineChunk>> = HashMap::new();
    for chunk in chunks {
        let mut top = chunk.section;
        while let Some(parent) = sections.get(top).and_then(|s| s.parent) {
            top = parent;
        }
        map.entry(top).or_default().push(chunk);
    }
    map
}

fn check_front_matter(sections: &[SectionNode], warnings: &mut Vec<QaIssue>) {
    for section in sections {
        if section.kind != SectionKind::FrontMatter {
            continue;
        }
        let non_index_chars: usize = section
            .atoms
            .iter()
            .filter(|a| a.kind != BlockKind::Index)
            .map(|a| a.text.chars().count())
            .sum();
        let has_clinical_signal = section.atoms.iter().any(|a| {
            let lower = a.text.to_lowercase();
            lower.contains("chẩn đoán")
                || lower.contains("điều trị")
                || lower.contains("chống chỉ định")
                || lower.contains("liều dùng")
        });

        if non_index_chars > FRONT_MATTER_WARN_CHARS || (non_index_chars > 500 && has_clinical_signal) {
            warnings.push(QaIssue {
                code: "suspicious_front_matter",
                message: format!(
                    "Phần mở đầu trước heading `#` đầu tiên có {non_index_chars} ký tự (trang {}–{}) và không được đưa vào tìm kiếm. Kiểm tra xem bài đầu tiên có bị quên đặt heading cấp 1 (`#`) không.",
                    section.first_page, section.last_page
                ),
                page: Some(section.first_page),
                block_ids: section.block_ids.iter().take(10).copied().collect(),
            });
        }
    }
}

fn check_duplicate_siblings(sections: &[SectionNode], warnings: &mut Vec<QaIssue>) {
    let mut seen: HashMap<(Option<usize>, usize, String), usize> = HashMap::new();
    for (idx, section) in sections.iter().enumerate() {
        if section.level != 2 {
            continue;
        }
        let key = (section.parent, section.level, strip_heading_prefix(&section.title));
        if let Some(&first_idx) = seen.get(&key) {
            let parent_title = section
                .parent
                .and_then(|p| sections.get(p))
                .map_or("tài liệu", |s| s.title.as_str());
            warnings.push(QaIssue {
                code: "duplicate_sibling_heading",
                message: format!(
                    "Mục `{}` lặp lại trong `{parent_title}` (trang {} và trang {}) — có thể bài tiếp theo chưa được đặt heading cấp 1 (`#`).",
                    section.title, sections[first_idx].first_page, section.first_page
                ),
                page: Some(section.first_page),
                block_ids: section.block_ids.iter().take(5).copied().collect(),
            });
        } else {
            seen.insert(key, idx);
        }
    }
}

fn check_unmarked_titles(blocks: &[QaBlockRef<'_>], warnings: &mut Vec<QaIssue>) {
    for block in blocks {
        if block.status == BlockStatus::Excluded || block.kind != BlockKind::Title {
            continue;
        }
        let has_heading = block.markdown.lines().any(|line| parse_heading_line(line).is_some());
        if !has_heading && !block.markdown.trim().is_empty() {
            warnings.push(QaIssue {
                code: "title_block_without_heading",
                message: format!(
                    "Khối tiêu đề tại trang {} chưa được gắn cấp heading (`#`, `##`...).",
                    block.page
                ),
                page: Some(block.page),
                block_ids: vec![block.id],
            });
        }
    }
}
