//! Stage 3: stitches cross-page sentences, merges multi-page tables (deduplicating repeated headers
//! or demoting false headers back into data rows), and binds lead-in sentences (`:`) to lists.

use laravel::str::Uuid;
use serde::Serialize;

use crate::models::BlockKind;

use super::tree::SectionContentAtom;

const MAX_LEAD_IN_CHARS: usize = 300;
const MAX_TABLE_CAPTION_CHARS: usize = 250;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
pub struct PageSpan {
    pub first_page: i32,
    pub last_page: i32,
}

impl PageSpan {
    pub fn single(page: i32) -> Self {
        Self {
            first_page: page,
            last_page: page,
        }
    }

    pub fn extend(&mut self, page: i32) {
        self.first_page = self.first_page.min(page);
        self.last_page = self.last_page.max(page);
    }

    pub fn merge(&mut self, other: Self) {
        self.first_page = self.first_page.min(other.first_page);
        self.last_page = self.last_page.max(other.last_page);
    }
}

#[derive(Clone, Debug)]
pub enum LogicalElement {
    Paragraph {
        text: String,
        pages: PageSpan,
        source_blocks: Vec<Uuid>,
    },
    ListWithLeadIn {
        lead_in: Option<String>,
        items: Vec<ListItem>,
        pages: PageSpan,
        source_blocks: Vec<Uuid>,
    },
    Table {
        caption: Option<String>,
        headers: Vec<String>,
        separator: Vec<String>,
        rows: Vec<TableRow>,
        pages: PageSpan,
        source_blocks: Vec<Uuid>,
    },
    Equation {
        markdown: String,
        pages: PageSpan,
        source_blocks: Vec<Uuid>,
    },
    ImageCaption {
        caption: String,
        pages: PageSpan,
        source_blocks: Vec<Uuid>,
    },
}

impl LogicalElement {
    pub fn source_blocks(&self) -> &[Uuid] {
        match self {
            Self::Paragraph { source_blocks, .. }
            | Self::ListWithLeadIn { source_blocks, .. }
            | Self::Table { source_blocks, .. }
            | Self::Equation { source_blocks, .. }
            | Self::ImageCaption { source_blocks, .. } => source_blocks,
        }
    }

    pub fn pages(&self) -> PageSpan {
        match self {
            Self::Paragraph { pages, .. }
            | Self::ListWithLeadIn { pages, .. }
            | Self::Table { pages, .. }
            | Self::Equation { pages, .. }
            | Self::ImageCaption { pages, .. } => *pages,
        }
    }
}

#[derive(Clone, Debug)]
pub struct ListItem {
    pub text: String,
    pub page: i32,
    pub block_id: Uuid,
}

#[derive(Clone, Debug)]
pub struct TableRow {
    pub cells: Vec<String>,
    pub page: i32,
    pub block_id: Uuid,
}

#[derive(Clone, Debug, Default)]
pub struct StitchResult {
    pub elements: Vec<LogicalElement>,
    pub stitched_paragraphs: usize,
    pub stitched_tables: usize,
    pub warnings: Vec<StitchWarning>,
}

#[derive(Clone, Debug)]
pub struct StitchWarning {
    pub code: &'static str,
    pub message: String,
    pub page: i32,
    pub block_ids: Vec<Uuid>,
}

/// Converts a section's ordered content atoms into stitched `LogicalElement`s.
pub fn assemble_section(atoms: &[SectionContentAtom]) -> StitchResult {
    let mut result = StitchResult::default();

    for atom in atoms {
        if atom.kind == BlockKind::Index {
            continue;
        }
        let pieces = parse_atom(atom, &mut result.warnings);
        for (idx, piece) in pieces.into_iter().enumerate() {
            let continues = if idx == 0 { atom.continues_previous } else { None };
            push_element(piece, continues, &mut result);
        }
    }

    result
}

