//! Stage 4: structure-aware chunking over stitched `LogicalElement`s.
//! Repeats table headers and list lead-in sentences across split chunks, respects Vietnamese
//! medical sentence boundaries, and enforces a hard upper bound on chunk length.

use laravel::str::Uuid;
use serde::Serialize;

use super::stitch::{
    ListItem, LogicalElement, PageSpan, StitchWarning, TableRow, extend_unique, is_protected_abbreviation,
};
use super::tree::SectionNode;

/// ~500–600 tokens of Vietnamese: enough for a whole short section, small enough to pinpoint answers.
pub const TARGET_CHUNK_CHARS: usize = 2000;
/// Hard safety cap so no chunk can overflow embedding model context.
pub const HARD_MAX_CHARS: usize = 2800;
/// Maximum prefix length (table header or list lead-in) repeated on every split piece.
const MAX_REPEAT_PREFIX_CHARS: usize = 600;

#[derive(Debug, Serialize)]
pub struct OutlineChunk {
    pub section: usize,
    pub heading: String,
    pub content: String,
    pub first_page: i32,
    pub last_page: i32,
    pub source_block_ids: Vec<Uuid>,
}

#[derive(Clone, Debug)]
struct RenderedPart {
    text: String,
    pages: PageSpan,
    source_blocks: Vec<Uuid>,
}

pub struct ChunkOutput {
    pub chunks: Vec<OutlineChunk>,
    pub warnings: Vec<StitchWarning>,
}

pub fn build_chunks(sections: &[SectionNode], section_elements: &[Vec<LogicalElement>]) -> ChunkOutput {
    let mut chunks = Vec::new();
    let mut warnings = Vec::new();

    for (index, section) in sections.iter().enumerate() {
        if section.parent.is_none() && section.searchable {
            add_chunks(
                sections,
                section_elements,
                index,
                &section.title,
                &mut chunks,
                &mut warnings,
            );
        }
    }

    ChunkOutput { chunks, warnings }
}

type Piece = (Option<usize>, Vec<RenderedPart>);

fn add_chunks(
    sections: &[SectionNode],
    section_elements: &[Vec<LogicalElement>],
    index: usize,
    heading: &str,
    chunks: &mut Vec<OutlineChunk>,
    warnings: &mut Vec<StitchWarning>,
) {
    if !sections[index].searchable {
        return;
    }

    let whole = whole_parts(sections, section_elements, index);
    if parts_len(&whole) <= TARGET_CHUNK_CHARS {
        push_chunk(index, heading, &whole, chunks);
        return;
    }

    let mut group: Vec<Piece> = Vec::new();
    for element in &section_elements[index] {
        for part in split_element(element, warnings) {
            add_piece(sections, index, heading, (None, vec![part]), &mut group, chunks);
        }
    }

    for child in children(sections, index) {
        if !sections[child].searchable {
            continue;
        }
        let text = whole_parts(sections, section_elements, child);
        if text.is_empty() {
            continue;
        }
        if parts_len(&text) <= TARGET_CHUNK_CHARS {
            add_piece(sections, index, heading, (Some(child), text), &mut group, chunks);
        } else {
            push_group(sections, index, heading, &mut group, chunks);
            let child_heading = format!("{heading} > {}", sections[child].title);
            add_chunks(sections, section_elements, child, &child_heading, chunks, warnings);
        }
    }

    push_group(sections, index, heading, &mut group, chunks);
}

fn add_piece(
    sections: &[SectionNode],
    index: usize,
    heading: &str,
    piece: Piece,
    group: &mut Vec<Piece>,
    chunks: &mut Vec<OutlineChunk>,
) {
    let gathered: usize = group.iter().map(|(_, parts)| parts_len(parts)).sum();
    if !group.is_empty() && gathered + parts_len(&piece.1) > TARGET_CHUNK_CHARS {
        push_group(sections, index, heading, group, chunks);
    }
    group.push(piece);
}

