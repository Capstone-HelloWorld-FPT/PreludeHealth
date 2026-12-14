//! Cuts a reviewed guideline into sections and search chunks, using nothing but the headings its
//! reviewers approved: `#` is an article (one disease or one technique), `##` to `######` the
//! sections under it. The same blocks always give the same result, so a draft's outline can be shown
//! before it is approved.

use laravel::str::Uuid;
use serde::Serialize;

use crate::models::{BlockStatus, GuidelineBlock, SectionKind};

/// About 600 tokens of Vietnamese: enough for a whole short section, and small enough that a match
/// says where the answer is.
const CHUNK_CHARS: usize = 2000;

#[derive(Debug, Serialize)]
pub struct Outline {
    pub sections: Vec<OutlineSection>,
    pub chunks: Vec<OutlineChunk>,
}

/// Sections come in reading order, so a parent is always before its children.
#[derive(Debug, Serialize)]
pub struct OutlineSection {
    pub parent: Option<usize>,
    /// 1 for an article.
    pub level: usize,
    pub position: i32,
    pub kind: SectionKind,
    pub title: String,
    pub first_page: i32,
    pub last_page: i32,
    #[serde(skip)]
    pub block_ids: Vec<Uuid>,
    #[serde(skip)]
    parts: Vec<Part>,
}

#[derive(Debug, Serialize)]
pub struct OutlineChunk {
    pub section: usize,
    pub heading: String,
    pub content: String,
    pub first_page: i32,
    pub last_page: i32,
}

#[derive(Clone, Debug)]
struct Part {
    page: i32,
    text: String,
}

impl Outline {
    /// `blocks` must be in reading order. Excluded ones are skipped.
    pub fn of_blocks(blocks: &[GuidelineBlock]) -> Self {
        Self::build(
            blocks
                .iter()
                .filter(|block| block.status != BlockStatus::Excluded)
                .map(|block| (block.id, block.page, block.markdown.as_str())),
        )
    }

    /// From each block's id, page and Markdown.
    fn build<'a>(blocks: impl Iterator<Item = (Uuid, i32, &'a str)>) -> Self {
        let sections = sections(blocks);
        let mut chunks = Vec::new();
        for (index, section) in sections.iter().enumerate() {
            if section.kind == SectionKind::Article {
                add_chunks(&sections, index, &section.title, &mut chunks);
            }
        }
        Self { sections, chunks }
    }
}

impl OutlineSection {
    fn new(kind: SectionKind, level: usize, title: String, page: i32, parent: Option<usize>, siblings: usize) -> Self {
        Self {
            parent,
            level,
            position: i32::try_from(siblings).unwrap_or(i32::MAX),
            kind,
            title,
            first_page: page,
            last_page: page,
            block_ids: Vec::new(),
            parts: Vec::new(),
        }
    }
}

fn sections<'a>(blocks: impl Iterator<Item = (Uuid, i32, &'a str)>) -> Vec<OutlineSection> {
    let mut sections: Vec<OutlineSection> = Vec::new();
    // The section being read and those it is in, outermost first.
    let mut open: Vec<usize> = Vec::new();

    for (id, page, markdown) in blocks {
        let (heading, text) = split_heading(markdown);
        let in_article = open
            .first()
            .is_some_and(|&top| sections[top].kind == SectionKind::Article);

        match heading {
            Some((level, title)) if level == 1 || in_article => {
                open.retain(|&index| level > 1 && sections[index].level < level);
                let parent = open.last().copied();
                let siblings = sections.iter().filter(|section| section.parent == parent).count();
                let kind = if level == 1 {
                    SectionKind::Article
                } else {
                    SectionKind::Section
                };
                sections.push(OutlineSection::new(kind, level, title, page, parent, siblings));
                open.push(sections.len() - 1);
            }
            // The decree itself, before the first article.
            _ if open.is_empty() => {
                let title = "Phần mở đầu".to_owned();
                sections.push(OutlineSection::new(SectionKind::FrontMatter, 1, title, page, None, 0));
                open.push(sections.len() - 1);
            }
            _ => {}
        }

        for &index in &open {
            sections[index].last_page = page;
        }
        if let Some(&current) = open.last() {
            let section = &mut sections[current];
            section.block_ids.push(id);
            if !text.is_empty() {
                section.parts.push(Part {
                    page,
                    text: describe_images(text),
                });
            }
        }
    }

    sections
}

