package outline

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"preludehealth/backend/ent/guidelineblock"
)

const (
	maxLeadIn  = 300
	maxCaption = 250
)

// stitch joins what page breaks cut apart: sentences, lists and tables. A reviewer's choice on a block wins over the
// rules, which only ever join consecutive pages.
func (b *builder) stitch(content []piece) []element {
	var elements []element
	for _, p := range content {
		if p.kind == guidelineblock.KindIndex {
			continue
		}
		for i, e := range b.parse(p) {
			continues := p.continues
			if i > 0 {
				continues = nil
			}
			if len(elements) > 0 && b.join(&elements[len(elements)-1], e, continues) {
				continue
			}
			var lead element
			var found bool
			switch {
			case e.kind == list && e.lead == "":
				lead, found = takeLeadIn(&elements)
			case e.kind == table:
				lead, found = takeCaption(&elements)
			}
			if found {
				e.lead = lead.text
				e.pages = e.pages.join(lead.pages)
				e.blocks = union(lead.blocks, e.blocks)
			}
			elements = append(elements, e)
		}
	}
	return elements
}

// join adds next to the element before it, if both are parts of one.
func (b *builder) join(prev *element, next element, continues *bool) bool {
	if prev.kind != next.kind || (continues != nil && !*continues) {
		return false
	}
	forced := continues != nil
	nextPage := next.pages.first == prev.pages.last+1
	switch next.kind {
	case prose:
		if !forced && (!nextPage || !continuesSentence(prev.text, next.text)) {
			if nextPage && !endsSentence(prev.text) && !startsBlock(next.text) {
				b.warn("possible_broken_sentence", fmt.Sprintf(
					"Nghi ngờ câu vắt từ trang %d sang trang %d bị cắt đôi. Kiểm tra và chọn nối nếu cần.",
					prev.pages.last, next.pages.first), next.pages.first, union(prev.blocks, next.blocks))
			}
			return false
		}
		prev.text = joinSentence(prev.text, next.text)
		b.stitchedParagraphs++
	case table:
		sameWidth := len(prev.header) > 0 && (len(prev.header) == len(next.header) ||
			(len(next.header) == 0 && len(next.rows) > 0 && len(next.rows[0].cells) == len(prev.header)))
		if !forced && (!nextPage || !sameWidth) {
			return false
		}
		joinTable(prev, next)
		b.stitchedTables++
	case list:
		if next.lead != "" || (!forced && next.pages.first > prev.pages.last+1) {
			return false
		}
		prev.rows = append(prev.rows, next.rows...)
	default:
		return false
	}
	prev.pages = prev.pages.join(next.pages)
	prev.blocks = union(prev.blocks, next.blocks)
	return true
}

// joinTable drops the second page's header when it repeats the first one. Otherwise it is a row that the extractor took
// for a header.
func joinTable(prev *element, next element) {
	columns := max(len(prev.header), len(next.header))
	if columns > len(prev.header) {
		prev.header, prev.align = widen(prev.header, columns, ""), widen(prev.align, columns, "---")
	}
	if len(next.header) > 0 && !slices.EqualFunc(prev.header, next.header, sameHeader) {
		prev.rows = append(prev.rows, row{cells: widen(next.header, columns, ""), page: next.pages.first, block: next.blocks[0]})
	}
	for _, r := range next.rows {
		r.cells = widen(r.cells, columns, "")
		prev.rows = append(prev.rows, r)
	}
}

var headerNoise = strings.NewReplacer("*", "", "(tiếp theo)", "", "(tiếp)", "", "(continued)", "")

func sameHeader(a, b string) bool {
	plain := func(cell string) string {
		return strings.Join(strings.Fields(headerNoise.Replace(strings.ToLower(cell))), " ")
	}
	return plain(a) == plain(b)
}

// takeLeadIn removes the sentence that introduces a list ("Chống chỉ định tuyệt đối:") from the paragraph before it.
func takeLeadIn(elements *[]element) (element, bool) {
	if len(*elements) == 0 {
		return element{}, false
	}
	last := &(*elements)[len(*elements)-1]
	text := strings.TrimSpace(last.text)
	if last.kind != prose || !strings.HasSuffix(text, ":") {
		return element{}, false
	}
	lead := *last
	if length(text) <= maxLeadIn {
		lead.text = text
		*elements = (*elements)[:len(*elements)-1]
		return lead, true
	}
	end := strings.LastIndex(text, "\n")
	if end < 0 || length(text[end+1:]) > maxLeadIn {
		return element{}, false
	}
	last.text, lead.text = strings.TrimSpace(text[:end]), strings.TrimSpace(text[end+1:])
	return lead, true
}

func takeCaption(elements *[]element) (element, bool) {
	if len(*elements) == 0 {
		return element{}, false
	}
	last := (*elements)[len(*elements)-1]
	last.text = strings.TrimSpace(last.text)
	title := strings.TrimPrefix(strings.ToLower(last.text), "**")
	if last.kind != prose || length(last.text) > maxCaption || strings.Contains(last.text, "\n") ||
		!(strings.HasPrefix(title, "bảng ") || strings.HasPrefix(title, "table ")) {
		return element{}, false
	}
	*elements = (*elements)[:len(*elements)-1]
	return last, true
}

func union(a, b []uuid.UUID) []uuid.UUID {
	out := slices.Clone(a)
	for _, id := range b {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// continuesSentence tells whether text at the top of a page goes on from the bottom of the page before.
func continuesSentence(prev, next string) bool {
	prev, next = strings.TrimSpace(prev), strings.TrimSpace(next)
	if endsSentence(prev) || startsBlock(next) {
		return false
	}
	first, _ := utf8.DecodeRuneInString(next)
	return unicode.IsLower(first) || strings.ContainsRune("0123456789(%,;", first) ||
		strings.ContainsRune(",-–/", lastRune(prev)) || endsWithConnector(prev)
}

func endsSentence(text string) bool {
	text = strings.TrimRight(strings.TrimSpace(text), `"”)]`)
	if before, found := strings.CutSuffix(text, "."); found {
		return !isAbbreviation(lastWord(before))
	}
	return strings.ContainsRune("?!:;…", lastRune(text))
}

func startsBlock(text string) bool {
	text = strings.TrimSpace(text)
	if isListItem(text) {
		return true
	}
	text = strings.ToLower(text)
	for _, start := range []string{
		"**lưu ý", "**ghi chú", "lưu ý:", "ghi chú:", "bảng ", "hình ", "**bảng ", "**hình ",
	} {
		if strings.HasPrefix(text, start) {
			return true
		}
	}
	return false
}

// No sentence ends with one of these words.
var connectors = []string{
	"và", "hoặc", "của", "với", "như", "là", "từ", "đến", "cho", "trong", "khi", "nếu", "nhưng", "theo", "bằng", "trên",
	"dưới", "quá", "gồm", "không",
}

func endsWithConnector(text string) bool {
	words := strings.Fields(strings.ToLower(text))
	return len(words) > 1 && slices.Contains(connectors, words[len(words)-1])
}

func joinSentence(prev, next string) string {
	next = strings.TrimSpace(next)
	// A drug's name broken at the end of the line: "hydro-" and "cortisone".
	first, _ := utf8.DecodeRuneInString(next)
	if stem, found := strings.CutSuffix(prev, "-"); found && unicode.IsLetter(lastRune(stem)) && unicode.IsLower(first) {
		return stem + next
	}
	return strings.TrimSuffix(prev, " ") + " " + next
}

func lastRune(text string) rune {
	r, _ := utf8.DecodeLastRuneInString(text)
	return r
}