fn push_group(
    sections: &[SectionNode],
    index: usize,
    heading: &str,
    group: &mut Vec<Piece>,
    chunks: &mut Vec<OutlineChunk>,
) {
    let group = std::mem::take(group);
    if group.is_empty() {
        return;
    }
    if let [(Some(child), parts)] = group.as_slice() {
        let child_heading = format!("{heading} > {}", sections[*child].title);
        push_chunk(*child, &child_heading, parts, chunks);
        return;
    }

    let mut gathered = Vec::new();
    for (child, parts) in group {
        if let Some(child_idx) = child {
            gathered.push(title_part(&sections[child_idx]));
        }
        gathered.extend(parts);
    }
    push_chunk(index, heading, &gathered, chunks);
}

fn title_part(section: &SectionNode) -> RenderedPart {
    RenderedPart {
        text: format!("{} {}", "#".repeat(section.level), section.title),
        pages: PageSpan::single(section.first_page),
        source_blocks: Vec::new(),
    }
}

fn children(sections: &[SectionNode], index: usize) -> impl Iterator<Item = usize> + '_ {
    (index + 1..sections.len()).filter(move |&child| sections[child].parent == Some(index))
}

fn whole_parts(sections: &[SectionNode], section_elements: &[Vec<LogicalElement>], index: usize) -> Vec<RenderedPart> {
    if !sections[index].searchable {
        return Vec::new();
    }

    let mut parts: Vec<RenderedPart> = section_elements[index].iter().map(render_whole).collect();
    for child in children(sections, index) {
        if !sections[child].searchable {
            continue;
        }
        let under = whole_parts(sections, section_elements, child);
        if under.is_empty() {
            continue;
        }
        parts.push(title_part(&sections[child]));
        parts.extend(under);
    }
    parts
}

fn parts_len(parts: &[RenderedPart]) -> usize {
    let text_len: usize = parts.iter().map(|part| part.text.chars().count()).sum();
    let sep_len = parts.len().saturating_sub(1) * 2;
    text_len + sep_len
}

fn push_chunk(section: usize, heading: &str, parts: &[RenderedPart], chunks: &mut Vec<OutlineChunk>) {
    let Some(first) = parts.first() else {
        return;
    };
    let mut pages = first.pages;
    let mut source_block_ids = Vec::new();
    let mut texts = Vec::with_capacity(parts.len());

    for part in parts {
        pages.merge(part.pages);
        extend_unique(&mut source_block_ids, &part.source_blocks);
        texts.push(part.text.as_str());
    }

    let content = texts.join("\n\n");
    if content.trim().is_empty() {
        return;
    }

    chunks.push(OutlineChunk {
        section,
        heading: heading.to_owned(),
        content,
        first_page: pages.first_page,
        last_page: pages.last_page,
        source_block_ids,
    });
}

fn render_whole(element: &LogicalElement) -> RenderedPart {
    let text = match element {
        LogicalElement::Paragraph { text, .. } => text.clone(),
        LogicalElement::ListWithLeadIn { lead_in, items, .. } => {
            let body = items
                .iter()
                .map(|item| item.text.as_str())
                .collect::<Vec<_>>()
                .join("\n");
            match lead_in {
                Some(lead) => format!("{lead}\n{body}"),
                None => body,
            }
        }
        LogicalElement::Table {
            caption,
            headers,
            separator,
            rows,
            ..
        } => render_table_text(caption.as_deref(), headers, separator, rows),
        LogicalElement::Equation { markdown, .. } => markdown.clone(),
        LogicalElement::ImageCaption { caption, .. } => caption.clone(),
    };

    RenderedPart {
        text,
        pages: element.pages(),
        source_blocks: element.source_blocks().to_vec(),
    }
}

fn split_element(element: &LogicalElement, warnings: &mut Vec<StitchWarning>) -> Vec<RenderedPart> {
    let whole = render_whole(element);
    if whole.text.chars().count() <= TARGET_CHUNK_CHARS {
        return vec![whole];
    }

    match element {
        LogicalElement::Table {
            caption,
            headers,
            separator,
            rows,
            source_blocks,
            ..
        } => split_table(caption.as_deref(), headers, separator, rows, source_blocks),
        LogicalElement::ListWithLeadIn {
            lead_in,
            items,
            pages,
            source_blocks,
        } => split_list(lead_in.as_deref(), items, *pages, source_blocks, warnings),
        LogicalElement::Paragraph {
            text,
            pages,
            source_blocks,
        } => split_prose(text, None, *pages, source_blocks),
        LogicalElement::Equation {
            markdown,
            pages,
            source_blocks,
        } => split_prose(markdown, None, *pages, source_blocks),
        LogicalElement::ImageCaption {
            caption,
            pages,
            source_blocks,
        } => split_prose(caption, None, *pages, source_blocks),
    }
}