fn push_element(element: LogicalElement, continues: Option<bool>, result: &mut StitchResult) {
    if try_stitch_paragraph(&element, continues, result)
        || try_merge_table(&element, continues, result)
        || try_stitch_list(&element, continues, result)
    {
        return;
    }

    if let LogicalElement::Table {
        caption: None,
        headers,
        separator,
        rows,
        mut pages,
        source_blocks,
    } = element
    {
        if let Some(cap) = take_preceding_table_caption(&mut result.elements) {
            let mut merged_blocks = cap.source_blocks;
            extend_unique(&mut merged_blocks, &source_blocks);
            pages.merge(cap.pages);
            result.elements.push(LogicalElement::Table {
                caption: Some(cap.text),
                headers,
                separator,
                rows,
                pages,
                source_blocks: merged_blocks,
            });
            return;
        }
        result.elements.push(LogicalElement::Table {
            caption: None,
            headers,
            separator,
            rows,
            pages,
            source_blocks,
        });
        return;
    }

    result.elements.push(element);
}

fn try_stitch_paragraph(element: &LogicalElement, continues: Option<bool>, result: &mut StitchResult) -> bool {
    let LogicalElement::Paragraph {
        text: next_text,
        pages: next_pages,
        source_blocks: next_blocks,
    } = element
    else {
        return false;
    };
    let Some(LogicalElement::Paragraph {
        text: prev_text,
        pages: prev_pages,
        source_blocks: prev_blocks,
    }) = result.elements.last_mut()
    else {
        return false;
    };

    let adjacent_page = next_pages.first_page == prev_pages.last_page + 1;
    let should_merge = match continues {
        Some(true) => true,
        Some(false) => false,
        None => adjacent_page && should_stitch_paragraphs(prev_text, next_text),
    };
    if should_merge {
        stitch_text_in_place(prev_text, next_text);
        prev_pages.merge(*next_pages);
        extend_unique(prev_blocks, next_blocks);
        result.stitched_paragraphs += 1;
        return true;
    }

    if continues.is_none() && adjacent_page && looks_like_possible_broken_sentence(prev_text, next_text) {
        let mut ids = prev_blocks.clone();
        extend_unique(&mut ids, next_blocks);
        result.warnings.push(StitchWarning {
            code: "possible_broken_sentence",
            message: format!(
                "Nghi ngờ câu vắt từ trang {} sang trang {} bị cắt đôi. Kiểm tra và chọn nối nếu cần.",
                prev_pages.last_page, next_pages.first_page
            ),
            page: next_pages.first_page,
            block_ids: ids,
        });
    }
    false
}

fn try_merge_table(element: &LogicalElement, continues: Option<bool>, result: &mut StitchResult) -> bool {
    let LogicalElement::Table {
        caption: next_caption,
        headers: next_headers,
        separator: next_sep,
        rows: next_rows,
        pages: next_pages,
        source_blocks: next_blocks,
    } = element
    else {
        return false;
    };
    let Some(LogicalElement::Table {
        headers: prev_headers,
        separator: prev_sep,
        rows: prev_rows,
        pages: prev_pages,
        source_blocks: prev_blocks,
        ..
    }) = result.elements.last_mut()
    else {
        return false;
    };

    let adjacent_page = next_pages.first_page == prev_pages.last_page + 1;
    let has_new_table_caption = next_caption.as_deref().is_some_and(is_new_table_caption);
    let same_cols = !prev_headers.is_empty() && prev_headers.len() == next_headers.len();
    let next_is_headerless =
        next_headers.is_empty() && next_rows.first().is_some_and(|r| r.cells.len() == prev_headers.len());

    let should_merge = match continues {
        Some(true) => true,
        Some(false) => false,
        None => adjacent_page && !has_new_table_caption && (same_cols || next_is_headerless),
    };
    if !should_merge {
        return false;
    }

    let col_count = prev_headers.len().max(next_headers.len());
    if prev_headers.len() < col_count {
        prev_headers.resize(col_count, String::new());
        prev_sep.resize(col_count, "---".to_owned());
    }

    // Demote page-(N+1) header back into a data row when it differs from page N's header or has no separator.
    if !next_headers.is_empty() && (!headers_match(prev_headers, next_headers) || next_sep.is_empty()) {
        let mut cells = next_headers.clone();
        cells.resize(col_count, String::new());
        let page = next_pages.first_page;
        let block_id = next_blocks.first().copied().unwrap_or_else(Uuid::nil);
        prev_rows.push(TableRow { cells, page, block_id });
    }

    for row in next_rows {
        let mut row = row.clone();
        row.cells.resize(col_count, String::new());
        prev_rows.push(row);
    }
    prev_pages.merge(*next_pages);
    extend_unique(prev_blocks, next_blocks);
    result.stitched_tables += 1;
    true
}

