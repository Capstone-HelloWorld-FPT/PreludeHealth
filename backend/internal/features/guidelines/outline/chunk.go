package outline

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const (
	// targetLength, in characters, is about 500–600 tokens of Vietnamese: enough for a whole short section, and small
	// enough to point at an answer.
	targetLength = 2000
	// maxLength keeps every chunk within what the embedding model reads.
	maxLength = 2800
	// maxRepeated is the longest list introduction or table header that is repeated on every chunk.
	maxRepeated = 600
)

// Chunk is a passage that search can find: a short section whole, or a part of a longer one.
type Chunk struct {
	Section        int         `json:"section" doc:"Index of its section"`
	Heading        string      `json:"heading" doc:"The headings above the text, joined: Bại não > II. Chẩn đoán"`
	Content        string      `json:"content"`
	FirstPage      int         `json:"first_page"`
	LastPage       int         `json:"last_page"`
	SourceBlockIDs []uuid.UUID `json:"source_block_ids"`
}

// part is text that goes into a chunk uncut.
type part struct {
	text   string
	pages  pageSpan
	blocks []uuid.UUID
}

// group gathers neighbouring parts of a section, and its short children, until they fill a chunk.
type group struct {
	parts []part
	size  int
	// only is the child section that makes up the whole group, or -1.
	only int
}

// addChunks keeps a section that fits in one chunk whole. Otherwise its own text and short children are gathered, and
// long children are cut in turn.
func (b *builder) addChunks(index int, heading string) {
	whole := b.wholeParts(index)
	if size(whole) <= targetLength {
		b.push(index, heading, whole)
		return
	}

	g := group{only: -1}
	flush := func() {
		if g.only >= 0 {
			// The child's title is in the heading rather than in the text.
			b.push(g.only, heading+" > "+b.sections[g.only].Title, g.parts[1:])
		} else {
			b.push(index, heading, g.parts)
		}
		g = group{only: -1}
	}
	add := func(child int, parts []part) {
		added := size(parts)
		if len(g.parts) > 0 && g.size+added > targetLength {
			flush()
		}
		if child >= 0 {
			if len(g.parts) == 0 {
				g.only = child
			} else {
				g.only = -1
			}
			g.parts = append(g.parts, b.titlePart(child))
		} else {
			g.only = -1
		}
		g.parts = append(g.parts, parts...)
		g.size += added
	}

	for _, e := range b.sections[index].elements {
		for _, p := range b.split(e) {
			add(-1, []part{p})
		}
	}
	for _, child := range b.children(index) {
		parts := b.wholeParts(child)
		if len(parts) == 0 {
			continue
		}
		if size(parts) <= targetLength {
			add(child, parts)
		} else {
			flush()
			b.addChunks(child, heading+" > "+b.sections[child].Title)
		}
	}
	flush()
}

func (b *builder) push(section int, heading string, parts []part) {
	if len(parts) == 0 {
		return
	}
	pages := parts[0].pages
	texts := make([]string, len(parts))
	blocks := []uuid.UUID{}
	for i, p := range parts {
		texts[i] = p.text
		pages = pages.join(p.pages)
		blocks = union(blocks, p.blocks)
	}
	content := strings.Join(texts, "\n\n")
	if strings.TrimSpace(content) == "" {
		return
	}
	b.chunks = append(b.chunks, Chunk{section, heading, content, pages.first, pages.last, blocks})
}

func (b *builder) children(index int) []int {
	var children []int
	for i, section := range b.sections {
		if section.Parent != nil && *section.Parent == index && section.searchable {
			children = append(children, i)
		}
	}
	return children
}

func (b *builder) titlePart(index int) part {
	section := b.sections[index]
	return part{
		text:  strings.Repeat("#", section.Level) + " " + section.Title,
		pages: pageSpan{section.FirstPage, section.FirstPage},
	}
}

func (b *builder) wholeParts(index int) []part {
	var parts []part
	for _, e := range b.sections[index].elements {
		parts = append(parts, part{e.String(), e.pages, e.blocks})
	}
	for _, child := range b.children(index) {
		if under := b.wholeParts(child); len(under) > 0 {
			parts = append(append(parts, b.titlePart(child)), under...)
		}
	}
	return parts
}

func size(parts []part) int {
	total := max(0, len(parts)-1) * len("\n\n")
	for _, p := range parts {
		total += length(p.text)
	}
	return total
}

// split cuts an element that is too long for one chunk. Every part of a list or table repeats what introduces it.
func (b *builder) split(e element) []part {
	whole := e.String()
	if length(whole) <= targetLength {
		return []part{{whole, e.pages, e.blocks}}
	}
	if e.kind == prose || e.kind == verbatim {
		return splitProse(whole, "", e.pages, e.blocks)
	}

	head, limit := e.head(), targetLength
	if e.kind == table {
		limit = maxLength // Half a row is hard to read, so a long one may take the chunk's full length.
	}
	if length(head) > maxRepeated {
		e.lead = ""
		head = e.head()
	}
	headLength := 0
	if head != "" {
		headLength = length(head) + 1
	}
	if len(e.rows) == 0 {
		return []part{{head, e.pages, e.blocks}}
	}

	var parts []part
	var rows []row
	used := headLength
	flush := func() {
		if len(rows) > 0 {
			parts = append(parts, rowsPart(head, rows, e.blocks[0]))
		}
		rows, used = nil, headLength
	}
	for _, r := range e.rows {
		added := length(r.String()) + 1
		if used+added > targetLength {
			flush()
		}
		if len(rows) == 0 && headLength+added > limit {
			parts = append(parts, splitProse(r.String(), head, pageSpan{r.page, r.page}, union(e.blocks[:1], []uuid.UUID{r.block}))...)
			continue
		}
		rows = append(rows, r)
		used += added
	}
	flush()

	if e.kind == list && head == "" && len(parts) > 1 {
		b.warn("list_without_lead_in", fmt.Sprintf(
			"Danh sách dài tại trang %d bị tách thành %d đoạn nhưng không có câu dẫn (`:`) phía trên.",
			e.pages.first, len(parts)), e.pages.first, e.blocks)
	}
	return parts
}

func rowsPart(head string, rows []row, headBlock uuid.UUID) part {
	p := part{text: joinRows(head, rows), pages: pageSpan{rows[0].page, rows[0].page}}
	if head != "" {
		p.blocks = []uuid.UUID{headBlock}
	}
	for _, r := range rows {
		p.pages = p.pages.join(pageSpan{r.page, r.page})
		p.blocks = union(p.blocks, []uuid.UUID{r.block})
	}
	return p
}

func splitProse(text, head string, pages pageSpan, blocks []uuid.UUID) []part {
	target, limit := targetLength, maxLength
	if head != "" {
		head += "\n"
		// A header can be longer than a chunk: then something still has to follow it.
		target, limit = max(target-length(head), 200), max(limit-length(head), 400)
	}
	var parts []part
	current := ""
	flush := func() {
		if current != "" {
			parts = append(parts, part{head + current, pages, blocks})
		}
		current = ""
	}
	for _, line := range splitLines(text) {
		for _, sentence := range splitSentences(strings.TrimSpace(line)) {
			for _, unit := range splitAnywhere(sentence, target, limit) {
				if current != "" && length(current)+1+length(unit) > target {
					flush()
				}
				if current != "" {
					current += " "
				}
				current += unit
			}
		}
	}
	flush()
	return parts
}
