//! Five-stage deterministic pipeline turning reviewed guideline blocks into sections,
//! structure-aware search chunks, and QA validation reports:
//! 1. `atoms`   — multi-heading split & `BlockKind`-aware normalization
//! 2. `tree`    — section tree with `FrontMatter`, `Article`, `Appendix` and non-searchable `References`
//! 3. `stitch`  — cross-page sentence stitching, multi-page table merging, and list lead-in binding
//! 4. `chunker` — structure-aware chunking repeating table headers & list lead-ins with medical sentence splitting
//! 5. `qa`      — deterministic QA validation gates (missing pages, 100% coverage audit, warnings)

mod atoms;
mod chunker;
mod qa;
mod stitch;
mod tree;

use laravel::str::Uuid;
use serde::Serialize;

use crate::models::{BlockStatus, GuidelineBlock, SectionKind};

pub use chunker::OutlineChunk;
pub use qa::{OutlineReport, OutlineStats, QaIssue};

use atoms::BlockInput;
use qa::{QaBlockRef, QaContext};
use stitch::StitchWarning;

#[derive(Debug, Serialize)]
pub struct Outline {
    pub sections: Vec<OutlineSection>,
    pub chunks: Vec<OutlineChunk>,
}

#[derive(Debug, Serialize)]
pub struct OutlineWithReport {
    pub outline: Outline,
    pub report: OutlineReport,
}

/// Sections come in reading order, so a parent is always before its children.
#[derive(Debug, Serialize)]
pub struct OutlineSection {
    pub parent: Option<usize>,
    /// 1 for an article or top-level appendix.
    pub level: usize,
    pub position: i32,
    pub kind: SectionKind,
    pub title: String,
    pub first_page: i32,
    pub last_page: i32,
    #[serde(skip)]
    pub block_ids: Vec<Uuid>,
}

impl Outline {
    /// `blocks` must be in reading order. Excluded ones are skipped.
    pub fn of_blocks(blocks: &[GuidelineBlock]) -> Self {
        let inputs: Vec<BlockInput<'_>> = blocks
            .iter()
            .filter(|block| block.status != BlockStatus::Excluded)
            .map(|block| BlockInput {
                id: block.id,
                page: block.page,
                kind: block.kind,
                markdown: block.markdown.as_str(),
                continues_previous: block.continues_previous,
            })
            .collect();
        Self::build(&inputs).0
    }

    /// Full pipeline with deterministic QA validation report.
    pub fn build_with_report(blocks: &[GuidelineBlock], page_count: i32, blank_pages: &[i32]) -> OutlineWithReport {
        let inputs: Vec<BlockInput<'_>> = blocks
            .iter()
            .filter(|block| block.status != BlockStatus::Excluded)
            .map(|block| BlockInput {
                id: block.id,
                page: block.page,
                kind: block.kind,
                markdown: block.markdown.as_str(),
                continues_previous: block.continues_previous,
            })
            .collect();

        let (outline, sections_internal, stitch_warnings, stitched_paragraphs, stitched_tables) = Self::build(&inputs);

        let qa_blocks: Vec<QaBlockRef<'_>> = blocks
            .iter()
            .map(|block| QaBlockRef {
                id: block.id,
                page: block.page,
                kind: block.kind,
                status: block.status,
                markdown: block.markdown.as_str(),
            })
            .collect();

        let report = qa::evaluate(QaContext {
            page_count,
            blank_pages,
            blocks: &qa_blocks,
            sections: &sections_internal,
            chunks: &outline.chunks,
            stitch_warnings,
            stitched_paragraphs,
            stitched_tables,
        });

        OutlineWithReport { outline, report }
    }

