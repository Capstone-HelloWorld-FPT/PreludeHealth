package outline

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
)

const (
	longFrontMatter = 4000
	tinyArticle     = 80
)

// Report decides whether a draft may be submitted, and points reviewers at what looks wrong.
type Report struct {
	BlockingErrors []Issue `json:"blocking_errors"`
	Warnings       []Issue `json:"warnings"`
	Stats          Stats   `json:"stats"`
	CanSubmit      bool    `json:"can_submit"`
}

type Issue struct {
	Code     string      `json:"code"`
	Message  string      `json:"message"`
	Page     *int        `json:"page"`
	BlockIDs []uuid.UUID `json:"block_ids"`
}

type Stats struct {
	PageCount          int     `json:"page_count"`
	ExtractedPages     int     `json:"extracted_pages"`
	MissingPages       int     `json:"missing_pages"`
	MissingPageNumbers []int   `json:"missing_page_numbers"`
	PendingBlocks      int     `json:"pending_blocks"`
	ApprovedBlocks     int     `json:"approved_blocks"`
	ExcludedBlocks     int     `json:"excluded_blocks"`
	SearchableBlocks   int     `json:"searchable_blocks"`
	CoveredBlocks      int     `json:"covered_blocks" doc:"Searchable blocks that reached a chunk"`
	CoverageRatio      float64 `json:"coverage_ratio"`
	StitchedParagraphs int     `json:"stitched_paragraphs"`
	StitchedTables     int     `json:"stitched_tables"`
	ArticleCount       int     `json:"article_count"`
	ChunkCount         int     `json:"chunk_count"`
	MaxChunkChars      int     `json:"max_chunk_chars"`
}

func (r *Report) block(code, message string, page *int, blocks []uuid.UUID) {
	r.BlockingErrors = append(r.BlockingErrors, Issue{code, message, page, firstFew(blocks, 20)})
}

func (r *Report) warn(code, message string, page int, blocks []uuid.UUID) {
	r.Warnings = append(r.Warnings, Issue{code, message, &page, firstFew(blocks, 10)})
}

func firstFew(ids []uuid.UUID, n int) []uuid.UUID {
	return append([]uuid.UUID{}, ids[:min(n, len(ids))]...)
}

func (b *builder) report(blocks []*ent.GuidelineBlock, pageCount int, blankPages []int) Report {
	r := Report{BlockingErrors: []Issue{}, Warnings: []Issue{}, Stats: Stats{
		PageCount:          pageCount,
		MissingPageNumbers: []int{},
		StitchedParagraphs: b.stitchedParagraphs,
		StitchedTables:     b.stitchedTables,
		ChunkCount:         len(b.chunks),
	}}
	checkBlocks(&r, blocks, blankPages)
	b.checkArticles(&r)
	b.checkCoverage(&r, blocks)
	b.checkChunkLength(&r)
	b.checkFrontMatter(&r)
	b.checkRepeatedHeadings(&r)
	checkTitles(&r, blocks)
	r.Warnings = append(r.Warnings, b.warnings...)
	r.CanSubmit = len(r.BlockingErrors) == 0
	return r
}

func checkBlocks(r *Report, blocks []*ent.GuidelineBlock, blankPages []int) {
	extracted := map[int]bool{}
	var pending []*ent.GuidelineBlock
	for _, block := range blocks {
		extracted[block.Page] = true
		switch block.Status {
		case guidelineblock.StatusPending:
			pending = append(pending, block)
		case guidelineblock.StatusApproved:
			r.Stats.ApprovedBlocks++
		case guidelineblock.StatusExcluded:
			r.Stats.ExcludedBlocks++
		}
	}
	for page := 1; page <= r.Stats.PageCount; page++ {
		if !extracted[page] && !slices.Contains(blankPages, page) {
			r.Stats.MissingPageNumbers = append(r.Stats.MissingPageNumbers, page)
		}
	}
	r.Stats.ExtractedPages, r.Stats.PendingBlocks = len(extracted), len(pending)
	r.Stats.MissingPages = len(r.Stats.MissingPageNumbers)

	if missing := r.Stats.MissingPageNumbers; len(missing) > 0 {
		r.block("missing_pages", fmt.Sprintf(
			"Thiếu %d trang chưa được trích xuất hoặc đánh dấu trang trắng (ví dụ trang %d).", len(missing), missing[0]), &missing[0], nil)
	}
	if len(pending) > 0 {
		var ids []uuid.UUID
		for _, block := range pending {
			ids = append(ids, block.ID)
		}
		r.block("pending_blocks", fmt.Sprintf("Còn %d khối chưa được duyệt hoặc loại bỏ.", len(pending)), &pending[0].Page, ids)
	}
}

