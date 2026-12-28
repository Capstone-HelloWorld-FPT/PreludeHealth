package guidelines

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"preludehealth/backend/ent"
)

const passagesFound = 6

// Passage is a chunk that may answer a question.
type Passage struct {
	// ID is what answers cite, such as k2f9. A number would get mixed up with ranks and pages, and the citation would
	// still look right.
	ID             string `json:"id"`
	DocumentNumber string `json:"document_number"`
	Title          string `json:"title"`
	Heading        string `json:"heading"`
	Content        string `json:"content"`
	FirstPage      int    `json:"first_page"`
	LastPage       int    `json:"last_page"`
	FileID         int64  `json:"file_id"`
	// ChunkID is the chunk's own ID, for roadmaps that cite it.
	ChunkID int64 `json:"-"`
}

// Searcher finds passages in the guidelines in force, by meaning and by words.
type Searcher struct {
	DB       *ent.Client
	Embedder *Embedder
}

// Search returns the best passages first. It leaves out guidelines that were replaced or haven't taken effect yet, even
// published ones.
func (s *Searcher) Search(ctx context.Context, question string) ([]Passage, error) {
	question = NormalizeText(question)
	vectors, err := s.Embedder.embed(ctx, "task: question answering | query: "+question)
	if err != nil {
		return nil, err
	}

	// Reciprocal rank fusion: the two scores can't be compared, but the two rankings can.
	rows, err := s.DB.QueryContext(ctx, `
		WITH candidates AS (
			SELECT c.*, g.document_number, g.title, r.guideline_file_id
			FROM guideline_chunks c
			JOIN guideline_revisions r ON r.id = c.revision_id AND r.status = 'published'
			JOIN guidelines g ON g.id = r.guideline_id AND g.effective_on <= $1
			WHERE NOT EXISTS (
				SELECT 1 FROM guideline_relations l JOIN guidelines newer ON newer.id = l.guideline_id
				WHERE l.target_id = g.id AND l.kind = 'replaces' AND newer.effective_on <= $1
			)
		), by_meaning AS (
			SELECT id, row_number() OVER (ORDER BY embedding <=> $2::vector, id) AS place
			FROM candidates WHERE embedding_model = $3 ORDER BY place LIMIT 30
		), by_words AS (
			SELECT id, row_number() OVER (ORDER BY ts_rank(search, query) DESC, id) AS place
			FROM candidates, to_tsquery('simple', $4) query WHERE search @@ query ORDER BY place LIMIT 30
		)
		SELECT c.id, c.document_number, c.title, c.heading, c.content, c.first_page, c.last_page, c.guideline_file_id
		FROM candidates c LEFT JOIN by_meaning m ON m.id = c.id LEFT JOIN by_words w ON w.id = c.id
		WHERE m.id IS NOT NULL OR w.id IS NOT NULL
		ORDER BY coalesce(1.0 / (60 + m.place), 0) + coalesce(1.0 / (60 + w.place), 0) DESC, c.id
		LIMIT $5`, Today(), vectors[0], s.Embedder.Model, syllablePairs(question), passagesFound)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	passages := []Passage{}
	for rows.Next() {
		var id int64
		var p Passage
		if err := rows.Scan(&id, &p.DocumentNumber, &p.Title, &p.Heading, &p.Content, &p.FirstPage, &p.LastPage, &p.FileID); err != nil {
			return nil, err
		}
		// Multiplying by an odd number keeps neighbouring chunks' IDs apart, and unique up to 65,536 chunks.
		p.ID = fmt.Sprintf("k%04x", id*40503&0xffff)
		p.ChunkID = id
		passages = append(passages, p)
	}
	return passages, rows.Err()
}

// syllablePairs searches for pairs, since most Vietnamese words are two syllables written apart and a single syllable
// is in nearly every passage: "chống chỉ định" → 'chống' <-> 'chỉ' | 'chỉ' <-> 'định'.
func syllablePairs(question string) string {
	syllables := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
	if len(syllables) == 1 {
		return "'" + syllables[0] + "'"
	}
	var pairs []string
	for i := 1; i < len(syllables); i++ {
		pair := fmt.Sprintf("'%s' <-> '%s'", syllables[i-1], syllables[i])
		if !slices.Contains(pairs, pair) {
			pairs = append(pairs, pair)
		}
	}
	return strings.Join(pairs, " | ")
}