fn try_stitch_list(element: &LogicalElement, continues: Option<bool>, result: &mut StitchResult) -> bool {
    let LogicalElement::ListWithLeadIn {
        lead_in: next_lead_in,
        items: next_items,
        pages: next_pages,
        source_blocks: next_blocks,
    } = element
    else {
        return false;
    };

    if next_lead_in.is_none()
        && continues != Some(false)
        && let Some(LogicalElement::ListWithLeadIn {
            items: prev_items,
            pages: prev_pages,
            source_blocks: prev_blocks,
            ..
        }) = result.elements.last_mut()
        && (continues == Some(true) || next_pages.first_page <= prev_pages.last_page + 1)
    {
        prev_items.extend(next_items.iter().cloned());
        prev_pages.merge(*next_pages);
        extend_unique(prev_blocks, next_blocks);
        return true;
    }

    if next_lead_in.is_none()
        && let Some(lead) = take_preceding_lead_in(&mut result.elements)
    {
        let mut merged_blocks = lead.source_blocks;
        extend_unique(&mut merged_blocks, next_blocks);
        let mut merged_pages = lead.pages;
        merged_pages.merge(*next_pages);
        result.elements.push(LogicalElement::ListWithLeadIn {
            lead_in: Some(lead.text),
            items: next_items.clone(),
            pages: merged_pages,
            source_blocks: merged_blocks,
        });
        return true;
    }

    false
}

struct ExtractedPrefix {
    text: String,
    pages: PageSpan,
    source_blocks: Vec<Uuid>,
}

fn take_preceding_lead_in(elements: &mut Vec<LogicalElement>) -> Option<ExtractedPrefix> {
    let last = elements.last()?;
    let LogicalElement::Paragraph {
        text,
        pages,
        source_blocks,
    } = last
    else {
        return None;
    };

    let trimmed = text.trim();
    if !trimmed.ends_with(':') {
        return None;
    }

    // Whole paragraph is a short lead-in (e.g. "Chống chỉ định tuyệt đối:").
    if trimmed.chars().count() <= MAX_LEAD_IN_CHARS {
        let Some(LogicalElement::Paragraph {
            text,
            pages,
            source_blocks,
        }) = elements.pop()
        else {
            return None;
        };
        return Some(ExtractedPrefix {
            text: text.trim().to_owned(),
            pages,
            source_blocks,
        });
    }

    // Multi-line paragraph whose last line is a short lead-in.
    if let Some((before, last_line)) = trimmed.rsplit_once('\n') {
        let last_line = last_line.trim();
        if last_line.ends_with(':') && last_line.chars().count() <= MAX_LEAD_IN_CHARS {
            let before_owned = before.trim().to_owned();
            let lead_text = last_line.to_owned();
            let pages = *pages;
            let blocks = source_blocks.clone();
            if let Some(LogicalElement::Paragraph { text, .. }) = elements.last_mut() {
                *text = before_owned;
            }
            return Some(ExtractedPrefix {
                text: lead_text,
                pages,
                source_blocks: blocks,
            });
        }
    }

    None
}

