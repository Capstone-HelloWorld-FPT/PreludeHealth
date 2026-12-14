//! Stage 1: normalizes raw blocks into typed atoms, splitting any ATX heading that appears
//! mid-block rather than only on the first line.

use laravel::str::Uuid;

use crate::models::BlockKind;

#[derive(Clone, Debug)]
pub struct BlockInput<'a> {
    pub id: Uuid,
    pub page: i32,
    pub kind: BlockKind,
    pub markdown: &'a str,
    pub continues_previous: Option<bool>,
}

#[derive(Clone, Debug)]
pub enum RawAtom {
    Heading {
        block_id: Uuid,
        page: i32,
        level: usize,
        title: String,
    },
    Content {
        block_id: Uuid,
        page: i32,
        kind: BlockKind,
        text: String,
        continues_previous: Option<bool>,
    },
}

/// Breaks one block into headings and content runs in reading order.
/// Table-of-contents (`Index`) blocks never create headings so they cannot hijack the section tree.
pub fn split_block(block: &BlockInput<'_>) -> Vec<RawAtom> {
    let markdown = block.markdown.trim();
    if markdown.is_empty() {
        return Vec::new();
    }

    if block.kind == BlockKind::Index {
        return vec![RawAtom::Content {
            block_id: block.id,
            page: block.page,
            kind: block.kind,
            text: describe_images(markdown),
            continues_previous: block.continues_previous,
        }];
    }

    let mut atoms = Vec::new();
    let mut buffer: Vec<&str> = Vec::new();
    let mut in_code_fence = false;
    let mut first_content = true;

    for line in markdown.lines() {
        let trimmed = line.trim();
        if trimmed.starts_with("```") {
            in_code_fence = !in_code_fence;
            buffer.push(line);
            continue;
        }

        if !in_code_fence && let Some((level, title)) = parse_heading_line(trimmed) {
            flush_content(&mut buffer, block, &mut first_content, &mut atoms);
            atoms.push(RawAtom::Heading {
                block_id: block.id,
                page: block.page,
                level,
                title,
            });
            continue;
        }

        buffer.push(line);
    }

    flush_content(&mut buffer, block, &mut first_content, &mut atoms);
    atoms
}

fn flush_content(buffer: &mut Vec<&str>, block: &BlockInput<'_>, first_content: &mut bool, atoms: &mut Vec<RawAtom>) {
    let joined = buffer.join("\n");
    buffer.clear();
    let text = joined.trim();
    if text.is_empty() {
        return;
    }

    let continues = if *first_content { block.continues_previous } else { None };
    *first_content = false;

    atoms.push(RawAtom::Content {
        block_id: block.id,
        page: block.page,
        kind: block.kind,
        text: describe_images(text),
        continues_previous: continues,
    });
}

/// `## **II. CHẨN ĐOÁN**` → `Some((2, "II. CHẨN ĐOÁN"))`.
pub fn parse_heading_line(line: &str) -> Option<(usize, String)> {
    let trimmed = line.trim();
    let level = trimmed.chars().take_while(|&ch| ch == '#').count();
    if !(1..=6).contains(&level) || !trimmed[level..].starts_with(' ') {
        return None;
    }
    let without_trailing = trimmed[level..].trim().trim_end_matches('#').trim();
    let cleaned = without_trailing.replace("**", "");
    let title = cleaned.trim().trim_matches('*').trim();
    if title.is_empty() {
        return None;
    }
    Some((level, title.to_owned()))
}

/// Pictures aren't searchable, but their captions are: `![Hình 1. Nẹp](mineru://…)` → `[Hình 1. Nẹp]`.
pub fn describe_images(text: &str) -> String {
    let mut described = String::with_capacity(text.len());
    let mut rest = text;
    while let Some((before, image)) = rest.split_once("![") {
        described.push_str(before);
        let parsed = image
            .split_once("](")
            .and_then(|(caption, target)| Some((caption, target.split_once(')')?.1)));
        if let Some((caption, after)) = parsed {
            let caption = caption.trim();
            if !caption.is_empty() {
                described.push('[');
                described.push_str(caption);
                described.push(']');
            }
            rest = after;
        } else {
            described.push_str("![");
            rest = image;
        }
    }
    described.push_str(rest);
    described
}
