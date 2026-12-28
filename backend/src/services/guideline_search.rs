//! Finds the passages of the guidelines in force that answer a question, by meaning and by words.

use std::collections::{HashMap, HashSet};

use laravel::db;
use serde::Serialize;

use crate::config::ai::Ai;
use crate::models::Guideline;
use crate::services::ai;

const PASSAGES: i64 = 6;

#[derive(Serialize)]
pub struct Passage {
    /// What answers cite, such as `k2f9`. A number gets mixed up with ranks and pages, and the citation
    /// would still look right.
    pub id: String,
    pub document_number: String,
    pub title: String,
    pub heading: String,
    pub content: String,
    pub first_page: i32,
    pub last_page: i32,
    pub file_id: i64,
}

#[derive(db::FromRow)]
struct Found {
    id: i64,
    guideline_id: i64,
    file_id: i64,
    heading: String,
    content: String,
    first_page: i32,
    last_page: i32,
}

/// Best first. Replaced and not yet effective guidelines are left out, published or not.
pub async fn search(question: &str) -> laravel::Result<Vec<Passage>> {
    let question = Guideline::normalize_text(question);
    let in_force: HashMap<i64, Guideline> = Guideline::in_force_on(laravel::time::today())
        .await?
        .into_iter()
        .map(|guideline| (guideline.id, guideline))
        .collect();
    let ids: Vec<i64> = in_force.keys().copied().collect();
    if ids.is_empty() {
        return Ok(Vec::new());
    }

    let embedding = ai::embed_question(&question).await?;
    let model = laravel::config().section::<Ai>().embeddings_model.clone();
    let words = word_pairs(&question);

    // Reciprocal rank fusion: the two scores can't be compared, but the two rankings can.
    let found = db::query!(
        "WITH candidates AS ( \
             SELECT c.*, r.guideline_id, r.guideline_file_id FROM guideline_chunks c \
             JOIN guideline_revisions r ON r.id = c.revision_id \
             WHERE r.status = 'published' AND r.guideline_id IN ({...ids}) \
         ), by_meaning AS ( \
             SELECT id, row_number() OVER (ORDER BY embedding <=> {embedding}::text::vector, id) AS place \
             FROM candidates WHERE embedding_model = {model} ORDER BY place LIMIT 30 \
         ), by_words AS ( \
             SELECT id, row_number() OVER (ORDER BY ts_rank(search, query) DESC, id) AS place \
             FROM candidates, to_tsquery('simple', {words}) query \
             WHERE search @@ query ORDER BY place LIMIT 30 \
         ) \
         SELECT c.id, c.guideline_id, c.guideline_file_id AS file_id, c.heading, c.content, c.first_page, c.last_page \
         FROM candidates c LEFT JOIN by_meaning m ON m.id = c.id LEFT JOIN by_words w ON w.id = c.id \
         WHERE m.id IS NOT NULL OR w.id IS NOT NULL \
         ORDER BY coalesce(1.0 / (60 + m.place), 0) + coalesce(1.0 / (60 + w.place), 0) DESC, c.id \
         LIMIT {PASSAGES}"
    )
    .select_as::<Found>()
    .await?;

    Ok(found
        .into_iter()
        .filter_map(|found| Some((in_force.get(&found.guideline_id)?, found)))
        .map(|(guideline, found)| Passage {
            id: citation_id(found.id),
            document_number: guideline.document_number.clone(),
            title: guideline.title.clone(),
            heading: found.heading,
            content: found.content,
            first_page: found.first_page,
            last_page: found.last_page,
            file_id: found.file_id,
        })
        .collect())
}

/// Multiplying by an odd number keeps the ids of neighbouring chunks apart, and unique up to 65,536 chunks.
fn citation_id(chunk_id: i64) -> String {
    format!("k{:04x}", chunk_id.wrapping_mul(40_503) & 0xffff)
}

/// Most Vietnamese words are two syllables written apart, and single syllables match nearly every
/// passage: `chống chỉ định` → `'chống' <-> 'chỉ' | 'chỉ' <-> 'định'`.
fn word_pairs(question: &str) -> String {
    let syllables: Vec<String> = question
        .to_lowercase()
        .split(|letter: char| !letter.is_alphanumeric())
        .filter(|syllable| !syllable.is_empty())
        .map(|syllable| format!("'{syllable}'"))
        .collect();
    if let [only] = syllables.as_slice() {
        return only.clone();
    }

    let mut seen = HashSet::new();
    syllables
        .windows(2)
        .map(|pair| pair.join(" <-> "))
        .filter(|pair| seen.insert(pair.clone()))
        .collect::<Vec<_>>()
        .join(" | ")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn questions_are_searched_by_pairs_of_syllables() {
        assert_eq!(
            word_pairs("Chống chỉ định, chống chỉ?"),
            "'chống' <-> 'chỉ' | 'chỉ' <-> 'định' | 'định' <-> 'chống'"
        );
        assert_eq!(word_pairs("Bobath"), "'bobath'");
        assert_eq!(word_pairs("?!"), "");
    }
}