    fn build(inputs: &[BlockInput<'_>]) -> (Self, Vec<tree::SectionNode>, Vec<StitchWarning>, usize, usize) {
        let raw_atoms = inputs.iter().flat_map(atoms::split_block).collect();
        let section_nodes = tree::build_tree(raw_atoms);

        let mut section_elements = Vec::with_capacity(section_nodes.len());
        let mut stitch_warnings = Vec::new();
        let mut stitched_paragraphs = 0;
        let mut stitched_tables = 0;

        for node in &section_nodes {
            let assembled = stitch::assemble_section(&node.atoms);
            stitched_paragraphs += assembled.stitched_paragraphs;
            stitched_tables += assembled.stitched_tables;
            stitch_warnings.extend(assembled.warnings);
            section_elements.push(assembled.elements);
        }

        let chunk_output = chunker::build_chunks(&section_nodes, &section_elements);
        stitch_warnings.extend(chunk_output.warnings);

        let sections: Vec<OutlineSection> = section_nodes
            .iter()
            .map(|node| OutlineSection {
                parent: node.parent,
                level: node.level,
                position: node.position,
                kind: node.kind,
                title: node.title.clone(),
                first_page: node.first_page,
                last_page: node.last_page,
                block_ids: node.block_ids.clone(),
            })
            .collect();

        (
            Self {
                sections,
                chunks: chunk_output.chunks,
            },
            section_nodes,
            stitch_warnings,
            stitched_paragraphs,
            stitched_tables,
        )
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::models::BlockKind;
    use crate::services::guideline_outline::chunker::{HARD_MAX_CHARS, TARGET_CHUNK_CHARS, split_medical_sentences};

    fn make_inputs<'a>(blocks: &'a [(i32, BlockKind, &'a str, Option<bool>)]) -> Vec<BlockInput<'a>> {
        blocks
            .iter()
            .enumerate()
            .map(|(idx, &(page, kind, markdown, continues_previous))| BlockInput {
                id: Uuid::from_u128(idx as u128 + 1),
                page,
                kind,
                markdown,
                continues_previous,
            })
            .collect()
    }

    fn build(blocks: &[(i32, BlockKind, &str, Option<bool>)]) -> Outline {
        let inputs = make_inputs(blocks);
        Outline::build(&inputs).0
    }

    #[test]
    fn headings_become_a_tree_and_a_short_article_stays_whole() {
        let outline = build(&[
            (1, BlockKind::Text, "BỘ Y TẾ", None),
            (1, BlockKind::Title, "## QUYẾT ĐỊNH", None),
            (2, BlockKind::Title, "# **BẠI NÃO**", None),
            (
                2,
                BlockKind::Text,
                "## I. ĐẠI CƯƠNG\nTổn thương não không tiến triển.",
                None,
            ),
            (3, BlockKind::Title, "## II. CHẨN ĐOÁN", None),
            (3, BlockKind::Title, "#### 1. Lâm sàng", None),
            (
                4,
                BlockKind::Text,
                "Tăng trương lực cơ. ![Hình 1](mineru://page-4/block-2)",
                None,
            ),
            (5, BlockKind::Title, "# VẸO CỔ", None),
            (5, BlockKind::Text, "Vật lý trị liệu sớm.", None),
        ]);

        let tree: Vec<_> = outline
            .sections
            .iter()
            .map(|s| (s.title.as_str(), s.parent, s.position, s.last_page))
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
    fn cross_page_sentence_is_stitched_without_breaking_dose() {
        // Long filler forces a chunk boundary right near page 1 -> page 2 if not stitched.
        let filler = "Theo dõi sát mạch, huyết áp và nhịp thở của người bệnh. ".repeat(35);
        let outline = build(&[
            (1, BlockKind::Title, "# ĐIỀU TRỊ CO CỨNG", None),
            (1, BlockKind::Title, "## I. THUỐC GIÃN CƠ", None),
            (1, BlockKind::Text, &filler, None),
            (1, BlockKind::Text, "Liều tối đa không quá", None),
            (2, BlockKind::Text, "10 mg mỗi ngày cho trẻ dưới 12 tuổi.", None),
        ]);

        assert!(
            outline.chunks.iter().any(|c| c
                .content
                .contains("Liều tối đa không quá 10 mg mỗi ngày cho trẻ dưới 12 tuổi.")),
            "expected stitched sentence in one chunk, got: {:?}",
            outline.chunks.iter().map(|c| &c.content).collect::<Vec<_>>()
        );
        let stitched_chunk = outline
            .chunks
            .iter()
            .find(|c| c.content.contains("Liều tối đa không quá 10 mg"))
            .unwrap_or_else(|| unreachable!());
        assert_eq!((stitched_chunk.first_page, stitched_chunk.last_page), (1, 2));
    }

    #[test]
    fn long_list_repeats_lead_in_sentence_on_every_chunk() {
        let items: Vec<String> = (1..=60)
            .map(|i| format!("- Chống chỉ định số {i}: tình trạng lâm sàng nặng không được áp dụng kỹ thuật này."))
            .collect();
        let list_md = items.join("\n");

        let outline = build(&[
            (1, BlockKind::Title, "# ĐIỆN XUNG TRỊ LIỆU", None),
            (1, BlockKind::Title, "## III. CHỐNG CHỈ ĐỊNH", None),
            (1, BlockKind::Text, "Chống chỉ định tuyệt đối:", None),
            (1, BlockKind::List, &list_md, None),
        ]);

        assert!(outline.chunks.len() > 1, "long list must split into multiple chunks");
        assert!(
            outline.chunks.iter().all(|chunk| chunk
                .content
                .starts_with("Chống chỉ định tuyệt đối:\n- Chống chỉ định số")),
            "every split chunk must repeat the lead-in sentence"
        );
        for item in &items {
            assert_eq!(
                outline.chunks.iter().filter(|c| c.content.contains(item)).count(),
                1,
                "each list item must appear exactly once: {item}"
            );
        }
    }

    #[test]
    fn cross_page_table_merges_and_demotes_false_header_into_data_row() {
        // Page 1 has real headers. Page 2 has OCR-generated fake header (actually a data row!).
        let page1_rows: Vec<String> = (1..=80)
            .map(|i| format!("| Cơ số {i} | {i} độ | Ghi chú lâm sàng chi tiết {i} |"))
            .collect();
        let page1_table = format!("| Cơ | Góc | Ghi chú |\n|:---|---:|:---:|\n{}", page1_rows.join("\n"));

        let page2_table = "| Cơ số 81 | 81 độ | Ghi chú lâm sàng chi tiết 81 |\n|---|---:|---|\n\
                           | Cơ số 82 | 82 độ | Ghi chú lâm sàng chi tiết 82 |\n\
                           | Cơ số 83 | 83 độ | Ghi chú lâm sàng chi tiết 83 |";

        let outline = build(&[
            (1, BlockKind::Title, "# ĐO TẦM VẬN ĐỘNG", None),
            (1, BlockKind::Title, "## I. BẢNG GIÁ TRỊ", None),
            (1, BlockKind::Table, &page1_table, None),
            (2, BlockKind::Table, page2_table, None),
        ]);

        assert!(outline.chunks.len() > 1);
        for chunk in &outline.chunks {
            assert!(
                chunk
                    .content
                    .starts_with("| Cơ | Góc | Ghi chú |\n| :--- | ---: | :---: |\n"),
                "every table chunk must keep the original page-1 header, got:\n{}",
                chunk.content
            );
            assert!(
                !chunk.content.starts_with("| Cơ số 81"),
                "data row from page 2 must NEVER become a table header"
            );
        }
        // Row 81 must still be present as a normal data row!
        assert!(outline.chunks.iter().any(|c| {
            c.content
                .contains("| Cơ số 81 | 81 độ | Ghi chú lâm sàng chi tiết 81 |")
        }));
        assert!(outline.chunks.iter().any(|c| {
            c.content
                .contains("| Cơ số 83 | 83 độ | Ghi chú lâm sàng chi tiết 83 |")
        }));
    }

    #[test]
    fn cross_page_table_deduplicates_repeated_header() {
        let page1 = "| Thuốc | Liều |\n| --- | --- |\n| Baclofen | 5 mg |";
        let page2 = "| Thuốc | Liều |\n| --- | --- |\n| Diazepam | 2 mg |";

        let outline = build(&[
            (1, BlockKind::Title, "# CO CỨNG", None),
            (1, BlockKind::Table, page1, None),
            (2, BlockKind::Table, page2, None),
        ]);

        assert_eq!(outline.chunks.len(), 1);
        assert_eq!(outline.chunks[0].content.matches("| Thuốc | Liều |").count(), 1);
        assert!(outline.chunks[0].content.contains("| Baclofen | 5 mg |"));
        assert!(outline.chunks[0].content.contains("| Diazepam | 2 mg |"));
        assert_eq!((outline.chunks[0].first_page, outline.chunks[0].last_page), (1, 2));
    }

    #[test]
    fn mid_block_headings_are_recognized_and_references_are_excluded() {
        let outline = build(&[
            (1, BlockKind::Title, "# ĐỘT QUỴ NÃO", None),
            (
                1,
                BlockKind::Text,
                "Đoạn mở đầu.\n\n## II. PHỤC HỒI CHỨC NĂNG\nTập vận động sớm.\n\n## III. TÀI LIỆU THAM KHẢO\n1. Bộ Y tế (2014).",
                None,
            ),
        ]);

        assert_eq!(outline.chunks.len(), 1);
        assert!(outline.chunks[0].content.contains("Tập vận động sớm."));
        assert!(
            !outline.chunks[0].content.contains("Bộ Y tế (2014)"),
            "references section must not pollute RAG chunks"
        );
    }

    #[test]
    fn medical_sentence_splitter_protects_vietnamese_abbreviations_and_decimals() {
        let text = "Theo PGS. TS. Nguyễn Văn A, liều dùng là 0.5 mg/kg (mã bệnh J18.9) cho trẻ em. \
                    BS. điều trị cần theo dõi sát vd. nhịp tim và huyết áp. Ngừng thuốc khi có dị ứng.";
        let sentences = split_medical_sentences(text);
        assert_eq!(sentences.len(), 3, "got: {sentences:?}");
        assert!(sentences[0].contains("PGS. TS."));
        assert!(sentences[0].contains("0.5 mg/kg"));
        assert!(sentences[1].contains("BS."));
        assert!(sentences[1].contains("vd."));
        assert_eq!(sentences[2], "Ngừng thuốc khi có dị ứng.");
    }

    #[test]
    fn qa_report_blocks_missing_pages_and_passes_when_marked_blank() {
        let raw = [
            (2, BlockKind::Title, "# BẠI NÃO", None),
            (
                2,
                BlockKind::Text,
                "Phục hồi chức năng sớm giúp cải thiện vận động cho trẻ bại não.",
                None,
            ),
        ];
        let inputs = make_inputs(&raw);
        let (outline, sections, stitch_warnings, stitched_paragraphs, stitched_tables) = Outline::build(&inputs);
        let qa_blocks: Vec<QaBlockRef<'_>> = inputs
            .iter()
            .map(|b| QaBlockRef {
                id: b.id,
                page: b.page,
                kind: b.kind,
                status: BlockStatus::Approved,
                markdown: b.markdown,
            })
            .collect();

        // Page 1 is missing -> blocked.
        let blocked = qa::evaluate(QaContext {
            page_count: 2,
            blank_pages: &[],
            blocks: &qa_blocks,
            sections: &sections,
            chunks: &outline.chunks,
            stitch_warnings: stitch_warnings.clone(),
            stitched_paragraphs,
            stitched_tables,
        });
        assert!(!blocked.can_submit);
        assert!(blocked.blocking_errors.iter().any(|e| e.code == "missing_pages"));

        // Page 1 marked as intentional blank page -> passes with 100% coverage!
        let ok = qa::evaluate(QaContext {
            page_count: 2,
            blank_pages: &[1],
            blocks: &qa_blocks,
            sections: &sections,
            chunks: &outline.chunks,
            stitch_warnings,
            stitched_paragraphs,
            stitched_tables,
        });
        assert!(ok.can_submit, "errors: {:?}", ok.blocking_errors);
        assert!((ok.stats.coverage_ratio - 1.0).abs() < f32::EPSILON);
    }

    #[test]
    fn long_prose_stays_within_hard_cap() {
        let prose = "Kéo giãn nhẹ nhàng 30 giây. ".repeat(150);
        let outline = build(&[
            (1, BlockKind::Title, "# BẠI NÃO", None),
            (1, BlockKind::Title, "## I. ĐIỀU TRỊ", None),
            (1, BlockKind::Text, &prose, None),
        ]);

        assert!(outline.chunks.len() > 1);
        assert!(
            outline
                .chunks
                .iter()
                .all(|c| c.content.chars().count() <= HARD_MAX_CHARS)
        );
        assert!(
            outline
                .chunks
                .iter()
                .all(|c| c.content.chars().count() <= TARGET_CHUNK_CHARS + 50)
        );
    }
}