func (b *builder) checkArticles(r *Report) {
	found := map[int]int{} // Characters that search can find, by article.
	for _, chunk := range b.chunks {
		top := chunk.Section
		for b.sections[top].Parent != nil {
			top = *b.sections[top].Parent
		}
		found[top] += length(chunk.Content)
	}
	for i, section := range b.sections {
		if section.Kind != kindArticle && section.Kind != kindAppendix {
			continue
		}
		r.Stats.ArticleCount++
		if found[i] == 0 {
			r.block("empty_articles", fmt.Sprintf("Bài `%s` không có nội dung tìm kiếm nào.", section.Title), &section.FirstPage, section.blocks)
		} else if found[i] < tinyArticle {
			r.warn("tiny_article", fmt.Sprintf("Bài `%s` quá ngắn (%d ký tự) — kiểm tra xem có gắn nhầm heading `#` không.",
				section.Title, found[i]), section.FirstPage, section.blocks)
		}
	}
	if r.Stats.ArticleCount == 0 || len(b.chunks) == 0 {
		r.block("no_articles", "Chưa có tiêu đề bài cấp 1 (`#`) nào có nội dung tìm kiếm được.", nil, nil)
	}
}

// checkCoverage guards against the outline itself losing text.
func (b *builder) checkCoverage(r *Report, blocks []*ent.GuidelineBlock) {
	searchable, covered := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, section := range b.sections {
		for _, p := range section.content {
			if section.searchable && p.kind != guidelineblock.KindIndex && strings.TrimSpace(p.text) != "" {
				searchable[p.block] = true
			}
		}
	}
	for _, chunk := range b.chunks {
		for _, id := range chunk.SourceBlockIDs {
			if searchable[id] {
				covered[id] = true
			}
		}
	}
	r.Stats.SearchableBlocks, r.Stats.CoveredBlocks, r.Stats.CoverageRatio = len(searchable), len(covered), 1
	if len(searchable) > 0 {
		r.Stats.CoverageRatio = float64(len(covered)) / float64(len(searchable))
	}

	var lost []uuid.UUID
	var page *int
	for _, block := range blocks {
		if searchable[block.ID] && !covered[block.ID] {
			if page == nil {
				page = &block.Page
			}
			lost = append(lost, block.ID)
		}
	}
	if len(lost) > 0 {
		r.block("uncovered_blocks", fmt.Sprintf(
			"Phát hiện %d khối nội dung bị rơi mất khi cắt chunk (lỗi độ phủ dữ liệu).", len(lost)), page, lost)
	}
}

func (b *builder) checkChunkLength(r *Report) {
	longest := -1
	for i, chunk := range b.chunks {
		if n := length(chunk.Content); n > r.Stats.MaxChunkChars {
			r.Stats.MaxChunkChars, longest = n, i
		}
	}
	if r.Stats.MaxChunkChars > maxLength {
		chunk := b.chunks[longest]
		r.block("oversized_chunk", fmt.Sprintf("Có đoạn trích dài %d ký tự vượt ngưỡng an toàn (%d ký tự).",
			r.Stats.MaxChunkChars, maxLength), &chunk.FirstPage, chunk.SourceBlockIDs)
	}
}

// checkFrontMatter finds a first article whose heading was forgotten: search would never see it.
func (b *builder) checkFrontMatter(r *Report) {
	for _, section := range b.sections {
		if section.Kind != kindFrontMatter {
			continue
		}
		total, clinical := 0, false
		for _, p := range section.content {
			if p.kind != guidelineblock.KindIndex {
				total += length(p.text)
			}
			text := strings.ToLower(p.text)
			for _, term := range []string{"chẩn đoán", "điều trị", "chống chỉ định", "liều dùng"} {
				clinical = clinical || strings.Contains(text, term)
			}
		}
		if total > longFrontMatter || (total > 500 && clinical) {
			r.warn("suspicious_front_matter", fmt.Sprintf(
				"Phần mở đầu trước heading `#` đầu tiên có %d ký tự (trang %d–%d) và không được đưa vào tìm kiếm. "+
					"Kiểm tra xem bài đầu tiên có bị quên đặt heading cấp 1 (`#`) không.",
				total, section.FirstPage, section.LastPage), section.FirstPage, section.blocks)
		}
	}
}

// checkRepeatedHeadings: two "II. CHẨN ĐOÁN" in one article usually mean the next article's heading was forgotten.
func (b *builder) checkRepeatedHeadings(r *Report) {
	type heading struct {
		parent int
		title  string
	}
	seen := map[heading]*Section{}
	for _, section := range b.sections {
		if section.Level != 2 || section.Parent == nil {
			continue
		}
		key := heading{*section.Parent, bareTitle(section.Title)}
		first, repeated := seen[key]
		if !repeated {
			seen[key] = section
			continue
		}
		r.warn("duplicate_sibling_heading", fmt.Sprintf(
			"Mục `%s` lặp lại trong `%s` (trang %d và trang %d) — có thể bài tiếp theo chưa được đặt heading cấp 1 (`#`).",
			section.Title, b.sections[key.parent].Title, first.FirstPage, section.FirstPage), section.FirstPage, section.blocks)
	}
}

func checkTitles(r *Report, blocks []*ent.GuidelineBlock) {
	for _, block := range blocks {
		if block.Status == guidelineblock.StatusExcluded || block.Kind != guidelineblock.KindTitle || strings.TrimSpace(block.Markdown) == "" {
			continue
		}
		if !slices.ContainsFunc(splitLines(block.Markdown), func(line string) bool {
			level, _ := parseHeading(line)
			return level > 0
		}) {
			r.warn("title_block_without_heading", fmt.Sprintf(
				"Khối tiêu đề tại trang %d chưa được gắn cấp heading (`#`, `##`...).", block.Page), block.Page, []uuid.UUID{block.ID})
		}
	}
}