fn take_preceding_table_caption(elements: &mut Vec<LogicalElement>) -> Option<ExtractedPrefix> {
    let last = elements.last()?;
    let LogicalElement::Paragraph { text, .. } = last else {
        return None;
    };
    let trimmed = text.trim();
    if trimmed.chars().count() > MAX_TABLE_CAPTION_CHARS || trimmed.contains('\n') {
        return None;
    }
    let lower = trimmed.to_lowercase();
    let is_caption = lower.starts_with("bảng ")
        || lower.starts_with("**bảng ")
        || lower.starts_with("table ")
        || lower.starts_with("**table ");
    if !is_caption {
        return None;
    }

    let Some(LogicalElement::Paragraph {
        text,
        pages,
        source_blocks,
    }) = elements.pop()
    else {
        return None;
    };
    Some(ExtractedPrefix {
        text: text.trim().to_owned(),
        pages,
        source_blocks,
    })
}

/// Parses one `SectionContentAtom` into one or more typed `LogicalElement`s.
fn parse_atom(atom: &SectionContentAtom, warnings: &mut Vec<StitchWarning>) -> Vec<LogicalElement> {
    let text = atom.text.trim();
    if text.is_empty() {
        return Vec::new();
    }

    if atom.kind == BlockKind::Equation {
        return vec![LogicalElement::Equation {
            markdown: text.to_owned(),
            pages: PageSpan::single(atom.page),
            source_blocks: vec![atom.block_id],
        }];
    }

    if atom.kind == BlockKind::Image {
        return vec![LogicalElement::ImageCaption {
            caption: text.to_owned(),
            pages: PageSpan::single(atom.page),
            source_blocks: vec![atom.block_id],
        }];
    }

    let lines: Vec<&str> = text.lines().collect();
    let elements = scan_lines(&lines, atom, warnings);

    if atom.kind == BlockKind::Table && !elements.iter().any(|el| matches!(el, LogicalElement::Table { .. })) {
        warnings.push(StitchWarning {
            code: "malformed_table",
            message: format!(
                "Khối bảng tại trang {} không đúng định dạng bảng Markdown (thiếu ký tự `|` hoặc dòng phân cách).",
                atom.page
            ),
            page: atom.page,
            block_ids: vec![atom.block_id],
        });
    }

    elements
}

fn scan_lines(lines: &[&str], atom: &SectionContentAtom, warnings: &mut Vec<StitchWarning>) -> Vec<LogicalElement> {
    let mut elements = Vec::new();
    let mut index = 0;

    while index < lines.len() {
        let line = lines[index].trim();
        if line.is_empty() {
            index += 1;
            continue;
        }

        if is_pipe_row(line) && index + 1 < lines.len() && is_table_separator(lines[index + 1]) {
            let (table, consumed) = parse_gfm_table(&lines[index..], atom, warnings);
            elements.push(table);
            index += consumed;
            continue;
        }

        if atom.kind == BlockKind::Table && is_pipe_row(line) {
            let (table, consumed) = parse_headerless_table(&lines[index..], atom);
            elements.push(table);
            index += consumed;
            continue;
        }

        if is_list_item_start(line) {
            let (items, consumed) = parse_list_items(&lines[index..], atom);
            let lead_in = take_preceding_lead_in(&mut elements).map(|prefix| prefix.text);
            elements.push(LogicalElement::ListWithLeadIn {
                lead_in,
                items,
                pages: PageSpan::single(atom.page),
                source_blocks: vec![atom.block_id],
            });
            index += consumed;
            continue;
        }

        let (para, consumed) = take_paragraph_lines(&lines[index..], atom.kind == BlockKind::Table);
        if !para.is_empty() {
            elements.push(LogicalElement::Paragraph {
                text: para,
                pages: PageSpan::single(atom.page),
                source_blocks: vec![atom.block_id],
            });
        }
        index += consumed.max(1);
    }

    elements
}

fn take_paragraph_lines(lines: &[&str], is_table_block: bool) -> (String, usize) {
    let mut para_lines = Vec::new();
    let mut consumed = 0;
    while consumed < lines.len() {
        let current = lines[consumed].trim();
        if current.is_empty() {
            consumed += 1;
            break;
        }
        if is_list_item_start(current) {
            break;
        }
        if is_pipe_row(current) && (is_table_block || lines.get(consumed + 1).is_some_and(|n| is_table_separator(n))) {
            break;
        }
        para_lines.push(current);
        consumed += 1;
    }
    (para_lines.join("\n"), consumed)
}

