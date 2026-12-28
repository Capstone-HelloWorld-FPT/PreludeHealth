//! The guarantees the database itself gives when several admins import and review at once.

use app::models::{
    BlockKind, BlockStatus, BoundingBox, Guideline, GuidelineBlock, GuidelineFile, GuidelineRelation,
    GuidelineRevision, GuidelineSection, RelationKind, RevisionStatus, SectionKind, SectionRole,
};
use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str::{self, Uuid};
use laravel::time::civil::{Date, date};

async fn file_of(guideline: &Guideline, sha256: &str) -> laravel::Result<GuidelineFile> {
    create!(GuidelineFile {
        guideline_id: guideline.id,
        sha256: sha256.repeat(64),
        original_name: "guideline.pdf",
        size_bytes: 1024,
        page_count: 10,
    })
    .await
}

async fn revision_of(file: &GuidelineFile, number: i32, import_key: Uuid) -> laravel::Result<GuidelineRevision> {
    create!(GuidelineRevision {
        guideline_id: file.guideline_id,
        guideline_file_id: file.id,
        number,
        import_key,
        engine: "mineru",
    })
    .await
}

#[test]
fn one_document_number_typed_differently_normalizes_the_same() {
    for typed in [
        "3109/QĐ-BYT",
        " 3109 / qđ - byt ",
        "Số: 3109/QĐ-BYT",
        "3109/Q\u{d0}-BYT",
        "3109/QD-BYT",
    ] {
        assert_eq!(
            Guideline::normalize_number(typed).as_deref(),
            Some("3109/QĐ-BYT"),
            "{typed}"
        );
    }
    assert_eq!(Guideline::normalize_number("5/QĐ-BYT").as_deref(), Some("05/QĐ-BYT"));
    assert_eq!(Guideline::normalize_number("23/2024/TT-BYT"), None);
}

#[laravel::test]
async fn a_document_number_is_unique_within_its_year(_app: Application) -> laravel::Result<()> {
    let decree = |issued_on: Date| {
        create!(Guideline::factory() {
            document_number: "54/QĐ-BYT",
            issued_on,
            effective_on: issued_on,
        })
    };
    decree(date(2014, 1, 6)).await?;

    assert!(decree(date(2014, 8, 19)).await.is_err());
    assert!(decree(date(2015, 1, 6)).await.is_ok());

    Ok(())
}

#[laravel::test]
async fn the_same_pdf_belongs_to_one_guideline(_app: Application) -> laravel::Result<()> {
    let first = Guideline::factory().create().await?;
    let second = Guideline::factory().create().await?;
    let file = file_of(&first, "a").await?;

    assert!(file_of(&second, "a").await.is_err());

    // Nor can a revision of one guideline be made from another's file.
    let stray = create!(GuidelineRevision {
        guideline_id: second.id,
        guideline_file_id: file.id,
        number: 1,
        import_key: str::uuid7(),
        engine: "mineru",
    })
    .await;
    assert!(stray.is_err());

    Ok(())
}

#[laravel::test]
async fn a_guideline_has_one_open_and_one_published_revision(_app: Application) -> laravel::Result<()> {
    let guideline = Guideline::factory().create().await?;
    let file = file_of(&guideline, "a").await?;

    let mut first = revision_of(&file, 1, str::uuid7()).await?;
    assert_eq!(first.status, RevisionStatus::Draft);
    assert!(revision_of(&file, 2, str::uuid7()).await.is_err());

    update!(first {
        status: RevisionStatus::Published,
        published_at: laravel::now()
    })
    .await?;
    let mut second = revision_of(&file, 2, str::uuid7()).await?;
    assert!(
        update!(second {
            status: RevisionStatus::Published,
            published_at: laravel::now()
        })
        .await
        .is_err()
    );

    Ok(())
}

#[laravel::test]
async fn a_repeated_import_cannot_make_a_second_revision(_app: Application) -> laravel::Result<()> {
    let guideline = Guideline::factory().create().await?;
    let file = file_of(&guideline, "a").await?;
    let import_key = str::uuid7();

    let mut first = revision_of(&file, 1, import_key).await?;
    update!(first {
        status: RevisionStatus::Discarded
    })
    .await?;

    assert!(revision_of(&file, 2, import_key).await.is_err());

    Ok(())
}

