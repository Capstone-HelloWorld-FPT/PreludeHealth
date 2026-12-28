use app::services::guidelines;

fn clean(markdown: &str, chapters: &[&str]) -> String {
    let chapters: Vec<String> = chapters.iter().map(|title| (*title).to_owned()).collect();
    guidelines::clean(markdown, &chapters)
}

fn headings(markdown: &str) -> Vec<&str> {
    markdown.lines().filter(|line| line.starts_with('#')).collect()
}

const VIEM_NAO: &str = "PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO";

#[test]
fn drops_everything_before_the_first_chapter() {
    let markdown = "## BỘ Y TẾ CỘNG HÒA XÃ HỘI CHỦ NGHĨA VIỆT NAM\n\n## QUYẾT ĐỊNH\n\n**MỤC LỤC**\n\
                    PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO.........6\n\n\
                    ## PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO\n\n## I. ĐẠI CƯƠNG\n\nViêm não...";

    let cleaned = clean(markdown, &[VIEM_NAO]);

    assert!(cleaned.starts_with("# PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO\n"));
    assert!(!cleaned.contains("MỤC LỤC"));
    assert!(!cleaned.contains("QUYẾT ĐỊNH"));
}

#[test]
fn finds_chapter_titles_however_the_markdown_lays_them_out() {
    let markdown = "## Nguyễn Trường Sơn\n\n\
                    # HƯỚNG DẪN\n\n\
                    PHỤC HỒI CHỨC NĂNG BỆNH VIÊM ĐƯỜNG HÔ HẤP (COVID-19) *(Ban hành kèm theo Quyết định số 1719/QĐ-BYT)*\n\n\
                    **I. ĐẠI CƯƠNG**\n\nNội dung\n\n\
                    **1. ĐIỀU TRỊ BẰNG SÓNG NGẮN**\n\n## I. ĐẠI CƯƠNG\n\nNội dung\n\n\
                    ||113. THỬ CƠ BẰNG TAY|\n|---|---|\n\n## I. ĐẠI CƯƠNG";

    let cleaned = clean(
        markdown,
        &[
            "HƯỚNG DẪN PHỤC HỒI CHỨC NĂNG BỆNH VIÊM ĐƯỜNG HÔ HẤP (COVID-19)",
            "1. ĐIỀU TRỊ BẰNG SÓNG NGẮN",
            "113. THỬ CƠ BẰNG TAY",
        ],
    );

    assert_eq!(
        headings(&cleaned),
        [
            "# HƯỚNG DẪN PHỤC HỒI CHỨC NĂNG BỆNH VIÊM ĐƯỜNG HÔ HẤP (COVID-19)",
            "## I. ĐẠI CƯƠNG",
            "# 1. ĐIỀU TRỊ BẰNG SÓNG NGẮN",
            "## I. ĐẠI CƯƠNG",
            "# 113. THỬ CƠ BẰNG TAY",
            "## I. ĐẠI CƯƠNG",
        ]
    );
    assert!(cleaned.contains("(COVID-19)\n\n(Ban hành kèm theo Quyết định số 1719/QĐ-BYT)\n"));
}

#[test]
fn leaves_a_document_without_chapters_alone_but_for_glyphs() {
    let markdown = "## Hƣớng dẫn VẬT LÝ TRỊ LIỆU\n\n**- Mục tiêu:** a + B";

    assert_eq!(
        clean(markdown, &[]),
        "## Hướng dẫn VẬT LÝ TRỊ LIỆU\n\n**- Mục tiêu:** a + B"
    );
}

#[test]
fn pulls_roman_section_titles_out_of_paragraphs() {
    let markdown = "# PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO\n\n\
                    ## I. ĐẠI CƯƠNG\n\nTrẻ để lại di chứng… **II.CHẨN ĐOÁN**\n\n# 1. Các công việc của chẩn đoán\n\n\
                    Dựa vào CT scanner não **III. PHỤC HỒI CHỨC NĂNG VÀ ĐIỀU TRỊ:**\n\n\
                    - Tâm lý trị liệu **IV THEO DÕI VÀ TÁI KHÁM** Tái khám định kỳ 3 tháng.";

    let cleaned = clean(markdown, &[VIEM_NAO]);

    assert_eq!(
        headings(&cleaned),
        [
            "# PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO",
            "## I. ĐẠI CƯƠNG",
            "## II. CHẨN ĐOÁN",
            "### 1. Các công việc của chẩn đoán",
            "## III. PHỤC HỒI CHỨC NĂNG VÀ ĐIỀU TRỊ",
            "## IV. THEO DÕI VÀ TÁI KHÁM",
        ]
    );
    assert!(cleaned.contains("Trẻ để lại di chứng…\n\n## II."));
    assert!(cleaned.contains("## IV. THEO DÕI VÀ TÁI KHÁM\n\nTái khám định kỳ 3 tháng."));
}

