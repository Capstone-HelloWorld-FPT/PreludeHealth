//! Finds chapter titles from the page layout rather than the Markdown: in the Bộ Y tế guideline
//! template every chapter opens with section `I.` (ĐẠI CƯƠNG, ĐỊNH NGHĨA, ...), and its title is
//! the run of mostly upper-case lines right above it.

use pdf_inspector::types::ItemType;
use pdf_inspector::{PdfError, TextItem};

use super::fix_glyphs;

/// A title is at most this many lines; longer runs are body text in capitals.
const MAX_TITLE_LINES: usize = 4;

struct Line {
    page: u32,
    text: String,
}

pub fn chapter_titles(pdf: &[u8]) -> Result<Vec<String>, PdfError> {
    let lines = visual_lines(pdf_inspector::extract_text_with_positions_mem(pdf)?);
    Ok(lines
        .iter()
        .enumerate()
        .filter(|(_, line)| opens_chapter(&line.text))
        .filter_map(|(at, _)| title_before(&lines, at))
        .collect())
}

/// Groups text runs into the lines a reader sees: same page, baselines within 2pt, left to right.
fn visual_lines(mut items: Vec<TextItem>) -> Vec<Line> {
    items.retain(|item| matches!(item.item_type, ItemType::Text) && !item.text.trim().is_empty());
    items.sort_by(|a, b| a.page.cmp(&b.page).then(b.y.total_cmp(&a.y)).then(a.x.total_cmp(&b.x)));

    let mut rows: Vec<(u32, f32, Vec<&TextItem>)> = Vec::new();
    for item in &items {
        match rows.last_mut() {
            Some((page, y, runs)) if *page == item.page && (*y - item.y).abs() < 2.0 => runs.push(item),
            _ => rows.push((item.page, item.y, vec![item])),
        }
    }
    rows.into_iter()
        .map(|(page, _, mut runs)| {
            runs.sort_by(|a, b| a.x.total_cmp(&b.x));
            let text = runs.iter().map(|run| run.text.as_str()).collect::<Vec<_>>().join(" ");
            Line {
                page,
                text: fix_glyphs(&text.split_whitespace().collect::<Vec<_>>().join(" ")),
            }
        })
        .collect()
}

fn opens_chapter(text: &str) -> bool {
    text.starts_with("I.") && mostly_upper(text)
}

/// Walks up from the chapter's `I.` line over the title. Page numbers and parenthetical lines
/// ("(Ban hành kèm theo ...)") are passed over, and the walk crosses into the previous page only
/// when the title sits wholly at its bottom.
fn title_before(lines: &[Line], at: usize) -> Option<String> {
    let page = lines[at].page;
    let mut title: Vec<&str> = Vec::new();
    for line in lines[..at].iter().rev() {
        if title.len() == MAX_TITLE_LINES || (line.page != page && !title.is_empty()) {
            break;
        }
        if is_page_number(&line.text) {
            continue;
        }
        if is_roman_section(&line.text) {
            break;
        }
        if mostly_upper(&line.text) {
            title.push(&line.text);
        } else if !line.text.starts_with('(') {
            break;
        }
    }
    title.reverse();
    (!title.is_empty()).then(|| title.join(" "))
}

/// At least 70% upper-case letters, so a title with an acronym or a Latin name still counts.
fn mostly_upper(text: &str) -> bool {
    let (upper, letters) = text
        .chars()
        .filter(|c| c.is_alphabetic())
        .fold((0, 0), |(upper, letters), c| {
            (upper + usize::from(c.is_uppercase()), letters + 1)
        });
    letters > 0 && upper * 10 >= letters * 7
}

fn is_page_number(text: &str) -> bool {
    let number = text.trim_start_matches("Trang").trim_start_matches([' ', '|']);
    !number.is_empty() && number.chars().all(|c| c.is_ascii_digit())
}

fn is_roman_section(text: &str) -> bool {
    let numeral = text.trim_start_matches(['I', 'V', 'X']);
    numeral.len() < text.len() && numeral.starts_with('.')
}
