//! Turns Bộ Y tế guideline PDFs (treatment guidelines, technical procedures) into Markdown whose
//! headings follow the document's structure: `#` chapter, `##` I./II., `###` 1., `####` 1.1.
//! A PDF outside that template comes back as pdf-inspector's Markdown, untouched but for glyphs.

mod chapters;

use std::collections::HashSet;
use std::sync::LazyLock;

use pdf_inspector::{MarkdownOptions, PdfOptions};
use regex::{Captures, Regex};

#[derive(Debug, thiserror::Error)]
pub enum GuidelineError {
    #[error("could not read the PDF: {0}")]
    Pdf(#[from] pdf_inspector::PdfError),
    #[error("the PDF has no text layer and needs OCR")]
    NoText,
}

pub fn to_markdown(pdf: &[u8]) -> Result<String, GuidelineError> {
    // Underlines come out as `<u>` tags that split headings; the documents carry no meaning in them.
    let options = PdfOptions::new().markdown(MarkdownOptions {
        detect_underline: false,
        ..MarkdownOptions::default()
    });
    let markdown = pdf_inspector::process_pdf_mem_with_options(pdf, options)?
        .markdown
        .ok_or(GuidelineError::NoText)?;
    Ok(clean(&markdown, &chapters::chapter_titles(pdf)?))
}

/// Legacy Vietnamese fonts map "ư" to "ƣ" (U+01A3, Latin oi), which Vietnamese never uses.
pub fn fix_glyphs(text: &str) -> String {
    text.replace('ƣ', "ư").replace('Ƣ', "Ư")
}

static NUMBERED: LazyLock<Regex> = LazyLock::new(|| regex(r"^(\d+(?:\.\d+)*)\.?\s"));
static ROMAN: LazyLock<Regex> = LazyLock::new(|| regex(r"^(?:I|II|III|IV|V|VI|VII|VIII|IX|X)\.\s"));
static BOLD_ROMAN_TITLE: LazyLock<Regex> =
    LazyLock::new(|| regex(r"[ \t]*\*\*((?:I|II|III|IV|V|VI|VII|VIII|IX|X)(?:\.\s*|\s+)[^*\n]+?)\s*:?\s*\*\*:?[ \t]*"));
static ROMAN_TITLE_AFTER_HEADING: LazyLock<Regex> =
    LazyLock::new(|| regex(r"(?m)^(#+ .+?)\s+((?:I|II|III|IV|V|VI|VII|VIII|IX|X)\.\s*[^a-zđ\n]+)$"));
static BOLD_DASH: LazyLock<Regex> = LazyLock::new(|| regex(r"^\*\*-\s*([^*]+?)\s*\*\*"));
static BOLD_DASH_ONLY: LazyLock<Regex> = LazyLock::new(|| regex(r"^\*\*-\*\*\s*"));
static TIGHT_DASH: LazyLock<Regex> = LazyLock::new(|| regex(r"^-(\p{Lu}|\*\*)"));
static BLANK_LINES: LazyLock<Regex> = LazyLock::new(|| regex(r"\n{3,}"));

// The patterns are literals covered by the tests, so a bad one is a programming error.
#[allow(clippy::expect_used)]
fn regex(pattern: &str) -> Regex {
    Regex::new(pattern).expect("valid regex literal")
}

/// Marks the given chapter titles (found in the page layout) as `#` headings, drops the decree and
/// table of contents in front of the first one, pulls Roman-numeral section titles out of the
/// paragraphs they were merged into, normalizes heading levels, and unpacks the `+ item + item`
/// runs the PDF flattens into one line. Without a chapter to anchor on, only glyphs are fixed.
pub fn clean(markdown: &str, chapter_titles: &[String]) -> String {
    let markdown = fix_glyphs(markdown);
    let (lines, first_chapter) = mark_chapters(&markdown, chapter_titles);
    let Some(first_chapter) = first_chapter else {
        return markdown;
    };
    let chapters: HashSet<String> = chapter_titles.iter().map(|title| match_key(title)).collect();
    let body = split_roman_titles(&lines[first_chapter..].join("\n"));

    let cleaned = body
        .lines()
        .map(|line| match heading_text(line) {
            // Blank lines around headings so none is read as part of the paragraph above it.
            Some(text) => {
                let level = heading_level(text, chapters.contains(&match_key(text)));
                format!("\n{} {text}\n", "#".repeat(level))
            }
            None => unpack_list_items(line),
        })
        .collect::<Vec<_>>()
        .join("\n");
    BLANK_LINES.replace_all(cleaned.trim(), "\n\n").into_owned()
}

/// Replaces each title's Markdown lines (a title often spans several) with one `#` line, in
/// document order. Returns the lines and the index of the first chapter found.
fn mark_chapters(markdown: &str, titles: &[String]) -> (Vec<String>, Option<usize>) {
    let mut lines: Vec<String> = markdown.lines().map(str::to_owned).collect();
    let mut first = None;
    let mut from = 0;
    for title in titles {
        let Some(found) = find_title(&lines, from, &match_key(title)) else {
            continue;
        };
        let heading = format!("# {}", title.split_whitespace().collect::<Vec<_>>().join(" "));
        let replacement = match found.rest_of_line {
            Some(rest) => vec![heading, String::new(), rest],
            None => vec![heading],
        };
        lines.splice(found.start..found.end, replacement);
        first.get_or_insert(found.start);
        from = found.start + 1;
    }
    (lines, first)
}

struct TitleLines {
    start: usize,
    end: usize,
    /// Text after the title on its last line, when the title shares that line.
    rest_of_line: Option<String>,
}

/// The first run of lines from `from` on whose text, put together, is the title.
fn find_title(lines: &[String], from: usize, title: &str) -> Option<TitleLines> {
    (from..lines.len()).find_map(|start| {
        if match_key(&lines[start]).is_empty() {
            return None;
        }
        let mut rest = title;
        let mut end = start;
        while !rest.is_empty() {
            let key = match_key(lines.get(end)?);
            end += 1;
            // A title split over several headings has blank lines between its parts, whose key is empty.
            if let Some(after) = rest.strip_prefix(key.as_str()) {
                rest = after;
            } else if end - 1 > start && key.starts_with(rest) {
                // The title's last part shares its line with what follows:
                // "PHỤC HỒI ... (COVID-19) *(Ban hành kèm theo ...)*". Not on the first line, where
                // this would match a table-of-contents entry ("TITLE.....6").
                let rest_of_line = after_key_chars(&lines[end - 1], rest.chars().count());
                return Some(TitleLines {
                    start,
                    end,
                    rest_of_line: Some(rest_of_line),
                });
            } else {
                return None;
            }
        }
        Some(TitleLines {
            start,
            end,
            rest_of_line: None,
        })
    })
}

/// What follows the first `count` characters of `line`'s match key.
fn after_key_chars(line: &str, count: usize) -> String {
    let text = plain_text(line);
    let at = text
        .char_indices()
        .filter(|(_, c)| !c.is_whitespace())
        .nth(count)
        .map_or(text.len(), |(at, _)| at);
    text[at..].trim().to_owned()
}

/// Compares text across the layout and the Markdown: markup and spacing removed, since the two
/// split runs and words differently. Case stays: the decree's list of chapters repeats each title
/// in sentence case ("1. Điều trị bằng sóng ngắn"), and must not pass for the chapter itself.
fn match_key(text: &str) -> String {
    plain_text(text).chars().filter(|c| !c.is_whitespace()).collect()
}

/// Markup removed, table pipes included: pdf-inspector sometimes takes a title for a table cell.
fn plain_text(line: &str) -> String {
    line.trim_start_matches('#').replace(['*', '_', '|'], " ")
}

/// `**- Khám:** Lâm sàng + Tăng trương lực + Phản xạ: Tăng` →
/// `- **Khám:** Lâm sàng`, then `  - Tăng trương lực` and `  - Phản xạ: Tăng`.
/// A paragraph's `+` items become a list under it instead.
fn unpack_list_items(line: &str) -> String {
    if line.starts_with('|') {
        return line.to_owned();
    }
    let line = bullet_marker(line);
    // A line that opens with "+" is itself a run of sibling items.
    let (line, siblings) = match line.strip_prefix("+ ") {
        Some(rest) => (format!("- {rest}"), true),
        None => (line, false),
    };
    let parts = split_plus_items(&line);
    let Some((head, items)) = parts.split_first().filter(|(_, items)| !items.is_empty()) else {
        return line;
    };

    let is_item = head.starts_with("- ");
    let head = if is_item {
        (*head).to_owned()
    } else {
        format!("{head}\n")
    };
    let indent = if is_item && !siblings { "  " } else { "" };
    let items = items.iter().map(|item| format!("{indent}- {item}"));
    std::iter::once(head).chain(items).collect::<Vec<_>>().join("\n")
}

/// The dash ends up inside the bold, or without its space, and no longer marks a list item:
/// `**- Hỏi bệnh:**` / `**-**Khiếm thính` / `-Với hội chứng` → `- **Hỏi bệnh:**` / `- Khiếm thính` / `- Với hội chứng`.
fn bullet_marker(line: &str) -> String {
    let line = BOLD_DASH_ONLY.replace(line, "- ");
    let line = BOLD_DASH.replace(&line, "- **$1**");
    TIGHT_DASH.replace(&line, "- $1").into_owned()
}

/// Splits at the ` + ` that start an item: before a capital letter or bold text, or right after
/// a sentence ends. `khạc ra + kháng sinh đồ` is an actual "plus" and stays whole.
fn split_plus_items(line: &str) -> Vec<&str> {
    let mut parts = Vec::new();
    let mut start = 0;
    for (at, _) in line.match_indices(" + ") {
        let next = &line[at + 3..];
        let starts_item = next.chars().next().is_some_and(char::is_uppercase) || next.starts_with("**");
        let after_sentence = line[..at].ends_with(['.', ':', ';']);
        if starts_item || after_sentence {
            parts.push(line[start..at].trim());
            start = at + 3;
        }
    }
    parts.push(line[start..].trim());
    parts.retain(|part| !part.is_empty());
    parts
}

fn heading_level(text: &str, is_chapter: bool) -> usize {
    if is_chapter {
        1
    } else if ROMAN.is_match(text) {
        2
    } else if let Some(number) = NUMBERED.captures(text) {
        (2 + number[1].split('.').count()).min(6)
    } else {
        4
    }
}

fn heading_text(line: &str) -> Option<&str> {
    let rest = line.trim_start_matches('#');
    (rest.len() < line.len() && rest.starts_with(' ')).then(|| rest.trim())
}

/// `... giác quan… **II. CHẨN ĐOÁN** Bệnh nhân ...` → paragraph, `## II. CHẨN ĐOÁN`, paragraph.
fn split_roman_titles(markdown: &str) -> String {
    let split = BOLD_ROMAN_TITLE.replace_all(markdown, |c: &Captures| {
        let text = &c[1];
        let ends_paragraph = c.get(0).is_some_and(|m| markdown[m.end()..].starts_with('\n'));
        // All-caps titles anywhere; "**II. Chẩn đoán**" only where it closes a paragraph,
        // so bold phrases in running text stay put.
        if text == text.to_uppercase() || ends_paragraph {
            format!("\n\n## {}\n\n", spaced_roman(text))
        } else {
            c[0].to_owned()
        }
    });
    // A plain-text title glued to the end of a heading: "#### 5.4. Không rõ. III. PHỤC HỒI ...".
    let split = ROMAN_TITLE_AFTER_HEADING.replace_all(&split, |c: &Captures| {
        format!("{}\n\n## {}\n\n", &c[1], spaced_roman(&c[2]))
    });
    BLANK_LINES.replace_all(&split, "\n\n").into_owned()
}

/// "II.CHẨN ĐOÁN" / "IV THEO DÕI" → "II. CHẨN ĐOÁN" / "IV. THEO DÕI"
fn spaced_roman(text: &str) -> String {
    let end = text.find(|c: char| c == '.' || c.is_whitespace()).unwrap_or(text.len());
    let (numeral, title) = text.split_at(end);
    format!("{numeral}. {}", title.trim_start_matches('.').trim())
}