fn parse_gfm_table(
    lines: &[&str],
    atom: &SectionContentAtom,
    warnings: &mut Vec<StitchWarning>,
) -> (LogicalElement, usize) {
    let headers = parse_table_cells(lines[0]);
    let raw_sep = parse_table_cells(lines[1]);
    let mut col_count = headers.len().max(raw_sep.len());

    let mut rows = Vec::new();
    let mut consumed = 2;
    let mut uneven_cols = false;

    while consumed < lines.len() {
        let trimmed = lines[consumed].trim();
        if trimmed.is_empty() || !is_pipe_row(trimmed) {
            break;
        }
        if is_table_separator(trimmed) {
            consumed += 1;
            continue;
        }
        let cells = parse_table_cells(trimmed);
        if cells.len() != col_count {
            uneven_cols = true;
            col_count = col_count.max(cells.len());
        }
        rows.push(TableRow {
            cells,
            page: atom.page,
            block_id: atom.block_id,
        });
        consumed += 1;
    }

    let mut headers = headers;
    headers.resize(col_count, String::new());
    let mut separator = raw_sep;
    separator.resize(col_count, "---".to_owned());
    for row in &mut rows {
        row.cells.resize(col_count, String::new());
    }

    if uneven_cols {
        warnings.push(StitchWarning {
            code: "malformed_table",
            message: format!("Bảng tại trang {} có số cột không đồng nhất giữa các dòng.", atom.page),
            page: atom.page,
            block_ids: vec![atom.block_id],
        });
    }

    (
        LogicalElement::Table {
            caption: None,
            headers,
            separator,
            rows,
            pages: PageSpan::single(atom.page),
            source_blocks: vec![atom.block_id],
        },
        consumed,
    )
}

fn parse_headerless_table(lines: &[&str], atom: &SectionContentAtom) -> (LogicalElement, usize) {
    let mut rows = Vec::new();
    let mut consumed = 0;
    let mut col_count = 0;

    while consumed < lines.len() {
        let trimmed = lines[consumed].trim();
        if trimmed.is_empty() || !is_pipe_row(trimmed) {
            break;
        }
        if is_table_separator(trimmed) {
            consumed += 1;
            continue;
        }
        let cells = parse_table_cells(trimmed);
        col_count = col_count.max(cells.len());
        rows.push(TableRow {
            cells,
            page: atom.page,
            block_id: atom.block_id,
        });
        consumed += 1;
    }

    for row in &mut rows {
        row.cells.resize(col_count, String::new());
    }

    (
        LogicalElement::Table {
            caption: None,
            headers: Vec::new(),
            separator: Vec::new(),
            rows,
            pages: PageSpan::single(atom.page),
            source_blocks: vec![atom.block_id],
        },
        consumed,
    )
}

fn parse_list_items(lines: &[&str], atom: &SectionContentAtom) -> (Vec<ListItem>, usize) {
    let mut items: Vec<ListItem> = Vec::new();
    let mut consumed = 0;

    while consumed < lines.len() {
        let raw = lines[consumed];
        let trimmed = raw.trim();
        if trimmed.is_empty() {
            // Look ahead: if next non-empty line is another list item, keep going; else end list.
            let next_is_list = lines
                .get(consumed + 1)
                .is_some_and(|next| is_list_item_start(next.trim()));
            if next_is_list {
                consumed += 1;
                continue;
            }
            break;
        }

        if is_pipe_row(trimmed) && lines.get(consumed + 1).is_some_and(|n| is_table_separator(n)) {
            break;
        }

        if is_list_item_start(trimmed) {
            items.push(ListItem {
                text: raw.trim_end().to_owned(),
                page: atom.page,
                block_id: atom.block_id,
            });
            consumed += 1;
        } else if let Some(last) = items.last_mut() {
            // Indented or wrapped continuation line of the current list item.
            last.text.push('\n');
            last.text.push_str(raw.trim_end());
            consumed += 1;
        } else {
            break;
        }
    }

    (items, consumed)
}

