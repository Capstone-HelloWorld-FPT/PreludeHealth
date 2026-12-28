package outline

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"preludehealth/backend/ent/guidelineblock"
)

type elementKind int

const (
	prose    elementKind = iota
	verbatim             // An equation or a picture's caption, never joined with its neighbours.
	list
	table
)

// element is a paragraph, a list or a table, whole again after stitching.
type element struct {
	kind   elementKind
	text   string // Of prose and verbatim.
	lead   string // What introduces the list, or the table's caption.
	header []string
	// align is the divider under the header.
	align  []string
	rows   []row // The list's items, or the table's rows.
	pages  pageSpan
	blocks []uuid.UUID
}

type row struct {
	text  string   // Of a list's item.
	cells []string // Of a table's row.
	page  int
	block uuid.UUID
}

func (r row) String() string {
	if r.cells != nil {
		return "| " + strings.Join(r.cells, " | ") + " |"
	}
	return r.text
}

// head is what every chunk of a long list or table starts with.
func (e element) head() string {
	var lines []string
	if e.lead != "" {
		lines = append(lines, e.lead)
	}
	if len(e.header) > 0 {
		lines = append(lines, row{cells: e.header}.String(), row{cells: e.align}.String())
	}
	return strings.Join(lines, "\n")
}

func (e element) String() string {
	if e.kind == prose || e.kind == verbatim {
		return e.text
	}
	return joinRows(e.head(), e.rows)
}

func joinRows(head string, rows []row) string {
	var lines []string
	if head != "" {
		lines = append(lines, head)
	}
	for _, r := range rows {
		lines = append(lines, r.String())
	}
	return strings.Join(lines, "\n")
}

// parse finds the lists, tables and paragraphs in a piece of text.
func (b *builder) parse(p piece) []element {
	text := strings.TrimSpace(p.text)
	base := element{pages: pageSpan{p.page, p.page}, blocks: []uuid.UUID{p.block}}
	if text == "" {
		return nil
	}
	if p.kind == guidelineblock.KindEquation || p.kind == guidelineblock.KindImage {
		base.kind, base.text = verbatim, text
		return []element{base}
	}

	var elements []element
	inTable := p.kind == guidelineblock.KindTable
	lines := splitLines(text)
	for i := 0; i < len(lines); {
		e, line := base, strings.TrimSpace(lines[i])
		switch {
		case line == "":
			i++
			continue
		case startsTable(lines, i), inTable && isPipeRow(line):
			i += b.parseTable(&e, lines[i:], p)
		case isListItem(line):
			i += parseList(&e, lines[i:], p)
			if lead, found := takeLeadIn(&elements); found {
				e.lead = lead.text
			}
		default:
			start := i
			for i++; i < len(lines); i++ {
				next := strings.TrimSpace(lines[i])
				if next == "" || isListItem(next) || startsTable(lines, i) || (inTable && isPipeRow(next)) {
					break
				}
			}
			for _, line := range lines[start:i] {
				e.text += "\n" + strings.TrimSpace(line)
			}
			e.text = e.text[1:]
		}
		elements = append(elements, e)
	}

	if inTable && !slices.ContainsFunc(elements, func(e element) bool { return e.kind == table }) {
		b.warn("malformed_table", fmt.Sprintf(
			"Khối bảng tại trang %d không đúng định dạng bảng Markdown (thiếu ký tự `|` hoặc dòng phân cách).", p.page), p.page, base.blocks)
	}
	return elements
}

// parseTable returns how many lines the table took.
func (b *builder) parseTable(e *element, lines []string, p piece) int {
	e.kind = table
	used := 0
	if startsTable(lines, 0) {
		e.header, e.align = tableCells(lines[0]), tableCells(lines[1])
		used = 2
	}
	columns := max(len(e.header), len(e.align))
	uneven := false
	for ; used < len(lines) && isPipeRow(lines[used]); used++ {
		if isTableSeparator(lines[used]) {
			continue
		}
		cells := tableCells(lines[used])
		uneven = uneven || len(cells) != columns
		columns = max(columns, len(cells))
		e.rows = append(e.rows, row{cells: cells, page: p.page, block: p.block})
	}
	if e.header != nil {
		e.header, e.align = widen(e.header, columns, ""), widen(e.align, columns, "---")
		if uneven {
			b.warn("malformed_table", fmt.Sprintf("Bảng tại trang %d có số cột không đồng nhất giữa các dòng.", p.page), p.page, e.blocks)
		}
	}
	for i := range e.rows {
		e.rows[i].cells = widen(e.rows[i].cells, columns, "")
	}
	return used
}

func widen(cells []string, columns int, with string) []string {
	cells = slices.Clone(cells)
	for len(cells) < columns {
		cells = append(cells, with)
	}
	return cells
}

func parseList(e *element, lines []string, p piece) int {
	e.kind = list
	used := 0
	for ; used < len(lines); used++ {
		line := strings.TrimRight(lines[used], " \t")
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "":
			if used+1 >= len(lines) || !isListItem(strings.TrimSpace(lines[used+1])) {
				return used
			}
		case startsTable(lines, used):
			return used
		case isListItem(trimmed):
			e.rows = append(e.rows, row{text: line, page: p.page, block: p.block})
		default: // The item goes on, on a line of its own.
			e.rows[len(e.rows)-1].text += "\n" + line
		}
	}
	return used
}

func length(text string) int { return utf8.RuneCountInString(text) }
