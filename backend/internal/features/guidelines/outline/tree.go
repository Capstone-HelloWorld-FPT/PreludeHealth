package outline

import (
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const (
	kindFrontMatter = "front_matter"
	kindArticle     = "article"
	kindSection     = "section"
	kindReferences  = "references"
	kindAppendix    = "appendix"
)

// Section is a heading and what is under it. Sections come in reading order, so a parent is before its children.
type Section struct {
	Parent *int `json:"parent" doc:"Index of the section it is in"`
	// Level is 1 for an article (one disease or one technique) or an appendix.
	Level     int    `json:"level"`
	Position  int    `json:"position" doc:"Among the sections with the same parent"`
	Kind      string `json:"kind" enum:"front_matter,article,section,references,appendix"`
	Title     string `json:"title"`
	FirstPage int    `json:"first_page"`
	LastPage  int    `json:"last_page"`

	// Only articles, appendices and what is under them answer questions: not the decree itself, its editors, its table of
	// contents or its references.
	searchable bool
	blocks     []uuid.UUID
	content    []piece
	elements   []element
}

func buildTree(pieces []piece) []*Section {
	sections := []*Section{}
	var open []int // From the article down to the section being read.
	siblings := map[int]int{}
	add := func(kind string, searchable bool, level int, title string, page int) {
		section := &Section{Level: level, Kind: kind, Title: title, FirstPage: page, LastPage: page, searchable: searchable}
		parent := -1
		if len(open) > 0 {
			parent = open[len(open)-1]
			section.Parent = &parent
		}
		section.Position = siblings[parent]
		siblings[parent]++
		sections = append(sections, section)
		open = append(open, len(sections)-1)
	}

	for _, p := range pieces {
		inBody := len(open) > 0 && sections[open[0]].Kind != kindFrontMatter
		if p.level == 1 || (p.level > 1 && inBody) {
			for len(open) > 0 && (p.level == 1 || sections[open[len(open)-1]].Level >= p.level) {
				open = open[:len(open)-1]
			}
			kind, searchable := classify(p, len(open) == 0 || sections[open[len(open)-1]].searchable)
			add(kind, searchable, p.level, p.text, p.page)
		} else if len(open) == 0 {
			add(kindFrontMatter, false, 1, "Phần mở đầu", p.page)
		}

		for _, i := range open {
			sections[i].LastPage = max(sections[i].LastPage, p.page)
		}
		current := sections[open[len(open)-1]]
		if n := len(current.blocks); n == 0 || current.blocks[n-1] != p.block {
			current.blocks = append(current.blocks, p.block)
		}
		if p.level == 0 {
			current.content = append(current.content, p)
		}
	}
	return sections
}

func classify(heading piece, parentSearchable bool) (kind string, searchable bool) {
	title := bareTitle(heading.text)
	switch title {
	case "tài liệu tham khảo", "tai lieu tham khao", "references", "reference":
		return kindReferences, false
	}
	if heading.level > 1 {
		return kindSection, parentSearchable
	}
	for _, word := range []string{"phụ lục", "phu luc", "appendix"} {
		if title == word || strings.HasPrefix(title, word+" ") {
			return kindAppendix, true
		}
	}
	return kindArticle, true
}

// bareTitle drops a title's number and closing punctuation: "V. TÀI LIỆU THAM KHẢO:" → "tài liệu tham khảo".
func bareTitle(title string) string {
	title = strings.TrimRight(strings.ToLower(strings.TrimSpace(title)), ":. ")
	if end := strings.IndexFunc(title, unicode.IsSpace); end > 0 {
		number := strings.TrimRight(title[:end], ".)")
		if number != "" && (strings.Trim(number, "ivx") == "" || strings.Trim(number, "0123456789.") == "") {
			title = title[end:]
		}
	}
	return strings.Join(strings.Fields(title), " ")
}