#[test]
fn accepts_a_mixed_case_section_title_only_where_it_closes_a_paragraph() {
    let markdown = "# PHỤC HỒI CHỨC NĂNG BẠI NÃO THỂ CO CỨNG\n\n\
                    Giới tính: tỷ lệ trai/gái = 1,35/1 **II. Chẩn đoán**\n\n\
                    Xem thêm **V. Thuốc** trong bài khác.";

    let cleaned = clean(markdown, &["PHỤC HỒI CHỨC NĂNG BẠI NÃO THỂ CO CỨNG"]);

    assert_eq!(
        headings(&cleaned),
        ["# PHỤC HỒI CHỨC NĂNG BẠI NÃO THỂ CO CỨNG", "## II. Chẩn đoán"]
    );
    assert!(cleaned.contains("Xem thêm **V. Thuốc** trong bài khác."));
}

#[test]
fn splits_a_plain_roman_title_glued_to_a_heading() {
    let markdown = "# PHỤC HỒI CHỨC NĂNG CHO TRẺ CHẬM PHÁT TRIỂN TINH THẦN\n\n\
                    ## 5.4. Không rõ nguyên nhân. III. PHỤC HỒI CHỨC NĂNG VÀ ĐIỀU TRỊ\n\nNội dung";

    let cleaned = clean(markdown, &["PHỤC HỒI CHỨC NĂNG CHO TRẺ CHẬM PHÁT TRIỂN TINH THẦN"]);

    assert_eq!(
        headings(&cleaned),
        [
            "# PHỤC HỒI CHỨC NĂNG CHO TRẺ CHẬM PHÁT TRIỂN TINH THẦN",
            "#### 5.4. Không rõ nguyên nhân.",
            "## III. PHỤC HỒI CHỨC NĂNG VÀ ĐIỀU TRỊ",
        ]
    );
}

#[test]
fn unpacks_bold_dash_bullets_and_plus_items() {
    let markdown = "# PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO\n\n\
                    ### 1. Các công việc của chẩn đoán\n\n\
                    **- Hỏi bệnh:** Tiền sử bị viêm não.\n\
                    **- Khám và lượng giá chức năng** + Chậm phát triển + Trương lực cơ: Tăng\n\
                    **-Chỉ định xét nghiệm:** MRI\n\
                    **-**Khiếm thính\n\
                    -Với hội chứng não cấp\n\
                    ### 2. Chẩn đoán xác định\n\
                    Kỹ thuật: + Điện trị liệu + Vận động\n\
                    + Chụp X-quang + Đo thị lực\n\
                    - Lấy đờm khạc ra + kháng sinh đồ. + 8 độ < độ xoay";

    let cleaned = clean(markdown, &[VIEM_NAO]);

    assert_eq!(
        cleaned,
        "# PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO\n\n\
         ### 1. Các công việc của chẩn đoán\n\n\
         - **Hỏi bệnh:** Tiền sử bị viêm não.\n\
         - **Khám và lượng giá chức năng**\n  - Chậm phát triển\n  - Trương lực cơ: Tăng\n\
         - **Chỉ định xét nghiệm:** MRI\n\
         - Khiếm thính\n\
         - Với hội chứng não cấp\n\n\
         ### 2. Chẩn đoán xác định\n\n\
         Kỹ thuật:\n\n- Điện trị liệu\n- Vận động\n\
         - Chụp X-quang\n- Đo thị lực\n\
         - Lấy đờm khạc ra + kháng sinh đồ.\n  - 8 độ < độ xoay"
    );
}

// Real Bộ Y tế documents. Slow in debug builds: `cargo test --release --test guidelines -- --ignored`