pub fn is_pipe_row(line: &str) -> bool {
    let trimmed = line.trim();
    trimmed.starts_with('|') || (trimmed.matches('|').count() >= 2)
}

/// Accepts any GFM table divider: `| --- | --- |`, `|---|---|`, `|:---|---:|`, `| :---: |`.
pub fn is_table_separator(line: &str) -> bool {
    let trimmed = line.trim();
    if !trimmed.contains('-') || !trimmed.contains('|') {
        return false;
    }
    let cells = parse_table_cells(trimmed);
    !cells.is_empty()
        && cells.iter().all(|cell| {
            let core = cell.trim().trim_matches(':');
            core.len() >= 2 && core.chars().all(|c| c == '-')
        })
}

/// Splits a pipe table row into cells while respecting escaped `\|`.
pub fn parse_table_cells(line: &str) -> Vec<String> {
    let mut trimmed = line.trim();
    if let Some(rest) = trimmed.strip_prefix('|') {
        trimmed = rest;
    }
    if let Some(rest) = trimmed.strip_suffix('|')
        && !rest.ends_with('\\')
    {
        trimmed = rest;
    }

    let mut cells = Vec::new();
    let mut current = String::new();
    let mut escaped = false;
    for ch in trimmed.chars() {
        if escaped {
            current.push(ch);
            escaped = false;
            continue;
        }
        if ch == '\\' {
            escaped = true;
            current.push(ch);
            continue;
        }
        if ch == '|' {
            cells.push(current.trim().to_owned());
            current.clear();
        } else {
            current.push(ch);
        }
    }
    cells.push(current.trim().to_owned());
    cells
}

pub fn is_list_item_start(trimmed: &str) -> bool {
    if trimmed.starts_with("- ")
        || trimmed.starts_with("* ")
        || trimmed.starts_with("+ ")
        || trimmed.starts_with("• ")
        || trimmed.starts_with("– ")
    {
        return true;
    }

    // Numbered (`1. `, `2) `) or lettered (`a) `, `b. `) list markers.
    let bytes = trimmed.as_bytes();
    let digit_count = bytes.iter().take_while(|b| b.is_ascii_digit()).count();
    if digit_count > 0 && digit_count <= 3 {
        let rest = &trimmed[digit_count..];
        if rest.starts_with(". ") || rest.starts_with(") ") {
            return true;
        }
    }

    if let Some(first) = trimmed.chars().next()
        && first.is_ascii_lowercase()
    {
        let rest = &trimmed[first.len_utf8()..];
        if rest.starts_with(") ") || rest.starts_with(". ") {
            return true;
        }
    }

    false
}

fn headers_match(a: &[String], b: &[String]) -> bool {
    if a.len() != b.len() {
        return false;
    }
    a.iter()
        .zip(b.iter())
        .all(|(left, right)| normalize_header(left) == normalize_header(right))
}

fn normalize_header(cell: &str) -> String {
    let stripped = cell.replace("**", "").replace('*', "");
    let lower = stripped.to_lowercase();
    let without_cont = lower
        .replace("(tiếp theo)", "")
        .replace("(tiếp)", "")
        .replace("(continued)", "");
    without_cont.split_whitespace().collect::<Vec<_>>().join(" ")
}

fn is_new_table_caption(caption: &str) -> bool {
    let lower = caption.to_lowercase();
    !lower.contains("tiếp") && !lower.contains("continued")
}

/// Determines whether two consecutive cross-page paragraphs are one broken sentence.
fn should_stitch_paragraphs(prev: &str, next: &str) -> bool {
    let prev = prev.trim_end();
    let next = next.trim_start();
    if prev.is_empty() || next.is_empty() {
        return false;
    }
    if ends_with_sentence_terminator(prev) {
        return false;
    }
    if starts_new_structural_block(next) {
        return false;
    }

    let first_char = next.chars().next();
    let starts_lower_or_number =
        first_char.is_some_and(|c| c.is_lowercase() || c.is_ascii_digit() || matches!(c, '(' | '%' | ',' | ';'));
    let ends_with_connector = prev.ends_with([',', '-', '–', '/']) || ends_with_vietnamese_connector(prev);

    starts_lower_or_number || ends_with_connector
}

