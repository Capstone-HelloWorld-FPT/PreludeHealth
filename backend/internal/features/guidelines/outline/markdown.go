package outline

import (
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
)

// piece is a heading, or the text between two headings of a block.
type piece struct {
	block uuid.UUID
	page  int
	// level is 1 to 6 for a heading, whose title is text, and 0 for anything else.
	level     int
	text      string
	kind      guidelineblock.Kind
	continues *bool
}

// splitBlock keeps a table of contents whole, so that its lines can't take over the tree.
func splitBlock(block *ent.GuidelineBlock) []piece {
	markdown := strings.TrimSpace(block.Markdown)
	if markdown == "" {
		return nil
	}
	content := func(text string, continues *bool) piece {
		return piece{block: block.ID, page: block.Page, text: describeImages(text), kind: block.Kind, continues: continues}
	}
	if block.Kind == guidelineblock.KindIndex {
		return []piece{content(markdown, block.ContinuesPrevious)}
	}

	var pieces []piece
	var run []string
	continues := block.ContinuesPrevious
	flush := func() {
		if text := strings.TrimSpace(strings.Join(run, "\n")); text != "" {
			pieces = append(pieces, content(text, continues))
			continues = nil // Only the block's first text can go on from the block before.
		}
		run = nil
	}
	inCode := false
	for _, line := range splitLines(markdown) {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
		} else if !inCode {
			if level, title := parseHeading(line); level > 0 {
				flush()
				pieces = append(pieces, piece{block: block.ID, page: block.Page, level: level, text: title})
				continue
			}
		}
		run = append(run, line)
	}
	flush()
	return pieces
}

func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// parseHeading: `## **II. CHẨN ĐOÁN**` is level 2, "II. CHẨN ĐOÁN". Level 0 means it isn't a heading.
func parseHeading(line string) (int, string) {
	line = strings.TrimSpace(line)
	rest := strings.TrimLeft(line, "#")
	level := len(line) - len(rest)
	if level < 1 || level > 6 || !strings.HasPrefix(rest, " ") {
		return 0, ""
	}
	title := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest), "#"))
	title = strings.TrimSpace(strings.Trim(strings.TrimSpace(strings.ReplaceAll(title, "**", "")), "*"))
	if title == "" {
		return 0, ""
	}
	return level, title
}

// describeImages keeps only captions, since pictures can't be searched: `![Hình 1. Nẹp](mineru://…)` → `[Hình 1. Nẹp]`.
func describeImages(text string) string {
	var out strings.Builder
	for {
		before, image, found := strings.Cut(text, "![")
		out.WriteString(before)
		if !found {
			return out.String()
		}
		caption, target, _ := strings.Cut(image, "](")
		_, after, complete := strings.Cut(target, ")")
		if !complete {
			out.WriteString("![")
			text = image
			continue
		}
		if caption = strings.TrimSpace(caption); caption != "" {
			out.WriteString("[" + caption + "]")
		}
		text = after
	}
}

func isPipeRow(line string) bool {
	line = strings.TrimSpace(line)
	return strings.HasPrefix(line, "|") || strings.Count(line, "|") >= 2
}

// isTableSeparator accepts any divider under a table's header: `| --- | --- |`, `|:---|---:|`.
func isTableSeparator(line string) bool {
	return strings.Contains(line, "-") && strings.Contains(line, "|") &&
		!slices.ContainsFunc(tableCells(line), func(cell string) bool {
			dashes := strings.Trim(cell, ":")
			return len(dashes) < 2 || strings.Trim(dashes, "-") != ""
		})
}

// startsTable tells whether a table with a header starts at the line.
func startsTable(lines []string, at int) bool {
	return at+1 < len(lines) && isPipeRow(lines[at]) && isTableSeparator(lines[at+1])
}

// tableCells leaves an escaped `\|` inside its cell.
func tableCells(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	if rest, found := strings.CutSuffix(line, "|"); found && !strings.HasSuffix(rest, `\`) {
		line = rest
	}
	var cells []string
	start, escaped := 0, false
	for i, ch := range line {
		switch {
		case escaped:
			escaped = false
		case ch == '\\':
			escaped = true
		case ch == '|':
			cells = append(cells, strings.TrimSpace(line[start:i]))
			start = i + 1
		}
	}
	return append(cells, strings.TrimSpace(line[start:]))
}

// isListItem recognizes `- `, `• `, `12. `, `2) ` and `a) `.
func isListItem(line string) bool {
	for _, bullet := range []string{"- ", "* ", "+ ", "• ", "– "} {
		if strings.HasPrefix(line, bullet) {
			return true
		}
	}
	rest := strings.TrimLeft(line, "0123456789")
	digits := len(line) - len(rest)
	if digits == 0 && line != "" && line[0] >= 'a' && line[0] <= 'z' {
		rest = line[1:]
	} else if digits == 0 || digits > 3 {
		return false
	}
	return strings.HasPrefix(rest, ". ") || strings.HasPrefix(rest, ") ")
}