/// Converts `tests/fixtures/<name>.pdf`, leaving the Markdown for inspection in the build's
/// `tmp/` directory (`CARGO_TARGET_TMPDIR`) as `<name>.md`.
fn convert(name: &str) -> Result<String, Box<dyn std::error::Error>> {
    let pdf = std::fs::read(format!("{}/tests/fixtures/{name}.pdf", env!("CARGO_MANIFEST_DIR")))?;
    let markdown = guidelines::to_markdown(&pdf)?;
    std::fs::write(format!("{}/{name}.md", env!("CARGO_TARGET_TMPDIR")), &markdown)?;
    Ok(markdown)
}

fn chapters(markdown: &str) -> Vec<&str> {
    markdown.lines().filter_map(|line| line.strip_prefix("# ")).collect()
}

/// QĐ 3109/QĐ-BYT (2014): 110 treatment guidelines, each in sections I–IV.
#[test]
#[ignore = "parses a 467-page PDF; run with --ignored"]
fn converts_the_treatment_guidelines() {
    let markdown = convert("qd-3109-2014-huong-dan-phcn").unwrap();

    let chapters = chapters(&markdown);
    assert_eq!(chapters.len(), 110);
    assert_eq!(chapters[0], "PHỤC HỒI CHỨC NĂNG CHO TRẺ BỊ DI CHỨNG VIÊM NÃO");
    // Its subtitle "(HỘI CHỨNG De Quervain)" reads as a parenthetical, like "(Ban hành kèm theo ...)".
    assert!(chapters.contains(&"PHỤC HỒI CHỨC NĂNG VIÊM MỎM TRÂM QUAY"));
    assert!(!markdown.contains("MỤC LỤC"));
    for section in ["## I. ĐẠI CƯƠNG", "## II. CHẨN ĐOÁN", "## IV. THEO DÕI VÀ TÁI KHÁM"] {
        assert!(
            markdown.lines().filter(|line| *line == section).count() >= 100,
            "{section}"
        );
    }
}

/// QĐ 54/QĐ-BYT (2014): 145 numbered technical procedures, set in a legacy font that prints "ư" as "ƣ".
#[test]
#[ignore = "parses a 394-page PDF; run with --ignored"]
fn converts_the_technical_procedures() {
    let markdown = convert("qd-54-2014-quy-trinh-ky-thuat-phcn").unwrap();

    let chapters = chapters(&markdown);
    assert_eq!(chapters.len(), 145);
    assert_eq!(chapters[0], "1. ĐIỀU TRỊ BẰNG SÓNG NGẮN VÀ SÓNG CỰC NGẮN");
    for (number, title) in (1..).zip(&chapters) {
        assert!(title.starts_with(&format!("{number}. ")), "{title}");
    }
    assert!(!markdown.contains(['ƣ', 'Ƣ']));
    // The decree in front, with its list of the 145 procedures and its signature, is gone.
    assert!(!markdown.contains("Tổng số 145 quy trình kỹ thuật"));
    assert!(!markdown.contains("Nguyễn Thị Xuyên"));
}

/// QĐ 1719/QĐ-BYT (2020): one guideline plus an appendix procedure, after a one-page decree.
#[test]
#[ignore = "parses a PDF; run with --ignored"]
fn converts_the_covid_19_guideline() {
    let markdown = convert("qd-1719-2020-phcn-covid-19").unwrap();

    assert_eq!(
        chapters(&markdown),
        [
            "HƯỚNG DẪN PHỤC HỒI CHỨC NĂNG BỆNH VIÊM ĐƯỜNG HÔ HẤP CẤP TÍNH DO SARS-COV-2 (COVID-19)",
            "QUY TRÌNH KỸ THUẬT THỞ CHU KỲ CHỦ ĐỘNG",
        ]
    );
    assert!(!markdown.contains("Nguyễn Trường Sơn"));
}

/// QĐ 5623/QĐ-BYT (2018) follows its own numbered layout, not sections I–IV: it is left as is.
#[test]
#[ignore = "parses a PDF; run with --ignored"]
fn leaves_a_guideline_in_another_layout_as_is() {
    let markdown = convert("qd-5623-2018-phcn-chan-thuong-so-nao").unwrap();

    assert!(markdown.contains("MỤC LỤC"));
    assert!(markdown.contains("HƯỚNG DẪN CHẨN ĐOÁN, ĐIỀU TRỊ PHỤC HỒI CHỨC NĂNG"));
}