/// `## **II. CHẨN ĐOÁN**` and what follows it in the same block → `(2, "II. CHẨN ĐOÁN")` and the rest.
fn split_heading(markdown: &str) -> (Option<(usize, String)>, &str) {
    let markdown = markdown.trim();
    let (line, rest) = markdown.split_once('\n').unwrap_or((markdown, ""));
    let level = line.chars().take_while(|&letter| letter == '#').count();
    let title = line[level..].replace("**", "");
    let title = title.trim().trim_matches('*').trim();
    if !(1..=6).contains(&level) || !line[level..].starts_with(' ') || title.is_empty() {
        return (None, markdown);
    }
    (Some((level, title.to_owned())), rest.trim())
}

/// Pictures aren't searchable, but their captions are: `![Hình 1. Nẹp](mineru://…)` → `[Hình 1. Nẹp]`.
fn describe_images(text: &str) -> String {
    let mut described = String::with_capacity(text.len());
    let mut rest = text;
    while let Some((before, image)) = rest.split_once("![") {
        described.push_str(before);
        let parsed = image
            .split_once("](")
            .and_then(|(caption, target)| Some((caption, target.split_once(')')?.1)));
        if let Some((caption, after)) = parsed {
            described.push('[');
            described.push_str(caption);
            described.push(']');
            rest = after;
        } else {
            described.push_str("![");
            rest = image;
        }
    }
    described.push_str(rest);
    described
}

/// A section that fits goes whole, subsections included. In a longer one, neighbouring paragraphs
/// and short subsections are gathered until a chunk is full, since a lone "Mục tiêu" of one line says
/// nothing; a long subsection is cut the same way on its own.
fn add_chunks(sections: &[OutlineSection], index: usize, heading: &str, chunks: &mut Vec<OutlineChunk>) {
    let whole = whole_text(sections, index);
    if length(&whole) <= CHUNK_CHARS {
        push_chunk(index, heading, &whole, chunks);
        return;
    }

    let mut group: Vec<Piece> = Vec::new();
    for part in sections[index].parts.iter().flat_map(split_part) {
        add_piece(sections, index, heading, (None, vec![part]), &mut group, chunks);
    }
    for child in children(sections, index) {
        let text = whole_text(sections, child);
        if text.is_empty() {
            continue;
        }
        if length(&text) <= CHUNK_CHARS {
            add_piece(sections, index, heading, (Some(child), text), &mut group, chunks);
        } else {
            push_group(sections, index, heading, &mut group, chunks);
            let heading = format!("{heading} > {}", sections[child].title);
            add_chunks(sections, child, &heading, chunks);
        }
    }
    push_group(sections, index, heading, &mut group, chunks);
}

/// Text of the section itself, or all the text of a short subsection.
type Piece = (Option<usize>, Vec<Part>);

fn add_piece(
    sections: &[OutlineSection],
    index: usize,
    heading: &str,
    piece: Piece,
    group: &mut Vec<Piece>,
    chunks: &mut Vec<OutlineChunk>,
) {
    let gathered: usize = group.iter().map(|(_, parts)| length(parts)).sum();
    if gathered + length(&piece.1) > CHUNK_CHARS {
        push_group(sections, index, heading, group, chunks);
    }
    group.push(piece);
}

fn push_group(
    sections: &[OutlineSection],
    index: usize,
    heading: &str,
    group: &mut Vec<Piece>,
    chunks: &mut Vec<OutlineChunk>,
) {
    let group = std::mem::take(group);
    if let [(Some(child), parts)] = group.as_slice() {
        let heading = format!("{heading} > {}", sections[*child].title);
        push_chunk(*child, &heading, parts, chunks);
        return;
    }
    let mut gathered = Vec::new();
    for (child, parts) in group {
        gathered.extend(child.map(|child| title_part(&sections[child])));
        gathered.extend(parts);
    }
    push_chunk(index, heading, &gathered, chunks);
}

fn title_part(section: &OutlineSection) -> Part {
    Part {
        page: section.first_page,
        text: format!("{} {}", "#".repeat(section.level), section.title),
    }
}