fn render_table_header(caption: Option<&str>, headers: &[String], separator: &[String]) -> String {
    let mut lines = Vec::new();
    if let Some(cap) = caption {
        lines.push(cap.to_owned());
    }
    if !headers.is_empty() {
        lines.push(format!("| {} |", headers.join(" | ")));
        let sep_cells: Vec<&str> = if separator.is_empty() {
            vec!["---"; headers.len()]
        } else {
            separator.iter().map(String::as_str).collect()
        };
        lines.push(format!("| {} |", sep_cells.join(" | ")));
    }
    lines.join("\n")
}

fn render_table_row(row: &TableRow) -> String {
    format!("| {} |", row.cells.join(" | "))
}

fn render_table_text(caption: Option<&str>, headers: &[String], separator: &[String], rows: &[TableRow]) -> String {
    let header = render_table_header(caption, headers, separator);
    let body = rows.iter().map(render_table_row).collect::<Vec<_>>().join("\n");
    if header.is_empty() {
        body
    } else if body.is_empty() {
        header
    } else {
        format!("{header}\n{body}")
    }
}

fn split_table(
    caption: Option<&str>,
    headers: &[String],
    separator: &[String],
    rows: &[TableRow],
    table_source_blocks: &[Uuid],
) -> Vec<RenderedPart> {
    let full_header = render_table_header(caption, headers, separator);
    let prefix = if full_header.chars().count() <= MAX_REPEAT_PREFIX_CHARS {
        full_header
    } else {
        render_table_header(None, headers, separator)
    };

    if rows.is_empty() {
        return vec![RenderedPart {
            text: prefix,
            pages: PageSpan::single(1),
            source_blocks: table_source_blocks.to_vec(),
        }];
    }

    let mut pieces = Vec::new();
    let mut current_rows: Vec<&TableRow> = Vec::new();
    let mut current_len = prefix.chars().count();

    for row in rows {
        let rendered = render_table_row(row);
        let row_len = rendered.chars().count() + 1;

        if !current_rows.is_empty() && current_len + row_len > TARGET_CHUNK_CHARS {
            pieces.push(finalize_table_piece(&prefix, &current_rows, table_source_blocks));
            current_rows.clear();
            current_len = prefix.chars().count();
        }

        // Single row longer than HARD_MAX_CHARS: split safely while keeping the header.
        if current_rows.is_empty() && prefix.chars().count() + row_len > HARD_MAX_CHARS {
            let mut blocks = table_source_blocks.to_vec();
            extend_unique(&mut blocks, &[row.block_id]);
            pieces.extend(split_prose(
                &rendered,
                (!prefix.is_empty()).then_some(prefix.as_str()),
                PageSpan::single(row.page),
                &blocks,
            ));
            continue;
        }

        current_rows.push(row);
        current_len += row_len;
    }

    if !current_rows.is_empty() {
        pieces.push(finalize_table_piece(&prefix, &current_rows, table_source_blocks));
    }

    pieces
}

fn finalize_table_piece(prefix: &str, rows: &[&TableRow], table_source_blocks: &[Uuid]) -> RenderedPart {
    let first_page = rows.first().map_or(1, |r| r.page);
    let mut pages = PageSpan::single(first_page);
    let mut blocks = Vec::new();
    if let Some(&header_block) = table_source_blocks.first() {
        blocks.push(header_block);
    }

    let mut lines = Vec::with_capacity(rows.len() + 1);
    if !prefix.is_empty() {
        lines.push(prefix.to_owned());
    }
    for row in rows {
        pages.extend(row.page);
        extend_unique(&mut blocks, &[row.block_id]);
        lines.push(render_table_row(row));
    }

    RenderedPart {
        text: lines.join("\n"),
        pages,
        source_blocks: blocks,
    }
}