#[laravel::test]
async fn sections_and_blocks_keep_one_order_within_their_revision(_app: Application) -> laravel::Result<()> {
    let guideline = Guideline::factory().create().await?;
    let file = file_of(&guideline, "a").await?;
    let mut old = revision_of(&file, 1, str::uuid7()).await?;
    update!(old {
        status: RevisionStatus::Archived
    })
    .await?;
    let current = revision_of(&file, 2, str::uuid7()).await?;

    let section = |revision_id: i64, parent_id: Option<i64>| {
        create!(GuidelineSection {
            revision_id,
            parent_id,
            position: 0,
            kind: if parent_id.is_some() {
                SectionKind::Section
            } else {
                SectionKind::Article
            },
            role: parent_id.map(|_| SectionRole::Overview),
            title: "PHỤC HỒI CHỨC NĂNG VIÊM QUANH KHỚP VAI",
            first_page: 1,
            last_page: 2,
        })
    };
    let chapter = section(current.id, None).await?;
    assert!(section(current.id, None).await.is_err());
    assert!(section(current.id, Some(chapter.id)).await.is_ok());
    assert!(section(old.id, Some(chapter.id)).await.is_err());

    let block = |revision_id: i64| {
        create!(GuidelineBlock {
            revision_id,
            section_id: Some(chapter.id),
            page: 1,
            position: 0,
            kind: BlockKind::Text,
            bbox: (BoundingBox([0.1, 0.1, 0.9, 0.2])),
            raw_markdown: "Viêm quanh khớp vai",
            markdown: "Viêm quanh khớp vai",
        })
    };
    let saved = block(current.id).await?;
    assert_eq!(saved.lock_version, 1);
    assert!(block(current.id).await.is_err());
    assert!(block(old.id).await.is_err());

    Ok(())
}

/// 54 (2014) was replaced by volume 1 at once and by volume 2, issued the same day, months later.
#[laravel::test]
async fn a_replaced_guideline_stays_in_force_until_a_replacement_takes_effect(
    _app: Application,
) -> laravel::Result<()> {
    let decree = |number: &'static str, issued_on: Date, effective_on: Date| create!(Guideline::factory() { document_number: number, issued_on, effective_on });
    let old = decree("54/QĐ-BYT", date(2014, 1, 6), date(2014, 1, 6)).await?;
    let second = decree("3554/QĐ-BYT", date(2025, 11, 14), date(2026, 7, 1)).await?;
    let replaces = |guideline: &Guideline| {
        create!(GuidelineRelation {
            guideline_id: guideline.id,
            target_id: old.id,
            kind: RelationKind::Replaces,
        })
    };
    replaces(&second).await?;

    let in_force = async |day| -> laravel::Result<Vec<i64>> {
        let guidelines = Guideline::in_force_on(day).await?;
        Ok(guidelines.into_iter().map(|guideline| guideline.id).collect())
    };
    assert_eq!(in_force(date(2026, 6, 30)).await?, [old.id]);
    assert_eq!(in_force(date(2026, 7, 1)).await?, [second.id]);

    let first = decree("3553/QĐ-BYT", date(2025, 11, 14), date(2025, 11, 14)).await?;
    replaces(&first).await?;
    assert_eq!(in_force(date(2026, 6, 30)).await?, [first.id]);

    Ok(())
}

#[laravel::test]
async fn guidelines_follow_the_ministrys_form(_app: Application) -> laravel::Result<()> {
    for number in ["5/QĐ-BYT", "054/QĐ-BYT", "54/QD-BYT", "54 /QĐ-BYT", "54"] {
        let guideline = create!(Guideline::factory() { document_number: number }).await;
        assert!(guideline.is_err(), "{number}");
    }

    let early = create!(Guideline::factory() { effective_on: date(2014, 8, 18) }).await;
    assert!(early.is_err());

    Ok(())
}

#[laravel::test]
async fn an_article_has_each_section_once_and_text_in_one_spelling(_app: Application) -> laravel::Result<()> {
    let guideline = Guideline::factory().create().await?;
    let file = file_of(&guideline, "a").await?;
    let revision = revision_of(&file, 1, str::uuid7()).await?;
    let article = create!(GuidelineSection {
        revision_id: revision.id,
        position: 0,
        kind: SectionKind::Article,
        title: "ĐIỀU TRỊ BẰNG SÓNG NGẮN",
        first_page: 1,
        last_page: 2,
    })
    .await?;
    let contraindications = |position| {
        create!(GuidelineSection {
            revision_id: revision.id,
            parent_id: Some(article.id),
            position,
            kind: SectionKind::Section,
            role: Some(SectionRole::Contraindications),
            title: "CHỐNG CHỈ ĐỊNH",
            first_page: 1,
            last_page: 1,
        })
    };
    contraindications(0).await?;
    assert!(contraindications(1).await.is_err());

    let block = |position: i32, markdown: &'static str, status| {
        create!(GuidelineBlock {
            revision_id: revision.id,
            page: 1,
            position,
            kind: BlockKind::Text,
            bbox: (BoundingBox([0.1, 0.1, 0.9, 0.2])),
            raw_markdown: markdown,
            markdown,
            status,
        })
    };
    assert!(block(0, "Người bệnh", BlockStatus::Pending).await.is_ok());
    // "ƣ" from a legacy font, and "ệ" as a letter with combining accents.
    assert!(block(1, "Ngƣời bệnh", BlockStatus::Pending).await.is_err());
    assert!(block(1, "be\u{323}\u{302}nh", BlockStatus::Pending).await.is_err());
    // Nobody reviewed it.
    assert!(block(1, "Người bệnh", BlockStatus::Approved).await.is_err());

    Ok(())
}