fn children(sections: &[OutlineSection], index: usize) -> impl Iterator<Item = usize> {
    (index + 1..sections.len()).filter(move |&child| sections[child].parent == Some(index))
}

/// The section's text and its subsections', each under its heading. Headings alone are no text.
fn whole_text(sections: &[OutlineSection], index: usize) -> Vec<Part> {
    let mut parts = sections[index].parts.clone();
    for child in children(sections, index) {
        let under = whole_text(sections, child);
        if under.is_empty() {
            continue;
        }
        parts.push(title_part(&sections[child]));
        parts.extend(under);
    }
    parts
}

fn length(parts: &[Part]) -> usize {
    parts.iter().map(|part| part.text.chars().count()).sum()
}

fn push_chunk(section: usize, heading: &str, parts: &[Part], chunks: &mut Vec<OutlineChunk>) {
    let (Some(first), Some(last)) = (parts.first(), parts.last()) else {
        return;
    };
    let texts: Vec<&str> = parts.iter().map(|part| part.text.as_str()).collect();
    chunks.push(OutlineChunk {
        section,
        heading: heading.to_owned(),
        content: texts.join("\n\n"),
        first_page: first.page,
        last_page: last.page,
    });
}

/// Cuts an overlong block between table rows, list items or sentences, and never inside one: half a
/// row or half a dose would be worse than a long chunk. Every piece of a table repeats its header.
fn split_part(part: &Part) -> Vec<Part> {
    if part.text.chars().count() <= CHUNK_CHARS {
        return vec![part.clone()];
    }

    let lines: Vec<&str> = part.text.lines().collect();
    let header_lines = lines
        .iter()
        .position(|line| line.starts_with("| ---"))
        .map_or(0, |divider| divider + 1);
    let header = lines[..header_lines].join("\n");
    // Text above the table that is too long to repeat is cut like any other.
    let (header, lines) = if header.chars().count() < CHUNK_CHARS / 2 {
        (header, &lines[header_lines..])
    } else {
        (String::new(), lines.as_slice())
    };
    let units = lines.iter().flat_map(|line| {
        if line.starts_with('|') || line.chars().count() <= CHUNK_CHARS {
            vec![("\n", *line)]
        } else {
            let sentences = line.split_inclusive(". ").map(|sentence| ("", sentence));
            std::iter::once(("\n", "")).chain(sentences).collect()
        }
    });

    let mut pieces = Vec::new();
    let mut piece = header.clone();
    for (separator, unit) in units {
        let has_units = piece.len() > header.len();
        if has_units && piece.chars().count() + unit.chars().count() > CHUNK_CHARS {
            pieces.push(std::mem::replace(&mut piece, header.clone()));
        }
        // After a header, even a sentence starts on its own line.
        if piece.len() == header.len() && !header.is_empty() {
            piece.push('\n');
        } else if !piece.is_empty() {
            piece.push_str(separator);
        }
        piece.push_str(unit);
    }
    pieces.push(piece);

    pieces
        .into_iter()
        .map(|text| text.trim().to_owned())
        .filter(|text| !text.is_empty())
        .map(|text| Part { page: part.page, text })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn outline(blocks: &[(i32, &str)]) -> Outline {
        Outline::build(blocks.iter().map(|&(page, markdown)| (Uuid::nil(), page, markdown)))
    }

    #[test]
    fn headings_become_a_tree_and_a_short_article_stays_whole() {
        let outline = outline(&[
            (1, "BỘ Y TẾ"),
            (1, "## QUYẾT ĐỊNH"),
            (2, "# **BẠI NÃO**"),
            (2, "## I. ĐẠI CƯƠNG\nTổn thương não không tiến triển."),
            (3, "## II. CHẨN ĐOÁN"),
            (3, "#### 1. Lâm sàng"),
            (4, "Tăng trương lực cơ. ![Hình 1](mineru://page-4/block-2)"),
            (5, "# VẸO CỔ"),
            (5, "Vật lý trị liệu sớm."),
        ]);

        let tree: Vec<_> = outline
            .sections
            .iter()
            .map(|section| {
                (
                    section.title.as_str(),
                    section.parent,
                    section.position,
                    section.last_page,
                )
            })
            .collect();
        assert_eq!(
            tree,
            [
                ("Phần mở đầu", None, 0, 1),
                ("BẠI NÃO", None, 1, 4),
                ("I. ĐẠI CƯƠNG", Some(1), 0, 2),
                ("II. CHẨN ĐOÁN", Some(1), 1, 4),
                ("1. Lâm sàng", Some(3), 0, 4),
                ("VẸO CỔ", None, 2, 5),
            ]
        );
        // The decree answers no question about a disease.
        assert_eq!(outline.chunks.len(), 2);
        assert_eq!(outline.chunks[0].heading, "BẠI NÃO");
        assert_eq!(
            outline.chunks[0].content,
            "## I. ĐẠI CƯƠNG\n\nTổn thương não không tiến triển.\n\n## II. CHẨN ĐOÁN\n\n\
             #### 1. Lâm sàng\n\nTăng trương lực cơ. [Hình 1]"
        );
        assert_eq!((outline.chunks[0].first_page, outline.chunks[0].last_page), (2, 4));
    }

    #[test]
    fn long_sections_are_cut_without_losing_text_or_table_headers() {
        let rows: Vec<String> = (0..120).map(|row| format!("| Cơ số {row} | {row} độ |")).collect();
        let table = format!("| Cơ | Góc |\n| --- | --- |\n{}", rows.join("\n"));
        let prose = "Kéo giãn nhẹ nhàng 30 giây. ".repeat(150);
        let outline = outline(&[
            (1, "# BẠI NÃO"),
            (1, "## I. ĐO TẦM VẬN ĐỘNG"),
            (1, &table),
            (2, "## II. ĐIỀU TRỊ"),
            (2, &prose),
        ]);

        let of = |section: usize| outline.chunks.iter().filter(move |chunk| chunk.section == section);
        assert!(of(1).count() > 1 && of(2).count() > 1);
        assert!(of(1).all(|chunk| chunk.content.starts_with("| Cơ | Góc |\n| --- | --- |\n| Cơ số")));
        assert!(of(1).all(|chunk| chunk.heading == "BẠI NÃO > I. ĐO TẦM VẬN ĐỘNG"));
        for row in &rows {
            assert_eq!(of(1).filter(|chunk| chunk.content.contains(row)).count(), 1, "{row}");
        }
        let sentences: usize = of(2).map(|chunk| chunk.content.matches("30 giây.").count()).sum();
        assert_eq!(sentences, 150);
        assert!(
            outline
                .chunks
                .iter()
                .all(|chunk| chunk.content.chars().count() <= CHUNK_CHARS + 10)
        );
    }

    #[test]
    fn short_neighbouring_sections_are_gathered_under_their_headings() {
        let prose = "Kéo giãn nhẹ nhàng 30 giây. ".repeat(60);
        let outline = outline(&[
            (1, "# VẸO CỘT SỐNG"),
            (1, "## I. ĐẠI CƯƠNG\nLệch trục cột sống."),
            (2, "## II. ĐIỀU TRỊ"),
            (2, "### Bài tập 1"),
            (2, &prose),
            (3, "### Bài tập 2"),
            (3, "#### Mục tiêu\nTăng cơ lực."),
            (4, "#### Kỹ thuật\nNằm ngửa, gập gối."),
            (4, "### Bài tập 3"),
            (4, &prose),
        ]);

        let chunks: Vec<_> = outline
            .chunks
            .iter()
            .map(|chunk| (chunk.heading.as_str(), chunk.first_page, chunk.last_page))
            .collect();
        assert_eq!(
            chunks,
            [
                ("VẸO CỘT SỐNG > I. ĐẠI CƯƠNG", 1, 1),
                ("VẸO CỘT SỐNG > II. ĐIỀU TRỊ", 2, 4),
                ("VẸO CỘT SỐNG > II. ĐIỀU TRỊ > Bài tập 3", 4, 4),
            ]
        );
        assert!(
            outline.chunks[1]
                .content
                .ends_with("### Bài tập 2\n\n#### Mục tiêu\n\nTăng cơ lực.\n\n#### Kỹ thuật\n\nNằm ngửa, gập gối.")
        );
    }
}