fn split_list(
    lead_in: Option<&str>,
    items: &[ListItem],
    list_pages: PageSpan,
    list_source_blocks: &[Uuid],
    warnings: &mut Vec<StitchWarning>,
) -> Vec<RenderedPart> {
    let prefix = lead_in.filter(|lead| lead.chars().count() <= MAX_REPEAT_PREFIX_CHARS);
    let prefix_len = prefix.map_or(0, |p| p.chars().count() + 1);

    let mut pieces = Vec::new();
    let mut current_items: Vec<&ListItem> = Vec::new();
    let mut current_len = prefix_len;

    for item in items {
        let item_len = item.text.chars().count() + 1;
        if !current_items.is_empty() && current_len + item_len > TARGET_CHUNK_CHARS {
            pieces.push(finalize_list_piece(prefix, &current_items, list_source_blocks));
            current_items.clear();
            current_len = prefix_len;
        }

        if current_items.is_empty() && prefix_len + item_len > TARGET_CHUNK_CHARS {
            let mut blocks = Vec::new();
            if let Some(&lead_block) = list_source_blocks.first() {
                blocks.push(lead_block);
            }
            extend_unique(&mut blocks, &[item.block_id]);
            pieces.extend(split_prose(&item.text, prefix, PageSpan::single(item.page), &blocks));
            continue;
        }

        current_items.push(item);
        current_len += item_len;
    }

    if !current_items.is_empty() {
        pieces.push(finalize_list_piece(prefix, &current_items, list_source_blocks));
    }

    if pieces.len() > 1 && prefix.is_none() {
        warnings.push(StitchWarning {
            code: "list_without_lead_in",
            message: format!(
                "Danh sách dài tại trang {} bị tách thành {} đoạn nhưng không có câu dẫn (`:`) phía trên.",
                list_pages.first_page,
                pieces.len()
            ),
            page: list_pages.first_page,
            block_ids: list_source_blocks.to_vec(),
        });
    }

    pieces
}

fn finalize_list_piece(prefix: Option<&str>, items: &[&ListItem], list_source_blocks: &[Uuid]) -> RenderedPart {
    let first_page = items.first().map_or(1, |i| i.page);
    let mut pages = PageSpan::single(first_page);
    let mut blocks = Vec::new();
    if prefix.is_some()
        && let Some(&lead_block) = list_source_blocks.first()
    {
        blocks.push(lead_block);
    }

    let mut lines = Vec::with_capacity(items.len() + 1);
    if let Some(lead) = prefix {
        lines.push(lead.to_owned());
    }
    for item in items {
        pages.extend(item.page);
        extend_unique(&mut blocks, &[item.block_id]);
        lines.push(item.text.clone());
    }

    RenderedPart {
        text: lines.join("\n"),
        pages,
        source_blocks: blocks,
    }
}

fn split_prose(text: &str, prefix: Option<&str>, pages: PageSpan, source_blocks: &[Uuid]) -> Vec<RenderedPart> {
    let prefix_str = prefix.unwrap_or("");
    let prefix_len = if prefix_str.is_empty() {
        0
    } else {
        prefix_str.chars().count() + 1
    };
    let budget = TARGET_CHUNK_CHARS.saturating_sub(prefix_len).max(200);
    let hard_budget = HARD_MAX_CHARS.saturating_sub(prefix_len).max(400);

    let mut units: Vec<String> = Vec::new();
    for line in text.lines() {
        let trimmed = line.trim();
        if trimmed.is_empty() {
            continue;
        }
        for sentence in split_medical_sentences(trimmed) {
            if sentence.chars().count() <= hard_budget {
                units.push(sentence);
            } else {
                units.extend(hard_split_long_unit(&sentence, budget, hard_budget));
            }
        }
    }

    let mut pieces = Vec::new();
    let mut current = String::new();

    for unit in units {
        let sep_len = usize::from(!current.is_empty());
        if !current.is_empty() && current.chars().count() + sep_len + unit.chars().count() > budget {
            pieces.push(RenderedPart {
                text: with_prefix(prefix_str, &current),
                pages,
                source_blocks: source_blocks.to_vec(),
            });
            current.clear();
        }
        if !current.is_empty() {
            current.push(' ');
        }
        current.push_str(&unit);
    }

    if !current.is_empty() {
        pieces.push(RenderedPart {
            text: with_prefix(prefix_str, &current),
            pages,
            source_blocks: source_blocks.to_vec(),
        });
    }

    pieces
}

