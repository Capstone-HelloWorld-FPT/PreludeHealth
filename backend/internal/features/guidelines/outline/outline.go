// Package outline turns a revision's reviewed blocks into sections and into the chunks that search reads, and reports
// what is wrong with them. It works by fixed rules, so the same blocks always give the same result:
//
//  1. markdown.go splits blocks at their headings
//  2. tree.go puts headings and what is under them in a tree
//  3. stitch.go joins sentences, lists and tables cut by a page break
//  4. chunk.go cuts sections into chunks that make sense on their own
//  5. report.go checks that no page or block was lost on the way
package outline

import (
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
)

type Outline struct {
	Sections []*Section `json:"sections"`
	Chunks   []Chunk    `json:"chunks"`
	Report   Report     `json:"report"`
}

// Build needs the blocks in reading order. It skips excluded ones.
func Build(blocks []*ent.GuidelineBlock, pageCount int, blankPages []int) Outline {
	var pieces []piece
	for _, block := range blocks {
		if block.Status != guidelineblock.StatusExcluded {
			pieces = append(pieces, splitBlock(block)...)
		}
	}
	b := &builder{sections: buildTree(pieces), chunks: []Chunk{}}
	for _, section := range b.sections {
		section.elements = b.stitch(section.content)
	}
	for i, section := range b.sections {
		if section.Parent == nil && section.searchable {
			b.addChunks(i, section.Title)
		}
	}
	return Outline{Sections: b.sections, Chunks: b.chunks, Report: b.report(blocks, pageCount, blankPages)}
}

type builder struct {
	sections           []*Section
	chunks             []Chunk
	warnings           []Issue
	stitchedParagraphs int
	stitchedTables     int
}

func (b *builder) warn(code, message string, page int, blocks []uuid.UUID) {
	b.warnings = append(b.warnings, Issue{Code: code, Message: message, Page: &page, BlockIDs: blocks})
}

type pageSpan struct{ first, last int }

func (p pageSpan) join(other pageSpan) pageSpan {
	return pageSpan{min(p.first, other.first), max(p.last, other.last)}
}
