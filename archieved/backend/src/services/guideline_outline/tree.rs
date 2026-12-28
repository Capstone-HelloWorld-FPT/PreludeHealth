//! Stage 2: builds the heading tree from normalized atoms, recognizing `FrontMatter`, Articles,
//! Appendices (searchable) and References (excluded from RAG search).

use laravel::str::Uuid;

use crate::models::{BlockKind, SectionKind};

use super::atoms::RawAtom;

#[derive(Clone, Debug)]
pub struct SectionContentAtom {
    pub block_id: Uuid,
    pub page: i32,
    pub kind: BlockKind,
    pub text: String,
    pub continues_previous: Option<bool>,
}

#[derive(Clone, Debug)]
pub struct SectionNode {
    pub parent: Option<usize>,
    pub level: usize,
    pub position: i32,
    pub kind: SectionKind,
    pub searchable: bool,
    pub title: String,
    pub first_page: i32,
    pub last_page: i32,
    pub block_ids: Vec<Uuid>,
    pub atoms: Vec<SectionContentAtom>,
}

impl SectionNode {
    fn new(kind: SectionKind, searchable: bool, level: usize, title: String, page: i32, parent: Option<usize>) -> Self {
        Self {
            parent,
            level,
            position: 0,
            kind,
            searchable,
            title,
            first_page: page,
            last_page: page,
            block_ids: Vec::new(),
            atoms: Vec::new(),
        }
    }

    fn with_position(mut self, siblings: usize) -> Self {
        self.position = i32::try_from(siblings).unwrap_or(i32::MAX);
        self
    }

    fn push_block_id(&mut self, id: Uuid) {
        if self.block_ids.last() != Some(&id) {
            self.block_ids.push(id);
        }
    }
}

pub fn build_tree(atoms: Vec<RawAtom>) -> Vec<SectionNode> {
    let mut sections: Vec<SectionNode> = Vec::new();
    let mut open: Vec<usize> = Vec::new();

    for atom in atoms {
        match atom {
            RawAtom::Heading {
                block_id,
                page,
                level,
                title,
            } => {
                let in_body = open.first().is_some_and(|&top| {
                    matches!(
                        sections[top].kind,
                        SectionKind::Article | SectionKind::Appendix | SectionKind::References
                    )
                });

                if level == 1 || in_body {
                    open.retain(|&idx| level > 1 && sections[idx].level < level);
                    let parent = open.last().copied();
                    let siblings = sections.iter().filter(|s| s.parent == parent).count();
                    let parent_searchable = parent.is_none_or(|p| sections[p].searchable);

                    let (kind, searchable) = classify_heading(level, &title, parent_searchable);
                    sections
                        .push(SectionNode::new(kind, searchable, level, title, page, parent).with_position(siblings));
                    open.push(sections.len() - 1);
                } else if open.is_empty() {
                    sections.push(SectionNode::new(
                        SectionKind::FrontMatter,
                        false,
                        1,
                        "Phần mở đầu".to_owned(),
                        page,
                        None,
                    ));
                    open.push(sections.len() - 1);
                }

                for &idx in &open {
                    sections[idx].last_page = sections[idx].last_page.max(page);
                }
                if let Some(&current) = open.last() {
                    sections[current].push_block_id(block_id);
                }
            }
            RawAtom::Content {
                block_id,
                page,
                kind,
                text,
                continues_previous,
            } => {
                if open.is_empty() {
                    sections.push(SectionNode::new(
                        SectionKind::FrontMatter,
                        false,
                        1,
                        "Phần mở đầu".to_owned(),
                        page,
                        None,
                    ));
                    open.push(sections.len() - 1);
                }

                for &idx in &open {
                    sections[idx].last_page = sections[idx].last_page.max(page);
                }
                if let Some(&current) = open.last() {
                    let section = &mut sections[current];
                    section.push_block_id(block_id);
                    section.atoms.push(SectionContentAtom {
                        block_id,
                        page,
                        kind,
                        text,
                        continues_previous,
                    });
                }
            }
        }
    }

    sections
}

fn classify_heading(level: usize, title: &str, parent_searchable: bool) -> (SectionKind, bool) {
    if is_references_heading(title) {
        return (SectionKind::References, false);
    }
    if level == 1 {
        if is_appendix_heading(title) {
            return (SectionKind::Appendix, true);
        }
        return (SectionKind::Article, true);
    }
    (SectionKind::Section, parent_searchable)
}

/// Matches "Tài liệu tham khảo", "V. TÀI LIỆU THAM KHẢO", "6. Tài liệu tham khảo:", "References".
pub fn is_references_heading(title: &str) -> bool {
    let stripped = strip_heading_prefix(title);
    matches!(
        stripped.as_str(),
        "tài liệu tham khảo" | "tai lieu tham khao" | "references" | "reference"
    )
}

/// Matches "Phụ lục", "PHỤ LỤC 1. ...", "Appendix A".
pub fn is_appendix_heading(title: &str) -> bool {
    let stripped = strip_heading_prefix(title);
    stripped == "phụ lục"
        || stripped.starts_with("phụ lục ")
        || stripped == "phu luc"
        || stripped.starts_with("phu luc ")
        || stripped == "appendix"
        || stripped.starts_with("appendix ")
}

/// Strips leading Roman numerals (`I.`, `IV.`), numbers (`1.`, `2.1.`), and trailing punctuation.
pub fn strip_heading_prefix(title: &str) -> String {
    let lower = title.trim().to_lowercase();
    let trimmed = lower.trim_end_matches([':', '.', ' ']);
    let mut rest = trimmed;

    if let Some((prefix, after)) = rest.split_once(|ch: char| ch.is_whitespace()) {
        let bare = prefix.trim_end_matches(['.', ')']);
        let is_roman = !bare.is_empty() && bare.chars().all(|c| matches!(c, 'i' | 'v' | 'x'));
        let is_number = !bare.is_empty() && bare.chars().all(|c| c.is_ascii_digit() || c == '.');
        if is_roman || is_number {
            rest = after.trim();
        }
    }

    rest.split_whitespace().collect::<Vec<_>>().join(" ")
}