fn with_prefix(prefix: &str, body: &str) -> String {
    if prefix.is_empty() {
        body.to_owned()
    } else {
        format!("{prefix}\n{body}")
    }
}

/// Splits Vietnamese medical prose into sentences without breaking abbreviations (`PGS. TS.`,
/// `BS.`, `vd.`, `mg.`), decimals (`0.5`), ICD codes (`J18.9`), or numbered items (`1. `).
pub fn split_medical_sentences(text: &str) -> Vec<String> {
    let mut sentences = Vec::new();
    let chars: Vec<(usize, char)> = text.char_indices().collect();
    let mut start = 0;
    let mut idx = 0;

    while idx < chars.len() {
        let (byte_pos, ch) = chars[idx];
        let is_ender = matches!(ch, '.' | '?' | '!' | '…');
        if !is_ender {
            idx += 1;
            continue;
        }

        // Skip optional closing quote/bracket immediately after sentence punctuation.
        let mut end_idx = idx;
        while end_idx + 1 < chars.len() && matches!(chars[end_idx + 1].1, '"' | '”' | ')' | ']') {
            end_idx += 1;
        }

        let after_idx = end_idx + 1;
        if after_idx >= chars.len() {
            break;
        }
        if !chars[after_idx].1.is_whitespace() {
            idx += 1;
            continue;
        }

        // Find first non-whitespace character of the potential next sentence.
        let mut next_idx = after_idx;
        while next_idx < chars.len() && chars[next_idx].1.is_whitespace() {
            next_idx += 1;
        }
        if next_idx >= chars.len() {
            break;
        }

        if ch == '.' {
            // Protect decimals and codes (`0.5`, `J18.9`) — already skipped above because no whitespace,
            // plus protect abbreviations and leading numbers (`1. `, `PGS. `, `BS. `, `vd. `).
            let before = &text[start..byte_pos];
            let last_token = before.rsplit(|c: char| !c.is_alphanumeric()).next().unwrap_or("");
            if is_protected_abbreviation(last_token)
                || (!last_token.is_empty() && last_token.chars().all(|c| c.is_ascii_digit()))
            {
                idx += 1;
                continue;
            }
        }

        let next_char = chars[next_idx].1;
        let valid_next =
            next_char.is_uppercase() || next_char.is_ascii_digit() || matches!(next_char, '(' | '[' | '"' | '“' | '-');
        if !valid_next {
            idx += 1;
            continue;
        }

        let cut_end = chars[after_idx].0;
        let segment = text[start..cut_end].trim();
        if !segment.is_empty() {
            sentences.push(segment.to_owned());
        }
        start = chars[next_idx].0;
        idx = next_idx;
    }

    let tail = text[start..].trim();
    if !tail.is_empty() {
        sentences.push(tail.to_owned());
    }

    sentences
}

/// Fallback splitter for pathologically long punctuation-less runs (e.g. OCR errors).
fn hard_split_long_unit(text: &str, target: usize, hard_max: usize) -> Vec<String> {
    let mut parts = Vec::new();
    let mut rest = text.trim();

    while rest.chars().count() > hard_max {
        let cut = find_fallback_cut(rest, target, hard_max);
        let (head, tail) = rest.split_at(cut);
        let head = head.trim();
        if !head.is_empty() {
            parts.push(head.to_owned());
        }
        rest = tail.trim();
    }

    if !rest.is_empty() {
        parts.push(rest.to_owned());
    }
    parts
}

fn find_fallback_cut(text: &str, target: usize, hard_max: usize) -> usize {
    let char_offsets: Vec<usize> = text.char_indices().map(|(i, _)| i).collect();
    let max_idx = hard_max.min(char_offsets.len().saturating_sub(1));
    let min_idx = (target / 2).min(max_idx);
    let window = &text[..char_offsets[max_idx]];

    // Prefer `; `, then `, `, then whitespace inside `[min_idx..max_idx]`.
    for delim in ["; ", ", ", " "] {
        if let Some(pos) = window.rfind(delim)
            && pos >= char_offsets[min_idx]
        {
            return pos + delim.len();
        }
    }

    char_offsets[max_idx]
}