fn looks_like_possible_broken_sentence(prev: &str, next: &str) -> bool {
    let prev = prev.trim_end();
    let next = next.trim_start();
    !prev.is_empty() && !next.is_empty() && !ends_with_sentence_terminator(prev) && !starts_new_structural_block(next)
}

fn ends_with_sentence_terminator(text: &str) -> bool {
    let trimmed = text.trim_end_matches(['"', '”', ')', ']']);
    if trimmed.ends_with(['?', '!', ':', ';', '…']) {
        return true;
    }
    if let Some(without_dot) = trimmed.strip_suffix('.') {
        // An abbreviation like "vd.", "BS.", "mg." does NOT end a sentence.
        let last_word = without_dot.rsplit(|c: char| !c.is_alphanumeric()).next().unwrap_or("");
        return !is_protected_abbreviation(last_word);
    }
    false
}

fn starts_new_structural_block(text: &str) -> bool {
    if is_list_item_start(text) {
        return true;
    }
    let lower = text.to_lowercase();
    lower.starts_with("**lưu ý")
        || lower.starts_with("**ghi chú")
        || lower.starts_with("lưu ý:")
        || lower.starts_with("ghi chú:")
        || lower.starts_with("bảng ")
        || lower.starts_with("hình ")
        || lower.starts_with("**bảng ")
        || lower.starts_with("**hình ")
}

fn ends_with_vietnamese_connector(text: &str) -> bool {
    const CONNECTORS: &[&str] = &[
        " và", " hoặc", " của", " với", " như", " là", " từ", " đến", " cho", " trong", " khi", " nếu", " nhưng",
        " theo", " bằng", " trên", " dưới", " quá", " gồm", " không",
    ];
    let lower = text.to_lowercase();
    CONNECTORS.iter().any(|suffix| lower.ends_with(suffix))
}

fn stitch_text_in_place(prev: &mut String, next: &str) {
    let next = next.trim_start();
    // Soft hyphenated Latin/drug word split across lines: "hydro-" + "cortisone".
    if prev.ends_with('-')
        && !prev.ends_with(" -")
        && prev.chars().rev().nth(1).is_some_and(char::is_alphabetic)
        && next.chars().next().is_some_and(char::is_lowercase)
    {
        prev.pop();
        prev.push_str(next);
    } else {
        if !prev.ends_with(' ') {
            prev.push(' ');
        }
        prev.push_str(next);
    }
}

/// Abbreviations common in Vietnamese Ministry of Health guidelines that end in `.` without ending a sentence.
pub fn is_protected_abbreviation(word: &str) -> bool {
    if word.is_empty() {
        return false;
    }
    let lower = word.to_lowercase();
    if lower.chars().count() == 1 && lower.chars().all(char::is_alphabetic) {
        return true;
    }
    matches!(
        lower.as_str(),
        "gs" | "pgs"
            | "ts"
            | "ths"
            | "bs"
            | "bscki"
            | "bsckii"
            | "ds"
            | "đd"
            | "ktv"
            | "cn"
            | "ks"
            | "số"
            | "qđ"
            | "byt"
            | "nđ"
            | "tt"
            | "tr"
            | "vd"
            | "vv"
            | "tp"
            | "stt"
            | "mg"
            | "ml"
            | "mcg"
            | "kg"
            | "cm"
            | "mm"
            | "mmhg"
            | "iu"
            | "ui"
            | "đv"
            | "iv"
            | "im"
            | "sc"
            | "po"
            | "tid"
            | "bid"
            | "qd"
            | "prn"
            | "etc"
            | "vs"
            | "approx"
            | "max"
            | "min"
            | "sp"
            | "spp"
            | "ii"
            | "iii"
            | "vi"
            | "vii"
            | "viii"
            | "ix"
    )
}

pub fn extend_unique(target: &mut Vec<Uuid>, more: &[Uuid]) {
    for &id in more {
        if !target.contains(&id) {
            target.push(id);
        }
    }
}
